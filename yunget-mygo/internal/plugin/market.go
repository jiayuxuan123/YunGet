package plugin

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/wasmrt"
)

// IsWasmBinary reports whether raw starts with the standard WebAssembly binary magic header.
func IsWasmBinary(raw []byte) bool {
	return len(raw) >= 8 && raw[0] == 0x00 && raw[1] == 0x61 && raw[2] == 0x73 && raw[3] == 0x6d
}

// IsWasmRecord reports whether rec points to a .wasm module rather than a JS script.
func IsWasmRecord(rec InstalledRecord) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(rec.ScriptPath)), ".wasm") ||
		strings.HasPrefix(strings.ToLower(strings.TrimSpace(rec.ID)), "wasm.")
}

const SupportedMarketSchema = 2

type MirrorRoute string

const (
	RouteOfficialCFMirror   MirrorRoute = "OFFICIAL_CF_MIRROR"
	RouteSourceMirror       MirrorRoute = "SOURCE_MIRROR"
	RouteGlobalGitHubMirror MirrorRoute = "GLOBAL_GITHUB_MIRROR"
	RoutePublicChinaMirror  MirrorRoute = "PUBLIC_CHINA_MIRROR"
	RouteDirect             MirrorRoute = "DIRECT"
)

const (
	officialGitHubRawPrefix = "https://raw.githubusercontent.com/jiayuxuan123/YunGet-Plugins/main/"
	officialCFMirrorPrefix  = "https://community.yunget.yunl.us.ci/plugins-mirror/"
	publicChinaMirrorPrefix = "https://ghfast.top/"
)

type MirrorCandidate struct {
	URL   string
	Route MirrorRoute
}

// MirrorCandidates 候选回退顺序：
// 本源自定义镜像 -> 全局 GitHub 镜像 -> 官方国内 Cloudflare Edge 镜像 -> 公共国内加速镜像 -> GitHub 原始直连。
// 所有通道取回的字节走完全同一条本地 Ed25519 + SHA-256 验签链。
func MirrorCandidates(rawURL, globalPrefix, sourceMirror string) []MirrorCandidate {
	raw := strings.TrimSpace(rawURL)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []MirrorCandidate
	add := func(cand MirrorCandidate) {
		if !seen[cand.URL] {
			seen[cand.URL] = true
			out = append(out, cand)
		}
	}
	apply := func(target, prefix string) string {
		p := strings.TrimSpace(prefix)
		if !strings.HasSuffix(p, "/") {
			p += "/"
		}
		return p + target
	}
	if sm := strings.TrimSpace(sourceMirror); sm != "" {
		add(MirrorCandidate{URL: apply(raw, sm), Route: RouteSourceMirror})
	} else if gp := strings.TrimSpace(globalPrefix); gp != "" && isGitHubHost(u.Host) {
		add(MirrorCandidate{URL: apply(raw, gp), Route: RouteGlobalGitHubMirror})
	}
	// 官方 YunGet-Plugins 仓库资源默认优先走国内直连的 Cloudflare Edge 镜像，未自定义镜像时额外提供公共国内镜像保底
	if strings.HasPrefix(raw, officialGitHubRawPrefix) {
		rel := strings.TrimPrefix(raw, officialGitHubRawPrefix)
		add(MirrorCandidate{URL: officialCFMirrorPrefix + rel, Route: RouteOfficialCFMirror})
		if strings.TrimSpace(sourceMirror) == "" && strings.TrimSpace(globalPrefix) == "" {
			add(MirrorCandidate{URL: apply(raw, publicChinaMirrorPrefix), Route: RoutePublicChinaMirror})
		}
	}
	add(MirrorCandidate{URL: raw, Route: RouteDirect})
	return out
}

func isGitHubHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "github.com" || h == "raw.githubusercontent.com" || strings.HasSuffix(h, ".githubusercontent.com")
}

// ---------- MarketIndex（1:1 对齐 MarketIndex.kt） ----------

type MarketVersion struct {
	Version     string   `json:"version"`
	ScriptURL   string   `json:"scriptUrl"`
	DownloadURL string   `json:"downloadUrl,omitempty"`
	SHA256      string   `json:"sha256"`
	Signature   string   `json:"signature"`
	KeyID       string   `json:"keyId,omitempty"`
	Changelog   string   `json:"changelog"`
	Permissions []string `json:"permissions,omitempty"`
}

func (v *MarketVersion) UnmarshalJSON(data []byte) error {
	type alias struct {
		Version     string   `json:"version"`
		ScriptURL   string   `json:"scriptUrl"`
		DownloadURL string   `json:"downloadUrl"`
		SHA256      string   `json:"sha256"`
		Signature   string   `json:"signature"`
		KeyID       string   `json:"keyId"`
		Changelog   string   `json:"changelog"`
		Permissions []string `json:"permissions"`
	}
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	a.ScriptURL = strings.TrimSpace(a.ScriptURL)
	a.DownloadURL = strings.TrimSpace(a.DownloadURL)
	if a.ScriptURL == "" && a.DownloadURL != "" {
		a.ScriptURL = a.DownloadURL
	}
	if a.DownloadURL == "" && a.ScriptURL != "" {
		a.DownloadURL = a.ScriptURL
	}
	*v = MarketVersion(a)
	return nil
}

func (v MarketVersion) effectiveURL() string {
	return nonEmpty(v.ScriptURL, v.DownloadURL)
}

type MarketPlugin struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Author      string          `json:"author"`
	Description string          `json:"description"`
	Permissions []string        `json:"permissions"`
	Versions    []MarketVersion `json:"versions"`
	SourceID    string          `json:"-"`
}

func (p MarketPlugin) Latest() *MarketVersion {
	if len(p.Versions) == 0 {
		return nil
	}
	best := p.Versions[0]
	for _, v := range p.Versions[1:] {
		if CompareSemver(v.Version, best.Version) > 0 {
			best = v
		}
	}
	return &best
}

type MarketSkipped struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type MarketIndex struct {
	SchemaVersion int             `json:"schemaVersion"`
	SourceID      string          `json:"sourceId"`
	SourceName    string          `json:"sourceName"`
	TrustLevel    string          `json:"trustLevel"`
	PublicKeyURL  string          `json:"publicKeyUrl"`
	PublicKey     string          `json:"publicKey,omitempty"`
	Plugins       []MarketPlugin  `json:"plugins"`
	Skipped       []MarketSkipped `json:"skipped"`
}

func ParseMarketIndex(rawJSON string) (*MarketIndex, error) {
	var root struct {
		SchemaVersion int `json:"schemaVersion"`
		Source        struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			TrustLevel   string `json:"trustLevel"`
			PublicKeyURL string `json:"publicKeyUrl"`
			PublicKey    string `json:"publicKey"`
		} `json:"source"`
		Plugins []json.RawMessage `json:"plugins"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &root); err != nil {
		return nil, fmt.Errorf("插件源索引 JSON 解析失败: %w", err)
	}
	if root.SchemaVersion <= 0 {
		return nil, fmt.Errorf("索引缺少 schemaVersion")
	}
	if root.SchemaVersion > SupportedMarketSchema {
		return nil, fmt.Errorf("索引格式版本 %d 高于当前支持版本 %d，请先更新应用", root.SchemaVersion, SupportedMarketSchema)
	}
	idx := &MarketIndex{
		SchemaVersion: root.SchemaVersion,
		SourceID:      nonEmpty(root.Source.ID, "unknown"),
		SourceName:    nonEmpty(root.Source.Name, "未命名插件源"),
		TrustLevel:    nonEmpty(root.Source.TrustLevel, "untrusted"),
		PublicKeyURL:  strings.TrimSpace(root.Source.PublicKeyURL),
		PublicKey:     strings.TrimSpace(root.Source.PublicKey),
	}
	for _, raw := range root.Plugins {
		var p MarketPlugin
		if err := json.Unmarshal(raw, &p); err != nil {
			idx.Skipped = append(idx.Skipped, MarketSkipped{Reason: "条目 JSON 格式错误"})
			continue
		}
		p.ID = strings.TrimSpace(p.ID)
		if !validPluginID(p.ID) {
			idx.Skipped = append(idx.Skipped, MarketSkipped{ID: p.ID, Reason: "插件 ID 不合法"})
			continue
		}
		if len(p.Versions) == 0 {
			idx.Skipped = append(idx.Skipped, MarketSkipped{ID: p.ID, Reason: "缺少可用版本"})
			continue
		}
		if p.Name == "" {
			p.Name = p.ID
		}
		p.SourceID = idx.SourceID
		idx.Plugins = append(idx.Plugins, p)
	}
	return idx, nil
}

// CompareSemver 对比两个版本号（支持 v 前缀、多段数字与预发布后缀：1.0.0-rc1 < 1.0.0）。
func CompareSemver(a, b string) int {
	baseA, preA := splitSemver(a)
	baseB, preB := splitSemver(b)
	n := len(baseA)
	if len(baseB) > n {
		n = len(baseB)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(baseA) {
			va = baseA[i]
		}
		if i < len(baseB) {
			vb = baseB[i]
		}
		if va != vb {
			if va > vb {
				return 1
			}
			return -1
		}
	}
	if preA == "" && preB == "" {
		return 0
	}
	if preA == "" {
		return 1
	}
	if preB == "" {
		return -1
	}
	return comparePreRelease(preA, preB)
}

func splitSemver(raw string) ([]int, string) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if plus := strings.IndexByte(s, '+'); plus >= 0 {
		s = s[:plus]
	}
	var pre string
	if dash := strings.IndexByte(s, '-'); dash >= 0 {
		pre = strings.TrimSpace(s[dash+1:])
		s = s[:dash]
	}
	parts := strings.Split(s, ".")
	nums := make([]int, len(parts))
	for i, part := range parts {
		nums[i], _ = strconv.Atoi(strings.TrimSpace(part))
	}
	return nums, pre
}

func comparePreRelease(a, b string) int {
	pa := strings.FieldsFunc(a, func(r rune) bool { return r == '.' || r == '-' })
	pb := strings.FieldsFunc(b, func(r rune) bool { return r == '.' || r == '-' })
	n := len(pa)
	if len(pb) < n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		if cmp := comparePreSegment(pa[i], pb[i]); cmp != 0 {
			return cmp
		}
	}
	if len(pa) > len(pb) {
		return 1
	}
	if len(pa) < len(pb) {
		return -1
	}
	return 0
}

func comparePreSegment(a, b string) int {
	na, errA := strconv.Atoi(a)
	nb, errB := strconv.Atoi(b)
	if errA == nil && errB == nil {
		if na > nb {
			return 1
		}
		if na < nb {
			return -1
		}
		return 0
	}
	if errA == nil {
		return -1
	}
	if errB == nil {
		return 1
	}
	alphaA, numA, hasNumA := splitAlphaNum(strings.ToLower(a))
	alphaB, numB, hasNumB := splitAlphaNum(strings.ToLower(b))
	if alphaA != alphaB {
		if alphaA > alphaB {
			return 1
		}
		return -1
	}
	if hasNumA && hasNumB {
		if numA > numB {
			return 1
		}
		if numA < numB {
			return -1
		}
	}
	if a > b {
		return 1
	}
	if a < b {
		return -1
	}
	return 0
}

func splitAlphaNum(s string) (string, int, bool) {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	if i == len(s) {
		return s, 0, false
	}
	n, err := strconv.Atoi(s[i:])
	if err != nil {
		return s, 0, false
	}
	return s[:i], n, true
}

// ---------- 持久化插件仓库 + 单代回滚存储（1:1 复刻 PluginRepository + PluginRollbackStore） ----------

type PluginSource struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	IndexURL     string `json:"indexUrl"`
	MirrorPrefix string `json:"mirrorPrefix"`
	TrustLevel   string `json:"trustLevel"`
	Enabled      bool   `json:"enabled"`
	PublicKey    string `json:"publicKey,omitempty"`
}

type InstalledRecord struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Version        string   `json:"version"`
	Enabled        bool     `json:"enabled"`
	ScriptPath     string   `json:"scriptPath"`
	ScriptSHA256   string   `json:"scriptSha256"`
	SourceKind     string   `json:"sourceKind"` // paste / file / market
	SourceURI      string   `json:"sourceUri"`
	TrustLevel     string   `json:"trustLevel"`
	Permissions    []string `json:"permissions,omitempty"`
	ApprovedGrants []string `json:"approvedGrants,omitempty"`
	InstalledAt    int64    `json:"installedAt"`
}

type RollbackSnapshot struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Version        string   `json:"version"`
	ScriptPath     string   `json:"scriptPath"`
	ScriptSHA256   string   `json:"scriptSha256"`
	SourceKind     string   `json:"sourceKind"`
	SourceURI      string   `json:"sourceUri"`
	TrustLevel     string   `json:"trustLevel"`
	Permissions    []string `json:"permissions,omitempty"`
	ApprovedGrants []string `json:"approvedGrants,omitempty"`
	SavedAt        int64    `json:"savedAt"`
}

type Repository struct {
	mu               sync.Mutex
	rootDir          string
	manager          *Manager
	installed        map[string]InstalledRecord
	sources          []PluginSource
	sourceKeys       map[string]string
	managedGrants    map[string]bool
	installedModTime time.Time
	sourcesModTime   time.Time
	installedHash    [32]byte
	hasInstalledHash bool
	sourcesHash      [32]byte
	hasSourcesHash   bool
}

var minimalDefaultGrants = []string{"http", "network", "crypto", "log", "time"}

func isMinimalDefaultGrant(perm string) bool {
	for _, g := range minimalDefaultGrants {
		if g == perm {
			return true
		}
	}
	return false
}

func effectiveGrants(approved []string) []string {
	return mergePermissions(minimalDefaultGrants, approved)
}

func (r *Repository) syncManagerGrantsLocked() {
	if r.manager == nil {
		return
	}
	needed := map[string]bool{}
	for _, rec := range r.installed {
		if !rec.Enabled {
			continue
		}
		for _, g := range rec.ApprovedGrants {
			g = strings.TrimSpace(g)
			if g != "" && !isMinimalDefaultGrant(g) {
				needed[g] = true
			}
		}
	}
	if r.managedGrants == nil {
		r.managedGrants = map[string]bool{}
	}
	for g := range needed {
		if !r.managedGrants[g] {
			r.manager.SetGrant(g, true)
			r.managedGrants[g] = true
		}
	}
	for g := range r.managedGrants {
		if !needed[g] {
			r.manager.SetGrant(g, false)
			delete(r.managedGrants, g)
		}
	}
}

var reValidPluginID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{1,63}$`)

func validPluginID(id string) bool {
	return reValidPluginID.MatchString(id) && !strings.Contains(id, "..")
}

func sanitizeIDForFile(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func OpenRepository(dataDir string, mgr *Manager) (*Repository, error) {
	repo, err := OpenRepositoryMetadataOnly(dataDir, mgr)
	if err != nil {
		return nil, err
	}
	repo.bootEnabledPlugins()
	return repo, nil
}

// OpenRepositoryMetadataOnly loads installed.json / sources.json WITHOUT executing any JS plugin code.
// Callers (GUI, CLI, MCP) MUST check SafeMode / MCPEnabled before activating scripts via ReadVerifiedScript.
func OpenRepositoryMetadataOnly(dataDir string, mgr *Manager) (*Repository, error) {
	root := filepath.Join(dataDir, "plugins")
	for _, sub := range []string{"scripts", "sources", "rollback"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			return nil, err
		}
	}
	repo := &Repository{
		rootDir:       root,
		manager:       mgr,
		installed:     map[string]InstalledRecord{},
		sourceKeys:    map[string]string{},
		managedGrants: map[string]bool{},
	}
	repo.loadState()
	return repo, nil
}

// ReadVerifiedScript reads an installed plugin's script from the controlled scripts directory
// and verifies its SHA-256 digest matches the persisted installation record before execution.
func (r *Repository) ReadVerifiedScript(id string) ([]byte, InstalledRecord, error) {
	r.mu.Lock()
	rec, ok := r.installed[id]
	scriptsDir := filepath.Clean(filepath.Join(r.rootDir, "scripts"))
	r.mu.Unlock()
	if !ok {
		return nil, InstalledRecord{}, fmt.Errorf("插件 %q 未安装", id)
	}
	cleanPath := filepath.Clean(rec.ScriptPath)
	rel, err := filepath.Rel(scriptsDir, cleanPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, rec, fmt.Errorf("插件 %q 脚本路径越界：%s", id, rec.ScriptPath)
	}
	raw, err := os.ReadFile(cleanPath)
	if err != nil {
		return nil, rec, err
	}
	if err := verifyScriptSHA256(raw, rec.ScriptSHA256); err != nil {
		return nil, rec, fmt.Errorf("插件 %q 脚本完整性校验失败：%w", id, err)
	}
	return raw, rec, nil
}

const (
	defaultOfficialSourceURL       = "https://raw.githubusercontent.com/jiayuxuan123/YunGet-Plugins/main/plugins.json"
	legacyDefaultOfficialSourceURL = "https://raw.githubusercontent.com/jiayuxuan123/YunGet/main/plugins/plugins.json"
)

func (r *Repository) loadState() {
	instPath := filepath.Join(r.rootDir, "installed.json")
	if fi, serr := os.Stat(instPath); serr == nil {
		r.installedModTime = fi.ModTime()
	}
	if b, err := os.ReadFile(instPath); err == nil {
		var list []InstalledRecord
		if json.Unmarshal(b, &list) == nil {
			next := make(map[string]InstalledRecord, len(list))
			for _, rec := range list {
				next[rec.ID] = rec
			}
			r.installed = next
			r.installedHash = sha256.Sum256(b)
			r.hasInstalledHash = true
		}
	}
	srcPath := filepath.Join(r.rootDir, "sources.json")
	if fi, serr := os.Stat(srcPath); serr == nil {
		r.sourcesModTime = fi.ModTime()
	}
	if b, err := os.ReadFile(srcPath); err == nil {
		if json.Unmarshal(b, &r.sources) == nil {
			r.sourcesHash = sha256.Sum256(b)
			r.hasSourcesHash = true
		}
	}
	if len(r.sources) == 0 {
		r.sources = []PluginSource{
			{
				ID:         "official-yunget",
				Name:       "云取官方插件源",
				IndexURL:   defaultOfficialSourceURL,
				TrustLevel: "official",
				Enabled:    true,
			},
		}
		r.saveSourcesLocked()
	} else {
		migrated := false
		for i := range r.sources {
			if r.sources[i].ID == "official-yunget" && strings.TrimSpace(r.sources[i].IndexURL) == legacyDefaultOfficialSourceURL {
				r.sources[i].IndexURL = defaultOfficialSourceURL
				migrated = true
			}
			if strings.TrimSpace(r.sources[i].PublicKey) != "" {
				r.sourceKeys[r.sources[i].ID] = strings.TrimSpace(r.sources[i].PublicKey)
			}
		}
		if migrated {
			r.saveSourcesLocked()
		}
	}
}

func (r *Repository) bootEnabledPlugins() {
	if r.manager == nil {
		return
	}
	r.mu.Lock()
	r.syncManagerGrantsLocked()
	snapshot := make([]InstalledRecord, 0, len(r.installed))
	for _, rec := range r.installed {
		if rec.Enabled {
			snapshot = append(snapshot, rec)
		}
	}
	r.mu.Unlock()
	for _, rec := range snapshot {
		if b, err := os.ReadFile(rec.ScriptPath); err == nil {
			if err := verifyScriptSHA256(b, rec.ScriptSHA256); err != nil {
				continue
			}
			if IsWasmRecord(rec) || IsWasmBinary(b) {
				continue
			}
			eff := effectiveGrants(rec.ApprovedGrants)
			r.manager.SetPluginGrants(rec.ID, eff)
			_, _ = r.manager.LoadScriptWithGrants(rec.ID, rec.SourceURI, string(b), eff)
		}
	}
}

// ReloadIfChanged reloads installed.json / sources.json when updated externally by yunget-cli or MCP.
// Compares content SHA-256 so same-tick Windows NTFS rewrites are never missed.
func (r *Repository) ReloadIfChanged() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	changed := false
	instPath := filepath.Join(r.rootDir, "installed.json")
	if b, rerr := os.ReadFile(instPath); rerr == nil && len(b) > 0 {
		sum := sha256.Sum256(b)
		if !r.hasInstalledHash || sum != r.installedHash {
			var list []InstalledRecord
			if json.Unmarshal(b, &list) == nil {
				next := make(map[string]InstalledRecord, len(list))
				for _, rec := range list {
					next[rec.ID] = rec
				}
				r.installed = next
				r.installedHash = sum
				r.hasInstalledHash = true
				if fi, err := os.Stat(instPath); err == nil {
					r.installedModTime = fi.ModTime()
				}
				changed = true
			}
		}
	}
	srcPath := filepath.Join(r.rootDir, "sources.json")
	if b, rerr := os.ReadFile(srcPath); rerr == nil && len(b) > 0 {
		sum := sha256.Sum256(b)
		if !r.hasSourcesHash || sum != r.sourcesHash {
			var list []PluginSource
			if json.Unmarshal(b, &list) == nil {
				r.sources = list
				r.sourcesHash = sum
				r.hasSourcesHash = true
				if fi, err := os.Stat(srcPath); err == nil {
					r.sourcesModTime = fi.ModTime()
				}
				changed = true
			}
		}
	}
	return changed
}

func (r *Repository) saveInstalledLocked() {
	list := make([]InstalledRecord, 0, len(r.installed))
	for _, rec := range r.installed {
		list = append(list, rec)
	}
	b, _ := json.MarshalIndent(list, "", "  ")
	dst := filepath.Join(r.rootDir, "installed.json")
	_ = store.WithFileLock(dst, func() error {
		tmp := fmt.Sprintf("%s.%d.tmp", dst, time.Now().UnixNano())
		if err := os.WriteFile(tmp, b, 0o644); err == nil {
			if os.Rename(tmp, dst) != nil {
				_ = os.WriteFile(dst, b, 0o644)
				_ = os.Remove(tmp)
			}
		}
		return nil
	})
	r.installedHash = sha256.Sum256(b)
	r.hasInstalledHash = true
	if fi, serr := os.Stat(dst); serr == nil {
		r.installedModTime = fi.ModTime()
	}
}

func (r *Repository) saveSourcesLocked() {
	b, _ := json.MarshalIndent(r.sources, "", "  ")
	dst := filepath.Join(r.rootDir, "sources.json")
	_ = store.WithFileLock(dst, func() error {
		tmp := fmt.Sprintf("%s.%d.tmp", dst, time.Now().UnixNano())
		if err := os.WriteFile(tmp, b, 0o644); err == nil {
			if os.Rename(tmp, dst) != nil {
				_ = os.WriteFile(dst, b, 0o644)
				_ = os.Remove(tmp)
			}
		}
		return nil
	})
	r.sourcesHash = sha256.Sum256(b)
	r.hasSourcesHash = true
	if fi, serr := os.Stat(dst); serr == nil {
		r.sourcesModTime = fi.ModTime()
	}
}

func (r *Repository) ListInstalled() []InstalledRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]InstalledRecord, 0, len(r.installed))
	for _, rec := range r.installed {
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (r *Repository) ListSources() []PluginSource {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]PluginSource, len(r.sources))
	copy(out, r.sources)
	return out
}

var reGitHubShorthand = regexp.MustCompile(`^([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)$`)

func normalizeSourceInput(name, rawURL string) (string, string, error) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return "", "", fmt.Errorf("插件源地址不能为空")
	}
	derivedName := ""
	if !strings.Contains(raw, "://") {
		trimmed := strings.Trim(raw, "/")
		if m := reGitHubShorthand.FindStringSubmatch(trimmed); m != nil {
			owner := m[1]
			repo := strings.TrimSuffix(m[2], ".git")
			if owner != "." && owner != ".." && repo != "" && repo != "." && repo != ".." {
				raw = fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/main/plugins.json", owner, repo)
				derivedName = owner + "/" + repo
			}
		}
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", "", fmt.Errorf("插件源地址须为 http(s)://... 或 owner/repo")
	}
	finalName := strings.TrimSpace(name)
	if finalName == "" {
		if derivedName != "" {
			finalName = derivedName
		} else if strings.EqualFold(u.Hostname(), "raw.githubusercontent.com") {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
				finalName = parts[0] + "/" + parts[1]
			}
		}
		if finalName == "" {
			finalName = u.Host
		}
	}
	return finalName, raw, nil
}

func (r *Repository) AddSource(name, indexURL, mirrorPrefix string) error {
	finalName, finalURL, err := normalizeSourceInput(name, indexURL)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	id := fmt.Sprintf("src-%d", time.Now().UnixMilli())
	r.sources = append(r.sources, PluginSource{
		ID:           id,
		Name:         finalName,
		IndexURL:     finalURL,
		MirrorPrefix: strings.TrimSpace(mirrorPrefix),
		TrustLevel:   "community",
		Enabled:      true,
	})
	r.saveSourcesLocked()
	return nil
}

func (r *Repository) RemoveSource(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]PluginSource, 0, len(r.sources))
	for _, s := range r.sources {
		if s.ID != id {
			out = append(out, s)
		}
	}
	r.sources = out
	r.saveSourcesLocked()
}

// FetchSourceIndex 拉取并解析某个插件源的索引（支持镜像回退与本地缓存）。
func (r *Repository) FetchSourceIndex(ctx context.Context, src PluginSource, globalMirror string) (*MarketIndex, MirrorRoute, error) {
	cands := MirrorCandidates(src.IndexURL, globalMirror, src.MirrorPrefix)
	if len(cands) == 0 {
		return nil, "", fmt.Errorf("无效的插件源地址：%s", src.IndexURL)
	}
	cl := &http.Client{Timeout: 12 * time.Second}
	cacheFile := filepath.Join(r.rootDir, "sources", sanitizeIDForFile(src.ID)+".json")
	for _, cand := range cands {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cand.URL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "YunGet/3.0")
		resp, err := cl.Do(req)
		if err != nil {
			continue
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if rerr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			continue
		}
		idx, err := ParseMarketIndex(string(body))
		if err != nil {
			return nil, cand.Route, err
		}
		r.cacheSourcePublicKey(ctx, src, idx, globalMirror)
		_ = os.WriteFile(cacheFile, body, 0o644)
		return idx, cand.Route, nil
	}
	if cached, err := os.ReadFile(cacheFile); err == nil {
		if idx, err := ParseMarketIndex(string(cached)); err == nil {
			r.cacheSourcePublicKey(ctx, src, idx, globalMirror)
			return idx, RouteDirect, nil
		}
	}
	return nil, "", fmt.Errorf("插件源「%s」全部通道均无法拉取", src.Name)
}

func (r *Repository) cacheSourcePublicKey(ctx context.Context, src PluginSource, idx *MarketIndex, globalMirror string) {
	pub := strings.TrimSpace(src.PublicKey)
	if pub == "" && idx != nil {
		pub = strings.TrimSpace(idx.PublicKey)
	}
	if pub == "" && idx != nil && strings.TrimSpace(idx.PublicKeyURL) != "" {
		cands := MirrorCandidates(idx.PublicKeyURL, globalMirror, src.MirrorPrefix)
		cl := &http.Client{Timeout: 8 * time.Second}
		for _, cand := range cands {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, cand.URL, nil)
			if err != nil {
				continue
			}
			resp, err := cl.Do(req)
			if err != nil {
				continue
			}
			b, rerr := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			resp.Body.Close()
			if rerr == nil && resp.StatusCode >= 200 && resp.StatusCode < 300 && len(b) > 0 {
				pub = strings.TrimSpace(string(b))
				break
			}
		}
	}
	if pub == "" {
		return
	}
	r.mu.Lock()
	if r.sourceKeys == nil {
		r.sourceKeys = map[string]string{}
	}
	if src.ID != "" {
		r.sourceKeys[src.ID] = pub
	}
	if idx != nil && idx.SourceID != "" {
		r.sourceKeys[idx.SourceID] = pub
	}
	r.mu.Unlock()
}

// InstallScript 将插件脚本文本落盘、记录上一版回滚快照，并加载进 moejs 沙盒。
func (r *Repository) InstallScript(id, name, version, script, sourceKind, sourceURI, trustLevel string, perms []string) (InstalledRecord, error) {
	id = strings.TrimSpace(id)
	if !validPluginID(id) {
		return InstalledRecord{}, fmt.Errorf("插件 ID 不合法：%q", id)
	}
	if strings.TrimSpace(script) == "" {
		return InstalledRecord{}, fmt.Errorf("插件脚本内容为空")
	}
	sum := sha256.Sum256([]byte(script))
	shaHex := hex.EncodeToString(sum[:])

	r.mu.Lock()
	defer r.mu.Unlock()

	var approved []string
	if prev, ok := r.installed[id]; ok {
		approved = mergePermissions(nil, prev.ApprovedGrants)
	}
	if sourceKind == "market-official" && len(perms) > 0 {
		// 官方源且已通过 Ed25519 签名校验的安装/升级自动合并其声明能力（避免 v2.0→v2.1 新增 storage/ui 拒载）；
		// 第三方/未签名/本地粘贴源仍严格保持最小默认权限 {http, crypto, log, time}。
		approved = mergePermissions(approved, perms)
		sourceKind = "market"
	} else if (sourceKind == "local-studio" || sourceKind == "modpack") && len(perms) > 0 && len(approved) == 0 {
		// 本地制作工坊或用户已预览确认的整合包，按用户确认的能力初始化单插件白名单
		approved = mergePermissions(nil, perms)
	}
	eff := effectiveGrants(approved)

	// 在持有 r.mu 时按统一锁序（r.mu -> m.mu）完成沙盒加载校验与落盘，消除并发安装锁序竞争
	var loadedMeta Meta
	if r.manager != nil {
		r.syncManagerGrantsLocked()
		for _, g := range eff {
			if !isMinimalDefaultGrant(g) {
				r.manager.SetGrant(g, true)
			}
		}
		r.manager.SetPluginGrants(id, eff)
		lp, err := r.manager.LoadScriptWithGrants(id, sourceURI, script, eff)
		if err != nil {
			r.syncManagerGrantsLocked()
			return InstalledRecord{}, fmt.Errorf("moejs 沙盒加载校验失败: %w", err)
		}
		if lp != nil {
			loadedMeta = lp.Meta
		}
	}
	if strings.TrimSpace(name) == "" || strings.TrimSpace(name) == id {
		if strings.TrimSpace(loadedMeta.Name) != "" {
			name = strings.TrimSpace(loadedMeta.Name)
		} else if parsedName := extractMetaFieldFromJS(script, "name"); parsedName != "" {
			name = parsedName
		}
	}
	if strings.TrimSpace(version) == "" || sourceKind == "modpack" {
		if strings.TrimSpace(loadedMeta.Version) != "" {
			version = strings.TrimSpace(loadedMeta.Version)
		} else if parsedVer := extractMetaFieldFromJS(script, "version"); parsedVer != "" {
			version = parsedVer
		}
	}

	scriptPath := filepath.Join(r.rootDir, "scripts", fmt.Sprintf("%s_%s.js", sanitizeIDForFile(id), shaHex[:8]))
	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		if r.manager != nil {
			if prev, ok := r.installed[id]; ok && prev.Enabled {
				if pb, perr := os.ReadFile(prev.ScriptPath); perr == nil && verifyScriptSHA256(pb, prev.ScriptSHA256) == nil {
					prevEff := effectiveGrants(prev.ApprovedGrants)
					r.manager.SetPluginGrants(prev.ID, prevEff)
					_, _ = r.manager.LoadScriptWithGrants(prev.ID, prev.SourceURI, string(pb), prevEff)
				}
			} else {
				r.manager.Unload(id)
			}
		}
		return InstalledRecord{}, err
	}

	// 若已存在旧版本，保存单代回滚快照（对应 PluginRollbackStore.save）
	if prev, ok := r.installed[id]; ok && prev.ScriptPath != "" && prev.ScriptPath != scriptPath {
		r.saveRollbackLocked(RollbackSnapshot{
			ID:             prev.ID,
			Name:           prev.Name,
			Version:        prev.Version,
			ScriptPath:     prev.ScriptPath,
			ScriptSHA256:   prev.ScriptSHA256,
			SourceKind:     prev.SourceKind,
			SourceURI:      prev.SourceURI,
			TrustLevel:     prev.TrustLevel,
			Permissions:    prev.Permissions,
			ApprovedGrants: prev.ApprovedGrants,
			SavedAt:        time.Now().UnixMilli(),
		})
	}

	rec := InstalledRecord{
		ID:             id,
		Name:           nonEmpty(name, id),
		Version:        nonEmpty(version, "1.0.0"),
		Enabled:        true,
		ScriptPath:     scriptPath,
		ScriptSHA256:   shaHex,
		SourceKind:     nonEmpty(sourceKind, "paste"),
		SourceURI:      sourceURI,
		TrustLevel:     nonEmpty(trustLevel, "local"),
		Permissions:    perms,
		ApprovedGrants: approved,
		InstalledAt:    time.Now().UnixMilli(),
	}
	r.installed[id] = rec
	r.syncManagerGrantsLocked()
	r.saveInstalledLocked()
	r.cleanupOrphanScriptsLocked()
	return rec, nil
}

// InstallFromMarket 从插件市场下载脚本，严格校验 SHA-256（缺省直接拒绝，不回退镜像）与可选 Ed25519 验签后安装进 moejs。
func (r *Repository) InstallFromMarket(ctx context.Context, p MarketPlugin, v MarketVersion, globalMirror, sourceMirror, trustLevel string) (InstalledRecord, error) {
	pubKey := r.lookupSourcePublicKey(p, sourceMirror)
	return r.InstallFromMarketWithPublicKey(ctx, p, v, globalMirror, sourceMirror, trustLevel, pubKey)
}

// InstallFromMarketWithPublicKey 支持显式传入源公钥的插件市场安装入口。
func (r *Repository) InstallFromMarketWithPublicKey(ctx context.Context, p MarketPlugin, v MarketVersion, globalMirror, sourceMirror, trustLevel, publicKey string) (InstalledRecord, error) {
	want := strings.ToLower(strings.TrimSpace(v.SHA256))
	want = strings.TrimPrefix(want, "sha256:")
	if want == "" {
		return InstalledRecord{}, fmt.Errorf("安全校验失败：插件「%s」缺少 SHA-256 校验值", p.Name)
	}
	scriptURL := v.effectiveURL()
	cands := MirrorCandidates(scriptURL, globalMirror, sourceMirror)
	if len(cands) == 0 {
		return InstalledRecord{}, fmt.Errorf("插件脚本地址非法：%s", scriptURL)
	}
	cl := &http.Client{Timeout: 15 * time.Second}
	var fetched []byte
	for _, cand := range cands {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cand.URL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "YunGet/3.0")
		resp, err := cl.Do(req)
		if err != nil {
			continue
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if rerr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 || len(body) == 0 {
			continue
		}
		fetched = body
		break
	}
	if len(fetched) == 0 {
		return InstalledRecord{}, fmt.Errorf("下载插件「%s」脚本失败", p.Name)
	}
	// 严格 SHA-256 校验（对齐 PluginMirror 安全边界②：校验失败直接拒绝，不再换镜像）
	got := sha256.Sum256(fetched)
	gotHex := hex.EncodeToString(got[:])
	if gotHex != want {
		shortWant := want
		if len(shortWant) > 12 {
			shortWant = shortWant[:12]
		}
		return InstalledRecord{}, fmt.Errorf("安全校验失败：SHA-256 不匹配（期望 %s，实得 %s）", shortWant, gotHex[:12])
	}
	// 当版本带 Signature 且源配置了公钥时执行 Ed25519 验签
	sig := strings.TrimSpace(v.Signature)
	pub := strings.TrimSpace(publicKey)
	if pub == "" {
		pub = r.lookupSourcePublicKey(p, sourceMirror)
	}
	verifiedEd25519 := false
	if sig != "" && pub != "" {
		if err := VerifyEd25519Signature(fetched, sig, pub); err != nil {
			return InstalledRecord{}, fmt.Errorf("安全校验失败：Ed25519 签名验证未通过: %w", err)
		}
		verifiedEd25519 = true
	}
	perms := mergePermissions(v.Permissions, p.Permissions)
	if IsWasmBinary(fetched) || strings.HasSuffix(strings.ToLower(scriptURL), ".wasm") || strings.HasPrefix(strings.ToLower(p.ID), "wasm.") {
		return r.InstallWasm(p.ID, p.Name, v.Version, fetched, "market", scriptURL, trustLevel, perms)
	}
	installSourceKind := "market"
	if verifiedEd25519 && strings.EqualFold(strings.TrimSpace(trustLevel), "official") {
		installSourceKind = "market-official"
	}
	return r.InstallScript(p.ID, p.Name, v.Version, string(fetched), installSourceKind, scriptURL, trustLevel, perms)
}

// InstallWasm validates a WebAssembly binary in wasmrt, writes it to scripts/<id>_<sha8>.wasm,
// records a single-generation rollback snapshot, and persists its InstalledRecord without passing it to moejs.
func (r *Repository) InstallWasm(id, name, version string, wasmBytes []byte, sourceKind, sourceURI, trustLevel string, perms []string) (InstalledRecord, error) {
	id = strings.TrimSpace(id)
	if !validPluginID(id) {
		return InstalledRecord{}, fmt.Errorf("插件 ID 不合法：%q", id)
	}
	if !IsWasmBinary(wasmBytes) {
		return InstalledRecord{}, fmt.Errorf("WASM 模块格式无效（缺少 \\x00asm 魔数）")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mod, err := wasmrt.LoadModule(ctx, id, wasmBytes, extkernel.NewCapabilityGranter(), nil, wasmrt.Config{})
	if err != nil {
		return InstalledRecord{}, fmt.Errorf("WASM 沙盒校验失败: %w", err)
	}
	if _, merr := mod.Manifest(ctx); merr != nil {
		_ = mod.Close(ctx)
		return InstalledRecord{}, fmt.Errorf("WASM 清单读取失败: %w", merr)
	}
	_ = mod.Close(ctx)

	sum := sha256.Sum256(wasmBytes)
	shaHex := hex.EncodeToString(sum[:])

	r.mu.Lock()
	defer r.mu.Unlock()

	var approved []string
	if prev, ok := r.installed[id]; ok {
		approved = mergePermissions(nil, prev.ApprovedGrants)
	}
	scriptPath := filepath.Join(r.rootDir, "scripts", fmt.Sprintf("%s_%s.wasm", sanitizeIDForFile(id), shaHex[:8]))
	if err := os.WriteFile(scriptPath, wasmBytes, 0o644); err != nil {
		return InstalledRecord{}, err
	}
	if prev, ok := r.installed[id]; ok && prev.ScriptPath != "" && prev.ScriptPath != scriptPath {
		r.saveRollbackLocked(RollbackSnapshot{
			ID:             prev.ID,
			Name:           prev.Name,
			Version:        prev.Version,
			ScriptPath:     prev.ScriptPath,
			ScriptSHA256:   prev.ScriptSHA256,
			SourceKind:     prev.SourceKind,
			SourceURI:      prev.SourceURI,
			TrustLevel:     prev.TrustLevel,
			Permissions:    prev.Permissions,
			ApprovedGrants: prev.ApprovedGrants,
			SavedAt:        time.Now().UnixMilli(),
		})
	}
	rec := InstalledRecord{
		ID:             id,
		Name:           nonEmpty(name, id),
		Version:        nonEmpty(version, "1.0.0"),
		Enabled:        true,
		ScriptPath:     scriptPath,
		ScriptSHA256:   shaHex,
		SourceKind:     nonEmpty(sourceKind, "market"),
		SourceURI:      sourceURI,
		TrustLevel:     nonEmpty(trustLevel, "official"),
		Permissions:    mergePermissions(nil, perms),
		ApprovedGrants: approved,
		InstalledAt:    time.Now().UnixMilli(),
	}
	r.installed[id] = rec
	r.saveInstalledLocked()
	r.cleanupOrphanScriptsLocked()
	return rec, nil
}

func (r *Repository) lookupSourcePublicKey(p MarketPlugin, sourceMirror string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.SourceID != "" {
		if k := strings.TrimSpace(r.sourceKeys[p.SourceID]); k != "" {
			return k
		}
		for _, s := range r.sources {
			if s.ID == p.SourceID && strings.TrimSpace(s.PublicKey) != "" {
				return strings.TrimSpace(s.PublicKey)
			}
		}
	}
	if sourceMirror != "" {
		for _, s := range r.sources {
			if strings.TrimSpace(s.MirrorPrefix) == strings.TrimSpace(sourceMirror) && strings.TrimSpace(s.PublicKey) != "" {
				return strings.TrimSpace(s.PublicKey)
			}
		}
	}
	for _, s := range r.sources {
		if strings.TrimSpace(s.PublicKey) != "" && len(r.sources) == 1 {
			return strings.TrimSpace(s.PublicKey)
		}
	}
	return ""
}

func mergePermissions(a, b []string) []string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, item := range list {
			item = strings.TrimSpace(item)
			if item == "" || seen[item] {
				continue
			}
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

func verifyScriptSHA256(data []byte, expectedHex string) error {
	want := strings.ToLower(strings.TrimSpace(expectedHex))
	want = strings.TrimPrefix(want, "sha256:")
	if want == "" {
		return fmt.Errorf("缺少脚本 SHA-256 摘要")
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != want {
		return fmt.Errorf("脚本文件 SHA-256 校验失败（可能已被篡改）")
	}
	return nil
}

// ParseEd25519PublicKey 解析 PEM（SPKI）、Base64（SPKI/32B raw）或 64 位 Hex Ed25519 公钥。
func ParseEd25519PublicKey(raw string) (ed25519.PublicKey, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, fmt.Errorf("公钥为空")
	}
	if strings.Contains(s, "-----BEGIN") {
		block, _ := pem.Decode([]byte(s))
		if block == nil {
			return nil, fmt.Errorf("PEM 公钥格式无效")
		}
		if pub, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
			if edPub, ok := pub.(ed25519.PublicKey); ok {
				return edPub, nil
			}
			return nil, fmt.Errorf("非 Ed25519 公钥类型")
		}
		if len(block.Bytes) == ed25519.PublicKeySize {
			return ed25519.PublicKey(block.Bytes), nil
		}
		return nil, fmt.Errorf("无法解析 PEM Ed25519 公钥")
	}
	if len(s) == ed25519.PublicKeySize*2 {
		if b, err := hex.DecodeString(s); err == nil && len(b) == ed25519.PublicKeySize {
			return ed25519.PublicKey(b), nil
		}
	}
	for _, dec := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := dec.DecodeString(s); err == nil {
			if len(b) == ed25519.PublicKeySize {
				return ed25519.PublicKey(b), nil
			}
			if pub, err := x509.ParsePKIXPublicKey(b); err == nil {
				if edPub, ok := pub.(ed25519.PublicKey); ok {
					return edPub, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("不支持的 Ed25519 公钥格式")
}

// VerifyEd25519Signature 验证 Base64 或 Hex 编码的 Ed25519 签名。
func VerifyEd25519Signature(payload []byte, signatureStr, publicKeyStr string) error {
	pub, err := ParseEd25519PublicKey(publicKeyStr)
	if err != nil {
		return err
	}
	sigRaw := strings.TrimSpace(signatureStr)
	var sig []byte
	if len(sigRaw) == ed25519.SignatureSize*2 {
		if b, derr := hex.DecodeString(sigRaw); derr == nil && len(b) == ed25519.SignatureSize {
			sig = b
		}
	}
	if sig == nil {
		for _, dec := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			if b, derr := dec.DecodeString(sigRaw); derr == nil && len(b) == ed25519.SignatureSize {
				sig = b
				break
			}
		}
	}
	if len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("签名格式或长度无效")
	}
	if !ed25519.Verify(pub, payload, sig) {
		return fmt.Errorf("签名不匹配")
	}
	return nil
}

func (r *Repository) rollbackPath(id string) string {
	return filepath.Join(r.rootDir, "rollback", sanitizeIDForFile(id)+".json")
}

func (r *Repository) saveRollbackLocked(snap RollbackSnapshot) {
	b, _ := json.MarshalIndent(snap, "", "  ")
	tmp := r.rollbackPath(snap.ID) + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, r.rollbackPath(snap.ID))
	}
}

func (r *Repository) HasRollback(id string) bool {
	b, err := os.ReadFile(r.rollbackPath(id))
	if err != nil {
		return false
	}
	var snap RollbackSnapshot
	if json.Unmarshal(b, &snap) != nil || snap.ScriptPath == "" {
		return false
	}
	_, err = os.Stat(snap.ScriptPath)
	return err == nil
}

// Rollback 将插件原子回滚至上一可用版本并重新加载到 moejs。
func (r *Repository) Rollback(id string) (InstalledRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := os.ReadFile(r.rollbackPath(id))
	if err != nil {
		return InstalledRecord{}, fmt.Errorf("该插件暂无可回滚的上一版本")
	}
	var snap RollbackSnapshot
	if err := json.Unmarshal(b, &snap); err != nil || snap.ScriptPath == "" {
		return InstalledRecord{}, fmt.Errorf("回滚快照损坏")
	}
	scriptBytes, err := os.ReadFile(snap.ScriptPath)
	if err != nil {
		return InstalledRecord{}, fmt.Errorf("上一版本脚本文件已丢失: %w", err)
	}
	if err := verifyScriptSHA256(scriptBytes, snap.ScriptSHA256); err != nil {
		return InstalledRecord{}, fmt.Errorf("回滚脚本完整性校验失败: %w", err)
	}
	approved := mergePermissions(nil, snap.ApprovedGrants)
	isWasm := strings.HasSuffix(strings.ToLower(snap.ScriptPath), ".wasm") || IsWasmBinary(scriptBytes)
	if r.manager != nil && !isWasm {
		eff := effectiveGrants(approved)
		prevNeeded := r.installed[id].ApprovedGrants
		tmpRec := r.installed[id]
		tmpRec.ApprovedGrants = approved
		tmpRec.Enabled = true
		r.installed[id] = tmpRec
		r.syncManagerGrantsLocked()
		r.manager.SetPluginGrants(snap.ID, eff)
		if _, err := r.manager.LoadScriptWithGrants(snap.ID, snap.SourceURI, string(scriptBytes), eff); err != nil {
			tmpRec.ApprovedGrants = prevNeeded
			r.installed[id] = tmpRec
			r.syncManagerGrantsLocked()
			return InstalledRecord{}, fmt.Errorf("回滚版本加载失败: %w", err)
		}
	}
	rec := InstalledRecord{
		ID:             snap.ID,
		Name:           snap.Name,
		Version:        snap.Version,
		Enabled:        true,
		ScriptPath:     snap.ScriptPath,
		ScriptSHA256:   snap.ScriptSHA256,
		SourceKind:     snap.SourceKind,
		SourceURI:      snap.SourceURI,
		TrustLevel:     snap.TrustLevel,
		Permissions:    snap.Permissions,
		ApprovedGrants: approved,
		InstalledAt:    time.Now().UnixMilli(),
	}
	r.installed[id] = rec
	r.syncManagerGrantsLocked()
	r.saveInstalledLocked()
	_ = os.Remove(r.rollbackPath(id))
	r.cleanupOrphanScriptsLocked()
	return rec, nil
}

// SetPluginGrants 持久化插件的用户显式授权项，同步宿主 Manager 授权并热重载启用中的脚本。
func (r *Repository) SetPluginGrants(id string, grants []string) error {
	id = strings.TrimSpace(id)
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.installed[id]
	if !ok {
		return fmt.Errorf("插件不存在")
	}
	rec.ApprovedGrants = mergePermissions(nil, grants)
	r.installed[id] = rec
	r.saveInstalledLocked()
	r.syncManagerGrantsLocked()
	if r.manager == nil {
		return nil
	}
	eff := effectiveGrants(rec.ApprovedGrants)
	r.manager.SetPluginGrants(rec.ID, eff)
	if !rec.Enabled || IsWasmRecord(rec) {
		return nil
	}
	b, err := os.ReadFile(rec.ScriptPath)
	if err != nil {
		return fmt.Errorf("读取插件脚本失败: %w", err)
	}
	if err := verifyScriptSHA256(b, rec.ScriptSHA256); err != nil {
		return err
	}
	if _, err := r.manager.LoadScriptWithGrants(rec.ID, rec.SourceURI, string(b), eff); err != nil {
		return err
	}
	return nil
}

func (r *Repository) SetEnabled(id string, enabled bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.installed[id]
	if !ok {
		return fmt.Errorf("插件不存在")
	}
	if enabled && r.manager != nil && !IsWasmRecord(rec) {
		b, err := os.ReadFile(rec.ScriptPath)
		if err != nil {
			return fmt.Errorf("读取插件脚本失败: %w", err)
		}
		if err := verifyScriptSHA256(b, rec.ScriptSHA256); err != nil {
			return err
		}
		prevEnabled := rec.Enabled
		rec.Enabled = true
		r.installed[id] = rec
		r.syncManagerGrantsLocked()
		eff := effectiveGrants(rec.ApprovedGrants)
		r.manager.SetPluginGrants(rec.ID, eff)
		if _, err := r.manager.LoadScriptWithGrants(rec.ID, rec.SourceURI, string(b), eff); err != nil {
			rec.Enabled = prevEnabled
			r.installed[id] = rec
			r.syncManagerGrantsLocked()
			return err
		}
	} else if !enabled && r.manager != nil {
		r.manager.Unload(rec.ID)
	}
	rec.Enabled = enabled
	r.installed[id] = rec
	r.syncManagerGrantsLocked()
	r.saveInstalledLocked()
	return nil
}

func (r *Repository) Uninstall(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.installed[id]; ok {
		delete(r.installed, id)
		r.syncManagerGrantsLocked()
		r.saveInstalledLocked()
	}
	_ = os.Remove(r.rollbackPath(id))
	r.cleanupOrphanScriptsLocked()
	if r.manager != nil {
		r.manager.Unload(id)
	}
}

// cleanupOrphanScriptsLocked 清理 scripts/ 下不再被任何已安装记录或回滚快照引用的孤儿脚本文件。
func (r *Repository) cleanupOrphanScriptsLocked() {
	referenced := make(map[string]bool, len(r.installed)*2)
	for _, rec := range r.installed {
		if p := strings.TrimSpace(rec.ScriptPath); p != "" {
			referenced[filepath.Clean(p)] = true
		}
	}
	rbDir := filepath.Join(r.rootDir, "rollback")
	if entries, err := os.ReadDir(rbDir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
				continue
			}
			if b, err := os.ReadFile(filepath.Join(rbDir, ent.Name())); err == nil {
				var snap RollbackSnapshot
				if json.Unmarshal(b, &snap) == nil && strings.TrimSpace(snap.ScriptPath) != "" {
					referenced[filepath.Clean(snap.ScriptPath)] = true
				}
			}
		}
	}
	scriptsDir := filepath.Join(r.rootDir, "scripts")
	if entries, err := os.ReadDir(scriptsDir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() || (!strings.HasSuffix(ent.Name(), ".js") && !strings.HasSuffix(ent.Name(), ".wasm")) {
				continue
			}
			full := filepath.Clean(filepath.Join(scriptsDir, ent.Name()))
			if !referenced[full] {
				_ = os.Remove(full)
			}
		}
	}
}

func nonEmpty(a, fallback string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return fallback
}

func extractMetaFieldFromJS(script, field string) string {
	re := regexp.MustCompile(`plugin\.defineMeta\s*\(\s*\{[\s\S]*?\b` + regexp.QuoteMeta(field) + `\s*:\s*["']([^"']+)["']`)
	if m := re.FindStringSubmatch(script); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

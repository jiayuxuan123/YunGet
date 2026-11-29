package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const SupportedMarketSchema = 1

type MirrorRoute string

const (
	RouteSourceMirror       MirrorRoute = "SOURCE_MIRROR"
	RouteGlobalGitHubMirror MirrorRoute = "GLOBAL_GITHUB_MIRROR"
	RouteDirect             MirrorRoute = "DIRECT"
)

type MirrorCandidate struct {
	URL   string
	Route MirrorRoute
}

// MirrorCandidates 1:1 复刻 PluginMirror.kt 候选回退顺序（本源镜像 -> 全局 GitHub 镜像 -> 直连）。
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
	add(MirrorCandidate{URL: raw, Route: RouteDirect})
	return out
}

func isGitHubHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "github.com" || h == "raw.githubusercontent.com" || strings.HasSuffix(h, ".githubusercontent.com")
}

// ---------- MarketIndex（1:1 对齐 MarketIndex.kt） ----------

type MarketVersion struct {
	Version   string `json:"version"`
	ScriptURL string `json:"scriptUrl"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
	Changelog string `json:"changelog"`
}

type MarketPlugin struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Author      string          `json:"author"`
	Description string          `json:"description"`
	Permissions []string        `json:"permissions"`
	Versions    []MarketVersion `json:"versions"`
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
		idx.Plugins = append(idx.Plugins, p)
	}
	return idx, nil
}

// CompareSemver 对比两个版本号（支持 v 前缀与多段数字）。
func CompareSemver(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(strings.TrimSpace(a), "v"), ".")
	pb := strings.Split(strings.TrimPrefix(strings.TrimSpace(b), "v"), ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(strings.Split(pa[i], "-")[0])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(strings.Split(pb[i], "-")[0])
		}
		if va != vb {
			if va > vb {
				return 1
			}
			return -1
		}
	}
	return 0
}

// ---------- 持久化插件仓库 + 单代回滚存储（1:1 复刻 PluginRepository + PluginRollbackStore） ----------

type PluginSource struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	IndexURL     string `json:"indexUrl"`
	MirrorPrefix string `json:"mirrorPrefix"`
	TrustLevel   string `json:"trustLevel"`
	Enabled      bool   `json:"enabled"`
}

type InstalledRecord struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Enabled      bool     `json:"enabled"`
	ScriptPath   string   `json:"scriptPath"`
	ScriptSHA256 string   `json:"scriptSha256"`
	SourceKind   string   `json:"sourceKind"` // paste / file / market
	SourceURI    string   `json:"sourceUri"`
	TrustLevel   string   `json:"trustLevel"`
	Permissions  []string `json:"permissions,omitempty"`
	InstalledAt  int64    `json:"installedAt"`
}

type RollbackSnapshot struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	ScriptPath   string   `json:"scriptPath"`
	ScriptSHA256 string   `json:"scriptSha256"`
	SourceKind   string   `json:"sourceKind"`
	SourceURI    string   `json:"sourceUri"`
	TrustLevel   string   `json:"trustLevel"`
	Permissions  []string `json:"permissions,omitempty"`
	SavedAt      int64    `json:"savedAt"`
}

type Repository struct {
	mu        sync.Mutex
	rootDir   string
	manager   *Manager
	installed map[string]InstalledRecord
	sources   []PluginSource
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
	root := filepath.Join(dataDir, "plugins")
	for _, sub := range []string{"scripts", "sources", "rollback"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			return nil, err
		}
	}
	repo := &Repository{
		rootDir:   root,
		manager:   mgr,
		installed: map[string]InstalledRecord{},
	}
	repo.loadState()
	repo.bootEnabledPlugins()
	return repo, nil
}

func (r *Repository) loadState() {
	if b, err := os.ReadFile(filepath.Join(r.rootDir, "installed.json")); err == nil {
		var list []InstalledRecord
		if json.Unmarshal(b, &list) == nil {
			for _, rec := range list {
				r.installed[rec.ID] = rec
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(r.rootDir, "sources.json")); err == nil {
		_ = json.Unmarshal(b, &r.sources)
	}
	if len(r.sources) == 0 {
		r.sources = []PluginSource{
			{
				ID:         "official-yunget",
				Name:       "云取官方插件源",
				IndexURL:   "https://raw.githubusercontent.com/jiayuxuan123/YunGet/main/plugins/plugins.json",
				TrustLevel: "official",
				Enabled:    true,
			},
		}
		r.saveSourcesLocked()
	}
}

func (r *Repository) bootEnabledPlugins() {
	if r.manager == nil {
		return
	}
	for _, rec := range r.installed {
		if !rec.Enabled {
			continue
		}
		if b, err := os.ReadFile(rec.ScriptPath); err == nil {
			_, _ = r.manager.LoadScript(rec.ID, rec.SourceURI, string(b))
		}
	}
}

func (r *Repository) saveInstalledLocked() {
	list := make([]InstalledRecord, 0, len(r.installed))
	for _, rec := range r.installed {
		list = append(list, rec)
	}
	b, _ := json.MarshalIndent(list, "", "  ")
	_ = os.WriteFile(filepath.Join(r.rootDir, "installed.json"), b, 0o644)
}

func (r *Repository) saveSourcesLocked() {
	b, _ := json.MarshalIndent(r.sources, "", "  ")
	_ = os.WriteFile(filepath.Join(r.rootDir, "sources.json"), b, 0o644)
}

func (r *Repository) ListInstalled() []InstalledRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]InstalledRecord, 0, len(r.installed))
	for _, rec := range r.installed {
		out = append(out, rec)
	}
	return out
}

func (r *Repository) ListSources() []PluginSource {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]PluginSource, len(r.sources))
	copy(out, r.sources)
	return out
}

func (r *Repository) AddSource(name, indexURL, mirrorPrefix string) error {
	indexURL = strings.TrimSpace(indexURL)
	if !strings.HasPrefix(indexURL, "http://") && !strings.HasPrefix(indexURL, "https://") {
		return fmt.Errorf("插件源地址必须以 http:// 或 https:// 开头")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	id := fmt.Sprintf("src-%d", time.Now().UnixMilli())
	if strings.TrimSpace(name) == "" {
		name = indexURL
	}
	r.sources = append(r.sources, PluginSource{
		ID:           id,
		Name:         strings.TrimSpace(name),
		IndexURL:     indexURL,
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
		_ = os.WriteFile(cacheFile, body, 0o644)
		return idx, cand.Route, nil
	}
	if cached, err := os.ReadFile(cacheFile); err == nil {
		if idx, err := ParseMarketIndex(string(cached)); err == nil {
			return idx, RouteDirect, nil
		}
	}
	return nil, "", fmt.Errorf("插件源「%s」全部通道均无法拉取", src.Name)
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

	// 先在 moejs 沙盒校验能否正常编译注册，防止坏脚本覆盖好版本
	if r.manager != nil {
		if _, err := r.manager.LoadScript(id, sourceURI, script); err != nil {
			return InstalledRecord{}, fmt.Errorf("moejs 沙盒加载校验失败: %w", err)
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	scriptPath := filepath.Join(r.rootDir, "scripts", fmt.Sprintf("%s_%s.js", sanitizeIDForFile(id), shaHex[:8]))
	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		return InstalledRecord{}, err
	}

	// 若已存在旧版本，保存单代回滚快照（对应 PluginRollbackStore.save）
	if prev, ok := r.installed[id]; ok && prev.ScriptPath != "" && prev.ScriptPath != scriptPath {
		r.saveRollbackLocked(RollbackSnapshot{
			ID:           prev.ID,
			Name:         prev.Name,
			Version:      prev.Version,
			ScriptPath:   prev.ScriptPath,
			ScriptSHA256: prev.ScriptSHA256,
			SourceKind:   prev.SourceKind,
			SourceURI:    prev.SourceURI,
			TrustLevel:   prev.TrustLevel,
			Permissions:  prev.Permissions,
			SavedAt:      time.Now().UnixMilli(),
		})
	}

	rec := InstalledRecord{
		ID:           id,
		Name:         nonEmpty(name, id),
		Version:      nonEmpty(version, "1.0.0"),
		Enabled:      true,
		ScriptPath:   scriptPath,
		ScriptSHA256: shaHex,
		SourceKind:   nonEmpty(sourceKind, "paste"),
		SourceURI:    sourceURI,
		TrustLevel:   nonEmpty(trustLevel, "local"),
		Permissions:  perms,
		InstalledAt:  time.Now().UnixMilli(),
	}
	r.installed[id] = rec
	r.saveInstalledLocked()
	return rec, nil
}

// InstallFromMarket 从插件市场下载脚本，严格校验 SHA-256（校验不通过绝不回退其他镜像）后安装进 moejs。
func (r *Repository) InstallFromMarket(ctx context.Context, p MarketPlugin, v MarketVersion, globalMirror, sourceMirror, trustLevel string) (InstalledRecord, error) {
	cands := MirrorCandidates(v.ScriptURL, globalMirror, sourceMirror)
	if len(cands) == 0 {
		return InstalledRecord{}, fmt.Errorf("插件脚本地址非法：%s", v.ScriptURL)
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
	if want := strings.ToLower(strings.TrimSpace(v.SHA256)); want != "" {
		got := sha256.Sum256(fetched)
		gotHex := hex.EncodeToString(got[:])
		if gotHex != want {
			return InstalledRecord{}, fmt.Errorf("安全校验失败：SHA-256 不匹配（期望 %s，实得 %s）", want[:12], gotHex[:12])
		}
	}
	return r.InstallScript(p.ID, p.Name, v.Version, string(fetched), "market", v.ScriptURL, trustLevel, p.Permissions)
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
	if r.manager != nil {
		if _, err := r.manager.LoadScript(snap.ID, snap.SourceURI, string(scriptBytes)); err != nil {
			return InstalledRecord{}, fmt.Errorf("回滚版本加载失败: %w", err)
		}
	}
	rec := InstalledRecord{
		ID:           snap.ID,
		Name:         snap.Name,
		Version:      snap.Version,
		Enabled:      true,
		ScriptPath:   snap.ScriptPath,
		ScriptSHA256: snap.ScriptSHA256,
		SourceKind:   snap.SourceKind,
		SourceURI:    snap.SourceURI,
		TrustLevel:   snap.TrustLevel,
		Permissions:  snap.Permissions,
		InstalledAt:  time.Now().UnixMilli(),
	}
	r.installed[id] = rec
	r.saveInstalledLocked()
	_ = os.Remove(r.rollbackPath(id))
	return rec, nil
}

func (r *Repository) SetEnabled(id string, enabled bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.installed[id]
	if !ok {
		return fmt.Errorf("插件不存在")
	}
	rec.Enabled = enabled
	r.installed[id] = rec
	r.saveInstalledLocked()
	if r.manager != nil {
		if enabled {
			if b, err := os.ReadFile(rec.ScriptPath); err == nil {
				_, _ = r.manager.LoadScript(rec.ID, rec.SourceURI, string(b))
			}
		} else {
			r.manager.Unload(rec.ID)
		}
	}
	return nil
}

func (r *Repository) Uninstall(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec, ok := r.installed[id]; ok {
		_ = os.Remove(rec.ScriptPath)
		delete(r.installed, id)
		r.saveInstalledLocked()
	}
	_ = os.Remove(r.rollbackPath(id))
	if r.manager != nil {
		r.manager.Unload(id)
	}
}

func nonEmpty(a, fallback string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return fallback
}

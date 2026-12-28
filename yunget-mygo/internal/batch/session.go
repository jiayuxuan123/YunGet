package batch

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

type SourceKind string

const (
	SourceDirectHTTP    SourceKind = "direct_http"
	SourceCloudShare    SourceKind = "cloud_share"
	SourcePluginCustom  SourceKind = "plugin_custom"
	SourceMagnetTorrent SourceKind = "magnet_torrent"
	SourceGitHubRelease SourceKind = "github_release"
	SourceInvalid       SourceKind = "invalid"
)

type ItemStatus string

const (
	StatusReady            ItemStatus = "ready"
	StatusNeedsCode        ItemStatus = "needs_code"
	StatusNeedsAccount     ItemStatus = "needs_account"
	StatusDuplicateSkipped ItemStatus = "duplicate_skipped"
	StatusInvalid          ItemStatus = "invalid"
)

type PluginPatternRule struct {
	PluginID        string
	DisplayName     string
	MatchPatterns   []string
	RequiresAccount bool
	HasAccount      bool
}

type BatchItem struct {
	ID               string     `json:"id"`
	RawLine          string     `json:"rawLine"`
	NormalizedURL    string     `json:"normalizedUrl"`
	FileName         string     `json:"fileName"`
	ResolvedSaveName string     `json:"resolvedSaveName"`
	SourceKind       SourceKind `json:"sourceKind"`
	ProviderID       string     `json:"providerId"`
	ProviderLabel    string     `json:"providerLabel"`
	ExtractCode      string     `json:"extractCode,omitempty"`
	SizeBytes        int64      `json:"sizeBytes"` // -1 = unknown
	Category         string     `json:"category"`  // 视频/音频/压缩包/文档/安装包/图片/其他
	Status           ItemStatus `json:"status"`
	Selected         bool       `json:"selected"`
	DuplicateOfID    string     `json:"duplicateOfId,omitempty"`
	Reason           string     `json:"reason,omitempty"`
	ShareGroupKey    string     `json:"shareGroupKey"`
}

type SpaceAssessment struct {
	KnownTotalBytes          int64  `json:"knownTotalBytes"`
	UnknownSizeCount         int    `json:"unknownSizeCount"`
	FreeBytes                int64  `json:"freeBytes"`
	RecommendedHeadroomBytes int64  `json:"recommendedHeadroomBytes"`
	Sufficient               bool   `json:"sufficient"`
	Warning                  string `json:"warning,omitempty"`
}

type BatchPlan struct {
	BatchID string          `json:"batchId"`
	Title   string          `json:"title"`
	Items   []BatchItem     `json:"items"`
	Space   SpaceAssessment `json:"space"`
}

type BatchItemOutcome struct {
	ItemID           string `json:"itemId"`
	FileName         string `json:"fileName"`
	SourceURL        string `json:"sourceUrl"`
	ProviderLabel    string `json:"providerLabel"`
	Succeeded        bool   `json:"succeeded"`
	SkippedDuplicate bool   `json:"skippedDuplicate"`
	BytesDownloaded  int64  `json:"bytesDownloaded"`
	ErrorMessage     string `json:"errorMessage,omitempty"`
}

type BatchReport struct {
	BatchID        string             `json:"batchId"`
	Title          string             `json:"title"`
	TotalCount     int                `json:"totalCount"`
	SucceededCount int                `json:"succeededCount"`
	FailedCount    int                `json:"failedCount"`
	SkippedCount   int                `json:"skippedCount"`
	TotalBytes     int64              `json:"totalBytes"`
	ElapsedMs      int64              `json:"elapsedMs"`
	Outcomes       []BatchItemOutcome `json:"outcomes"`
}

var (
	reZeroWidth = regexp.MustCompile("[\u200B-\u200D\uFEFF\u2060]")
	reURL       = regexp.MustCompile(`(?i)(https?://[^\s<>"'\]）】」]+|magnet:\?[^\s<>"'\]）】」]+)`)
	reCode      = regexp.MustCompile(`(?i)(?:提取码|密码|访问码|口令|pwd|code)\s*[:：=]?\s*([A-Za-z0-9]{4,8})`)
	reUnsafeFN  = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1F]`)
)

var cloudHostMap = []struct {
	needle string
	id     string
	label  string
}{
	{"pan.quark.cn", "quark", "夸克网盘"},
	{"drive.uc.cn", "uc", "UC网盘"},
	{"pan.baidu.com", "baidu", "百度网盘"},
	{"www.alipan.com", "aliyun", "阿里云盘"},
	{"www.aliyundrive.com", "aliyun", "阿里云盘"},
	{"115.com", "pan115", "115网盘"},
	{"115cdn.com", "pan115", "115网盘"},
	{"www.123pan.com", "pan123", "123云盘"},
	{"www.123684.com", "pan123", "123云盘"},
	{"www.123865.com", "pan123", "123云盘"},
	{"lanzou", "lanzou", "蓝奏云"},
	{"cloud.189.cn", "tianyi", "天翼云盘"},
	{"pan.xunlei.com", "xunlei", "迅雷云盘"},
	{"mypikpak.com", "pikpak", "PikPak"},
	{"yun.139.com", "mobile139", "中国移动云盘"},
	{"www.jianguoyun.com", "jianguoyun", "坚果云"},
	{"1drv.ms", "onedrive", "OneDrive"},
	{"drive.google.com", "gdrive", "Google Drive"},
	{"mega.nz", "mega", "MEGA"},
	{"terabox", "terabox", "TeraBox"},
}

// SanitizeMixedText removes zero-width chars and converts full-width ASCII punctuation to ASCII.
func SanitizeMixedText(raw string) string {
	s := reZeroWidth.ReplaceAllString(raw, "")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\u3000':
			b.WriteByte(' ')
		case r >= '\uFF01' && r <= '\uFF5E':
			b.WriteRune(r - 0xFEE0)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// IsSingleFastPath returns true when input has 0 or 1 distinct URL, keeping the single-link short path intact.
func IsSingleFastPath(raw string) bool {
	cleaned := strings.TrimSpace(SanitizeMixedText(raw))
	if cleaned == "" {
		return true
	}
	matches := reURL.FindAllString(cleaned, -1)
	seen := map[string]bool{}
	for _, m := range matches {
		seen[trimTrailingPunct(m)] = true
	}
	return len(seen) <= 1
}

// BuildPlan parses mixed multi-line chat/text into a structured BatchPlan with code pairing,
// plugin recognition, deduplication, filename collision disambiguation, and disk space assessment.
func BuildPlan(raw string, pluginRules []PluginPatternRule, freeDiskBytes int64, knownSizes map[string]int64, title string) *BatchPlan {
	if strings.TrimSpace(title) == "" {
		title = "批量下载"
	}
	cleaned := SanitizeMixedText(raw)
	lines := strings.Split(cleaned, "\n")

	type rawEx struct {
		line string
		url  string
		code string
	}
	var extracted []*rawEx
	var last *rawEx

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		urls := reURL.FindAllString(line, -1)
		lineCode := ""
		if cm := reCode.FindStringSubmatch(line); len(cm) >= 2 {
			lineCode = cm[1]
		}
		if len(urls) == 0 {
			if lineCode != "" && last != nil && last.code == "" {
				last.code = lineCode
			}
			continue
		}
		for _, u := range urls {
			u = trimTrailingPunct(u)
			code := extractQueryCode(u)
			if code == "" {
				code = lineCode
			}
			ex := &rawEx{line: line, url: u, code: code}
			extracted = append(extracted, ex)
			last = ex
		}
	}

	seenURLs := map[string]string{}
	usedNames := map[string]bool{}
	items := make([]BatchItem, 0, len(extracted))

	for idx, ex := range extracted {
		id := fmt.Sprintf("item_%d", idx+1)
		norm := normalizeURL(ex.url)
		kind, provID, provLabel, needsAcc := classifyURL(norm, pluginRules)
		rawName := inferFileName(norm, kind, idx+1)
		cleanName := SanitizeFileName(rawName)
		cat := DetectCategory(cleanName)
		size := int64(-1)
		if knownSizes != nil {
			if s, ok := knownSizes[ex.url]; ok {
				size = s
			} else if s, ok := knownSizes[norm]; ok {
				size = s
			}
		}

		dupOf := seenURLs[norm]
		isDup := dupOf != ""
		if !isDup && kind != SourceInvalid {
			seenURLs[norm] = id
		}

		saveName := cleanName
		if !isDup {
			saveName = disambiguateName(cleanName, usedNames)
			usedNames[strings.ToLower(saveName)] = true
		}

		status := StatusReady
		reason := ""
		switch {
		case kind == SourceInvalid:
			status = StatusInvalid
			reason = "无效或受限的地址"
		case isDup:
			status = StatusDuplicateSkipped
			reason = fmt.Sprintf("与第 %s 项来源相同，已自动去重", strings.TrimPrefix(dupOf, "item_"))
		case needsAcc:
			status = StatusNeedsAccount
			reason = fmt.Sprintf("需先登录「%s」账号", provLabel)
		}

		items = append(items, BatchItem{
			ID:               id,
			RawLine:          ex.line,
			NormalizedURL:    norm,
			FileName:         cleanName,
			ResolvedSaveName: saveName,
			SourceKind:       kind,
			ProviderID:       provID,
			ProviderLabel:    provLabel,
			ExtractCode:      ex.code,
			SizeBytes:        size,
			Category:         cat,
			Status:           status,
			Selected:         status == StatusReady,
			DuplicateOfID:    dupOf,
			Reason:           reason,
			ShareGroupKey:    shareGroupKey(norm),
		})
	}

	plan := &BatchPlan{
		BatchID: fmt.Sprintf("batch_%d", time.Now().UnixNano()%1_000_000_000),
		Title:   title,
		Items:   items,
	}
	plan.Space = AssessSpace(items, freeDiskBytes)
	return plan
}

// ApplyExtractCodeToGroup fills a missing extraction code for every item sharing the same shareGroupKey.
func ApplyExtractCodeToGroup(plan *BatchPlan, groupKey, code string) {
	if plan == nil || strings.TrimSpace(groupKey) == "" || strings.TrimSpace(code) == "" {
		return
	}
	code = strings.TrimSpace(code)
	for i := range plan.Items {
		if plan.Items[i].ShareGroupKey == groupKey {
			plan.Items[i].ExtractCode = code
			if plan.Items[i].Status == StatusNeedsCode {
				plan.Items[i].Status = StatusReady
				plan.Items[i].Selected = true
				plan.Items[i].Reason = ""
			}
		}
	}
}

func AssessSpace(items []BatchItem, freeDiskBytes int64) SpaceAssessment {
	var known int64
	unknown := 0
	for _, it := range items {
		if !it.Selected || it.Status != StatusReady {
			continue
		}
		if it.SizeBytes > 0 {
			known += it.SizeBytes
		} else {
			unknown++
		}
	}
	headroom := int64(512<<20) + int64(unknown)*int64(100<<20)
	sufficient := freeDiskBytes < 0 || freeDiskBytes >= known+headroom
	warn := ""
	switch {
	case freeDiskBytes >= 0 && freeDiskBytes < known:
		warn = fmt.Sprintf("剩余空间不足：预计需要 %.1f MB，当前剩余 %.1f MB", float64(known)/(1024*1024), float64(freeDiskBytes)/(1024*1024))
	case !sufficient:
		warn = fmt.Sprintf("磁盘余量偏紧（含 %d 项未知大小文件），建议清理空间或分批下载", unknown)
	case unknown > 0:
		warn = fmt.Sprintf("含 %d 项未知大小文件，已预留安全余量", unknown)
	}
	return SpaceAssessment{
		KnownTotalBytes:          known,
		UnknownSizeCount:         unknown,
		FreeBytes:                freeDiskBytes,
		RecommendedHeadroomBytes: headroom,
		Sufficient:               sufficient,
		Warning:                  warn,
	}
}

// PickNextUnblocked prevents head-of-line blocking by prioritizing ready items from non-blocked providers.
func PickNextUnblocked(pending []BatchItem, blockedProviders map[string]bool) *BatchItem {
	for i := range pending {
		it := &pending[i]
		if it.Selected && it.Status == StatusReady && !blockedProviders[it.ProviderID] {
			return it
		}
	}
	for i := range pending {
		it := &pending[i]
		if it.Selected && it.Status == StatusReady {
			return it
		}
	}
	return nil
}

// TargetPathLock guards concurrent tasks in a batch against writing to the same destination path.
type TargetPathLock struct {
	mu     sync.Mutex
	active map[string]bool
}

func NewTargetPathLock() *TargetPathLock {
	return &TargetPathLock{active: map[string]bool{}}
}

func (l *TargetPathLock) TryAcquire(p string) bool {
	key := strings.ToLower(strings.TrimSpace(p))
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active[key] {
		return false
	}
	l.active[key] = true
	return true
}

func (l *TargetPathLock) Release(p string) {
	key := strings.ToLower(strings.TrimSpace(p))
	l.mu.Lock()
	delete(l.active, key)
	l.mu.Unlock()
}

func classifyURL(raw string, pluginRules []PluginPatternRule) (SourceKind, string, string, bool) {
	if strings.HasPrefix(strings.ToLower(raw), "magnet:") {
		return SourceMagnetTorrent, "torrent", "磁力链接", false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return SourceInvalid, "invalid", "无效链接", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "192.168.") || strings.HasPrefix(host, "10.") {
		return SourceInvalid, "invalid", "内网受限地址", false
	}
	for _, r := range pluginRules {
		for _, pat := range r.MatchPatterns {
			if globMatch(pat, raw) {
				return SourcePluginCustom, r.PluginID, r.DisplayName, r.RequiresAccount && !r.HasAccount
			}
		}
	}
	if host == "github.com" || host == "raw.githubusercontent.com" || host == "objects.githubusercontent.com" {
		return SourceGitHubRelease, "github", "GitHub", false
	}
	for _, c := range cloudHostMap {
		if host == c.needle || strings.HasSuffix(host, "."+c.needle) || strings.Contains(host, c.needle) {
			return SourceCloudShare, c.id, c.label, false
		}
	}
	return SourceDirectHTTP, host, "直链", false
}

func normalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(raw), "magnet:") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String()
}

func shareGroupKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return strings.ToLower(u.Hostname()) + u.Path
}

func extractQueryCode(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	q := u.Query()
	for _, k := range []string{"pwd", "code", "password", "passcode"} {
		if v := strings.TrimSpace(q.Get(k)); len(v) >= 4 && len(v) <= 8 {
			return v
		}
	}
	return ""
}

func trimTrailingPunct(s string) string {
	return strings.TrimRight(s, ".,;)]}>'\"，。；）】」")
}

func inferFileName(raw string, kind SourceKind, idx int) string {
	if kind == SourceMagnetTorrent {
		return fmt.Sprintf("magnet_%d.torrent", idx)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Sprintf("item_%d", idx)
	}
	base := path.Base(u.Path)
	if base != "" && base != "/" && base != "." && strings.Contains(base, ".") {
		return base
	}
	return fmt.Sprintf("item_%d", idx)
}

func SanitizeFileName(raw string) string {
	s := reUnsafeFN.ReplaceAllString(raw, "_")
	s = strings.ReplaceAll(s, "..", "_")
	s = strings.Trim(s, ". ")
	if s == "" {
		return "download_item"
	}
	if len([]rune(s)) > 120 {
		s = string([]rune(s)[:120])
	}
	return s
}

func disambiguateName(name string, used map[string]bool) string {
	if !used[strings.ToLower(name)] {
		return name
	}
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s (%d)%s", stem, n, ext)
		if !used[strings.ToLower(cand)] {
			return cand
		}
	}
}

func DetectCategory(name string) string {
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	switch ext {
	case "mp4", "mkv", "mov", "avi", "webm", "flv", "ts", "m3u8":
		return "视频"
	case "mp3", "flac", "wav", "aac", "m4a", "ogg", "opus":
		return "音频"
	case "zip", "rar", "7z", "tar", "gz", "bz2", "xz", "zst":
		return "压缩包"
	case "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "epub":
		return "文档"
	case "apk", "exe", "msi", "dmg", "deb", "rpm", "appimage":
		return "安装包"
	case "jpg", "jpeg", "png", "webp", "gif", "avif", "heic", "svg":
		return "图片"
	default:
		return "其他"
	}
}

func globMatch(pattern, target string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	target = strings.ToLower(target)
	if pattern == "" {
		return false
	}
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == target
	}
	pos := 0
	for i, part := range parts {
		if part == "" {
			continue
		}
		idx := strings.Index(target[pos:], part)
		if idx < 0 || (i == 0 && idx != 0) {
			return false
		}
		pos += idx + len(part)
	}
	if last := parts[len(parts)-1]; last != "" {
		return strings.HasSuffix(target, last)
	}
	return true
}

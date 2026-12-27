package diagnostics

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

type SystemInfo struct {
	OS                string         `json:"os"`
	Arch              string         `json:"arch"`
	Version           string         `json:"version"`
	Mode              string         `json:"mode"`
	Portable          bool           `json:"portable"`
	EngineBackend     string         `json:"engineBackend"`
	NativeLoaded      bool           `json:"nativeLoaded"`
	Capabilities      map[string]any `json:"capabilities,omitempty"`
	CapabilitiesRaw   string         `json:"capabilitiesRaw,omitempty"`
	ChromiumAvailable bool           `json:"chromiumAvailable"`
	ChromiumBrowser   string         `json:"chromiumBrowser,omitempty"`
	ConnectedCount    int            `json:"connectedAccountPlatforms"`
	GeneratedAt       string         `json:"generatedAt"`
}

type TaskDigest struct {
	ID           string `json:"id"`
	Platform     string `json:"platform"`
	SourceLabel  string `json:"sourceLabel,omitempty"`
	URLHost      string `json:"urlHost,omitempty"`
	State        uint32 `json:"state"`
	StateLabel   string `json:"stateLabel"`
	TotalBytes   int64  `json:"totalBytes"`
	Downloaded   uint64 `json:"downloaded"`
	Connections  int    `json:"connections"`
	ErrorMessage string `json:"errorMessage,omitempty"`
}

type TasksSummary struct {
	Total      int            `json:"total"`
	ByState    map[string]int `json:"byState"`
	ByPlatform map[string]int `json:"byPlatform"`
	Tasks      []TaskDigest   `json:"tasks"`
}

var (
	reURLWithQuery = regexp.MustCompile(`https?://[^\s"'<>]+`)
	reSensitiveKV  = regexp.MustCompile(`(?i)(token|password|passwd|pwd|secret|cookie|authorization|access_token|refresh_token)=([^&\s;"']+)`)
)

func collectSecrets(st *store.Store, cfg store.Settings) []string {
	seen := map[string]struct{}{}
	var secrets []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if len(v) < 4 {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		secrets = append(secrets, v)
	}
	add(cfg.SFTPPassword)
	add(cfg.SFTPPrivateKey)
	add(cfg.SFTPPublicKey)
	add(cfg.WebDAVPasswordEnc)
	add(cfg.WebDAVBackupPassEnc)
	add(cfg.RelayToken)
	add(cfg.PCPushToken)
	add(cfg.CustomSeedHex)
	if cfg.ProxyURL != "" {
		if u, err := url.Parse(strings.TrimSpace(cfg.ProxyURL)); err == nil && u.User != nil {
			if pwd, ok := u.User.Password(); ok {
				add(pwd)
			}
		}
	}
	if st != nil {
		for _, sec := range st.AllSecrets() {
			add(sec)
		}
	}
	// 先替换更长的敏感串，避免短子串截断替换后残留特征
	sort.Slice(secrets, func(i, j int) bool {
		return len(secrets[i]) > len(secrets[j])
	})
	return secrets
}

func scrubSecrets(text string, secrets []string) string {
	out := text
	for _, s := range secrets {
		if s != "" && strings.Contains(out, s) {
			out = strings.ReplaceAll(out, s, "[REDACTED]")
		}
	}
	out = reSensitiveKV.ReplaceAllString(out, "$1=[REDACTED]")
	out = reURLWithQuery.ReplaceAllStringFunc(out, func(raw string) string {
		return sanitizeURL(raw)
	})
	return out
}

func sanitizeURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		if idx := strings.Index(trimmed, "?"); idx >= 0 {
			return trimmed[:idx] + "?[REDACTED]"
		}
		return trimmed
	}
	u.User = nil
	if u.RawQuery != "" {
		u.RawQuery = "redacted=1"
	}
	u.Fragment = ""
	return u.String()
}

func sanitizeSettings(cfg store.Settings, secrets []string) store.Settings {
	out := cfg
	out.SFTPPassword = ""
	out.SFTPPrivateKey = ""
	out.SFTPPublicKey = ""
	out.SFTPKnownHosts = ""
	out.WebDAVPasswordEnc = ""
	out.WebDAVBackupPassEnc = ""
	out.RelayToken = ""
	out.PCPushToken = ""
	out.CustomSeedHex = ""
	if strings.TrimSpace(out.WebDAVUser) != "" {
		out.WebDAVUser = "[REDACTED]"
	}
	if strings.TrimSpace(out.SFTPUsername) != "" {
		out.SFTPUsername = "[REDACTED]"
	}
	out.ProxyURL = sanitizeURL(out.ProxyURL)
	out.WebDAVURL = sanitizeURL(out.WebDAVURL)
	out.DoHURL = sanitizeURL(out.DoHURL)
	out.PCPushEndpoint = sanitizeURL(out.PCPushEndpoint)
	out.GitHubMirrorPrefix = scrubSecrets(out.GitHubMirrorPrefix, secrets)
	return out
}

// BuildBundle 生成脱敏诊断 ZIP 的字节内容。
func BuildBundle(st *store.Store, eng turbodl.Engine) ([]byte, error) {
	if st == nil {
		return nil, fmt.Errorf("store is nil")
	}
	cfg := st.Settings()
	secrets := collectSecrets(st, cfg)

	mode := "installed"
	if st.IsPortable() {
		mode = "portable"
	}
	chromePath := platform.FindChromiumBrowser()
	chromeName := ""
	if chromePath != "" {
		chromeName = filepath.Base(chromePath)
	}
	sysInfo := SystemInfo{
		OS:                runtime.GOOS,
		Arch:              runtime.GOARCH,
		Version:           version.Current,
		Mode:              mode,
		Portable:          st.IsPortable(),
		ChromiumAvailable: chromePath != "",
		ChromiumBrowser:   chromeName,
		ConnectedCount:    len(st.AllSecrets()),
		GeneratedAt:       time.Now().UTC().Format(time.RFC3339),
	}
	if eng != nil {
		sysInfo.EngineBackend = eng.BackendName()
		sysInfo.NativeLoaded = eng.NativeLoaded()
		rawCap := strings.TrimSpace(eng.Capabilities())
		if rawCap != "" {
			var capMap map[string]any
			if err := json.Unmarshal([]byte(rawCap), &capMap); err == nil {
				sysInfo.Capabilities = capMap
			} else {
				sysInfo.CapabilitiesRaw = scrubSecrets(rawCap, secrets)
			}
		}
	}

	sanitizedCfg := sanitizeSettings(cfg, secrets)
	cfgBytes, err := json.MarshalIndent(sanitizedCfg, "", "  ")
	if err != nil {
		return nil, err
	}
	cfgJSON := scrubSecrets(string(cfgBytes), secrets)

	tasks := st.Tasks()
	summary := TasksSummary{
		Total:      len(tasks),
		ByState:    map[string]int{},
		ByPlatform: map[string]int{},
		Tasks:      make([]TaskDigest, 0, len(tasks)),
	}
	for _, tk := range tasks {
		stLbl := turbodl.StateLabel(tk.State)
		summary.ByState[stLbl]++
		plat := strings.TrimSpace(tk.Platform)
		if plat == "" {
			plat = "direct"
		}
		summary.ByPlatform[plat]++
		host := ""
		if u, uerr := url.Parse(strings.TrimSpace(tk.URL)); uerr == nil {
			host = u.Hostname()
		}
		summary.Tasks = append(summary.Tasks, TaskDigest{
			ID:           tk.ID,
			Platform:     plat,
			SourceLabel:  tk.SourceLabel,
			URLHost:      host,
			State:        tk.State,
			StateLabel:   stLbl,
			TotalBytes:   tk.TotalBytes,
			Downloaded:   tk.Downloaded,
			Connections:  tk.Connections,
			ErrorMessage: scrubSecrets(tk.ErrorMessage, secrets),
		})
	}

	sysBytes, err := json.MarshalIndent(sysInfo, "", "  ")
	if err != nil {
		return nil, err
	}
	tasksBytes, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return nil, err
	}
	tasksJSON := scrubSecrets(string(tasksBytes), secrets)

	logs := st.Logs()
	if len(logs) > 300 {
		logs = logs[len(logs)-300:]
	}
	var logBuf strings.Builder
	for _, entry := range logs {
		msg := scrubSecrets(entry.Message, secrets)
		logBuf.WriteString(fmt.Sprintf("[%s] [%s/%s] %s\n", entry.Time, entry.Level, entry.Category, msg))
	}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	files := []struct {
		name string
		data []byte
	}{
		{"system.json", sysBytes},
		{"settings_sanitized.json", []byte(cfgJSON)},
		{"tasks_summary.json", []byte(tasksJSON)},
		{"logs.txt", []byte(logBuf.String())},
	}
	for _, f := range files {
		w, werr := zw.Create(f.name)
		if werr != nil {
			_ = zw.Close()
			return nil, werr
		}
		if _, werr = w.Write(f.data); werr != nil {
			_ = zw.Close()
			return nil, werr
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return zipBuf.Bytes(), nil
}

// ExportBundle 将脱敏诊断包写入指定目录并返回生成的文件绝对路径。
func ExportBundle(st *store.Store, eng turbodl.Engine, outDir string) (string, error) {
	data, err := BuildBundle(st, eng)
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(outDir)
	if dir == "" {
		dir = st.DataDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("yunget-diagnostics-%s.zip", time.Now().Format("20060102-150405"))
	dst := filepath.Join(dir, name)
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return "", err
	}
	return dst, nil
}

var (
	defaultRecorderMu sync.RWMutex
	defaultRecorder   *FlightRecorder
)

// SetDefaultFlightRecorder 注册全局黑匣子实例，供未显式传参的诊断摘要调用复用。
func SetDefaultFlightRecorder(fr *FlightRecorder) {
	defaultRecorderMu.Lock()
	defaultRecorder = fr
	defaultRecorderMu.Unlock()
}

func getDefaultFlightRecorder() *FlightRecorder {
	defaultRecorderMu.RLock()
	fr := defaultRecorder
	defaultRecorderMu.RUnlock()
	return fr
}

// BuildSanitizedPreview 生成导出前可读的脱敏诊断预览（严格剔除分享地址、文件名、凭证与账号信息）。
func BuildSanitizedPreview(st *store.Store, eng turbodl.Engine) string {
	var extraSecrets []string
	if st != nil {
		for _, tk := range st.Tasks() {
			if fn := strings.TrimSpace(tk.FileName); len(fn) >= 3 {
				extraSecrets = append(extraSecrets, fn)
			}
			if sp := strings.TrimSpace(tk.SavePath); len(sp) >= 4 {
				extraSecrets = append(extraSecrets, sp)
			}
			if u := strings.TrimSpace(tk.URL); len(u) >= 8 {
				extraSecrets = append(extraSecrets, u)
			}
		}
		for _, acc := range st.AllAccounts() {
			if n := strings.TrimSpace(acc.Nickname); len(n) >= 2 {
				extraSecrets = append(extraSecrets, n)
			}
			if r := strings.TrimSpace(acc.Remark); len(r) >= 2 {
				extraSecrets = append(extraSecrets, r)
			}
			if id := strings.TrimSpace(acc.ID); len(id) >= 4 {
				extraSecrets = append(extraSecrets, id)
			}
		}
	}
	sort.Slice(extraSecrets, func(i, j int) bool { return len(extraSecrets[i]) > len(extraSecrets[j]) })
	raw := BuildCommunitySummary(st, eng)
	sanitized := scrubSecrets(raw, extraSecrets)
	// 预览中移除所有完整 URL，只保留协议+主机提示
	sanitized = reURLWithQuery.ReplaceAllStringFunc(sanitized, func(u string) string {
		if parsed, err := url.Parse(strings.TrimSpace(u)); err == nil && parsed.Hostname() != "" {
			return parsed.Scheme + "://" + parsed.Hostname() + "/[REDACTED]"
		}
		return "[REDACTED_URL]"
	})
	return "【已脱敏预览：分享链接、文件名、Cookie/Token 与账号信息均已移除】\n\n" + sanitized
}

// BuildCommunitySummary 生成适合社区反馈粘贴的精简脱敏诊断摘要（<= 1800 字符）。
func BuildCommunitySummary(st *store.Store, eng turbodl.Engine) string {
	return BuildCommunitySummaryWithRecorder(st, eng, getDefaultFlightRecorder())
}

// BuildCommunitySummaryWithRecorder 在脱敏诊断摘要末尾补充指定黑匣子的最近去重告警摘要。
func BuildCommunitySummaryWithRecorder(st *store.Store, eng turbodl.Engine, fr *FlightRecorder) string {
	var cfg store.Settings
	var secrets []string
	mode := "unknown"
	if st != nil {
		cfg = st.Settings()
		secrets = collectSecrets(st, cfg)
		if st.IsPortable() {
			mode = "portable"
		} else {
			mode = "installed"
		}
	}

	engName := "unknown"
	nativeLoaded := false
	if eng != nil {
		engName = eng.BackendName()
		nativeLoaded = eng.NativeLoaded()
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("YunGet v%s (%s/%s, %s)\n", version.Current, runtime.GOOS, runtime.GOARCH, mode))
	sb.WriteString(fmt.Sprintf("Engine: %s (native=%v) | Threads=%d MaxTasks=%d SafeCap=%v\n",
		engName, nativeLoaded, cfg.GlobalThreads, cfg.MaxConcurrentTasks, cfg.ProviderSafeCapEnabled))
	if freeBytes, ok := freeDiskSpaceBytes(cfg.DownloadDir); ok {
		sb.WriteString("DiskFree: " + formatBytesCompact(freeBytes) + "\n")
	}
	if strings.TrimSpace(cfg.ProxyURL) != "" {
		sb.WriteString("Proxy: " + sanitizeURL(cfg.ProxyURL) + "\n")
	}

	if st != nil {
		tasks := st.Tasks()
		var taskLines []string
		for i := len(tasks) - 1; i >= 0 && len(taskLines) < 4; i-- {
			tk := tasks[i]
			isActiveOrStuck := tk.State == turbodl.StateQueued ||
				tk.State == turbodl.StateProbing ||
				tk.State == turbodl.StateTransferring ||
				tk.State == turbodl.StatePausing ||
				tk.State == turbodl.StateVerifying
			isFailed := tk.State == turbodl.StateFailed || strings.TrimSpace(tk.ErrorMessage) != ""
			if !isActiveOrStuck && !isFailed {
				continue
			}
			plat := strings.TrimSpace(tk.Platform)
			if plat == "" {
				plat = "direct"
			}
			status := turbodl.StateLabel(tk.State)
			totalStr := "?"
			if tk.TotalBytes > 0 {
				totalStr = formatBytesCompact(uint64(tk.TotalBytes))
			}
			prog := fmt.Sprintf("%s/%s", formatBytesCompact(tk.Downloaded), totalStr)
			spd := formatBytesCompact(tk.SpeedBytesSec) + "/s"
			line := fmt.Sprintf("- [%s] %s | %s | %s | conns=%d", plat, status, prog, spd, tk.Connections)
			if rawErr := strings.TrimSpace(tk.ErrorMessage); rawErr != "" {
				taskSecrets := secrets
				if fn := strings.TrimSpace(tk.FileName); len(fn) >= 4 {
					taskSecrets = append([]string{fn}, secrets...)
				}
				errMsg := scrubSecrets(rawErr, taskSecrets)
				if runes := []rune(errMsg); len(runes) > 120 {
					errMsg = string(runes[:120]) + "…"
				}
				line += " | err=" + errMsg
			}
			taskLines = append(taskLines, line)
		}
		if len(taskLines) > 0 {
			sb.WriteString("Tasks Snapshot:\n")
			for _, line := range taskLines {
				sb.WriteString(line + "\n")
			}
		}

		errLogs := foldRecentWarnErrorLogs(st.Logs(), secrets, 8)
		if len(errLogs) > 0 {
			sb.WriteString("Recent WARN/ERROR:\n")
			for _, line := range errLogs {
				sb.WriteString(line + "\n")
			}
		} else {
			sb.WriteString("Recent WARN/ERROR: none\n")
		}
	}

	if alerts := fr.FoldRecentAlerts(6); len(alerts) > 0 {
		sb.WriteString("Blackbox Alerts:\n")
		for _, line := range alerts {
			sb.WriteString(line + "\n")
		}
	}

	out := scrubSecrets(strings.TrimSpace(sb.String()), secrets)
	const maxSummaryRunes = 1800
	runes := []rune(out)
	if len(runes) > maxSummaryRunes {
		const suffix = "\n…(truncated)"
		keep := maxSummaryRunes - len([]rune(suffix))
		if keep < 0 {
			keep = 0
		}
		out = string(runes[:keep]) + suffix
	}
	return out
}

func formatBytesCompact(b uint64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.2f GB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func foldRecentWarnErrorLogs(logs []store.LogEntry, secrets []string, maxGroups int) []string {
	type foldedGroup struct {
		latestTime string
		body       string
		count      int
	}
	var groups []foldedGroup
	for i := len(logs) - 1; i >= 0; i-- {
		l := logs[i]
		lvl := strings.ToUpper(strings.TrimSpace(l.Level))
		if lvl != "ERROR" && lvl != "WARN" {
			continue
		}
		msg := scrubSecrets(strings.TrimSpace(l.Message), secrets)
		body := fmt.Sprintf("%s/%s] %s", lvl, l.Category, msg)
		if n := len(groups); n > 0 && groups[n-1].body == body {
			groups[n-1].count++
			continue
		}
		if maxGroups > 0 && len(groups) >= maxGroups {
			break
		}
		groups = append(groups, foldedGroup{
			latestTime: strings.TrimSpace(l.Time),
			body:       body,
			count:      1,
		})
	}
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		line := fmt.Sprintf("- [%s %s", g.latestTime, g.body)
		if g.count > 1 {
			line += fmt.Sprintf(" [×%d]", g.count)
		}
		out = append(out, line)
	}
	return out
}

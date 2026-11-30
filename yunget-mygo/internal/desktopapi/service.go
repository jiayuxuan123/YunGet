package desktopapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/jiayuxuan123/yunget-mygo/internal/analytics"
	"github.com/jiayuxuan123/yunget-mygo/internal/cdp"
	"github.com/jiayuxuan123/yunget-mygo/internal/community"
	"github.com/jiayuxuan123/yunget-mygo/internal/export"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/relay"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

var AppVersion = version.Current

var (
	evtRelayLink      = mygo.NewEvent[relay.IncomingLink]("yunget:relay-link")
	evtAccountUpdated = mygo.NewEvent[map[string]string]("yunget:account-updated")
)

func platformDisplayName(plat string) string {
	for _, d := range baseDriveKinds {
		if d.Key == plat {
			return d.DisplayName
		}
	}
	switch strings.ToLower(strings.TrimSpace(plat)) {
	case "direct":
		return "直链下载"
	case "magnet", "torrent":
		return "磁力 / BT"
	case "plugin":
		return "插件解析"
	case "":
		return "直链"
	default:
		return plat
	}
}

type DriveKindDTO struct {
	Key                   string `json:"key"`
	DisplayName           string `json:"displayName"`
	CredentialLabel       string `json:"credentialLabel"`
	CredentialHint        string `json:"credentialHint"`
	SupportsPersonalDrive bool   `json:"supportsPersonalDrive"`
	SupportsPasswordLogin bool   `json:"supportsPasswordLogin"`
	SupportsSmsLogin      bool   `json:"supportsSmsLogin"`
	IsVideoPlatform       bool   `json:"isVideoPlatform"`
	WebLoginURL           string `json:"webLoginUrl"`
	LoggedIn              bool   `json:"loggedIn"`
	PrimaryNickname       string `json:"primaryNickname"`
	UsedBytes             int64  `json:"usedBytes"`
	TotalBytes            int64  `json:"totalBytes"`
	AccountCount          int    `json:"accountCount"`
}

type WebDriveDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	EntryURL    string `json:"entryUrl"`
}

type ProviderPolicyDTO struct {
	Key            string `json:"key"`
	DisplayName    string `json:"displayName"`
	DefaultSafeCap int    `json:"defaultSafeCap"`
	StrictThrottle bool   `json:"strictThrottle"`
	Override       int    `json:"override"`
}

type TaskStatsDTO struct {
	ActiveCount   int    `json:"activeCount"`
	DoneCount     int    `json:"doneCount"`
	IssueCount    int    `json:"issueCount"`
	TotalSpeed    uint64 `json:"totalSpeed"`
	EngineBackend string `json:"engineBackend"`
	NativeLoaded  bool   `json:"nativeLoaded"`
	RelayRunning  bool   `json:"relayRunning"`
	RelayPort     int    `json:"relayPort"`
}

type TaskViewDTO struct {
	store.DownloadRecord
	StateLabel string `json:"stateLabel"`
	FileExists bool   `json:"fileExists"`
}

type TasksSnapshotDTO struct {
	Tasks []TaskViewDTO `json:"tasks"`
	Stats TaskStatsDTO  `json:"stats"`
}

type ResolveResultDTO struct {
	Parsed *parser.ParsedLink    `json:"parsed,omitempty"`
	Items  []parser.ResolvedItem `json:"items"`
	Notice string                `json:"notice,omitempty"`
}

type ExportLinkDTO struct {
	URL        string            `json:"url"`
	Curl       string            `json:"curl"`
	Aria2      string            `json:"aria2"`
	HasHeaders bool              `json:"hasHeaders"`
	Headers    map[string]string `json:"headers,omitempty"`
}

type DriveListDTO struct {
	Items []parser.ResolvedItem `json:"items"`
	Quota *parser.QuotaInfo     `json:"quota,omitempty"`
}

type UpdateInfoDTO struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseURL     string `json:"releaseUrl"`
	Notes          string `json:"notes"`
}

type BootstrapDTO struct {
	Version          string                   `json:"version"`
	Settings         store.Settings           `json:"settings"`
	Drives           []DriveKindDTO           `json:"drives"`
	Accounts         []store.Account          `json:"accounts"`
	WebDrives        []WebDriveDTO            `json:"webDrives"`
	Tasks            []TaskViewDTO            `json:"tasks"`
	Stats            TaskStatsDTO             `json:"stats"`
	Bookmarks        []store.Bookmark         `json:"bookmarks"`
	History          []store.HistoryRecord    `json:"history"`
	Plugins          []plugin.InstalledRecord `json:"plugins"`
	PluginSources    []plugin.PluginSource    `json:"pluginSources"`
	ProviderPolicies []ProviderPolicyDTO      `json:"providerPolicies"`
	Logs             []store.LogEntry         `json:"logs"`
	CommunityURL     string                   `json:"communityUrl"`
	DeveloperURL     string                   `json:"developerUrl"`
	DataDir          string                   `json:"dataDir"`
}

var baseDriveKinds = []DriveKindDTO{
	{Key: "quark", DisplayName: "夸克网盘", CredentialLabel: "Cookie", CredentialHint: "从 pan.quark.cn 复制完整 Cookie，或点击网页登录自动抓取", SupportsPersonalDrive: true, WebLoginURL: "https://pan.quark.cn"},
	{Key: "baidu", DisplayName: "百度网盘", CredentialLabel: "Cookie", CredentialHint: "含 BDUSS / STOKEN 的完整 Cookie（默认安全并发 4）", SupportsPersonalDrive: true, WebLoginURL: "https://pan.baidu.com"},
	{Key: "uc", DisplayName: "UC 网盘", CredentialLabel: "Cookie", CredentialHint: "从 drive.uc.cn 复制完整 Cookie 或使用内置网页登录", SupportsPersonalDrive: true, WebLoginURL: "https://drive.uc.cn"},
	{Key: "xunlei", DisplayName: "迅雷云盘", CredentialLabel: "AccessToken / 网页凭据", CredentialHint: "支持账号密码登录、网页登录或粘贴凭据 JSON", SupportsPersonalDrive: true, SupportsPasswordLogin: true, WebLoginURL: "https://pan.xunlei.com"},
	{Key: "c139", DisplayName: "移动云盘", CredentialLabel: "Cookie", CredentialHint: "从 yun.139.com 网页登录后自动抓取或粘贴 Cookie", SupportsPersonalDrive: true, WebLoginURL: "https://yun.139.com"},
	{Key: "pan123", DisplayName: "123 云盘", CredentialLabel: "Bearer Token", CredentialHint: "支持账号密码直登或粘贴 authorization Token", SupportsPersonalDrive: true, SupportsPasswordLogin: true, WebLoginURL: "https://yun.123pan.cn/"},
	{Key: "pan115", DisplayName: "115 网盘", CredentialLabel: "Cookie", CredentialHint: "含 UID / CID / SEID 的 115.com 完整 Cookie", SupportsPersonalDrive: true, WebLoginURL: "https://115.com"},
	{Key: "ilanzou", DisplayName: "蓝奏优享", CredentialLabel: "appToken", CredentialHint: "支持账号密码直登或粘贴 appToken", SupportsPersonalDrive: true, SupportsPasswordLogin: true, WebLoginURL: "https://www.ilanzou.com"},
	{Key: "guangya", DisplayName: "光鸭网盘", CredentialLabel: "AccessToken", CredentialHint: "支持账号密码 / 短信验证码直登", SupportsPersonalDrive: true, SupportsPasswordLogin: true, SupportsSmsLogin: true, WebLoginURL: "https://www.guangyapan.com"},
	{Key: "lanzou", DisplayName: "蓝奏云", CredentialLabel: "Cookie", CredentialHint: "支持网页登录、账号密码或粘贴 phpdisk_info Cookie", SupportsPersonalDrive: true, SupportsPasswordLogin: true, WebLoginURL: "https://pc.woozooo.com"},
	{Key: "feijipan", DisplayName: "小飞机网盘", CredentialLabel: "Token", CredentialHint: "支持账号密码直登或粘贴 Token JSON", SupportsPersonalDrive: true, SupportsPasswordLogin: true, WebLoginURL: "https://www.feijipan.com"},
	{Key: "bilibili", DisplayName: "哔哩哔哩", CredentialLabel: "Cookie", CredentialHint: "含 SESSDATA 的 Cookie 解锁高清视频解析", IsVideoPlatform: true, WebLoginURL: "https://www.bilibili.com"},
	{Key: "xhs", DisplayName: "小红书", CredentialLabel: "Cookie", CredentialHint: "含 web_session 的 Cookie 用于图文/视频解析", IsVideoPlatform: true, WebLoginURL: "https://www.xiaohongshu.com"},
	{Key: "pixiv", DisplayName: "Pixiv", CredentialLabel: "Cookie", CredentialHint: "含 PHPSESSID 的 Cookie 解析全量作品", IsVideoPlatform: true, WebLoginURL: "https://www.pixiv.net"},
	{Key: "github", DisplayName: "GitHub", CredentialLabel: "Personal Access Token", CredentialHint: "可选：填写 ghp_... 提升 API 限额至 5000 次/小时", WebLoginURL: "https://github.com/settings/tokens"},
}

var officialWebDrives = []WebDriveDTO{
	{ID: "ctfile", DisplayName: "城通网盘", EntryURL: "https://www.ctfile.com"},
	{ID: "aliyun", DisplayName: "阿里云盘", EntryURL: "https://www.alipan.com"},
	{ID: "tianyi", DisplayName: "天翼云盘", EntryURL: "https://cloud.189.cn"},
	{ID: "weiyun", DisplayName: "腾讯微云", EntryURL: "https://www.weiyun.com/disk"},
	{ID: "wopan", DisplayName: "联通沃盘", EntryURL: "https://pan.wo.cn"},
	{ID: "pikpak", DisplayName: "PikPak", EntryURL: "https://mypikpak.com"},
}

const samplePluginScript = `plugin.defineMeta({
  id: "parser.custom.demo",
  name: "示例直链解析器",
  version: "1.0.0"
});
plugin.requires({ permissions: ["crypto", "log", "time"], abiMajor: 1 });
plugin.registerParser({
  name: "demo",
  match: function(url) { return url.indexOf("demo.yunget.local/") >= 0; },
  parse: function(ctx) {
    return { title: "Demo", items: [{ name: "demo.bin", url: ctx.url, size: 0 }] };
  }
});
`

type Service struct {
	mu           sync.Mutex
	store        *store.Store
	engine       turbodl.Engine
	resolver     *parser.Resolver
	plugins      *plugin.Manager
	pluginRepo   *plugin.Repository
	analytics    *analytics.Client
	relaySrv     *relay.Server
	relayPort    int
	mainWin      *mygo.Window
	tasks        []store.DownloadRecord
	smsPending   map[string]*parser.SmsChallenge
	stopCh       chan struct{}
	closed       bool
	lastRelayMsg string
}

func NewService(dataDir string) (*Service, error) {
	st, err := store.Open(dataDir)
	if err != nil {
		return nil, err
	}
	cfg := st.Settings()
	eng, _ := turbodl.Open(turbodl.EngineOptions{
		CheckpointDir:         filepath.Join(st.DataDir(), "checkpoints"),
		MaxActiveTasks:        uint32(max(1, cfg.MaxConcurrentTasks)),
		MaxTotalConnections:   policy.MaxDownloadThreads,
		BufferBudgetBytes:     64 << 20,
		GlobalSpeedLimitBytes: uint64(cfg.SpeedLimitMBPerSec * 1024 * 1024),
	})
	pm := plugin.NewManager()
	_, _ = pm.LoadScript("parser.custom.demo", "builtin:demo", samplePluginScript)
	prepo, _ := plugin.OpenRepository(st.DataDir(), pm)
	anCl := analytics.NewClient(cfg.InstallID, AppVersion, cfg.AnonymousAnalyticsEnabled)
	if cfg.AnonymousAnalyticsEnabled {
		anCl.Track("app_open", nil)
	}
	res := parser.NewResolver()
	if runtime.GOOS == "windows" {
		res.BrowserExtractor = cdp.ExtractPageHTML
	}
	s := &Service{
		store:      st,
		engine:     eng,
		resolver:   res,
		plugins:    pm,
		pluginRepo: prepo,
		analytics:  anCl,
		tasks:      st.Tasks(),
		smsPending: map[string]*parser.SmsChallenge{},
		stopCh:     make(chan struct{}),
	}
	st.AddLog("INFO", "desktop", fmt.Sprintf("YunGet %s Astryx 桌面端启动：%s (native=%v)", AppVersion, eng.BackendName(), eng.NativeLoaded()))
	s.syncRelayLocked(cfg)
	go s.pollLoop()
	return s, nil
}

func (s *Service) SetMainWindow(w *mygo.Window) {
	s.mu.Lock()
	s.mainWin = w
	s.mu.Unlock()
}

func (s *Service) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	close(s.stopCh)
	if s.relaySrv != nil {
		s.relaySrv.Stop()
		s.relaySrv = nil
	}
	if s.engine != nil {
		_ = s.engine.Close()
	}
	_ = s.store.SaveTasks(s.tasks)
	s.mu.Unlock()
}

func (s *Service) syncRelayLocked(cfg store.Settings) {
	if !cfg.RelayEnabled {
		if s.relaySrv != nil {
			s.relaySrv.Stop()
			s.relaySrv = nil
			s.relayPort = 0
		}
		return
	}
	port := cfg.RelayPort
	if port <= 0 {
		port = 18799
	}
	if s.relaySrv != nil && s.relayPort == port {
		return
	}
	if s.relaySrv != nil {
		s.relaySrv.Stop()
		s.relaySrv = nil
	}
	srv := relay.NewServerWithLAN(port, cfg.RelayAllowLan, cfg.RelayToken, func(inc relay.IncomingLink) {
		s.mu.Lock()
		s.lastRelayMsg = inc.URL
		s.store.AddLog("INFO", "relay", "收到浏览器/局域网推送链接："+inc.URL)
		win := s.mainWin
		if win != nil {
			win.Show()
			win.Focus()
		}
		s.mu.Unlock()
		if win != nil {
			_ = evtRelayLink.Emit(win, inc)
		}
	})
	if err := srv.Start(); err != nil {
		s.store.AddLog("WARN", "relay", "启动中继服务失败："+err.Error())
		return
	}
	s.relaySrv = srv
	s.relayPort = port
}

func (s *Service) pollLoop() {
	ticker := time.NewTicker(350 * time.Millisecond)
	defer ticker.Stop()
	lastBytes := map[uint64]uint64{}
	lastTick := time.Now()
	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			if s.engine == nil {
				continue
			}
			events, _ := s.engine.Poll(64)
			dt := now.Sub(lastTick).Seconds()
			if dt < 0.05 {
				dt = 0.35
			}
			lastTick = now
			if len(events) == 0 {
				continue
			}
			s.mu.Lock()
			changed := false
			for _, ev := range events {
				for i := range s.tasks {
					if s.tasks[i].EngineTaskID != ev.Snapshot.TaskID {
						continue
					}
					prev := lastBytes[ev.Snapshot.TaskID]
					var spd uint64
					if ev.Snapshot.DownloadedBytes >= prev && ev.Snapshot.State == turbodl.StateTransferring {
						spd = uint64(float64(ev.Snapshot.DownloadedBytes-prev) / dt)
					}
					lastBytes[ev.Snapshot.TaskID] = ev.Snapshot.DownloadedBytes
					s.tasks[i].SpeedBytesSec = spd
					s.tasks[i].Downloaded = ev.Snapshot.DownloadedBytes
					s.tasks[i].ActiveConns = ev.Snapshot.ActiveRequests
					if ev.Snapshot.TotalBytes > 0 {
						s.tasks[i].TotalBytes = ev.Snapshot.TotalBytes
					}
					s.tasks[i].State = ev.Snapshot.State
					if ev.Snapshot.Message != "" {
						s.tasks[i].ErrorMessage = ev.Snapshot.Message
					}
					changed = true
				}
			}
			if changed {
				_ = s.store.SaveTasks(s.tasks)
				cfg := s.store.Settings()
				active, _, _, _ := s.activeStatsLocked()
				platform.SetPreventSleep(cfg.PreventSleepWhileDL && active > 0)
			}
			s.mu.Unlock()
		}
	}
}

func (s *Service) activeStatsLocked() (active, done, issues int, totalSpeed uint64) {
	for _, t := range s.tasks {
		switch t.State {
		case turbodl.StateTransferring, turbodl.StateQueued, turbodl.StateProbing:
			active++
			totalSpeed += t.SpeedBytesSec
		case turbodl.StateCompleted:
			done++
		case turbodl.StateFailed, turbodl.StatePaused:
			issues++
		}
	}
	return
}

func (s *Service) buildTaskViewsLocked() []TaskViewDTO {
	out := make([]TaskViewDTO, 0, len(s.tasks))
	for _, t := range s.tasks {
		exists := false
		if t.SavePath != "" {
			if _, err := os.Stat(t.SavePath); err == nil {
				exists = true
			}
		}
		out = append(out, TaskViewDTO{
			DownloadRecord: t,
			StateLabel:     turbodl.StateLabel(t.State),
			FileExists:     exists,
		})
	}
	return out
}

func (s *Service) buildStatsLocked() TaskStatsDTO {
	a, d, iss, spd := s.activeStatsLocked()
	backend := "fallback"
	native := false
	if s.engine != nil {
		backend = s.engine.BackendName()
		native = s.engine.NativeLoaded()
	}
	return TaskStatsDTO{
		ActiveCount:   a,
		DoneCount:     d,
		IssueCount:    iss,
		TotalSpeed:    spd,
		EngineBackend: backend,
		NativeLoaded:  native,
		RelayRunning:  s.relaySrv != nil,
		RelayPort:     s.relayPort,
	}
}

func (s *Service) buildDrivesLocked() ([]DriveKindDTO, []store.Account) {
	drives := make([]DriveKindDTO, 0, len(baseDriveKinds))
	var allAccs []store.Account
	for _, k := range baseDriveKinds {
		item := k
		accs := s.store.AccountsOf(k.Key)
		item.AccountCount = len(accs)
		allAccs = append(allAccs, accs...)
		if pri, ok := s.store.PrimaryAccount(k.Key); ok {
			item.LoggedIn = true
			item.PrimaryNickname = pri.DisplayLabel()
			item.UsedBytes = pri.UsedBytes
			item.TotalBytes = pri.TotalBytes
		}
		drives = append(drives, item)
	}
	return drives, allAccs
}

func (s *Service) buildProviderPoliciesLocked(cfg store.Settings) []ProviderPolicyDTO {
	out := make([]ProviderPolicyDTO, 0, len(policy.ManagedProviders))
	for _, mp := range policy.ManagedProviders {
		ov := 0
		if cfg.ProviderThreadOverrides != nil {
			ov = cfg.ProviderThreadOverrides[mp.Key]
		}
		out = append(out, ProviderPolicyDTO{
			Key:            mp.Key,
			DisplayName:    mp.DisplayName,
			DefaultSafeCap: mp.DefaultSafeCap,
			StrictThrottle: mp.StrictThrottle,
			Override:       ov,
		})
	}
	return out
}

// GetBootstrap returns the complete desktop application state in one RPC call.
func (s *Service) GetBootstrap() BootstrapDTO {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.store.Settings()
	drives, accs := s.buildDrivesLocked()
	var pluginsList []plugin.InstalledRecord
	var sourcesList []plugin.PluginSource
	if s.pluginRepo != nil {
		pluginsList = s.pluginRepo.ListInstalled()
		sourcesList = s.pluginRepo.ListSources()
	}
	return BootstrapDTO{
		Version:          AppVersion,
		Settings:         cfg,
		Drives:           drives,
		Accounts:         accs,
		WebDrives:        officialWebDrives,
		Tasks:            s.buildTaskViewsLocked(),
		Stats:            s.buildStatsLocked(),
		Bookmarks:        s.store.Bookmarks(),
		History:          s.store.History(),
		Plugins:          pluginsList,
		PluginSources:    sourcesList,
		ProviderPolicies: s.buildProviderPoliciesLocked(cfg),
		Logs:             s.store.Logs(),
		CommunityURL:     community.BaseURL,
		DeveloperURL:     community.DeveloperURL,
		DataDir:          s.store.DataDir(),
	}
}

func (s *Service) GetTasks() TasksSnapshotDTO {
	s.mu.Lock()
	defer s.mu.Unlock()
	return TasksSnapshotDTO{
		Tasks: s.buildTaskViewsLocked(),
		Stats: s.buildStatsLocked(),
	}
}

func (s *Service) ReadClipboard() string {
	return strings.TrimSpace(mygo.Clipboard.ReadText())
}

func (s *Service) WriteClipboard(text string) {
	mygo.Clipboard.WriteText(text)
}

func (s *Service) Resolve(text, passcode string) (*ResolveResultDTO, error) {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return nil, errors.New("请输入分享链接、口令或直链")
	}
	cfg := s.store.Settings()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	// 1. 先尝试已启用的 moejs 插件解析器
	if s.plugins != nil {
		if items, pluginName, err := s.plugins.Parse(ctx, raw); err == nil && len(items) > 0 {
			out := make([]parser.ResolvedItem, 0, len(items))
			for idx, it := range items {
				name := strings.TrimSpace(it.FileName)
				if name == "" {
					name = strings.TrimSpace(it.Title)
				}
				if name == "" {
					name = fmt.Sprintf("plugin-item-%d", idx+1)
				}
				plat := strings.TrimSpace(it.Platform)
				if plat == "" {
					plat = "plugin"
				}
				out = append(out, parser.ResolvedItem{
					ID:       fmt.Sprintf("plugin-%d", idx),
					Name:     name,
					Size:     it.Size,
					URL:      it.URL,
					Headers:  it.Headers,
					Platform: plat,
					Quality:  it.Quality,
				})
			}
			label := "插件解析"
			if pluginName != "" {
				label = "插件: " + pluginName
			}
			s.store.RecordHistory(raw, passcode, out[0].Name, label)
			return &ResolveResultDTO{Items: out, Notice: "由 moejs 插件解析完成"}, nil
		}
	}

	s.resolver.GitHubMirrorPrefix = cfg.GitHubMirrorPrefix
	cookies := s.store.AllSecrets()
	parsed, items, notice, err := s.resolver.Resolve(ctx, raw, passcode, cookies)
	if err != nil {
		s.store.AddLog("ERROR", "resolve", err.Error())
		return nil, err
	}
	title := raw
	platLabel := "直链"
	if parsed != nil && parsed.Platform != "" {
		platLabel = platformDisplayName(parsed.Platform)
	}
	if len(items) > 0 && items[0].Name != "" {
		title = items[0].Name
		if items[0].Platform != "" {
			platLabel = platformDisplayName(items[0].Platform)
		}
	}
	s.store.RecordHistory(raw, passcode, title, platLabel)
	s.store.AddLog("INFO", "resolve", fmt.Sprintf("解析成功：%s（%d 项）", title, len(items)))
	return &ResolveResultDTO{Parsed: parsed, Items: items, Notice: notice}, nil
}

func (s *Service) EnqueueItems(items []parser.ResolvedItem, destDir string) (int, error) {
	if len(items) == 0 {
		return 0, errors.New("请至少选择一个文件")
	}
	cfg := s.store.Settings()
	if strings.TrimSpace(destDir) == "" {
		destDir = cfg.DownloadDir
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return 0, err
	}
	queued := 0
	var lastErr error
	for _, it := range items {
		if it.IsDir {
			continue
		}
		_, sec, _ := s.store.AccountSecret(it.Platform)
		dlURL := it.URL
		hdrs := it.Headers
		if dlURL == "" || it.Platform == "quark" || it.Platform == "uc" || it.Platform == "baidu" || it.Platform == "pan115" || it.Platform == "pan123" || it.Platform == "xunlei" || it.Platform == "c139" {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			u, h, err := s.resolver.ResolveDownloadLink(ctx, sec, it)
			cancel()
			if err != nil {
				lastErr = err
				continue
			}
			dlURL = u
			if len(h) > 0 {
				hdrs = h
			}
		}
		if err := s.submitDownloadTask(dlURL, it.Name, it.Platform, platformDisplayName(it.Platform), it.Size, hdrs, destDir, map[string]string{
			"id":       it.ID,
			"platform": it.Platform,
		}); err != nil {
			lastErr = err
			continue
		}
		queued++
	}
	if queued == 0 && lastErr != nil {
		return 0, lastErr
	}
	return queued, nil
}

func (s *Service) AddDirectDownload(rawURL, fileName, destDir string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return errors.New("下载链接不能为空")
	}
	cfg := s.store.Settings()
	if strings.TrimSpace(destDir) == "" {
		destDir = cfg.DownloadDir
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	if strings.HasPrefix(strings.ToLower(rawURL), "magnet:") || strings.HasSuffix(strings.ToLower(rawURL), ".torrent") {
		if s.engine == nil {
			return errors.New("引擎未初始化")
		}
		name := strings.TrimSpace(fileName)
		if name == "" {
			name = "BT/磁力任务"
		}
		tid, err := s.engine.SubmitTorrent(context.Background(), rawURL, destDir, fmt.Sprintf("bt-%d", time.Now().UnixNano()), 64)
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.tasks = append([]store.DownloadRecord{{
			ID:           fmt.Sprintf("t-%d", time.Now().UnixNano()),
			EngineTaskID: tid,
			FileName:     name,
			URL:          rawURL,
			SavePath:     destDir,
			Platform:     "torrent",
			SourceLabel:  "磁力 / BT",
			State:        turbodl.StateQueued,
			CreatedAt:    time.Now().UnixMilli(),
		}}, s.tasks...)
		_ = s.store.SaveTasks(s.tasks)
		s.mu.Unlock()
		return nil
	}
	if strings.TrimSpace(fileName) == "" {
		base := filepath.Base(strings.SplitN(rawURL, "?", 2)[0])
		if base == "" || base == "." || base == "/" {
			base = fmt.Sprintf("download-%d.bin", time.Now().Unix())
		}
		fileName = base
	}
	return s.submitDownloadTask(rawURL, fileName, "direct", "直链下载", 0, nil, destDir, nil)
}

func (s *Service) submitDownloadTask(dlURL, fileName, plat, sourceLabel string, totalBytes int64, headers map[string]string, destDir string, meta map[string]string) error {
	if s.engine == nil {
		return errors.New("TurboDL 引擎未初始化")
	}
	cfg := s.store.Settings()
	conns := policy.EffectiveConnections(plat, dlURL, cfg.GlobalThreads, 0, cfg.ProviderSafeCapEnabled, cfg.ProviderThreadOverrides, policy.MaxDownloadThreads)
	cleanName := strings.TrimSpace(fileName)
	if cleanName == "" {
		cleanName = fmt.Sprintf("file-%d.bin", time.Now().Unix())
	}
	savePath := filepath.Join(destDir, filepath.FromSlash(cleanName))
	if err := os.MkdirAll(filepath.Dir(savePath), 0o755); err != nil {
		return err
	}
	tid, err := s.engine.Submit(context.Background(), turbodl.TaskOptions{
		URL:            dlURL,
		Destination:    savePath,
		StableKey:      fmt.Sprintf("%s:%s", plat, cleanName),
		Headers:        headers,
		Connections:    uint32(conns),
		CooldownGroup:  policy.SourceKey(plat, dlURL, sourceLabel),
		RetryCount:     uint32(cfg.RetryCount),
		ConnectTimeout: uint32(cfg.ConnectTimeoutSec),
		ReadTimeout:    uint32(cfg.ReadTimeoutSec),
	})
	if err != nil {
		return err
	}
	if sourceLabel == "" {
		sourceLabel = plat
	}
	rec := store.DownloadRecord{
		ID:          fmt.Sprintf("t-%d", time.Now().UnixNano()),
		EngineTaskID: tid,
		FileName:    cleanName,
		URL:         dlURL,
		SavePath:    savePath,
		Platform:    plat,
		SourceLabel: sourceLabel,
		TotalBytes:  totalBytes,
		Connections: conns,
		State:       turbodl.StateQueued,
		Headers:     headers,
		SourceMeta:  meta,
		CreatedAt:   time.Now().UnixMilli(),
	}
	s.mu.Lock()
	s.tasks = append([]store.DownloadRecord{rec}, s.tasks...)
	_ = s.store.SaveTasks(s.tasks)
	s.store.AddLog("INFO", "download", fmt.Sprintf("已加入下载队列：%s（%d 连接）", cleanName, conns))
	s.mu.Unlock()
	return nil
}

func (s *Service) ExportDirectLink(item parser.ResolvedItem) (*ExportLinkDTO, error) {
	_, sec, _ := s.store.AccountSecret(item.Platform)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dlURL := item.URL
	hdrs := item.Headers
	if dlURL == "" || item.Platform != "direct" {
		if u, h, err := s.resolver.ResolveDownloadLink(ctx, sec, item); err == nil && u != "" {
			dlURL = u
			hdrs = h
		} else if dlURL == "" {
			return nil, err
		}
	}
	cfg := s.store.Settings()
	return &ExportLinkDTO{
		URL:        dlURL,
		Curl:       export.ToCurlCommand(dlURL, item.Name, hdrs),
		Aria2:      export.ToAria2Command(dlURL, item.Name, hdrs, cfg.GlobalThreads),
		HasHeaders: export.HasImportantHeaders(hdrs),
		Headers:    hdrs,
	}, nil
}

func (s *Service) SaveShareToDrive(item parser.ResolvedItem, targetDirID string) error {
	_, sec, ok := s.store.AccountSecret(item.Platform)
	if !ok || sec == "" {
		return errors.New("请先在「网盘」页面登录对应平台账号")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return s.resolver.SaveShareToDrive(ctx, item.Platform, sec, item, targetDirID)
}

func (s *Service) PauseTask(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.tasks {
		if s.tasks[i].ID == id {
			if s.engine != nil && s.tasks[i].EngineTaskID != 0 {
				_ = s.engine.Control(s.tasks[i].EngineTaskID, turbodl.CmdPause)
			}
			s.tasks[i].State = turbodl.StatePaused
			s.tasks[i].SpeedBytesSec = 0
			return s.store.SaveTasks(s.tasks)
		}
	}
	return nil
}

func (s *Service) ResumeTask(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.tasks {
		if s.tasks[i].ID == id {
			if s.engine != nil && s.tasks[i].EngineTaskID != 0 {
				_ = s.engine.Control(s.tasks[i].EngineTaskID, turbodl.CmdResume)
			}
			s.tasks[i].State = turbodl.StateQueued
			return s.store.SaveTasks(s.tasks)
		}
	}
	return nil
}

func (s *Service) PauseAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.tasks {
		if s.tasks[i].State == turbodl.StateTransferring || s.tasks[i].State == turbodl.StateQueued || s.tasks[i].State == turbodl.StateProbing {
			if s.engine != nil && s.tasks[i].EngineTaskID != 0 {
				_ = s.engine.Control(s.tasks[i].EngineTaskID, turbodl.CmdPause)
			}
			s.tasks[i].State = turbodl.StatePaused
			s.tasks[i].SpeedBytesSec = 0
		}
	}
	_ = s.store.SaveTasks(s.tasks)
}

func (s *Service) ResumeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.tasks {
		if s.tasks[i].State == turbodl.StatePaused || s.tasks[i].State == turbodl.StateFailed {
			if s.engine != nil && s.tasks[i].EngineTaskID != 0 {
				_ = s.engine.Control(s.tasks[i].EngineTaskID, turbodl.CmdResume)
			}
			s.tasks[i].State = turbodl.StateQueued
		}
	}
	_ = s.store.SaveTasks(s.tasks)
}

func (s *Service) RemoveTask(id string, deleteLocal bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.tasks[:0]
	for _, t := range s.tasks {
		if t.ID == id {
			if s.engine != nil && t.EngineTaskID != 0 {
				_ = s.engine.Control(t.EngineTaskID, turbodl.CmdCancel)
			}
			if deleteLocal && t.SavePath != "" {
				_ = os.Remove(t.SavePath)
			}
			continue
		}
		kept = append(kept, t)
	}
	s.tasks = kept
	_ = s.store.SaveTasks(s.tasks)
}

func (s *Service) RemoveAllTasks(deleteLocal bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.tasks {
		if s.engine != nil && t.EngineTaskID != 0 {
			_ = s.engine.Control(t.EngineTaskID, turbodl.CmdCancel)
		}
		if deleteLocal && t.SavePath != "" {
			_ = os.Remove(t.SavePath)
		}
	}
	s.tasks = nil
	_ = s.store.SaveTasks(s.tasks)
}

func (s *Service) OpenTaskFile(id string) error {
	s.mu.Lock()
	var p string
	for _, t := range s.tasks {
		if t.ID == id {
			p = t.SavePath
			break
		}
	}
	s.mu.Unlock()
	if p == "" {
		return errors.New("未找到任务路径")
	}
	return platform.OpenFile(p)
}

func (s *Service) OpenTaskFolder(id string) error {
	s.mu.Lock()
	var p string
	for _, t := range s.tasks {
		if t.ID == id {
			p = filepath.Dir(t.SavePath)
			break
		}
	}
	s.mu.Unlock()
	if p == "" {
		p = s.store.Settings().DownloadDir
	}
	return platform.OpenFolder(p)
}

func (s *Service) OpenDownloadDir() error {
	dir := s.store.Settings().DownloadDir
	_ = os.MkdirAll(dir, 0o755)
	return platform.OpenFolder(dir)
}

func (s *Service) PickDownloadDir() (string, error) {
	cfg := s.store.Settings()
	s.mu.Lock()
	win := s.mainWin
	s.mu.Unlock()
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      win,
		Title:       "选择下载保存目录",
		DefaultPath: cfg.DownloadDir,
		Directory:   true,
	})
	if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
		return cfg.DownloadDir, err
	}
	chosen := strings.TrimSpace(paths[0])
	_ = s.store.UpdateSettings(func(st *store.Settings) { st.DownloadDir = chosen })
	return chosen, nil
}

// Cloud Drive operations

func (s *Service) ListDriveDir(plat, parentID, keyword string) (*DriveListDTO, error) {
	_, sec, ok := s.store.AccountSecret(plat)
	if !ok || sec == "" {
		return nil, errors.New("该平台尚未登录")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	items, err := s.resolver.ListDriveDir(ctx, plat, sec, parentID, keyword)
	if err != nil {
		return nil, err
	}
	var quota *parser.QuotaInfo
	if parentID == "" && keyword == "" {
		qctx, qcancel := context.WithTimeout(context.Background(), 8*time.Second)
		if q, qerr := s.resolver.FetchQuota(qctx, plat, sec); qerr == nil && q != nil {
			quota = q
			if acc, has := s.store.PrimaryAccount(plat); has {
				_ = s.store.SaveAccountEx(plat, acc.Nickname, acc.Remark, sec, q.UsedBytes, q.TotalBytes, false)
			}
		}
		qcancel()
	}
	return &DriveListDTO{Items: items, Quota: quota}, nil
}

func (s *Service) CreateFolder(plat, parentID, name string) error {
	_, sec, ok := s.store.AccountSecret(plat)
	if !ok {
		return errors.New("未登录")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.resolver.CreateFolder(ctx, plat, sec, parentID, strings.TrimSpace(name))
}

func (s *Service) RenameDriveItem(plat string, item parser.ResolvedItem, newName string) error {
	_, sec, ok := s.store.AccountSecret(plat)
	if !ok {
		return errors.New("未登录")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.resolver.RenameDriveItem(ctx, plat, sec, item, strings.TrimSpace(newName))
}

func (s *Service) DeleteDriveItems(plat string, items []parser.ResolvedItem) error {
	_, sec, ok := s.store.AccountSecret(plat)
	if !ok {
		return errors.New("未登录")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.resolver.DeleteDriveItems(ctx, plat, sec, items)
}

func (s *Service) MoveDriveItems(plat string, items []parser.ResolvedItem, destParentID string) error {
	_, sec, ok := s.store.AccountSecret(plat)
	if !ok {
		return errors.New("未登录")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.resolver.MoveDriveItems(ctx, plat, sec, items, destParentID)
}

func (s *Service) CreateShareLink(plat string, items []parser.ResolvedItem, passcode string, expireDays int) (*parser.ShareCreatedResult, error) {
	_, sec, ok := s.store.AccountSecret(plat)
	if !ok {
		return nil, errors.New("未登录")
	}
	if expireDays <= 0 {
		expireDays = 7
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.resolver.CreateShareLink(ctx, plat, sec, items, passcode, expireDays)
}

func (s *Service) UploadLocalFile(plat, parentID string) (string, error) {
	_, sec, ok := s.store.AccountSecret(plat)
	if !ok {
		return "", errors.New("未登录")
	}
	s.mu.Lock()
	win := s.mainWin
	s.mu.Unlock()
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择要上传到网盘的文件"})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := s.resolver.UploadLocalFile(ctx, plat, sec, parentID, paths[0]); err != nil {
		return "", err
	}
	return filepath.Base(paths[0]), nil
}

// Accounts & WebView2 login / web drive / community windows

func (s *Service) SaveAccountCookie(plat, nickname, remark, secret string, addAsNew bool) (string, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return "", errors.New("凭据不能为空")
	}
	nick := strings.TrimSpace(nickname)
	if nick == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if verified, ok := s.resolver.VerifyLoginCookie(ctx, plat, secret); ok && verified != "" {
			nick = verified
		}
		cancel()
	}
	if nick == "" {
		nick = plat + " 账号"
	}
	if err := s.store.SaveAccountEx(plat, nick, strings.TrimSpace(remark), secret, 0, 0, addAsNew); err != nil {
		return "", err
	}
	s.store.AddLog("INFO", "account", fmt.Sprintf("已保存 %s 账号：%s", plat, nick))
	return nick, nil
}

func (s *Service) LoginWithPassword(plat, username, password string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	sec, nick, err := s.resolver.LoginWithPassword(ctx, plat, strings.TrimSpace(username), password)
	if err != nil {
		return "", err
	}
	if nick == "" {
		nick = strings.TrimSpace(username)
	}
	if err := s.store.SaveAccountEx(plat, nick, "", sec, 0, 0, false); err != nil {
		return "", err
	}
	return nick, nil
}

func (s *Service) SendSmsCode(plat, phone string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ch, err := s.resolver.SendSmsCode(ctx, plat, strings.TrimSpace(phone))
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.smsPending[plat] = ch
	s.mu.Unlock()
	return nil
}

func (s *Service) LoginWithSms(plat, code string) (string, error) {
	s.mu.Lock()
	ch := s.smsPending[plat]
	s.mu.Unlock()
	if ch == nil {
		return "", errors.New("请先发送短信验证码")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	sec, nick, err := s.resolver.LoginWithSms(ctx, ch, strings.TrimSpace(code))
	if err != nil {
		return "", err
	}
	if err := s.store.SaveAccountEx(plat, nick, "", sec, 0, 0, false); err != nil {
		return "", err
	}
	return nick, nil
}

func (s *Service) SetPrimaryAccount(plat, id string) error {
	return s.store.SetPrimaryAccount(plat, id)
}

func (s *Service) UpdateAccountRemark(id, remark string) error {
	return s.store.UpdateAccountRemark(id, remark)
}

func (s *Service) DeleteAccountByID(id string) error {
	return s.store.DeleteAccountByID(id)
}

func (s *Service) OpenWebLoginWindow(plat string) error {
	var target DriveKindDTO
	for _, d := range baseDriveKinds {
		if d.Key == plat {
			target = d
			break
		}
	}
	if target.WebLoginURL == "" {
		return errors.New("该平台暂不支持内置网页登录")
	}
	sess := mygo.NewSession("yunget-login-" + plat)
	loginWin := mygo.NewWindow(mygo.WindowOptions{
		Title:  target.DisplayName + " — 网页/扫码登录（登录成功后将自动识别保存）",
		URL:    target.WebLoginURL,
		Width:  980,
		Height: 720,
		Page:   mygo.PageOptions{Session: sess},
	})
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		deadline := time.Now().Add(8 * time.Minute)
		for range ticker.C {
			if loginWin.IsDestroyed() || time.Now().After(deadline) {
				return
			}
			cks, err := sess.Cookies.List(mygo.CookieFilter{URL: target.WebLoginURL})
			if err != nil || len(cks) == 0 {
				continue
			}
			var parts []string
			for _, ck := range cks {
				if ck.Name != "" && ck.Value != "" {
					parts = append(parts, ck.Name+"="+ck.Value)
				}
			}
			ckStr := strings.Join(parts, "; ")
			if ckStr == "" {
				continue
			}
			vctx, vcancel := context.WithTimeout(context.Background(), 6*time.Second)
			nick, ok := s.resolver.VerifyLoginCookie(vctx, plat, ckStr)
			vcancel()
			if !ok {
				continue
			}
			if nick == "" {
				nick = target.DisplayName + "账号"
			}
			_ = s.store.SaveAccountEx(plat, nick, "", ckStr, 0, 0, false)
			s.store.AddLog("INFO", "account", fmt.Sprintf("内置浏览器已自动捕获 %s 登录态：%s", target.DisplayName, nick))
			s.mu.Lock()
			win := s.mainWin
			s.mu.Unlock()
			if win != nil {
				_ = evtAccountUpdated.Emit(win, map[string]string{"platform": plat, "nickname": nick})
			}
			loginWin.Close()
			return
		}
	}()
	return nil
}

func (s *Service) OpenWebDriveWindow(id string) error {
	for _, wd := range officialWebDrives {
		if wd.ID == id {
			sess := mygo.NewSession("yunget-webdrive-" + wd.ID)
			mygo.NewWindow(mygo.WindowOptions{
				Title:  wd.DisplayName + " — 官方网页网盘",
				URL:    wd.EntryURL,
				Width:  1160,
				Height: 780,
				Page:   mygo.PageOptions{Session: sess},
			})
			return nil
		}
	}
	return errors.New("未知网页网盘")
}

func (s *Service) OpenCommunityWindow(subPath string) {
	targetURL := community.BaseURL + "/"
	if strings.HasPrefix(subPath, "http://") || strings.HasPrefix(subPath, "https://") {
		targetURL = subPath
	} else if subPath != "" {
		targetURL = strings.TrimRight(community.BaseURL, "/") + "/" + strings.TrimLeft(subPath, "/")
	}
	sess := mygo.NewSession("yunget-community")
	mygo.NewWindow(mygo.WindowOptions{
		Title:  "云取官方社区 — community.yunget.yunl.us.ci",
		URL:    targetURL,
		Width:  1100,
		Height: 780,
		Page:   mygo.PageOptions{Session: sess},
	})
}

func (s *Service) OpenExternalURL(rawURL string) error {
	return platform.OpenURL(rawURL)
}

// Bookmarks & History

func (s *Service) AddBookmark(link, title, plat, pwd, category, homeLabel string, pinned bool) store.Bookmark {
	return s.store.AddBookmark(link, title, plat, pwd, category, homeLabel, pinned)
}

func (s *Service) DeleteBookmark(id string) {
	s.store.DeleteBookmark(id)
}

func (s *Service) ToggleBookmarkPin(id string) {
	s.store.ToggleBookmarkPin(id)
}

func (s *Service) ClearHistory() {
	s.store.ClearHistory()
}

func (s *Service) RemoveHistory(id string) {
	s.store.RemoveHistory(id)
}

// Settings, Sync & Backup

func (s *Service) UpdateSettings(next store.Settings) (store.Settings, error) {
	err := s.store.UpdateSettings(func(st *store.Settings) {
		installID := st.InstallID
		schemaVer := st.SettingsSchemaVer
		*st = next
		if st.InstallID == "" {
			st.InstallID = installID
		}
		if st.SettingsSchemaVer < schemaVer {
			st.SettingsSchemaVer = schemaVer
		}
	})
	if err != nil {
		return s.store.Settings(), err
	}
	cfg := s.store.Settings()
	s.mu.Lock()
	if s.engine != nil {
		_ = s.engine.SetSpeedLimit(uint64(cfg.SpeedLimitMBPerSec * 1024 * 1024))
	}
	if s.analytics != nil {
		s.analytics.SetEnabled(cfg.AnonymousAnalyticsEnabled)
	}
	s.syncRelayLocked(cfg)
	s.mu.Unlock()
	return cfg, nil
}

func (s *Service) ResetProviderCaps() (store.Settings, error) {
	err := s.store.UpdateSettings(func(st *store.Settings) {
		st.ProviderSafeCapEnabled = true
		st.ProviderThreadOverrides = map[string]int{}
	})
	return s.store.Settings(), err
}

func (s *Service) ExportConfigJSON() (string, error) {
	return s.store.ExportConfigJSON()
}

func (s *Service) ImportConfigJSON(raw string) error {
	return s.store.ImportConfigJSON(raw)
}

func (s *Service) UploadWebDAV(webdavURL, user, password string) error {
	return s.store.UploadWebDAV(strings.TrimSpace(webdavURL), strings.TrimSpace(user), password)
}

func (s *Service) RestoreWebDAV(webdavURL, user, password string) error {
	return s.store.RestoreWebDAV(strings.TrimSpace(webdavURL), strings.TrimSpace(user), password)
}

// Plugins & Market

func (s *Service) ListPlugins() []plugin.InstalledRecord {
	if s.pluginRepo == nil {
		return nil
	}
	return s.pluginRepo.ListInstalled()
}

func (s *Service) TogglePlugin(id string, enabled bool) error {
	if s.pluginRepo == nil {
		return errors.New("插件仓库未初始化")
	}
	return s.pluginRepo.SetEnabled(id, enabled)
}

func (s *Service) InstallPluginScript(id, name, version, script string) (plugin.InstalledRecord, error) {
	if s.pluginRepo == nil {
		return plugin.InstalledRecord{}, errors.New("插件仓库未初始化")
	}
	return s.pluginRepo.InstallScript(strings.TrimSpace(id), strings.TrimSpace(name), strings.TrimSpace(version), script, "local", "manual", "community", []string{"log", "time", "crypto"})
}

func (s *Service) UninstallPlugin(id string) {
	if s.pluginRepo != nil {
		s.pluginRepo.Uninstall(id)
	}
}

func (s *Service) RollbackPlugin(id string) (plugin.InstalledRecord, error) {
	if s.pluginRepo == nil {
		return plugin.InstalledRecord{}, errors.New("插件仓库未初始化")
	}
	return s.pluginRepo.Rollback(id)
}

func (s *Service) AddPluginSource(name, indexURL, mirror string) error {
	if s.pluginRepo == nil {
		return errors.New("插件仓库未初始化")
	}
	return s.pluginRepo.AddSource(strings.TrimSpace(name), strings.TrimSpace(indexURL), strings.TrimSpace(mirror))
}

func (s *Service) RemovePluginSource(id string) {
	if s.pluginRepo != nil {
		s.pluginRepo.RemoveSource(id)
	}
}

func (s *Service) FetchPluginMarket(sourceID string) (*plugin.MarketIndex, error) {
	if s.pluginRepo == nil {
		return nil, errors.New("插件仓库未初始化")
	}
	cfg := s.store.Settings()
	for _, src := range s.pluginRepo.ListSources() {
		if src.ID == sourceID {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			idx, _, err := s.pluginRepo.FetchSourceIndex(ctx, src, cfg.GitHubMirrorPrefix)
			return idx, err
		}
	}
	return nil, errors.New("未找到插件源")
}

// Announcements, Logs & Updates

func (s *Service) FetchAnnouncements() ([]community.Announcement, error) {
	cfg := s.store.Settings()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cachePath := filepath.Join(s.store.DataDir(), "announcements_cache.json")
	items, _, err := community.FetchAnnouncements(ctx, cfg.GitHubMirrorPrefix, cachePath)
	return items, err
}

func (s *Service) MarkAnnouncementRead(id string) {
	s.store.MarkAnnouncementRead(id)
}

func (s *Service) GetLogs() []store.LogEntry {
	return s.store.Logs()
}

func (s *Service) ClearLogs() {
	s.store.ClearLogs()
}

func (s *Service) ExportLogsToClipboard() int {
	logs := s.store.Logs()
	var sb strings.Builder
	for _, l := range logs {
		sb.WriteString(fmt.Sprintf("[%s] %s/%s: %s\n", l.Time, l.Level, l.Category, l.Message))
	}
	mygo.Clipboard.WriteText(sb.String())
	return len(logs)
}

func (s *Service) CheckUpdate() (*UpdateInfoDTO, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/jiayuxuan123/YunGet/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "YunGet-Desktop/"+AppVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, err
	}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	return &UpdateInfoDTO{
		CurrentVersion: AppVersion,
		LatestVersion:  latest,
		HasUpdate:      latest != "" && latest != AppVersion,
		ReleaseURL:     rel.HTMLURL,
		Notes:          rel.Body,
	}, nil
}

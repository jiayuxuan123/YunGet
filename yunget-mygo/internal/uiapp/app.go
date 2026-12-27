package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/command"
	mobile "github.com/jiayuxuan123/yunget-mygo/internal/mygomobile"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/analytics"
	"github.com/jiayuxuan123/yunget-mygo/internal/cdp"
	"github.com/jiayuxuan123/yunget-mygo/internal/community"
	"github.com/jiayuxuan123/yunget-mygo/internal/diagnostics"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/relay"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
	"github.com/jiayuxuan123/yunget-mygo/internal/updater"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

const (
	TabResolve  = 0
	TabDrive    = 1
	TabDownload = 2
	TabSettings = 3
)

const (
	DlFilterAll    = 0
	DlFilterActive = 1
	DlFilterDone   = 2
	DlFilterIssues = 3
)

type DriveKind struct {
	Key                   string
	DisplayName           string
	CredentialLabel       string
	CredentialHint        string
	SupportsPersonalDrive bool
	SupportsPasswordLogin bool
	IsVideoPlatform       bool
	WebLoginURL           string
}

var AllDriveKinds = []DriveKind{
	{Key: "quark", DisplayName: "夸克网盘", CredentialLabel: "Cookie", CredentialHint: "从 pan.quark.cn 请求头复制完整 Cookie", SupportsPersonalDrive: true, WebLoginURL: "https://pan.quark.cn"},
	{Key: "baidu", DisplayName: "百度网盘", CredentialLabel: "Cookie", CredentialHint: "从 pan.baidu.com 复制含 BDUSS / STOKEN 的 Cookie（默认安全并发 4）", SupportsPersonalDrive: true, WebLoginURL: "https://pan.baidu.com"},
	{Key: "uc", DisplayName: "UC 网盘", CredentialLabel: "Cookie", CredentialHint: "从 drive.uc.cn 请求头复制完整 Cookie", SupportsPersonalDrive: true, WebLoginURL: "https://drive.uc.cn"},
	{Key: "xunlei", DisplayName: "迅雷云盘", CredentialLabel: "网页凭据 JSON / AccessToken", CredentialHint: "支持网页登录、短信登录或粘贴 pan.xunlei.com localStorage 凭据 / access_token", SupportsPersonalDrive: true, SupportsPasswordLogin: false, WebLoginURL: "https://pan.xunlei.com"},
	{Key: "c139", DisplayName: "移动云盘", CredentialLabel: "Cookie", CredentialHint: "从 yun.139.com 复制登录后的完整 Cookie", SupportsPersonalDrive: true, WebLoginURL: "https://yun.139.com"},
	{Key: "pan123", DisplayName: "123 云盘", CredentialLabel: "Bearer Token", CredentialHint: "支持账号密码登录或粘贴 authorization Token", SupportsPersonalDrive: true, SupportsPasswordLogin: true, WebLoginURL: "https://yun.123pan.cn/"},
	{Key: "pan115", DisplayName: "115 网盘", CredentialLabel: "Cookie", CredentialHint: "从 115.com 复制含 UID / CID / SEID 的 Cookie", SupportsPersonalDrive: true, WebLoginURL: "https://115.com"},
	{Key: "ilanzou", DisplayName: "蓝奏优享", CredentialLabel: "appToken", CredentialHint: "支持账号密码登录或粘贴 appToken", SupportsPersonalDrive: true, SupportsPasswordLogin: true, WebLoginURL: "https://www.ilanzou.com"},
	{Key: "guangya", DisplayName: "光鸭网盘", CredentialLabel: "AccessToken", CredentialHint: "支持账号密码/短信直登或粘贴 AccessToken", SupportsPersonalDrive: true, SupportsPasswordLogin: true, WebLoginURL: "https://www.guangyapan.com"},
	{Key: "lanzou", DisplayName: "蓝奏云", CredentialLabel: "Cookie", CredentialHint: "支持网页登录或粘贴含 phpdisk_info 的 Cookie", SupportsPersonalDrive: true, SupportsPasswordLogin: false, WebLoginURL: "https://pc.woozooo.com/account.php?action=login"},
	{Key: "feijipan", DisplayName: "小飞机网盘", CredentialLabel: "Token", CredentialHint: "支持账号密码直登或粘贴 Token JSON", SupportsPersonalDrive: true, SupportsPasswordLogin: true, WebLoginURL: "https://www.feijipan.com"},
	{Key: "aliyun", DisplayName: "阿里云盘", CredentialLabel: "RefreshToken / Token JSON", CredentialHint: "从 alipan.com 复制 localStorage.token 或 refresh_token，原生目录直连高速下载", SupportsPersonalDrive: true, WebLoginURL: "https://www.alipan.com/drive"},
	{Key: "tianyi", DisplayName: "天翼云盘", CredentialLabel: "Cookie", CredentialHint: "从 cloud.189.cn 复制登录后 Cookie，原生目录直连高速下载", SupportsPersonalDrive: true, WebLoginURL: "https://cloud.189.cn/web/login.html"},
	{Key: "pikpak", DisplayName: "PikPak", CredentialLabel: "AccessToken / Credentials JSON", CredentialHint: "从 mypikpak.com 复制 credentials JSON 或 access_token", SupportsPersonalDrive: true, WebLoginURL: "https://mypikpak.com/drive/all"},
	{Key: "weiyun", DisplayName: "腾讯微云", CredentialLabel: "Cookie", CredentialHint: "从 weiyun.com 复制含 wyctoken / skey / 微信态 Cookie", SupportsPersonalDrive: true, WebLoginURL: "https://www.weiyun.com/disk"},
	{Key: "wopan", DisplayName: "联通沃盘", CredentialLabel: "AccessToken", CredentialHint: "从沃盘登录页获取含 accessToken / refreshToken 凭据", SupportsPersonalDrive: true, WebLoginURL: "https://panservice.mail.wo.cn/h5/wocloud_ai/login"},
	{Key: "ctfile", DisplayName: "城通网盘", CredentialLabel: "Cookie / Session", CredentialHint: "从 my.ctfile.com 复制登录后 Cookie（含 ctfile_session 或 pubcookie）", SupportsPersonalDrive: true, WebLoginURL: "https://my.ctfile.com/login"},
	{Key: "douyin", DisplayName: "抖音", CredentialLabel: "Cookie", CredentialHint: "可选：从 douyin.com 复制含 ttwid / sessionid 的 Cookie，减少风控与解锁登录可见作品", IsVideoPlatform: true, WebLoginURL: "https://www.douyin.com"},
	{Key: "bilibili", DisplayName: "哔哩哔哩", CredentialLabel: "Cookie", CredentialHint: "从 bilibili.com 复制含 SESSDATA 的 Cookie 解锁高清视频解析", IsVideoPlatform: true, WebLoginURL: "https://www.bilibili.com"},
	{Key: "xhs", DisplayName: "小红书", CredentialLabel: "Cookie", CredentialHint: "从 xiaohongshu.com 复制含 web_session 的 Cookie 用于图文/视频解析", IsVideoPlatform: true, WebLoginURL: "https://www.xiaohongshu.com"},
	{Key: "pixiv", DisplayName: "Pixiv", CredentialLabel: "Cookie", CredentialHint: "从 pixiv.net 复制含 PHPSESSID 的 Cookie 解析全量作品", IsVideoPlatform: true, WebLoginURL: "https://www.pixiv.net"},
	{Key: "kuaishou", DisplayName: "快手", CredentialLabel: "Cookie", CredentialHint: "可选：从 kuaishou.com 复制登录后 Cookie，提高受限作品解析成功率", IsVideoPlatform: true, WebLoginURL: "https://www.kuaishou.com"},
	{Key: "weibo", DisplayName: "微博", CredentialLabel: "Cookie", CredentialHint: "可选：从 m.weibo.cn / weibo.com 复制含 SUB 的 Cookie，应对风控与登录可见微博", IsVideoPlatform: true, WebLoginURL: "https://m.weibo.cn"},
	{Key: "acfun", DisplayName: "AcFun", CredentialLabel: "Cookie", CredentialHint: "可选：从 acfun.cn 复制登录后 Cookie，解锁受限稿件", IsVideoPlatform: true, WebLoginURL: "https://www.acfun.cn"},
	{Key: "github", DisplayName: "GitHub", CredentialLabel: "Personal Access Token", CredentialHint: "可选：填写 ghp_... / github_pat_... 提升 API 限额到 5000 次/小时", WebLoginURL: "https://github.com/settings/tokens"},
}

type WebDriveMeta struct {
	ID          string
	DisplayName string
	EntryURL    string
}

var OfficialWebDrives = []WebDriveMeta{
	{ID: "ctfile", DisplayName: "城通网盘", EntryURL: "https://www.ctfile.com"},
	{ID: "aliyun", DisplayName: "阿里云盘", EntryURL: "https://www.alipan.com"},
	{ID: "tianyi", DisplayName: "天翼云盘", EntryURL: "https://cloud.189.cn"},
	{ID: "weiyun", DisplayName: "腾讯微云", EntryURL: "https://www.weiyun.com/disk"},
	{ID: "wopan", DisplayName: "联通沃盘", EntryURL: "https://pan.wo.cn"},
	{ID: "pikpak", DisplayName: "PikPak", EntryURL: "https://mypikpak.com"},
}

func FindDriveKind(key string) DriveKind {
	for _, k := range AllDriveKinds {
		if k.Key == key {
			return k
		}
	}
	return AllDriveKinds[0]
}

const sampleMoeJSPlugin = `plugin.defineMeta({
  id: "parser.custom.demo",
  name: "示例直链解析器",
  version: "1.0.0"
});
plugin.requires({ permissions: ["crypto", "log", "time"], abiMajor: 1 });

plugin.registerParser({
  priority: 300,
  parse(payload) {
    if (!payload.input.startsWith("custom://")) return null;
    const raw = payload.input.slice("custom://".length);
    const sig = host.crypto.sha256(raw).slice(0, 8);
    host.log.info("插件解析命中：" + raw + " sig=" + sig);
    return {
      url: "https://" + raw,
      fileName: "item_" + sig + ".bin",
      platform: "direct"
    };
  }
});`

type App struct {
	mu          sync.Mutex
	store       *store.Store
	engine      turbodl.Engine
	resolver    *parser.Resolver
	plugins     *plugin.Manager
	pluginRepo  *plugin.Repository
	analytics   *analytics.Client
	blackbox    *diagnostics.FlightRecorder
	quotaGate   *diagnostics.BlackboxQuotaGate
	taskWatcher *diagnostics.TaskAnomalyDetector
	relaySrv    *relay.Server
	win         *mygo.Window

	// mygo 1.0 原生能力状态（细粒度信号控制器、原生命令面板、原生堆叠 Toast 与 DWM 主题源去重）
	viewCtrl            *ui.ViewController
	cmdPaletteState     *command.State
	nativeToastMounted  bool
	lastNativeThemeMode store.ThemeMode
	themeWatchOff       func()

	currentTab       int
	toastText        string
	toastUntil       time.Time
	mobileStack      []string
	mobileRouter     *ui.Router
	mobileShowPwd    bool
	onboardingStep   int
	exportLinkItem   *parser.ResolvedItem
	pcPushEndpointIn string
	pcPushTokenIn    string
	pcPushBusy       bool
	communityTab     int // 0=应用内社区网页, 1=帖子直览
	communityWebView *mygo.WebView
	authBackupInput  string
	authBackupStatus string
	editRemarkAccID  string
	editRemarkInput  string
	supportTab       int // 0=微信赞赏, 1=支付宝赞赏
	enginePane       int // 0=内置实现, 1=Gopeed 内核

	// Clipboard banner
	clipboardCandidate string
	lastClipboardSeen  string

	// Resolve tab state
	rawInput       string
	passcode       string
	resolveBusy    bool
	resolveNotice  string
	resolveErr     string
	resolvedItems  []parser.ResolvedItem
	resolveCrumbs  []resolveCrumb
	resolveSort    FileSortOption
	resolvedSource string
	resolveFilter  string
	selectedResIDs map[string]bool
	historyTab     int // 0=最近解析, 1=收藏夹

	// Drive tab state
	selectedDrive    string
	selectedWebDrive string
	driveSearch      string
	driveFileSearch  string
	driveSort        FileSortOption
	driveBusy        bool
	driveErr         string
	driveFiles       []parser.ResolvedItem
	driveSelectedIDs map[string]bool
	driveBreadcrumbs []driveCrumb
	showNewFolder    bool
	newFolderInput   string
	showUploadBar    bool
	uploadPathInput  string
	showMoveBar      bool
	moveTargetInput  string
	renameItemID     string
	renameInput      string

	// CDP auto web login, password login & SMS login state
	cdpBusy         bool
	cdpStatus       string
	accUserInput    string
	accPassInput    string
	accPwdBusy      bool
	accSmsPhone     string
	accSmsCode      string
	accSmsBusy      bool
	accSmsHint      string
	accSmsChallenge *parser.SmsChallenge
	tray            *mygo.Tray

	// Downloads tab state
	tasks                    []store.DownloadRecord
	taskIndexByEngineID      map[uint64]int
	taskProgressDirty        bool
	nextTaskProgressSave     time.Time
	speedHistory             map[string][]uint64
	pendingForget            map[uint64]*pendingForgetEntry
	pendingDeleteLocal       map[string]string
	dlFilter                 int
	dlSearch                 string
	desktopQueueTools        bool
	desktopTaskTools         string
	desktopSources           bool
	desktopSettingsFilter    string
	prevActive               int
	lastBadgeCount           int
	keepRunningOff           func()
	hadCompletionSinceActive bool
	diagExportBusy           bool
	stopCh                   chan struct{}
	stopOnce                 sync.Once
	taskSaveCh               chan []store.DownloadRecord
	taskSaveDone             chan struct{}

	// Settings input buffers
	speedLimitInput    string
	proxyInput         string
	dohInput           string
	mirrorInput        string
	sftpUserInput      string
	sftpPassInput      string
	sftpKnownInput     string
	sftpPubInput       string
	sftpPrivInput      string
	relayPortInput     string
	dlDirInput           string
	customUAInput        string
	customYunUIJSONInput    string
	showThemeStudio         bool
	themeStudio             *themeStudioState
	seasonalPreviewOverride string
	seasonalOptOut          bool
	showEngineAdvanced      bool

	// moejs plugin editor
	pluginIDInput     string
	pluginScriptInput string
	pluginTestInput   string
	pluginTestOutput  string

	// Modal dialogs
	showProviderConcurrency bool
	accountDialogKey        string
	accMode                 int // 0=手动凭证, 1=网页登录, 2=账号密码
	accCredInput            string
	accNickInput            string
	accRemarkInput          string
	accAddAsNew             bool
	accErr                  string

	showNewDownload bool
	newDlURL        string
	newDlName       string
	newDlSHA        string

	showCommandPalette bool
	cmdQuery           string

	showLogViewer bool
	logFilter     string

	showWebDAV         bool
	webdavURLIn        string
	webdavUserIn       string
	webdavPassIn       string
	webdavStatus       string
	webdavBusy         bool
	autoRefreshed      map[string]int
	autoStallRecovered map[string]int
	rangeFallbackUsed  map[string]bool
	driveAutoInit      bool

	detailTaskID      string
	removeTaskID      string
	removeDeleteLocal bool
	replaceLinkTaskID string
	replaceLinkInput  string
	showDiagPreview   bool
	diagPreviewText   string
	reloginAccountID  string
	errorDedupe       map[string]*errorDedupeEntry

	// Embedded WebView login, 6 official web drives & in-app image preview
	webLoginKind            string
	webLoginHint            string
	webLoginSession         *mygo.Session
	webLoginView            *mygo.WebView
	webLoginCancel          func()
	webDriveViews           map[string]*mygo.WebView
	webViewInitCooldown     map[string]time.Time
	suppressFreezeThisFrame bool
	previewItem             *parser.ResolvedItem
	previewImg              ui.ImageSource
	previewBusy             bool
	previewErr              string

	shutdownScheduled    bool
	quitting             bool
	checkingUpdate       bool
	manualCheckPending   bool
	updateStatus         string
	showUpdateDialog     bool
	updateResult         *updater.CheckResult
	updateDownloading    bool
	updateProgress       updater.DownloadProgress
	updateDownloadErr    string
	updateDownloadedPath string
	updateCancel         context.CancelFunc

	// 服务端版本策略执行器（仅内存态，不持久化锁死）
	versionPolicy           updater.VersionPolicyVerdict
	versionPolicyBaseURL    string
	versionPolicyCheckedAt  time.Time
	versionPolicyChecking   bool
	versionPolicyDismissed  string
	policyAutoUpdatePending bool

	// Phase 2 modals: bookmarks / announcements / community / plugin market
	showBookmarks      bool
	bmCategoryFilter   string
	bmLinkInput        string
	bmTitleInput       string
	bmPwdInput         string
	bmPinNew           bool
	showAnnouncements  bool
	showWhatsNew       bool
	showSupport        bool
	openSource         *openSourceState
	migrationReport    *store.SelfCheckReport
	migrationStatus    string
	migrationSnapPath  string
	announceBusy       bool
	announceErr        string
	announceSource     string
	announcements      []community.Announcement
	showCommunity      bool
	communityBusy      bool
	communityErr       string
	communityPosts     []community.Post
	showPluginMarket   bool
	marketBusy         bool
	marketStatus       string
	marketSrcNameInput string
	marketSrcURLInput  string
	marketIndexes      map[string]*plugin.MarketIndex

	// 零轮询剪贴板与系统栏状态去重 + 移动端新增交互状态
	lastClipCheckAt       time.Time
	clipWatchOff          func()
	lastBarStyle          mygo.BarStyle
	communityURL          string
	communityFromAnnounce bool
	communityUnread       int
	showDevMenu           bool
	devDiagURLInput       string
	devDiagStatus         string
	devDiagResult         string
	dlMoreMenuOpen        bool
	dlPageState           mobile.PageState
	dlDeleteTargetID      string
	dlDeleteAllOpen       bool
	dlDeleteLocalFiles    bool
	dlCollapsedFolders    map[string]bool
	driveActionSheetKey   string
	colorPickerOpen       bool
	colorPickerHexIn      string
	dynamicColorsCache    map[string]string
	dynamicColorsFetched  bool

	// Wave 5B: 多选批量操作、哈希校验、快捷限速、定时队列与自动化
	dlMultiSelect        bool
	dlSelectedIDs        map[string]bool
	showBatchDeleteModal bool
	batchDeleteLocal     bool

	hashVerifyTaskID   string
	hashVerifyPath     string
	hashVerifyName     string
	hashVerifyBusy     bool
	hashVerifyErr      string
	hashVerifyMD5      string
	hashVerifySHA1     string
	hashVerifySHA256   string
	hashVerifyExpected string
	hashVerifySeq      uint64

	// 下载前后重命名与大文件半成品差量修补（GitHub #19）
	dlRenameTaskID      string
	dlRenameResolveItem *parser.ResolvedItem
	dlRenameInput       string
	dlRenameErr         string

	showPartialRepair bool
	repairTaskID      string
	repairLocalPath   string
	repairURL         string
	repairHeaders     map[string]string
	repairBusy        bool
	repairProgress    turbodl.RepairProgress
	repairErr         string
	repairSummary     string
	repairCancel      context.CancelFunc

	showWave5Automation bool
	preThrottleLimitMB  float64
	lastScheduleStart   string
	lastScheduleEnd     string
	extractedZipIDs     map[string]bool
	taskSpeedLimits     map[string]uint64
	lastTaskbarState    platform.TaskbarState
	lastTaskbarDone     uint64
	lastTaskbarTotal    uint64
}

type pendingForgetEntry struct {
	RecordID    string
	SavePath    string
	CreatedAt   time.Time
	NextRetryAt time.Time
	Attempts    int
}

func NewApp() *App {
	st, err := store.Open("")
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	cfg := st.Settings()
	eng, _ := turbodl.Open(turbodl.EngineOptions{
		CheckpointDir:         filepath.Join(st.DataDir(), "checkpoints"),
		MaxActiveTasks:        uint32(cfg.MaxConcurrentTasks),
		MaxTotalConnections:   policy.MaxDownloadThreads,
		BufferBudgetBytes:     64 << 20,
		GlobalSpeedLimitBytes: uint64(cfg.SpeedLimitMBPerSec * 1024 * 1024),
	})
	pm := plugin.NewManager()
	_, _ = pm.LoadScript("parser.custom.demo", "builtin:demo", sampleMoeJSPlugin)
	prepo, _ := plugin.OpenRepository(st.DataDir(), pm)
	anCl := analytics.NewClient(cfg.InstallID, version.Current, cfg.AnonymousAnalyticsEnabled)
	if cfg.AnonymousAnalyticsEnabled {
		anCl.Track("app_open", nil)
	}
	blackbox := diagnostics.NewFlightRecorder(diagnostics.DefaultRecorderCapacity)
	diagnostics.SetDefaultFlightRecorder(blackbox)
	quotaGate := diagnostics.NewBlackboxQuotaGate()
	taskWatcher := diagnostics.NewTaskAnomalyDetector()

	speedText := ""
	if cfg.SpeedLimitMBPerSec > 0 {
		speedText = fmt.Sprintf("%.1f", cfg.SpeedLimitMBPerSec)
	}

	// 启动清理：上一进程残留的活跃态任务重置为已暂停且 EngineTaskID=0，防止旧进程句柄导致按钮僵死无法续传
	loadedTasks := st.Tasks()
	tasksSanitized := false
	for i := range loadedTasks {
		loadedTasks[i].EngineTaskID = 0
		loadedTasks[i].SpeedBytesSec = 0
		loadedTasks[i].ActiveConns = 0
		switch loadedTasks[i].State {
		case turbodl.StateQueued, turbodl.StateProbing, turbodl.StateTransferring, turbodl.StatePausing, turbodl.StateVerifying:
			loadedTasks[i].State = turbodl.StatePaused
			tasksSanitized = true
		}
	}
	if tasksSanitized {
		_ = st.SaveTasks(loadedTasks)
	}

	a := &App{
		store:              st,
		engine:             eng,
		resolver:           parser.NewResolver(),
		plugins:            pm,
		pluginRepo:         prepo,
		analytics:          anCl,
		blackbox:           blackbox,
		quotaGate:          quotaGate,
		taskWatcher:        taskWatcher,
		mobileRouter:       ui.NewRouter("/"),
		selectedResIDs:     map[string]bool{},
		selectedDrive:      "quark",
		driveSelectedIDs:   map[string]bool{},
		marketIndexes:      map[string]*plugin.MarketIndex{},
		tasks:              loadedTasks,
		desktopSettingsFilter: "下载与引擎",
		speedHistory:          map[string][]uint64{},
		pendingForget:      map[uint64]*pendingForgetEntry{},
		pendingDeleteLocal: map[string]string{},
		autoRefreshed:      map[string]int{},
		autoStallRecovered: map[string]int{},
		rangeFallbackUsed:  map[string]bool{},
		dlSelectedIDs:      map[string]bool{},
		extractedZipIDs:    map[string]bool{},
		stopCh:             make(chan struct{}),
		taskSaveCh:         make(chan []store.DownloadRecord, 1),
		taskSaveDone:       make(chan struct{}),
		speedLimitInput:    speedText,
		proxyInput:         cfg.ProxyURL,
		dohInput:           cfg.DoHURL,
		mirrorInput:        cfg.GitHubMirrorPrefix,
		sftpUserInput:      cfg.SFTPUsername,
		sftpPassInput:      cfg.SFTPPassword,
		sftpKnownInput:     cfg.SFTPKnownHosts,
		sftpPubInput:       cfg.SFTPPublicKey,
		sftpPrivInput:      cfg.SFTPPrivateKey,
		relayPortInput:     fmt.Sprintf("%d", cfg.RelayPort),
		dlDirInput:         cfg.DownloadDir,
		customUAInput:      cfg.CustomUserAgent,
		webdavURLIn:        cfg.WebDAVURL,
		webdavUserIn:       cfg.WebDAVUser,
		pluginIDInput:      "parser.custom.demo",
		pluginScriptInput:  sampleMoeJSPlugin,
		pluginTestInput:    "custom://example.com/demo.bin",
		versionPolicy: updater.VersionPolicyVerdict{
			Status:            updater.PolicyStatusOK,
			AllowBackupExport: true,
			TTLSeconds:        1800,
		},
	}

	if cfg.WebDAVPasswordEnc != "" {
		if dec, derr := st.Decrypt(cfg.WebDAVPasswordEnc, "webdav:password"); derr == nil {
			a.webdavPassIn = dec
		}
	}
	if cfg.WebDAVBackupPassEnc != "" {
		if dec, derr := st.Decrypt(cfg.WebDAVBackupPassEnc, "webdav:backup_pass"); derr == nil {
			a.webdavExtra().encPass = dec
		}
	}
	if a.resolver != nil && a.resolver.Client != nil {
		a.resolver.Client.Transport = a.wrapHTTPTransport(a.resolver.Client.Transport)
	}
	if runtime.GOOS == "windows" {
		a.resolver.BrowserExtractor = cdp.ExtractPageHTML
	}
	st.AddLog("INFO", "engine", fmt.Sprintf("下载引擎已就绪：%s (native=%v)", eng.BackendName(), eng.NativeLoaded()))
	a.syncRelayServer(cfg)

	if runtime.GOOS == "windows" {
		go func() {
			select {
			case <-a.stopCh:
				return
			case <-time.After(1200 * time.Millisecond):
			}
			a.mu.Lock()
			a.checkVersionPolicyLocked(false)
			a.mu.Unlock()
		}()
	}
	if runtime.GOOS == "windows" && cfg.LastSeenWhatsNewVersion != version.Current && os.Getenv("YUNGET_DESKTOP_PREVIEWS") == "" {
		a.showWhatsNew = true
	}
	if runtime.GOOS == "windows" && cfg.AutoCheckUpdate && store.ShouldAutoCheckUpdate(cfg, time.Now()) {
		_ = st.UpdateSettings(func(s *store.Settings) {
			s.LastUpdateCheckUnix = time.Now().Unix()
		})
		go func() {
			select {
			case <-a.stopCh:
				return
			case <-time.After(3 * time.Second):
			}
			a.mu.Lock()
			a.checkUpdateInternalLocked(false)
			a.mu.Unlock()
		}()
	}

	go a.taskSaveLoop()
	go a.pollLoop()
	if runtime.GOOS == "windows" && os.Getenv("YUNGET_DESKTOP_PREVIEWS") == "" {
		go func() {
			select {
			case <-a.stopCh:
				return
			case <-time.After(6 * time.Second):
			}
			if removed, bytes := updater.PruneStaleUpdateCache(3 * 24 * time.Hour); removed > 0 {
				a.store.AddLog("INFO", "updater", fmt.Sprintf("已清理 %d 项过期更新缓存，释放 %s", removed, FormatBytes(bytes)))
			}
		}()
	}
	return a
}

type resolveCrumb struct {
	Name      string
	PrevItems []parser.ResolvedItem
}

func (a *App) taskSaveLoop() {
	defer close(a.taskSaveDone)
	var pending []store.DownloadRecord
	var timer *time.Timer
	var timerC <-chan time.Time
	flush := func() {
		if pending == nil {
			return
		}
		if err := a.store.SaveTasks(pending); err != nil {
			a.store.AddLog("WARN", "download", "保存下载任务状态失败："+err.Error())
		}
		pending = nil
	}
	for {
		select {
		case snap := <-a.taskSaveCh:
			pending = snap
			if timer == nil {
				timer = time.NewTimer(300 * time.Millisecond)
				timerC = timer.C
			}
		case <-timerC:
			timer = nil
			timerC = nil
			flush()
		case <-a.stopCh:
			if timer != nil {
				timer.Stop()
			}
			select {
			case snap := <-a.taskSaveCh:
				pending = snap
			default:
			}
			flush()
			return
		}
	}
}

// saveTasksAsyncLocked 在持锁状态下拷贝任务快照并异步落盘，避免磁盘 I/O 阻塞 a.mu 引发 UI 卡顿。
func (a *App) saveTasksAsyncLocked() {
	if a.store == nil {
		return
	}
	snap := make([]store.DownloadRecord, len(a.tasks))
	copy(snap, a.tasks)
	if a.taskSaveCh == nil {
		_ = a.store.SaveTasks(snap)
		return
	}
	select {
	case <-a.taskSaveCh:
	default:
	}
	a.taskSaveCh <- snap
}

func (a *App) syncRelayServer(cfg store.Settings) {
	if a.relaySrv != nil {
		a.relaySrv.Stop()
		a.relaySrv = nil
	}
	if !cfg.RelayEnabled || runtime.GOOS != "windows" {
		return
	}
	a.relaySrv = relay.NewServerWithLAN(cfg.RelayPort, cfg.RelayAllowLan, cfg.RelayToken, func(in relay.IncomingLink) {
		a.mu.Lock()
		srcTitle := "浏览器扩展"
		if strings.Contains(strings.ToLower(in.Source), "android") || strings.Contains(strings.ToLower(in.Source), "mobile") {
			srcTitle = "手机端云取"
		}
		isDirectDownload := strings.EqualFold(strings.TrimSpace(in.Mode), "download") && strings.TrimSpace(in.URL) != ""
		if isDirectDownload {
			name := strings.TrimSpace(in.FileName)
			if name == "" {
				name = strings.TrimSpace(in.Title)
			}
			a.currentTab = TabDownload
			a.enqueueItemWithSHALocked(parser.ResolvedItem{
				Name:     name,
				URL:      strings.TrimSpace(in.URL),
				Platform: "direct",
				Headers:  in.Headers,
			}, "")
			a.setToastLocked("已接收来自" + srcTitle + "的直链并加入下载队列")
			a.mu.Unlock()
			a.store.AddLog("INFO", "relay", "收到推送直链并入队："+in.URL)
		} else {
			a.rawInput = in.URL
			if strings.TrimSpace(in.Passcode) != "" {
				a.passcode = strings.TrimSpace(in.Passcode)
			}
			a.currentTab = TabResolve
			a.setToastLocked("已接收来自" + srcTitle + "的链接，正在解析…")
			a.mu.Unlock()
			a.store.AddLog("INFO", "relay", "收到推送链接："+in.URL)
			a.startResolve(in.URL)
		}
		if a.win != nil {
			a.win.Show()
			a.win.Focus()
		}
		a.invalidate()
	})
	if err := a.relaySrv.Start(); err != nil {
		a.store.AddLog("ERROR", "relay", fmt.Sprintf("中继服务启动失败（端口 %d）：%v", cfg.RelayPort, err))
		a.notify(fmt.Sprintf("扩展/手机推送监听端口 %d 启动失败：%v", cfg.RelayPort, err))
	}
}

func (a *App) invalidate() {
	if a.viewCtrl != nil {
		a.viewCtrl.Invalidate()
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) setToastLocked(msg string) {
	a.toastText = msg
	a.toastUntil = time.Now().Add(4 * time.Second)
	a.pushNativeToastSafe(msg, "", "", "", nil)
}

func (a *App) notify(msg string) {
	a.mu.Lock()
	a.setToastLocked(msg)
	a.mu.Unlock()
	a.invalidate()
}

func (a *App) stopPollLoop() {
	a.stopOnce.Do(func() {
		if a.stopCh != nil {
			close(a.stopCh)
		}
	})
	if a.taskSaveDone != nil {
		<-a.taskSaveDone
	}
}

func isTerminalState(st uint32) bool {
	return st == turbodl.StateCompleted || st == turbodl.StateFailed || st == turbodl.StateCancelled
}

func removeLocalFileWithRetry(path string) {
	if path == "" {
		return
	}
	err := os.Remove(path)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return
	}
	go func(p string) {
		for i := 0; i < 6; i++ {
			time.Sleep(120 * time.Millisecond)
			if rerr := os.Remove(p); rerr == nil || errors.Is(rerr, os.ErrNotExist) {
				return
			}
		}
	}(path)
}

func (a *App) pollLoop() {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	lastBytes := map[uint64]uint64{}
	stallSince := map[string]time.Time{}
	stallBytes := map[string]uint64{}
	lastTick := time.Now()
	var lastFGUpdate time.Time
	var lastScheduleCheck time.Time
	var lastWatchdogCheck time.Time
	var fgNotif *mygo.Notification
	for {
		var now time.Time
		select {
		case <-a.stopCh:
			return
		case now = <-ticker.C:
		}
		if a.engine == nil {
			continue
		}
		events, _ := a.engine.Poll(64)
		dt := now.Sub(lastTick).Seconds()
		if dt < 0.05 {
			dt = 0.4
		}
		lastTick = now

		a.mu.Lock()
		select {
		case <-a.stopCh:
			a.mu.Unlock()
			return
		default:
		}
		changed := false
		saveTasksNow := false
		// 合并同一轮 Poll 中同一 TaskID 的多次进度事件，取最新快照再算速率，避免速度剧烈抖动/归零
		latestByTask := map[uint64]turbodl.Snapshot{}
		taskOrder := make([]uint64, 0, len(events))
		for _, ev := range events {
			if _, seen := latestByTask[ev.Snapshot.TaskID]; !seen {
				taskOrder = append(taskOrder, ev.Snapshot.TaskID)
			}
			latestByTask[ev.Snapshot.TaskID] = ev.Snapshot
		}
		var autoRefreshIdx []int
		var rangeFallbackIdx []int
		for _, tid := range taskOrder {
			snap := latestByTask[tid]
			if pf, pending := a.pendingForget[tid]; pending && isTerminalState(snap.State) {
				if err := a.engine.Forget(tid); err == nil {
					delete(a.pendingForget, tid)
					delete(lastBytes, tid)
					if delPath, ok := a.pendingDeleteLocal[pf.RecordID]; ok {
						delete(a.pendingDeleteLocal, pf.RecordID)
						removeLocalFileWithRetry(delPath)
					}
				}
			}
			if i, ok := a.findTaskByEngineIDLocked(tid); ok {
				prev, seen := lastBytes[tid]
				var spd uint64
				if seen && snap.DownloadedBytes >= prev && snap.State == turbodl.StateTransferring {
					spd = uint64(float64(snap.DownloadedBytes-prev) / dt)
				}
				lastBytes[tid] = snap.DownloadedBytes
				a.tasks[i].SpeedBytesSec = spd
				a.tasks[i].Downloaded = snap.DownloadedBytes
				if snap.DurableBytes > a.tasks[i].DurableBytes {
					a.tasks[i].DurableBytes = snap.DurableBytes
				}
				a.tasks[i].ActiveConns = snap.ActiveRequests
				if snap.TotalBytes > 0 {
					a.tasks[i].TotalBytes = snap.TotalBytes
				}
				prevState := a.tasks[i].State
				a.tasks[i].State = snap.State
				saveTasksNow = saveTasksNow || prevState != snap.State
				if snap.State == turbodl.StateTransferring || snap.State == turbodl.StateCompleted {
					a.tasks[i].ErrorMessage = ""
					a.tasks[i].FailureHTTP = 0
					a.tasks[i].RetryAfterUnix = 0
				} else if snap.Message != "" {
					a.tasks[i].ErrorMessage = snap.Message
				}
				if prevState != turbodl.StateFailed && snap.State == turbodl.StateFailed {
					a.tasks[i].FailureHTTP = int(snap.HTTPStatus)
					switch prevState {
					case turbodl.StateQueued, turbodl.StateProbing:
						a.tasks[i].FailureStage = "probe"
					case turbodl.StateVerifying:
						a.tasks[i].FailureStage = "verify"
					default:
						a.tasks[i].FailureStage = "transfer"
					}
					if wait := ParseRetryAfter(snap.Message, now); wait > 0 {
						a.tasks[i].RetryAfterUnix = now.Add(wait).Unix()
					}
					info := ClassifyTaskFailure(a.tasks[i], now)
					dedupeKey := fmt.Sprintf("%s|%s|%d", a.tasks[i].ID, info.Category, a.tasks[i].FailureHTTP)
					a.dedupeErrorLogLocked(dedupeKey, "download", fmt.Sprintf("任务失败 [%s/%s] %s", info.Label, info.StageLabel, SanitizedFailureReason(a.tasks[i], now)), now)
				}
				if isTerminalState(snap.State) {
					delete(lastBytes, tid)
					delete(a.speedHistory, a.tasks[i].ID)
					if snap.State == turbodl.StateCompleted {
						delete(a.autoStallRecovered, a.tasks[i].ID)
						if prevState != turbodl.StateCompleted {
							a.hadCompletionSinceActive = true
							if a.store.Settings().AutoExtractZip {
								a.maybeAutoExtractZipLocked(a.tasks[i])
							}
						}
						_ = a.engine.Forget(tid)
					}
				}
				// 过期直链（HTTP 401/403/410，以及迅雷 400 / 夸克 UC 412）自动触发换链续传
				srcKey := policy.SourceKey(a.tasks[i].Platform, a.tasks[i].URL, a.tasks[i].SourceLabel)
				if prevState != turbodl.StateFailed && snap.State == turbodl.StateFailed &&
					len(a.tasks[i].SourceMeta) > 0 &&
					policy.IsExpiredSourceFailureForSource(int(snap.HTTPStatus), snap.Message, srcKey) &&
					a.autoRefreshed[a.tasks[i].ID] < 2 {
					a.autoRefreshed[a.tasks[i].ID]++
					autoRefreshIdx = append(autoRefreshIdx, i)
				} else if prevState != turbodl.StateFailed && snap.State == turbodl.StateFailed &&
					!a.rangeFallbackUsed[a.tasks[i].ID] &&
					(strings.Contains(strings.ToLower(snap.Message), "server ignored requested range") ||
						strings.Contains(strings.ToLower(snap.Message), "invalid content-range")) {
					if a.rangeFallbackUsed == nil {
						a.rangeFallbackUsed = map[string]bool{}
					}
					a.rangeFallbackUsed[a.tasks[i].ID] = true
					rangeFallbackIdx = append(rangeFallbackIdx, i)
				}
				if a.analytics != nil && prevState != snap.State {
					engName := "turbodl"
					if !a.engine.NativeLoaded() {
						engName = "legacy"
					}
					if snap.State == turbodl.StateCompleted {
						if a.taskWatcher != nil {
							a.taskWatcher.ClearTaskErrorLock(a.tasks[i].ID)
						}
						a.analytics.Track("download_completed", map[string]any{"source": a.tasks[i].Platform, "engine": engName})
					} else if snap.State == turbodl.StateFailed {
						// 单任务首次错误锁定：同一任务生命周期内只上报一次 download_failed，阻止重试风暴污染完成率分母
						if a.taskWatcher == nil || !a.taskWatcher.IsTaskErrorLocked(a.tasks[i].ID) {
							errCat := analytics.ClassifyDownloadError(int(snap.HTTPStatus), snap.Message)
							props := map[string]any{"source": a.tasks[i].Platform, "engine": engName, "error": errCat}
							if snap.HTTPStatus >= 400 && snap.HTTPStatus <= 699 {
								props["http_status"] = int(snap.HTTPStatus)
							}
							a.analytics.Track("download_failed", props)
							if a.taskWatcher != nil {
								a.taskWatcher.LockTaskError(a.tasks[i].ID)
							}
						}
					}
				}
				if prevState != snap.State && snap.State == turbodl.StateFailed && a.taskWatcher != nil {
					host := urlHostOnly(a.tasks[i].URL)
					for _, ev := range a.taskWatcher.ObserveFailure(a.tasks[i].ID, a.tasks[i].Platform, host, now) {
						a.reportBlackboxEvent(ev)
					}
				}
				if !isTerminalState(snap.State) {
					hist := append(a.speedHistory[a.tasks[i].ID], spd)
					if len(hist) > 60 {
						copy(hist, hist[len(hist)-60:])
						hist = hist[:60]
					}
					a.speedHistory[a.tasks[i].ID] = hist
				}
				changed = true
			}
		}
		for tid, pf := range a.pendingForget {
			if now.Before(pf.NextRetryAt) {
				continue
			}
			snap, qerr := a.engine.Query(tid)
			shouldForget := qerr != nil || isTerminalState(snap.State) || now.Sub(pf.CreatedAt) >= 3*time.Second
			if !shouldForget {
				pf.NextRetryAt = now.Add(250 * time.Millisecond)
				continue
			}
			if err := a.engine.Forget(tid); err == nil {
				delete(a.pendingForget, tid)
				delete(lastBytes, tid)
				if delPath, ok := a.pendingDeleteLocal[pf.RecordID]; ok {
					delete(a.pendingDeleteLocal, pf.RecordID)
					removeLocalFileWithRetry(delPath)
				}
			} else {
				pf.Attempts++
				if pf.Attempts >= 20 {
					delete(a.pendingForget, tid)
					delete(lastBytes, tid)
					if delPath, ok := a.pendingDeleteLocal[pf.RecordID]; ok {
						delete(a.pendingDeleteLocal, pf.RecordID)
						removeLocalFileWithRetry(delPath)
					}
				} else {
					pf.NextRetryAt = now.Add(300 * time.Millisecond)
				}
			}
		}
		// 零进度停滞自愈：连续 >=45s 字节零增长且速率为 0 时（最多 2 次/停滞周期），
		// 优先换链热替换（有 SourceMeta），否则暂停再续传重置半开连接。
		for i := range a.tasks {
			rec := a.tasks[i]
			if rec.State == turbodl.StateProbing || rec.State == turbodl.StateTransferring {
				prevDl, tracked := stallBytes[rec.ID]
				if !tracked || rec.Downloaded > prevDl || rec.SpeedBytesSec > 0 {
					if tracked && rec.Downloaded >= prevDl+65536 {
						delete(a.autoStallRecovered, rec.ID)
					}
					stallBytes[rec.ID] = rec.Downloaded
					stallSince[rec.ID] = now
				} else if now.Sub(stallSince[rec.ID]) >= 45*time.Second && a.autoStallRecovered[rec.ID] < 2 {
					if a.autoStallRecovered == nil {
						a.autoStallRecovered = map[string]int{}
					}
					a.autoStallRecovered[rec.ID]++
					stallSince[rec.ID] = now
					a.store.AddLog("WARN", "download", fmt.Sprintf("检测到任务停滞 >=45s，触发第 %d 次自动恢复：%s", a.autoStallRecovered[rec.ID], rec.FileName))
					if len(rec.SourceMeta) > 0 {
						autoRefreshIdx = append(autoRefreshIdx, i)
					} else if rec.EngineTaskID > 0 {
						_ = a.engine.Control(rec.EngineTaskID, turbodl.CmdPause)
						_ = a.engine.Control(rec.EngineTaskID, turbodl.CmdResume)
					}
				}
			} else {
				delete(stallSince, rec.ID)
				delete(stallBytes, rec.ID)
			}
		}
		for _, idx := range autoRefreshIdx {
			a.refreshAndResumeTaskLocked(idx)
		}
		for _, idx := range rangeFallbackIdx {
			a.retryTaskSingleConnectionLocked(idx)
		}
		// 限流/退避倒计时到期后按账号隔离自动重试（YG-2.8.14-002 / 013 / 014）
		nowUnix := now.Unix()
		for i := range a.tasks {
			t := a.tasks[i]
			if t.State == turbodl.StateFailed && t.RetryAfterUnix > 0 && nowUnix >= t.RetryAfterUnix {
				a.tasks[i].RetryAfterUnix = 0
				a.resumeTaskLocked(i)
				changed = true
			}
		}

		active, _, _, totalSpd := a.activeStatsLocked()
		cfg := a.store.Settings()
		a.syncTaskbarProgressLocked()
		if a.win != nil {
			if active != a.lastBadgeCount {
				a.lastBadgeCount = active
				mygo.App.SetBadgeCount(active)
			}
			if runtime.GOOS == "windows" {
				if active > 0 && a.keepRunningOff == nil {
					a.keepRunningOff = mygo.Power.KeepRunning("云取正在高速下载")
				} else if active == 0 && a.keepRunningOff != nil {
					a.keepRunningOff()
					a.keepRunningOff = nil
				}
			}
		}
		schedulePaused := false
		if now.Sub(lastScheduleCheck) >= 30*time.Second {
			lastScheduleCheck = now
			act, trig := a.checkScheduledQueueActionLocked(now, cfg)
			if trig {
				changed = true
				saveTasksNow = true
			}
			if act == "end" {
				schedulePaused = true
			}
		}
		if now.Sub(lastWatchdogCheck) >= 15*time.Second {
			lastWatchdogCheck = now
			a.inspectTasksWatchdogLocked(now)
		}
		if runtime.GOOS == "android" {
			if active > 0 && time.Since(lastFGUpdate) >= 2*time.Second {
				lastFGUpdate = now
				fgNotif = mygo.NewNotification(mygo.NotificationOptions{
					ID:     "yunget-dl-progress",
					Title:  fmt.Sprintf("云取正在高速下载（%d 个任务）", active),
					Body:   fmt.Sprintf("实时总速度 %s", FormatSpeed(totalSpd)),
					Silent: true,
				})
				go func(n *mygo.Notification) { _ = n.Show() }(fgNotif)
			} else if active == 0 && fgNotif != nil {
				old := fgNotif
				fgNotif = nil
				go old.Close()
			}
		}
		if cfg.PreventSleepWhileDL {
			platform.SetPreventSleep(active > 0)
		} else {
			platform.SetPreventSleep(false)
		}
		if a.handlePostDownloadCompletionLocked(active, schedulePaused, cfg) {
			changed = true
			saveTasksNow = true
		}
		if runtime.GOOS == "windows" && !a.versionPolicyCheckedAt.IsZero() && !a.versionPolicyChecking {
			if time.Since(a.versionPolicyCheckedAt) >= a.policyTTLDurationLocked() {
				a.checkVersionPolicyLocked(false)
			}
		}

		a.persistPolledTasksLocked(now, changed, saveTasksNow)
		toastExpired := a.toastText != "" && now.After(a.toastUntil)
		if toastExpired {
			a.toastText = ""
			changed = true
		}
		a.mu.Unlock()
		if changed {
			a.invalidate()
		}
	}
}

// 进度持续更新时合并整表写入，状态变化和退出异步刷盘，避免磁盘 I/O 阻塞 UI 渲染锁。
func (a *App) persistPolledTasksLocked(now time.Time, changed, flush bool) {
	a.taskProgressDirty = a.taskProgressDirty || changed
	if !a.taskProgressDirty || (!flush && now.Before(a.nextTaskProgressSave)) {
		return
	}
	a.nextTaskProgressSave = now.Add(2 * time.Second)
	a.saveTasksAsyncLocked()
	a.taskProgressDirty = false
}

func (a *App) handlePostDownloadCompletionLocked(active int, schedulePaused bool, cfg store.Settings) bool {
	if schedulePaused {
		a.hadCompletionSinceActive = false
	}
	changed := false
	if (a.prevActive > 0 || a.hadCompletionSinceActive) && active == 0 {
		if a.hadCompletionSinceActive && !schedulePaused {
			switch cfg.PostDownloadAction {
			case store.PostActionNone:
				dlDir := cfg.DownloadDir
				a.setToastActionLocked("全部下载任务已完成", "打开目录", func() {
					_ = platform.OpenFolder(dlDir)
				})
				changed = true
			case store.PostActionOpenFolder:
				_ = platform.OpenFolder(cfg.DownloadDir)
				a.setToastLocked("全部下载已完成，已打开下载目录")
				changed = true
			case store.PostActionSleep:
				a.setToastLocked("全部下载已完成，系统即将进入睡眠")
				a.store.AddLog("INFO", "power", "全部下载完成，执行系统睡眠")
				changed = true
				go func() {
					time.Sleep(1200 * time.Millisecond)
					if err := platform.SleepSystem(); err != nil {
						a.store.AddLog("ERROR", "power", "睡眠失败："+err.Error())
					}
				}()
			case store.PostActionHibernate:
				a.setToastLocked("全部下载已完成，系统即将进入休眠")
				a.store.AddLog("INFO", "power", "全部下载完成，执行系统休眠")
				changed = true
				go func() {
					time.Sleep(1200 * time.Millisecond)
					if err := platform.HibernateSystem(); err != nil {
						a.store.AddLog("ERROR", "power", "休眠失败："+err.Error())
					}
				}()
			case store.PostActionShutdownPC:
				if err := platform.ScheduleShutdown60s(); err == nil {
					a.shutdownScheduled = true
					changed = true
				}
			case store.PostActionQuit:
				a.setToastLocked("全部下载已完成，云取即将自动退出")
				a.store.AddLog("INFO", "power", "全部下载完成，自动退出云取")
				a.quitting = true
				changed = true
				go func() {
					time.Sleep(1200 * time.Millisecond)
					mygo.App.Quit()
				}()
			}
			if cfg.SystemNotifications && mygo.NotificationsSupported() {
				go func() {
					_ = mygo.NewNotification(mygo.NotificationOptions{
						Title: "云取下载完成",
						Body:  "全部下载任务已完成，可前往下载目录查看。",
					}).Show()
				}()
			}
		}
		a.hadCompletionSinceActive = false
	}
	a.prevActive = active
	return changed
}

// triggerClipboardCheckAsync 异步防抖检测剪贴板：彻底替代原先 1.2s 轮询（消除 Android 主线程 JNI 阻塞与粘贴气泡）。
func (a *App) triggerClipboardCheckAsync(force bool) {
	a.mu.Lock()
	cfg := a.store.Settings()
	if !cfg.ClipboardMonitor {
		a.mu.Unlock()
		return
	}
	if !force && time.Since(a.lastClipCheckAt) < 1500*time.Millisecond {
		a.mu.Unlock()
		return
	}
	a.lastClipCheckAt = time.Now()
	a.mu.Unlock()

	go func() {
		clip := strings.TrimSpace(mygo.Clipboard.ReadText())
		if clip == "" || len(clip) > 2048 {
			return
		}
		a.mu.Lock()
		if clip == a.lastClipboardSeen {
			a.mu.Unlock()
			return
		}
		a.lastClipboardSeen = clip
		parsed := parser.Detect(clip)
		if parsed != nil && (parsed.Kind != parser.KindDirect || cfg.AutoCaptureDirectLinks) {
			a.clipboardCandidate = clip
			a.mu.Unlock()
			a.invalidate()
			return
		}
		a.mu.Unlock()
	}()
}

// syncMobileSystemBarsLocked 同步根背景色与系统状态栏/导航栏图标深浅色（带去重，避免逐帧发消息）。
func (a *App) syncMobileSystemBarsLocked(c *ui.Context, bg ui.Color, dark bool) {
	c.Root().Background(bg)
	style := mygo.BarStyleDark
	if dark {
		style = mygo.BarStyleLight
	}
	if a.lastBarStyle != style {
		a.lastBarStyle = style
		mygo.SystemBars.SetStyle(style)
	}
}

func (a *App) paletteFor(cfg store.Settings, sysDark bool) Palette {
	dark := sysDark
	switch cfg.ThemeMode {
	case store.ThemeDark:
		dark = true
	case store.ThemeLight:
		dark = false
	}
	var pal Palette
	if cfg.UIStyle == "classic" {
		if dark {
			pal = ClassicDarkPalette
		} else {
			pal = ClassicLightPalette
		}
	} else {
		if dark {
			pal = DarkPalette
		} else {
			pal = LightPalette
		}
	}
	return applyMobileThemeColor(pal, cfg.ThemeColor, dark)
}

func (a *App) activeStatsLocked() (active int, done int, issues int, totalSpeed uint64) {
	for _, t := range a.tasks {
		switch t.State {
		case turbodl.StateCompleted:
			done++
		case turbodl.StatePaused, turbodl.StateFailed, turbodl.StateCancelled:
			issues++
		default:
			active++
			if t.State == turbodl.StateTransferring {
				totalSpeed += t.SpeedBytesSec
			}
		}
	}
	return
}

func (a *App) cancelAndScheduleCleanupLocked(row store.DownloadRecord, deleteLocal bool) {
	delete(a.speedHistory, row.ID)
	delete(a.autoRefreshed, row.ID)
	delete(a.autoStallRecovered, row.ID)
	delete(a.rangeFallbackUsed, row.ID)
	delete(a.dlSelectedIDs, row.ID)
	delete(a.extractedZipIDs, row.ID)
	if row.EngineTaskID == 0 {
		if deleteLocal && row.SavePath != "" {
			removeLocalFileWithRetry(row.SavePath)
		}
		return
	}
	if isTerminalState(row.State) {
		if err := a.engine.Forget(row.EngineTaskID); err == nil {
			if deleteLocal && row.SavePath != "" {
				removeLocalFileWithRetry(row.SavePath)
			}
			return
		}
	}
	_ = a.engine.Control(row.EngineTaskID, turbodl.CmdCancel)
	now := time.Now()
	if a.pendingForget == nil {
		a.pendingForget = map[uint64]*pendingForgetEntry{}
	}
	a.pendingForget[row.EngineTaskID] = &pendingForgetEntry{
		RecordID:    row.ID,
		SavePath:    row.SavePath,
		CreatedAt:   now,
		NextRetryAt: now.Add(250 * time.Millisecond),
	}
	if deleteLocal && row.SavePath != "" {
		if a.pendingDeleteLocal == nil {
			a.pendingDeleteLocal = map[string]string{}
		}
		a.pendingDeleteLocal[row.ID] = row.SavePath
	}
}

// 列表增删会移动下标，下一条引擎事件到来时再重建索引。
func (a *App) replaceTasksLocked(tasks []store.DownloadRecord) {
	a.tasks = tasks
	a.taskIndexByEngineID = nil
}

func (a *App) findTaskByEngineIDLocked(id uint64) (int, bool) {
	if a.taskIndexByEngineID == nil {
		a.taskIndexByEngineID = make(map[uint64]int)
		for i := range a.tasks {
			if taskID := a.tasks[i].EngineTaskID; taskID != 0 {
				a.taskIndexByEngineID[taskID] = i
			}
		}
	}
	i, ok := a.taskIndexByEngineID[id]
	return i, ok
}

func (a *App) setTaskEngineIDLocked(i int, id uint64) {
	if a.taskIndexByEngineID != nil {
		delete(a.taskIndexByEngineID, a.tasks[i].EngineTaskID)
		if id != 0 {
			a.taskIndexByEngineID[id] = i
		}
	}
	a.tasks[i].EngineTaskID = id
}

func (a *App) removeTaskByIDLocked(id string, deleteLocal bool) {
	for i := range a.tasks {
		if a.tasks[i].ID == id {
			row := a.tasks[i]
			a.cancelAndScheduleCleanupLocked(row, deleteLocal)
			a.replaceTasksLocked(append(a.tasks[:i], a.tasks[i+1:]...))
			a.saveTasksAsyncLocked()
			a.setToastLocked("已删除任务：" + row.FileName)
			return
		}
	}
}

func (a *App) removeAllTasksLocked(deleteLocal bool) {
	n := len(a.tasks)
	for _, row := range a.tasks {
		a.cancelAndScheduleCleanupLocked(row, deleteLocal && row.State == turbodl.StateCompleted)
	}
	a.replaceTasksLocked(nil)
	a.saveTasksAsyncLocked()
	a.setToastLocked(fmt.Sprintf("已清空全部 %d 个任务", n))
}

func vibrancyFor(cfg store.Settings) mygo.Vibrancy {
	if cfg.LiquidGlassEnabled {
		return mygo.VibrancyAcrylic
	}
	return mygo.VibrancyNone
}

func (a *App) view(c *ui.Context) {
	a.mu.Lock()
	a.suppressFreezeThisFrame = false
	renderStart := time.Now()
	defer func() {
		dur := time.Since(renderStart)
		suppressed := a.suppressFreezeThisFrame
		a.mu.Unlock()
		// 仅在单帧渲染真实卡顿 >=3s（对齐 Android ANR 阈值）且非系统休眠/唤醒跳变（<=30s）
		// 且非 WebView2 首次冷启动初始化帧时上报，避免把正常冷启耗时误记为 anr_freeze
		if !suppressed && dur >= 3*time.Second && dur <= 30*time.Second {
			a.reportBlackboxEvent(diagnostics.FlightEvent{
				Kind:      diagnostics.EventUIFreeze,
				Source:    "unknown",
				Stage:     "ui",
				Error:     "anr_freeze",
				DurBucket: diagnostics.DurationBucket(dur),
			})
		}
	}()

	cfg := a.store.Settings()
	sysDark := a.resolveSystemDarkLocked(c, cfg.ThemeMode)
	p := a.paletteFor(cfg, sysDark)
	seasonalSkin := a.activeSeasonalSkinLocked(cfg)
	vw, _ := c.Size()
	if runtime.GOOS != "android" && vw >= 680 {
		p = desktopPalette(p, cfg, seasonalSkin)
	}
	p.ApplyTo(c)
	vibrant := c.Vibrancy() && cfg.LiquidGlassEnabled
	if vibrant {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(p.Background)
	}

	blockedByPolicy := a.isPolicyBlockedLocked()

	// 原版快捷键 1:1 复刻：Ctrl+K / Ctrl+1..4 / Ctrl+N / Esc
	if !blockedByPolicy {
		if c.Shortcut(ui.Ctrl, ui.KeyK) && !c.ShortcutRepeated() {
			a.toggleCommandPaletteLocked()
		}
		if c.Shortcut(ui.Ctrl, ui.Key1) {
			a.currentTab = TabResolve
		}
		if c.Shortcut(ui.Ctrl, ui.Key2) {
			a.currentTab = TabDrive
		}
		if c.Shortcut(ui.Ctrl, ui.Key3) {
			a.currentTab = TabDownload
		}
		if c.Shortcut(ui.Ctrl, ui.Key4) {
			a.currentTab = TabSettings
		}
		if c.Shortcut(ui.Ctrl, ui.KeyN) {
			a.showNewDownload = true
		}
	}
	if c.Shortcut(0, ui.KeyEscape) {
		if blockedByPolicy {
			switch {
			case a.showUpdateDialog:
				if !a.updateDownloading {
					a.showUpdateDialog = false
				}
			case a.showWebDAV:
				if !a.webdavBusy {
					a.showWebDAV = false
				}
			}
		} else {
			switch {
			case a.webLoginKind != "":
				a.closeInAppWebLoginLocked()
			case a.previewItem != nil:
				a.previewItem = nil
				a.previewImg = nil
				a.previewErr = ""
			case a.showUpdateDialog:
				if !a.updateDownloading {
					a.showUpdateDialog = false
				}
			case cfg.ConcurrencyNoticeSeenVer < policy.ConcurrencyNoticeVersion && !a.showProviderConcurrency:
				// 被分网盘安全并发提示弹窗遮挡时，优先忽略 Esc 避免误关下层弹窗
			case a.showCommandPalette:
				a.showCommandPalette = false
			case a.showThemeStudio:
				a.showThemeStudio = false
			case a.hashVerifyTaskID != "":
				a.hashVerifyTaskID = ""
			case a.dlRenameTaskID != "" || a.dlRenameResolveItem != nil:
				a.closeRenameModalLocked()
			case a.showPartialRepair:
				if !a.repairBusy {
					a.showPartialRepair = false
				}
			case a.showBatchDeleteModal:
				a.showBatchDeleteModal = false
			case a.showWave5Automation:
				a.showWave5Automation = false
			case a.showProviderConcurrency:
				a.showProviderConcurrency = false
			case a.accountDialogKey != "":
				a.accountDialogKey = ""
			case a.showNewDownload:
				a.showNewDownload = false
			case a.showLogViewer:
				a.showLogViewer = false
			case a.showWebDAV:
				if !a.webdavBusy {
					a.showWebDAV = false
				}
			case a.showDiagPreview:
				a.showDiagPreview = false
			case a.replaceLinkTaskID != "":
				a.replaceLinkTaskID = ""
			case a.detailTaskID != "":
				a.detailTaskID = ""
			case a.removeTaskID != "":
				a.removeTaskID = ""
			case a.showBookmarks:
				a.showBookmarks = false
			case a.showWhatsNew:
				a.closeWhatsNewLocked()
			case a.showSupport:
				a.showSupport = false
			case a.openSource != nil && a.openSource.showLicensesModal:
				a.openSource.showLicensesModal = false
			case a.showAnnouncements:
				a.showAnnouncements = false
			case a.showCommunity:
				a.showCommunity = false
				if a.communityWebView != nil {
					wv := a.communityWebView
					a.communityWebView = nil
					go wv.Destroy()
				}
			case a.showPluginMarket:
				a.showPluginMarket = false
			case a.currentTab == TabDownload && a.desktopTaskTools != "":
				a.desktopTaskTools = ""
			case a.currentTab == TabDownload && a.desktopQueueTools:
				a.desktopQueueTools = false
			case a.currentMobilePage() != "" || (a.mobileRouter != nil && a.mobileRouter.CanGoBack()):
				a.popMobilePage()
			}
		}
	}

	activeCount, _, _, totalSpeed := a.activeStatsLocked()

	// Android 真机或移动端窄视口：1:1 渲染原版 Android 2.7.39+ Material 3 专属移动界面，与 Windows 桌面界面完全解耦
	if runtime.GOOS == "android" || vw < 680 {
		a.renderMobileShell(c, p, cfg, p.Dark, activeCount)
		return
	}

	useRail := vw >= 720

	root := ui.Box(c).Fill()
	if !vibrant {
		root.Background(p.Background)
	}
	root.Children(func() {
		if useRail {
			ui.Row(c).Fill().Children(func() {
				a.renderNavRail(c, p, cfg.LiquidGlassEnabled, vibrant, activeCount, totalSpeed)
				ui.Box(c).Width(1).FillHeight().Background(p.OutlineVariant)
				pane := ui.Column(c).Grow(1).FillHeight()
				if vibrant {
					paneAlpha := uint8(214)
					if p.Dark {
						paneAlpha = 232
					}
					pane.Background(ui.Color{R: p.Background.R, G: p.Background.G, B: p.Background.B, A: paneAlpha})
				}
				pane.Children(func() {
					if seasonalSkin == SeasonalSkinNewYear {
						a.renderFestiveHeaderRibbon(c, p)
					}
					a.renderVersionPolicyBanner(c, p, cfg, false)
					a.renderUpdateBanner(c, p, cfg)
					if !blockedByPolicy {
						a.renderClipboardBanner(c, p)
					}
					ui.Box(c).Grow(1).FillWidth().Children(func() {
						a.renderTabBody(c, p, cfg)
					})
				})
			})
		} else {
			ui.Column(c).Fill().Children(func() {
				if seasonalSkin == SeasonalSkinNewYear {
					a.renderFestiveHeaderRibbon(c, p)
				}
				a.renderVersionPolicyBanner(c, p, cfg, false)
				a.renderUpdateBanner(c, p, cfg)
				if !blockedByPolicy {
					a.renderClipboardBanner(c, p)
				}
				ui.Box(c).Grow(1).FillWidth().Padding(0, 0, 72, 0).Children(func() {
					a.renderTabBody(c, p, cfg)
				})
			})
			a.renderBottomBar(c, p, cfg.LiquidGlassEnabled, activeCount)
		}

		// Toast Snackbar（采用干净高对比不透明浮条，绝不套液态玻璃糊住底下文字）
		if a.toastText != "" && !a.nativeToastMounted {
			toastMaxW := vw - 48
			if toastMaxW > 520 {
				toastMaxW = 520
			}
			if toastMaxW < 220 {
				toastMaxW = 220
			}
			ui.Box(c).Absolute().Bottom(20).Right(24).MaxWidth(toastMaxW).Padding(10, 16).Radius(10).Background(p.OnSurface).Children(func() {
				ui.Text(c, a.toastText).FontSize(12).TextColor(p.Surface)
			})
		}

		if blockedByPolicy {
			if !a.renderVersionPolicyBlockOverlay(c, p, cfg, false) {
				if !a.renderUpdateModal(c, p, cfg) {
					a.renderWebDAVModal(c, p)
				}
			}
			return
		}

		// YunUI 专业工作室优先于常规弹窗，支持从设置页或命令面板直达
		if a.showThemeStudio {
			a.renderThemeStudioModal(c, p, cfg)
			return
		}

		// 2.8.15 新增弹窗（更新内容 / 赞助与求星标）优先于通用弹窗
		if !a.renderDesktop2815Modals(c, p, cfg) {
			// Wave 5B 弹窗与增强命令面板
			if !a.renderWave5Modals(c, p, cfg) {
				// 全部原版弹窗覆盖层
				a.renderModals(c, p, cfg)
			}
		}
	})
}

func (a *App) renderBottomBar(c *ui.Context, p Palette, useGlass bool, activeCount int) {
	bar := ui.Row(c).Absolute().Bottom(0).Left(0).Right(0).Padding(8, 10).Gap(6).Background(p.Surface).Border(1, p.OutlineVariant)
	bar.Children(func() {
		tabs := []struct {
			id    int
			title string
			icon  *ui.SVG
		}{
			{TabResolve, "解析", IconLink},
			{TabDrive, "网盘", IconCloud},
			{TabDownload, "下载", IconDownload},
			{TabSettings, "设置", IconSettings},
		}
		for _, tb := range tabs {
			selected := a.currentTab == tb.id
			btn := ui.ButtonBase(c.Key(fmt.Sprintf("bbar-%d", tb.id))).Grow(1).Padding(4).Radius(14).Children(func() {
				ui.Column(c).FillWidth().Gap(2).AlignItems(ui.Center).Children(func() {
					pill := ui.Row(c).Width(48).Height(28).Center().Gap(2).Radius(14)
					if selected {
						pill.Background(p.PrimaryContainer)
					}
					pill.Children(func() {
						ic := ui.Icon(c, tb.icon).Size(18, 18)
						if selected {
							ic.TextColor(p.Primary)
						} else {
							ic.TextColor(p.OnSurfaceVariant)
						}
					})
					lbl := tb.title
					if tb.id == TabDownload && activeCount > 0 {
						lbl = fmt.Sprintf("下载(%d)", activeCount)
					}
					t := ui.Text(c, lbl).FontSize(11)
					if selected {
						t.Bold().TextColor(p.Primary)
					} else {
						t.TextColor(p.OnSurfaceVariant)
					}
				})
			})
			if btn.Clicked() {
				a.currentTab = tb.id
			}
		}
	})
}

func (a *App) renderClipboardBanner(c *ui.Context, p Palette) {
	if a.clipboardCandidate == "" {
		return
	}
	preview := strings.ReplaceAll(a.clipboardCandidate, "\n", " ")
	if len(preview) > 96 {
		preview = preview[:96] + "…"
	}
	ui.Row(c).FillWidth().Padding(8, 16).Gap(10).Background(p.SecondaryContainer).AlignItems(ui.Center).Children(func() {
		DesktopPill(c, p, "剪贴板检测")
		ui.Text(c, preview).FontSize(12).TextColor(p.OnSecondaryContainer).Grow(1)
		if TonalButton(c.Key("clip-go"), p, "一键解析").Clicked() {
			clip := a.clipboardCandidate
			a.clipboardCandidate = ""
			a.rawInput = clip
			a.currentTab = TabResolve
			a.startResolveLocked(clip)
		}
		if ui.Button(c.Key("clip-ign"), "忽略").Clicked() {
			a.clipboardCandidate = ""
		}
	})
}

func (a *App) renderTabBody(c *ui.Context, p Palette, cfg store.Settings) {
	switch a.currentTab {
	case TabResolve:
		a.renderResolveTab(c, p, cfg)
	case TabDrive:
		a.renderDriveTab(c, p, cfg)
	case TabDownload:
		a.renderDownloadsTab(c, p, cfg)
	case TabSettings:
		a.renderSettingsTab(c, p, cfg)
	}
}

func (a *App) capabilitiesMap() map[string]bool {
	out := map[string]bool{}
	raw := a.engine.Capabilities()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err == nil {
		for k, v := range m {
			if b, ok := v.(bool); ok {
				out[k] = b
			}
		}
	}
	return out
}

func (a *App) handleDroppedFiles(paths []string) {
	if len(paths) == 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range paths {
		low := strings.ToLower(p)
		switch {
		case strings.HasSuffix(low, ".torrent"):
			a.enqueueItemLocked(parser.ResolvedItem{
				ID:       p,
				Name:     filepath.Base(p),
				URL:      p,
				Platform: "magnet",
			})
			a.currentTab = TabDownload
			a.dlFilter = DlFilterActive
		case strings.HasSuffix(low, ".txt") || strings.HasSuffix(low, ".url"):
			if b, err := os.ReadFile(p); err == nil {
				text := strings.TrimSpace(string(b))
				if text != "" {
					a.rawInput = text
					a.currentTab = TabResolve
					a.startResolveLocked(text)
				}
			}
		default:
			a.setToastLocked("已拖入文件：" + filepath.Base(p) + "（支持 .torrent / .txt 链接文件）")
		}
	}
	a.invalidate()
}

func (a *App) reportBlackboxEvent(ev diagnostics.FlightEvent) {
	diagnostics.ReportFlightEvent(a.blackbox, a.quotaGate, a.analytics, ev)
}

func (a *App) wrapHTTPTransport(base http.RoundTripper) http.RoundTripper {
	return diagnostics.WrapRoundTripper(base, a.reportBlackboxEvent)
}

func (a *App) sharedHTTPClientLocked(timeout time.Duration) *http.Client {
	var base http.RoundTripper
	if a.resolver != nil && a.resolver.Client != nil {
		base = a.resolver.Client.Transport
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: a.wrapHTTPTransport(base),
	}
}

func urlHostOnly(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(u.Hostname()))
}

func (a *App) inspectTasksWatchdogLocked(now time.Time) {
	if a.taskWatcher == nil || len(a.tasks) == 0 {
		return
	}
	snaps := make([]diagnostics.TaskWatchSnapshot, 0, len(a.tasks))
	for _, tk := range a.tasks {
		host := urlHostOnly(tk.URL)
		snaps = append(snaps, diagnostics.TaskWatchSnapshot{
			ID:         tk.ID,
			Source:     diagnostics.NormalizeSource(tk.Platform, host),
			Host:       host,
			State:      tk.State,
			TotalBytes: tk.TotalBytes,
			Downloaded: tk.Downloaded,
		})
	}
	for _, ev := range a.taskWatcher.Inspect(snaps, now) {
		a.reportBlackboxEvent(ev)
	}
}

func Run() {
	app := NewApp()
	defer func() {
		if r := recover(); r != nil {
			app.reportBlackboxEvent(diagnostics.FlightEvent{
				Kind:   diagnostics.EventPanic,
				Source: "unknown",
				Stage:  "startup",
				Error:  "crash_other",
			})
			if app.analytics != nil {
				app.analytics.Close()
			}
			panic(r)
		}
	}()
	cfg := app.store.Settings()
	mygo.KeepState(&app.currentTab)
	mygo.App.OnOpenURL(func(rawURL string) {
		incoming := strings.TrimSpace(rawURL)
		if incoming == "" {
			return
		}
		incoming = strings.TrimPrefix(incoming, "yunget://resolve?url=")
		app.mu.Lock()
		app.rawInput = incoming
		app.currentTab = TabResolve
		app.setToastLocked("已接收外部分享 / 扫码链接，正在解析…")
		app.startResolveLocked(incoming)
		if runtime.GOOS == "android" {
			app.pushMobilePage("resolve_result")
		}
		app.mu.Unlock()
		if app.win != nil {
			app.win.Show()
			app.win.Focus()
		}
		app.invalidate()
	})
	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		app.mu.Lock()
		app.quitting = true
		if app.keepRunningOff != nil {
			app.keepRunningOff()
			app.keepRunningOff = nil
		}
		if app.lastBadgeCount != 0 {
			app.lastBadgeCount = 0
			mygo.App.SetBadgeCount(0)
		}
		app.closeInAppWebLoginLocked()
		if app.communityWebView != nil {
			app.communityWebView.Destroy()
			app.communityWebView = nil
		}
		for k, wv := range app.webDriveViews {
			if wv != nil {
				wv.Destroy()
			}
			delete(app.webDriveViews, k)
		}
		app.mu.Unlock()
	})
	mygo.App.WhenReady(func() {
		// 窗口创建前即同步系统深浅色外观，防止深色模式下标题栏与 Windows 11 Acrylic 首帧闪白
		app.syncNativeThemeSourceLocked(cfg.ThemeMode, true)
		initVib := vibrancyFor(cfg)
		if runtime.GOOS == "windows" && initVib == mygo.VibrancyNone {
			// Windows 仅允许对创建时启用材质的窗口动态 SetVibrancy，先申请 Acrylic 再按需即时关闭
			initVib = mygo.VibrancyAcrylic
		}
		content, ctrl := ui.ViewWithSetup(app.view, app.setupNative10Features)
		app.viewCtrl = ctrl
		app.win = mygo.NewWindow(mygo.WindowOptions{
			Title:    "云取 YunGet " + version.Current,
			Width:    cfg.WindowWidth,
			Height:   cfg.WindowHeight,
			StateKey: "main",
			Vibrancy: initVib,
			Content:  content,
		})
		if !cfg.LiquidGlassEnabled && runtime.GOOS == "windows" {
			app.win.SetVibrancy(mygo.VibrancyNone)
		}
		if runtime.GOOS == "windows" {
			app.clipWatchOff = mygo.Clipboard.OnChanged(func() {
				app.triggerClipboardCheckAsync(true)
			})
			app.themeWatchOff = mygo.Theme.OnUpdated(func() {
				app.invalidate()
			})
		} else if runtime.GOOS == "android" {
			mygo.App.OnDidBecomeActive(func() {
				app.triggerClipboardCheckAsync(false)
			})
			go app.refreshAndroidDynamicColors()
		}
		app.win.OnFileDrop(func(ev *mygo.FileDropEvent) {
			if ev != nil && len(ev.Paths) > 0 {
				app.handleDroppedFiles(ev.Paths)
			}
		})
		if runtime.GOOS == "windows" {
			app.win.OnClose(func(e *mygo.CloseEvent) {
				app.mu.Lock()
				quitting := app.quitting
				app.mu.Unlock()
				if !quitting && app.store.Settings().MinimizeToTray && app.tray != nil {
					e.PreventDefault()
					app.win.Hide()
				}
			})
			var resizeMu sync.Mutex
			var resizeTimer *time.Timer
			app.win.OnResize(func() {
				w, h := app.win.Size()
				if w < 420 || h < 360 {
					return
				}
				resizeMu.Lock()
				if resizeTimer != nil {
					resizeTimer.Stop()
				}
				resizeTimer = time.AfterFunc(600*time.Millisecond, func() {
					_ = app.store.UpdateSettings(func(s *store.Settings) {
						s.WindowWidth = w
						s.WindowHeight = h
					})
				})
				resizeMu.Unlock()
			})
			var iconBytes []byte
			if raw, err := mobileAssetFS.ReadFile("assets/yunget_mark_approved.png"); err == nil && len(raw) > 0 {
				iconBytes = raw
			} else if exe, err := os.Executable(); err == nil {
				for _, cand := range []string{
					filepath.Join(filepath.Dir(exe), "resources", "icon.png"),
					filepath.Join("resources", "icon.png"),
				} {
					if b, err := os.ReadFile(cand); err == nil && len(b) > 0 {
						iconBytes = b
						break
					}
				}
			}
			trayMenu := mygo.NewMenu([]*mygo.MenuItem{
				{
					Label: "显示云取主窗口",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						if app.win != nil {
							app.win.Show()
							app.win.Focus()
						}
					},
				},
				mygo.Separator(),
				{
					Label: "全部继续下载",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						app.mu.Lock()
						app.resumeAllLocked()
						app.mu.Unlock()
						app.invalidate()
					},
				},
				{
					Label: "全部暂停下载",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						app.mu.Lock()
						app.pauseAllLocked()
						app.mu.Unlock()
						app.invalidate()
					},
				},
				{
					Label: "打开下载目录",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						_ = platform.OpenFolder(app.store.Settings().DownloadDir)
					},
				},
				mygo.Separator(),
				{
					Label: "退出云取",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						app.mu.Lock()
						app.quitting = true
						if app.tray != nil {
							app.tray.Destroy()
							app.tray = nil
						}
						app.mu.Unlock()
						mygo.App.Quit()
					},
				},
			})
			if tr, err := mygo.NewTray(mygo.TrayOptions{
				ID:      "yunget-tray",
				ToolTip: "云取 YunGet " + version.Current,
				Icon:    iconBytes,
				Menu:    trayMenu,
			}); err == nil {
				tr.OnClick(func() {
					if app.win != nil {
						app.win.Show()
						app.win.Focus()
					}
				})
				app.tray = tr
			}
		}
	})
	defer func() {
		app.stopPollLoop()
		platform.SetTaskbarProgress(platform.TaskbarNone, 0, 0)
		if app.clipWatchOff != nil {
			app.clipWatchOff()
		}
		if app.themeWatchOff != nil {
			app.themeWatchOff()
		}
		platform.SetPreventSleep(false)
		if app.relaySrv != nil {
			app.relaySrv.Stop()
		}
		if app.engine != nil {
			_ = app.engine.Close()
		}
		app.mu.Lock()
		if app.tray != nil {
			app.tray.Destroy()
			app.tray = nil
		}
		app.persistPolledTasksLocked(time.Now(), false, true)
		app.closeInAppWebLoginLocked()
		if app.communityWebView != nil {
			app.communityWebView.Destroy()
			app.communityWebView = nil
		}
		for _, wv := range app.webDriveViews {
			if wv != nil {
				wv.Destroy()
			}
		}
		app.mu.Unlock()
	}()
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

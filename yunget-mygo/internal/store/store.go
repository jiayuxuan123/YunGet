package store

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
)

type ThemeMode string

const (
	ThemeSystem ThemeMode = "SYSTEM"
	ThemeLight  ThemeMode = "LIGHT"
	ThemeDark   ThemeMode = "DARK"
)

type ConflictPolicy string

const (
	ConflictAutoRename   ConflictPolicy = "AUTO_RENAME"
	ConflictKeepExisting ConflictPolicy = "KEEP_EXISTING"
	ConflictOverwrite    ConflictPolicy = "overwrite"
)

type PostDownloadAction string

const (
	PostActionNone       PostDownloadAction = "NONE"
	PostActionOpenFolder PostDownloadAction = "OPEN_FOLDER"
	PostActionShutdownPC PostDownloadAction = "SHUTDOWN_PC"
	PostActionSleep      PostDownloadAction = "sleep"
	PostActionHibernate  PostDownloadAction = "hibernate"
	PostActionQuit       PostDownloadAction = "quit"
)

// Settings 与原版 DesktopConfig 1:1 全字段对齐（零删减）。
type Settings struct {
	DownloadDir               string             `json:"downloadDir"`
	ThemeMode                 ThemeMode          `json:"themeMode"`
	HTTPPolicy                int                `json:"httpPolicy"` // 0=自动, 1=HTTP/1.1, 2=HTTP/2, 3=HTTP/3
	MaxConcurrentTasks        int                `json:"maxConcurrentTasks"`
	GlobalThreads             int                `json:"globalThreads"`
	SpeedLimitMBPerSec        float64            `json:"speedLimitMbPerSec"`
	ProxyURL                  string             `json:"proxyUrl"`
	DoHURL                    string             `json:"dohUrl"`
	SFTPUsername              string             `json:"sftpUsername"`
	SFTPPassword              string             `json:"sftpPassword"`
	SFTPKnownHosts            string             `json:"sftpKnownHosts"`
	SFTPPublicKey             string             `json:"sftpPublicKey"`
	SFTPPrivateKey            string             `json:"sftpPrivateKey"`
	ConflictPolicy            ConflictPolicy     `json:"conflictPolicy"`
	GitHubMirrorPrefix        string             `json:"githubMirrorPrefix"`
	WindowWidth               int                `json:"windowWidth"`
	WindowHeight              int                `json:"windowHeight"`
	MinimizeToTray            bool               `json:"minimizeToTray"`
	SystemNotifications       bool               `json:"systemNotifications"`
	ClipboardMonitor          bool               `json:"clipboardMonitor"`
	PreventSleepWhileDL       bool               `json:"preventSleepWhileDownloading"`
	PostDownloadAction        PostDownloadAction `json:"postDownloadAction"`
	RelayEnabled              bool               `json:"relayEnabled"`
	RelayPort                 int                `json:"relayPort"`
	RelayAllowLan             bool               `json:"relayAllowLan"`
	RelayToken                string             `json:"relayToken"`
	WebDAVURL                 string             `json:"webdavUrl"`
	WebDAVUser                string             `json:"webdavUser"`
	WebDAVPasswordEnc         string             `json:"webdavPasswordEnc"`
	WebDAVBackupPassEnc       string             `json:"webdavBackupPassEnc,omitempty"`
	ProviderSafeCapEnabled    bool               `json:"providerSafeCapEnabled"`
	ProviderThreadOverrides   map[string]int     `json:"providerThreadOverrides"`
	PureHostOverrides         map[string]bool    `json:"pureHostOverrides,omitempty"`
	ConcurrencyNoticeSeenVer  int                `json:"concurrencyNoticeSeenVer"`
	LiquidGlassEnabled        bool               `json:"liquidGlassEnabled"`
	UIStyle                   string             `json:"uiStyle"` // "modern" | "classic"
	ThemeColor                string             `json:"themeColor,omitempty"`
	ContrastLevel             int                `json:"contrastLevel,omitempty"` // 0=标准, 1=中等, 2=高
	MotionLevel               int                `json:"motionLevel,omitempty"`   // 0=增强, 1=标准, 2=关闭
	FileNameMultiLine         bool               `json:"fileNameMultiLine,omitempty"`
	HideUnloggedDrives        bool               `json:"hideUnloggedDrives,omitempty"`
	ShowSettingHints          bool               `json:"showSettingHints,omitempty"`
	CloudThumbnails           bool               `json:"cloudThumbnails,omitempty"`
	DriveOrder                []string           `json:"driveOrder,omitempty"`
	AutoRetryFailed           bool               `json:"autoRetryFailed,omitempty"`
	RetryCount                int                `json:"retryCount,omitempty"`
	DynamicColor              bool               `json:"dynamicColor,omitempty"`
	EngineImpl                string             `json:"engineImpl,omitempty"`
	PrewarmConnections        bool               `json:"prewarmConnections,omitempty"`
	SlowStartEnabled          bool               `json:"slowStartEnabled,omitempty"`
	DynamicSplit              bool               `json:"dynamicSplit,omitempty"`
	TailStealing              bool               `json:"tailStealing,omitempty"`
	AdaptiveThroughput        bool               `json:"adaptiveThroughput,omitempty"`
	BlockSizeMB               int                `json:"blockSizeMb,omitempty"`
	MaxConnectionsPerHost     int                `json:"maxConnectionsPerHost,omitempty"`
	TrustWeakValidator        bool               `json:"trustWeakValidator,omitempty"`
	CustomUserAgent           string             `json:"customUserAgent,omitempty"`
	ConnectTimeoutSec         int                `json:"connectTimeoutSec,omitempty"`
	ReadTimeoutSec            int                `json:"readTimeoutSec,omitempty"`
	PCPushEndpoint            string             `json:"pcPushEndpoint,omitempty"`
	PCPushToken               string             `json:"pcPushToken,omitempty"`
	OnboardingDone            bool               `json:"onboardingDone,omitempty"`
	IgnoreSSLCert             bool               `json:"ignoreSslCert,omitempty"`
	AnonymousAnalyticsEnabled bool               `json:"anonymousAnalyticsEnabled"`
	InstallID                 string             `json:"installId"`
	NotificationShowSpeed     bool               `json:"notificationShowSpeed"`
	AutoUIDensity             bool               `json:"autoUiDensity"`
	UIFontScale               float64            `json:"uiFontScale,omitempty"`
	UISpacingScale            float64            `json:"uiSpacingScale,omitempty"`
	AppIconVariant            int                `json:"appIconVariant,omitempty"`
	CustomSeedHex             string             `json:"customSeedHex,omitempty"`
	AutoCheckUpdate           bool               `json:"autoCheckUpdate"`
	AcceptPrereleaseUpdate    bool               `json:"acceptPrereleaseUpdate,omitempty"`
	SeasonalSkinDisabled      bool               `json:"seasonalSkinDisabled,omitempty"`
	RemoteConfigDisabled      bool               `json:"remoteConfigDisabled,omitempty"`
	IgnoredUpdateVersion      string             `json:"ignoredUpdateVersion,omitempty"`
	SettingsSchemaVer         int                `json:"settingsSchemaVer,omitempty"`
	AutoCategorizeDownloads   bool               `json:"autoCategorizeDownloads,omitempty"`
	AutoExtractZip            bool               `json:"autoExtractZip,omitempty"`
	AutoCaptureDirectLinks    bool               `json:"autoCaptureDirectLinks,omitempty"`
	QuickThrottleMB           float64            `json:"quickThrottleMb,omitempty"`
	QuickThrottleActive       bool               `json:"quickThrottleActive,omitempty"`
	ScheduleEnabled           bool               `json:"scheduleEnabled,omitempty"`
	ScheduleStartHour         int                `json:"scheduleStartHour,omitempty"`
	ScheduleEndHour           int                `json:"scheduleEndHour,omitempty"`
	UpdateCheckFrequency      string             `json:"updateCheckFrequency,omitempty"`
	UpdateRemindWindow        string             `json:"updateRemindWindow,omitempty"`
	LastUpdateCheckUnix       int64              `json:"lastUpdateCheckUnix,omitempty"`
	LastSeenWhatsNewVersion   string             `json:"lastSeenWhatsNewVersion,omitempty"`
	LastMigrationBatchJSON    string             `json:"lastMigrationBatchJson,omitempty"`
	PendingMigrationID        string             `json:"pendingMigrationId,omitempty"`
	CompletedMigrationIDs     []string           `json:"completedMigrationIds,omitempty"`
	YunUIThemeID              string             `json:"yunuiThemeId,omitempty"`
	CustomYunUIThemeJSON      string             `json:"customYunuiThemeJson,omitempty"`
	YunUIStyleJSON            string             `json:"yunuiStyleJson,omitempty"`
	CustomHomeLayoutEnabled   bool               `json:"customHomeLayoutEnabled,omitempty"`
	CustomHomeLayoutJSON      string             `json:"customHomeLayoutJson,omitempty"`
	MCPEnabled                bool               `json:"mcpEnabled,omitempty"`
}

// PresetBookmarkCategories 1:1 复刻 BookmarkEntity.PRESET_CATEGORIES。
var PresetBookmarkCategories = []string{"未分类", "视频", "文档", "软件", "音乐", "图片", "压缩包", "其他"}

// CollectBookmarkCategories 合并预置分类与书签中已存在的自定义分类（去重，保留预置顺序在前），
// 确保从 Android 端 WebDAV 同步过来的自定义分类也能完整显示在筛选栏中。
func CollectBookmarkCategories(bms []Bookmark) []string {
	seen := make(map[string]bool, len(PresetBookmarkCategories)+8)
	out := make([]string, 0, len(PresetBookmarkCategories)+8)
	for _, c := range PresetBookmarkCategories {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, b := range bms {
		cat := strings.TrimSpace(b.Category)
		if cat == "" || cat == "全部" || seen[cat] {
			continue
		}
		seen[cat] = true
		out = append(out, cat)
	}
	return out
}

// Bookmark 1:1 复刻 BookmarkEntity（支持分类、主页快捷固定与自定义标签）。
type Bookmark struct {
	ID         string `json:"id"`
	Link       string `json:"link"`
	Title      string `json:"title"`
	Platform   string `json:"platform,omitempty"`
	Password   string `json:"pwd,omitempty"`
	Category   string `json:"category"`
	HomePinned bool   `json:"homePinned"`
	HomeLabel  string `json:"homeLabel,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
}

// Account 支持单平台多账号 + 主账号标记 + 备注 + 配额（对齐 DesktopAccount）。
type Account struct {
	ID         string            `json:"id"`
	Platform   string            `json:"platform"`
	Nickname   string            `json:"nickname"`
	Remark     string            `json:"remark,omitempty"`
	SecretEnc  string            `json:"secretEnc"`
	UsedBytes  int64             `json:"usedBytes"`
	TotalBytes int64             `json:"totalBytes"`
	Extra      map[string]string `json:"extra,omitempty"`
	IsPrimary  bool              `json:"isPrimary"`
	UpdatedAt  int64             `json:"updatedAt"`
}

func (a Account) DisplayLabel() string {
	if strings.TrimSpace(a.Remark) != "" {
		return strings.TrimSpace(a.Remark)
	}
	if strings.TrimSpace(a.Nickname) != "" {
		return strings.TrimSpace(a.Nickname)
	}
	return "已连接"
}

type HistoryRecord struct {
	ID            string `json:"id"`
	Input         string `json:"input"`
	Passcode      string `json:"passcode,omitempty"`
	Title         string `json:"title,omitempty"`
	PlatformLabel string `json:"platformLabel,omitempty"`
	Timestamp     int64  `json:"timestamp"`
}

type DownloadRecord struct {
	ID            string            `json:"id"`
	EngineTaskID  uint64            `json:"engineTaskId,omitempty"`
	FileName      string            `json:"fileName"`
	URL           string            `json:"url"`
	Platform      string            `json:"platform"`
	SourceLabel   string            `json:"sourceLabel,omitempty"`
	SavePath      string            `json:"savePath"`
	Headers       map[string]string `json:"headers,omitempty"`
	TotalBytes    int64             `json:"totalBytes"`
	Downloaded    uint64            `json:"downloaded"`
	SpeedBytesSec uint64            `json:"speedBytesSec"`
	ActiveConns   uint32            `json:"activeConns"`
	Connections   int               `json:"connections"`
	State          uint32            `json:"state"`
	ErrorMessage   string            `json:"errorMessage,omitempty"`
	AccountID      string            `json:"accountId,omitempty"`
	FailureStage   string            `json:"failureStage,omitempty"`
	FailureHTTP    int               `json:"failureHttp,omitempty"`
	RetryAfterUnix int64             `json:"retryAfterUnix,omitempty"`
	DurableBytes   uint64            `json:"durableBytes,omitempty"`
	SourceMeta     map[string]string `json:"sourceMeta,omitempty"`
	CreatedAt     int64             `json:"createdAt"`
}

type LogEntry struct {
	Time     string `json:"time"`
	Level    string `json:"level"`
	Category string `json:"category"`
	Message  string `json:"message"`
}

type StateFile struct {
	Settings            Settings         `json:"settings"`
	Accounts            []Account        `json:"accounts"`
	Tasks               []DownloadRecord `json:"tasks"`
	History             []HistoryRecord  `json:"history"`
	Favorites           []HistoryRecord  `json:"favorites"`
	Bookmarks           []Bookmark       `json:"bookmarks,omitempty"`
	ReadAnnouncementIDs []string         `json:"readAnnouncementIds,omitempty"`
}

type Store struct {
	mu           sync.RWMutex
	dir          string
	key          []byte
	portable     bool
	state        StateFile
	logs         []LogEntry
	webdavClient  *http.Client
	lastSavedHash [32]byte
	hasSavedHash  bool
	lastDiskBytes []byte
	lastModTime   time.Time
}

func detectPortableDataDir(exeDir string) (string, bool) {
	if strings.TrimSpace(exeDir) == "" {
		return "", false
	}
	for _, marker := range []string{"portable.flag", ".portable"} {
		if _, err := os.Stat(filepath.Join(exeDir, marker)); err == nil {
			return filepath.Join(exeDir, "data"), true
		}
	}
	if info, err := os.Stat(filepath.Join(exeDir, "data")); err == nil && info.IsDir() {
		return filepath.Join(exeDir, "data"), true
	}
	return "", false
}

func Open(dataDir string) (*Store, error) {
	portable := false
	if dataDir == "" {
		if exePath, err := os.Executable(); err == nil {
			if pDir, ok := detectPortableDataDir(filepath.Dir(exePath)); ok {
				dataDir = pDir
				portable = true
			}
		}
	}
	if dataDir == "" {
		if appData := os.Getenv("APPDATA"); appData != "" {
			dataDir = filepath.Join(appData, "YunGet")
		} else {
			home, _ := os.UserHomeDir()
			if home == "" {
				home = "."
			}
			dataDir = filepath.Join(home, ".yunget")
		}
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	key, err := loadOrCreateKey(filepath.Join(dataDir, ".master.key"))
	if err != nil {
		return nil, err
	}
	s := &Store{
		dir:      dataDir,
		key:      key,
		portable: portable,
		state: StateFile{
			Settings:  defaultSettings(dataDir),
			Accounts:  []Account{},
			Tasks:     []DownloadRecord{},
			History:   []HistoryRecord{},
			Favorites: []HistoryRecord{},
		},
		webdavClient: newSafeWebDAVClient(nil),
	}
	if err := s.load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.AddLog("WARN", "store", "加载状态文件异常（已保留原始备份）："+err.Error())
	}
	s.AddLog("INFO", "app", "YunGet 数据存储已初始化："+dataDir)
	return s, nil
}

func (s *Store) IsPortable() bool {
	return s.portable
}

func randomHex16() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func defaultSettings(dataDir string) Settings {
	dlDir := strings.TrimSpace(os.Getenv("YUNGET_DOWNLOAD_DIR"))
	if dlDir == "" && runtime.GOOS == "android" {
		pub := "/storage/emulated/0/Download/YunGet"
		if err := os.MkdirAll(pub, 0o755); err == nil {
			dlDir = pub
		}
	}
	if dlDir == "" {
		home, _ := os.UserHomeDir()
		if home != "" {
			dlDir = filepath.Join(home, "Downloads")
		} else {
			dlDir = filepath.Join(dataDir, "Downloads")
		}
	}
	return Settings{
		DownloadDir:               dlDir,
		ThemeMode:                 ThemeSystem,
		HTTPPolicy:                0,
		MaxConcurrentTasks:        1,
		GlobalThreads:             16,
		SpeedLimitMBPerSec:        0,
		ConflictPolicy:            ConflictAutoRename,
		WindowWidth:               1180,
		WindowHeight:              780,
		MinimizeToTray:            true,
		SystemNotifications:       true,
		NotificationShowSpeed:     true,
		ClipboardMonitor:          true,
		PreventSleepWhileDL:       true,
		PostDownloadAction:        PostActionNone,
		RelayEnabled:              true,
		RelayPort:                 17890,
		RelayAllowLan:             false,
		RelayToken:                randomHex16(),
		ProviderSafeCapEnabled:    true,
		ProviderThreadOverrides:   map[string]int{},
		LiquidGlassEnabled:        true,
		UIStyle:                   "modern",
		ThemeColor:                "",
		ShowSettingHints:          false,
		FileNameMultiLine:         false,
		CloudThumbnails:           true,
		AutoUIDensity:             true,
		UIFontScale:               1.0,
		UISpacingScale:            0.95,
		AutoRetryFailed:           true,
		RetryCount:                3,
		PrewarmConnections:        true,
		SlowStartEnabled:          false,
		DynamicSplit:              true,
		TailStealing:              true,
		AdaptiveThroughput:        false,
		BlockSizeMB:               16,
		MaxConnectionsPerHost:     0,
		TrustWeakValidator:        false,
		ConnectTimeoutSec:         15,
		ReadTimeoutSec:            30,
		EngineImpl:                "turbodl",
		AnonymousAnalyticsEnabled: true,
		InstallID:                 randomHex16() + randomHex16(),
		AutoCheckUpdate:           true,
		UpdateCheckFrequency:      "daily",
		UpdateRemindWindow:        "anytime",
		QuickThrottleMB:           2.0,
		ScheduleStartHour:         0,
		ScheduleEndHour:           7,
		SettingsSchemaVer:         5,
	}
}

func loadOrCreateKey(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err == nil {
		if len(b) == 32 {
			return b, nil
		}
		return nil, fmt.Errorf("master key at %s has invalid length %d (refusing to overwrite existing key)", path, len(b))
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read master key at %s: %w (refusing to overwrite)", path, err)
	}
	key := make([]byte, 32)
	if _, rerr := rand.Read(key); rerr != nil {
		return nil, rerr
	}
	// Use O_CREATE|O_EXCL so concurrent first-start processes cannot race and overwrite each other's master key.
	f, ferr := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if ferr != nil {
		if errors.Is(ferr, os.ErrExist) {
			for attempt := 0; attempt < 6; attempt++ {
				existing, rerr := os.ReadFile(path)
				if rerr == nil && len(existing) == 32 {
					return existing, nil
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
		return nil, ferr
	}
	if _, werr := f.Write(key); werr != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return nil, werr
	}
	if serr := f.Sync(); serr != nil {
		_ = f.Close()
		return nil, serr
	}
	if cerr := f.Close(); cerr != nil {
		return nil, cerr
	}
	return key, nil
}

func (s *Store) DataDir() string { return s.dir }

func (s *Store) AddLog(level, category, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append(s.logs, LogEntry{
		Time:     time.Now().Format("15:04:05"),
		Level:    level,
		Category: category,
		Message:  msg,
	})
	if len(s.logs) > 300 {
		copy(s.logs, s.logs[len(s.logs)-300:])
		clear(s.logs[300:])
		s.logs = s.logs[:300]
	}
}

func (s *Store) Logs() []LogEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]LogEntry, len(s.logs))
	copy(out, s.logs)
	return out
}

func (s *Store) ClearLogs() {
	s.mu.Lock()
	s.logs = nil
	s.mu.Unlock()
}

func (s *Store) Encrypt(plain, aad string) (string, error) {
	if plain == "" {
		return "", nil
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce, []byte(plain), []byte(aad))
	return "ygm:v1:" + base64.StdEncoding.EncodeToString(nonce) + ":" + base64.StdEncoding.EncodeToString(ct), nil
}

func (s *Store) Decrypt(stored, aad string) (string, error) {
	if stored == "" || !strings.HasPrefix(stored, "ygm:v1:") {
		return stored, nil
	}
	parts := strings.SplitN(stored, ":", 4)
	if len(parts) != 4 {
		return "", errors.New("malformed ciphertext")
	}
	nonce, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return "", err
	}
	ct, err := base64.StdEncoding.DecodeString(parts[3])
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, nonce, ct, []byte(aad))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.state.Settings
	cp.ProviderThreadOverrides = make(map[string]int, len(s.state.Settings.ProviderThreadOverrides))
	for k, v := range s.state.Settings.ProviderThreadOverrides {
		cp.ProviderThreadOverrides[k] = v
	}
	if s.state.Settings.DriveOrder != nil {
		cp.DriveOrder = make([]string, len(s.state.Settings.DriveOrder))
		copy(cp.DriveOrder, s.state.Settings.DriveOrder)
	}
	if s.state.Settings.CompletedMigrationIDs != nil {
		cp.CompletedMigrationIDs = make([]string, len(s.state.Settings.CompletedMigrationIDs))
		copy(cp.CompletedMigrationIDs, s.state.Settings.CompletedMigrationIDs)
	}
	return cp
}

func (s *Store) UpdateSettings(fn func(*Settings)) error {
	s.mu.Lock()
	fn(&s.state.Settings)
	st := &s.state.Settings
	if st.ProviderThreadOverrides == nil {
		st.ProviderThreadOverrides = map[string]int{}
	}
	if st.MaxConcurrentTasks < 1 {
		st.MaxConcurrentTasks = 1
	} else if st.MaxConcurrentTasks > 8 {
		st.MaxConcurrentTasks = 8
	}
	if st.GlobalThreads < 1 {
		st.GlobalThreads = 1
	} else if st.GlobalThreads > policy.MaxDownloadThreads {
		st.GlobalThreads = policy.MaxDownloadThreads
	}
	if st.RelayPort < 1024 || st.RelayPort > 65535 {
		st.RelayPort = 17890
	}
	if strings.TrimSpace(st.RelayToken) == "" {
		st.RelayToken = randomHex16()
	}
	if st.QuickThrottleMB <= 0 {
		st.QuickThrottleMB = 2.0
	}
	if st.ScheduleStartHour < 0 || st.ScheduleStartHour > 23 {
		st.ScheduleStartHour = 0
	}
	if st.ScheduleEndHour < 0 || st.ScheduleEndHour > 23 {
		st.ScheduleEndHour = 7
	}
	st.UpdateCheckFrequency = normalizeUpdateCheckFrequency(st.UpdateCheckFrequency)
	st.UpdateRemindWindow = normalizeUpdateRemindWindow(st.UpdateRemindWindow)
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) ExportConfigJSON() (string, error) {
	cfg := s.Settings()
	cfg.SFTPPassword = ""
	cfg.SFTPPrivateKey = ""
	cfg.WebDAVPasswordEnc = ""
	cfg.WebDAVBackupPassEnc = ""
	b, err := json.MarshalIndent(cfg, "", "  ")
	return string(b), err
}

func (s *Store) ImportConfigJSON(raw string) error {
	var imported Settings
	if err := json.Unmarshal([]byte(raw), &imported); err != nil {
		return err
	}
	return s.UpdateSettings(func(cur *Settings) {
		if imported.DownloadDir != "" {
			cur.DownloadDir = imported.DownloadDir
		}
		if imported.ThemeMode != "" {
			cur.ThemeMode = imported.ThemeMode
		}
		if imported.GlobalThreads > 0 {
			cur.GlobalThreads = imported.GlobalThreads
		}
		if imported.MaxConcurrentTasks > 0 {
			cur.MaxConcurrentTasks = imported.MaxConcurrentTasks
		}
		cur.HTTPPolicy = imported.HTTPPolicy
		cur.SpeedLimitMBPerSec = imported.SpeedLimitMBPerSec
		cur.ProxyURL = imported.ProxyURL
		cur.DoHURL = imported.DoHURL
		cur.GitHubMirrorPrefix = imported.GitHubMirrorPrefix
		if imported.ConflictPolicy != "" {
			cur.ConflictPolicy = imported.ConflictPolicy
		}
		cur.ProviderSafeCapEnabled = imported.ProviderSafeCapEnabled
		if imported.ProviderThreadOverrides != nil {
			cur.ProviderThreadOverrides = imported.ProviderThreadOverrides
		}
	})
}

// SaveAccount 支持新增多账号或更新主账号。
func (s *Store) SaveAccount(platform, nickname, secret string) error {
	return s.SaveAccountEx(platform, nickname, "", secret, -1, -1, false)
}

func (s *Store) SaveAccountEx(platform, nickname, remark, secret string, usedBytes, totalBytes int64, addAsNew bool) error {
	enc, err := s.Encrypt(secret, "account:"+platform)
	if err != nil {
		return err
	}
	s.mu.Lock()
	now := time.Now().UnixMilli()
	var existingPrimaryIdx = -1
	var countPlatform = 0
	for i := range s.state.Accounts {
		if s.state.Accounts[i].Platform == platform {
			countPlatform++
			if s.state.Accounts[i].IsPrimary {
				existingPrimaryIdx = i
			}
		}
	}
	if !addAsNew && existingPrimaryIdx >= 0 {
		acc := &s.state.Accounts[existingPrimaryIdx]
		acc.Nickname = nickname
		if remark != "" {
			acc.Remark = remark
		}
		acc.SecretEnc = enc
		if usedBytes >= 0 {
			acc.UsedBytes = usedBytes
		}
		if totalBytes > 0 {
			acc.TotalBytes = totalBytes
		}
		acc.UpdatedAt = now
	} else {
		isPrimary := countPlatform == 0 || !addAsNew
		if isPrimary {
			for i := range s.state.Accounts {
				if s.state.Accounts[i].Platform == platform {
					s.state.Accounts[i].IsPrimary = false
				}
			}
		}
		id := platform
		if countPlatform > 0 {
			id = fmt.Sprintf("%s-%s", platform, randomHex16()[:8])
		}
		s.state.Accounts = append(s.state.Accounts, Account{
			ID:         id,
			Platform:   platform,
			Nickname:   nickname,
			Remark:     remark,
			SecretEnc:  enc,
			UsedBytes:  usedBytes,
			TotalBytes: totalBytes,
			IsPrimary:  isPrimary,
			UpdatedAt:  now,
		})
	}
	err = s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) SetPrimaryAccount(platform, id string) error {
	s.mu.Lock()
	for i := range s.state.Accounts {
		if s.state.Accounts[i].Platform == platform {
			s.state.Accounts[i].IsPrimary = (s.state.Accounts[i].ID == id)
		}
	}
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) UpdateAccountRemark(id, remark string) error {
	s.mu.Lock()
	for i := range s.state.Accounts {
		if s.state.Accounts[i].ID == id {
			s.state.Accounts[i].Remark = strings.TrimSpace(remark)
		}
	}
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) DeleteAccount(platform string) error {
	s.mu.Lock()
	next := s.state.Accounts[:0]
	for _, a := range s.state.Accounts {
		if a.Platform != platform {
			next = append(next, a)
		}
	}
	s.state.Accounts = next
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) DeleteAccountByID(id string) error {
	s.mu.Lock()
	var deletedPlatform string
	var wasPrimary bool
	next := make([]Account, 0, len(s.state.Accounts))
	for _, a := range s.state.Accounts {
		if a.ID == id {
			deletedPlatform = a.Platform
			wasPrimary = a.IsPrimary
			continue
		}
		next = append(next, a)
	}
	if wasPrimary && deletedPlatform != "" {
		for i := range next {
			if next[i].Platform == deletedPlatform {
				next[i].IsPrimary = true
				break
			}
		}
	}
	s.state.Accounts = next
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) PrimaryAccount(platform string) (Account, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var fallback *Account
	for i := range s.state.Accounts {
		a := s.state.Accounts[i]
		if a.Platform == platform {
			if a.IsPrimary {
				return a, true
			}
			if fallback == nil {
				cp := a
				fallback = &cp
			}
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return Account{}, false
}

func (s *Store) PrimaryAccountID(platform string) string {
	acc, ok := s.PrimaryAccount(platform)
	if !ok {
		return ""
	}
	return acc.ID
}

func (s *Store) AllAccounts() []Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Account, len(s.state.Accounts))
	copy(out, s.state.Accounts)
	return out
}

func (s *Store) AccountsOf(platform string) []Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Account
	for _, a := range s.state.Accounts {
		if a.Platform == platform {
			out = append(out, a)
		}
	}
	return out
}

func (s *Store) AccountSecret(platform string) (string, string, bool) {
	acc, ok := s.PrimaryAccount(platform)
	if !ok {
		return "", "", false
	}
	dec, err := s.Decrypt(acc.SecretEnc, "account:"+platform)
	if err != nil {
		return "", "", false
	}
	return acc.DisplayLabel(), dec, true
}

func (s *Store) AllSecrets() map[string]string {
	s.mu.RLock()
	platforms := map[string]bool{}
	for _, a := range s.state.Accounts {
		platforms[a.Platform] = true
	}
	s.mu.RUnlock()
	res := make(map[string]string, len(platforms))
	for p := range platforms {
		if _, sec, ok := s.AccountSecret(p); ok && sec != "" {
			res[p] = sec
		}
	}
	return res
}

// History & Favorites
func (s *Store) RecordHistory(input, passcode, title, platformLabel string) {
	input = strings.TrimSpace(input)
	if input == "" {
		return
	}
	s.mu.Lock()
	rec := HistoryRecord{
		ID:            fmt.Sprintf("h-%d", time.Now().UnixNano()),
		Input:         input,
		Passcode:      strings.TrimSpace(passcode),
		Title:         strings.TrimSpace(title),
		PlatformLabel: strings.TrimSpace(platformLabel),
		Timestamp:     time.Now().UnixMilli(),
	}
	filtered := make([]HistoryRecord, 0, len(s.state.History)+1)
	filtered = append(filtered, rec)
	for _, h := range s.state.History {
		if !strings.EqualFold(h.Input, input) {
			filtered = append(filtered, h)
		}
		if len(filtered) >= 60 {
			break
		}
	}
	s.state.History = filtered
	_ = s.saveLocked()
	s.mu.Unlock()
}

func (s *Store) History() []HistoryRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]HistoryRecord, len(s.state.History))
	copy(out, s.state.History)
	return out
}

func (s *Store) ClearHistory() {
	s.mu.Lock()
	s.state.History = nil
	_ = s.saveLocked()
	s.mu.Unlock()
}

func (s *Store) RemoveHistory(id string) {
	s.mu.Lock()
	next := make([]HistoryRecord, 0, len(s.state.History))
	for _, h := range s.state.History {
		if h.ID != id {
			next = append(next, h)
		}
	}
	s.state.History = next
	_ = s.saveLocked()
	s.mu.Unlock()
}

func (s *Store) Favorites() []HistoryRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]HistoryRecord, len(s.state.Favorites))
	copy(out, s.state.Favorites)
	return out
}

func (s *Store) IsFavorite(input string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, f := range s.state.Favorites {
		if strings.EqualFold(f.Input, strings.TrimSpace(input)) {
			return true
		}
	}
	return false
}

func (s *Store) ToggleFavorite(input, passcode, title, platformLabel string) bool {
	input = strings.TrimSpace(input)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, f := range s.state.Favorites {
		if strings.EqualFold(f.Input, input) {
			s.state.Favorites = append(s.state.Favorites[:i], s.state.Favorites[i+1:]...)
			_ = s.saveLocked()
			return false
		}
	}
	rec := HistoryRecord{
		ID:            fmt.Sprintf("f-%d", time.Now().UnixNano()),
		Input:         input,
		Passcode:      strings.TrimSpace(passcode),
		Title:         strings.TrimSpace(title),
		PlatformLabel: strings.TrimSpace(platformLabel),
		Timestamp:     time.Now().UnixMilli(),
	}
	s.state.Favorites = append([]HistoryRecord{rec}, s.state.Favorites...)
	_ = s.saveLocked()
	return true
}

func (s *Store) Bookmarks() []Bookmark {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Bookmark, len(s.state.Bookmarks))
	copy(out, s.state.Bookmarks)
	return out
}

func (s *Store) AddBookmark(link, title, platform, pwd, category, homeLabel string, homePinned bool) Bookmark {
	s.mu.Lock()
	defer s.mu.Unlock()
	link = strings.TrimSpace(link)
	if strings.TrimSpace(category) == "" {
		category = "未分类"
	}
	if strings.TrimSpace(title) == "" {
		title = link
	}
	bm := Bookmark{
		ID:         fmt.Sprintf("bm-%d", time.Now().UnixNano()),
		Link:       link,
		Title:      strings.TrimSpace(title),
		Platform:   strings.TrimSpace(platform),
		Password:   strings.TrimSpace(pwd),
		Category:   strings.TrimSpace(category),
		HomePinned: homePinned,
		HomeLabel:  strings.TrimSpace(homeLabel),
		CreatedAt:  time.Now().UnixMilli(),
	}
	s.state.Bookmarks = append([]Bookmark{bm}, s.state.Bookmarks...)
	_ = s.saveLocked()
	return bm
}

func (s *Store) DeleteBookmark(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Bookmark, 0, len(s.state.Bookmarks))
	for _, b := range s.state.Bookmarks {
		if b.ID != id {
			out = append(out, b)
		}
	}
	s.state.Bookmarks = out
	_ = s.saveLocked()
}

func (s *Store) ToggleBookmarkPin(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Bookmarks {
		if s.state.Bookmarks[i].ID == id {
			s.state.Bookmarks[i].HomePinned = !s.state.Bookmarks[i].HomePinned
			break
		}
	}
	_ = s.saveLocked()
}

func (s *Store) IsAnnouncementRead(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, x := range s.state.ReadAnnouncementIDs {
		if x == id {
			return true
		}
	}
	return false
}

func (s *Store) MarkAnnouncementRead(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.state.ReadAnnouncementIDs {
		if x == id {
			return
		}
	}
	s.state.ReadAnnouncementIDs = append(s.state.ReadAnnouncementIDs, id)
	_ = s.saveLocked()
}

func (s *Store) Tasks() []DownloadRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]DownloadRecord, len(s.state.Tasks))
	copy(out, s.state.Tasks)
	return out
}

func (s *Store) SaveTasks(tasks []DownloadRecord) error {
	s.mu.Lock()
	s.state.Tasks = make([]DownloadRecord, len(tasks))
	copy(s.state.Tasks, tasks)
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

const (
	authMagicV1  = "YUNX_AUTH_V1"
	authMagicV2  = "YUNX_AUTH_V2"
	authIterV1   = 10_000
	authIterV2   = 210_000
	authSaltSize = 16
	authIVSize   = 12
	authKeyLen   = 32
	maxBackupLen = 8 << 20
)

// pbkdf2HMACSHA256 按 RFC 2898 标准实现 PBKDF2-HMAC-SHA256（零外部依赖）。
func pbkdf2HMACSHA256(password, salt []byte, iterations, keyLen int) []byte {
	const hLen = sha256.Size
	numBlocks := (keyLen + hLen - 1) / hLen
	dk := make([]byte, 0, numBlocks*hLen)
	var intBuf [4]byte
	u := make([]byte, hLen)
	t := make([]byte, hLen)
	for block := 1; block <= numBlocks; block++ {
		binary.BigEndian.PutUint32(intBuf[:], uint32(block))
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write(intBuf[:])
		sum := mac.Sum(u[:0])
		copy(t, sum)
		for iter := 2; iter <= iterations; iter++ {
			mac.Reset()
			mac.Write(u)
			sum = mac.Sum(u[:0])
			for j := 0; j < hLen; j++ {
				t[j] ^= sum[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

// EncryptAuthV2 使用与 Android AuthCrypto 完全一致的 YUNX_AUTH_V2 格式加密备份明文。
func EncryptAuthV2(plaintext []byte, passphrase string) (string, error) {
	if utf8.RuneCountInString(passphrase) < 8 {
		return "", errors.New("备份口令至少 8 位")
	}
	salt := make([]byte, authSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	iv := make([]byte, authIVSize)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	key := pbkdf2HMACSHA256([]byte(passphrase), salt, authIterV2, authKeyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, iv, plaintext, nil)
	payload := make([]byte, 0, len(authMagicV2)+authSaltSize+authIVSize+len(ct))
	payload = append(payload, []byte(authMagicV2)...)
	payload = append(payload, salt...)
	payload = append(payload, iv...)
	payload = append(payload, ct...)
	return base64.StdEncoding.EncodeToString(payload), nil
}

// DecryptAuthV2 解密 YUNX_AUTH_V2（210,000 次迭代）或兼容的 YUNX_AUTH_V1（10,000 次迭代）备份密文。
func DecryptAuthV2(encoded string, passphrase string) ([]byte, error) {
	trimmed := strings.TrimSpace(encoded)
	if trimmed == "" {
		return nil, errors.New("加密备份内容为空")
	}
	payload, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		payload, err = base64.RawStdEncoding.DecodeString(trimmed)
		if err != nil {
			return nil, errors.New("不是有效的加密备份文件")
		}
	}
	var magicLen, iterations int
	switch {
	case bytes.HasPrefix(payload, []byte(authMagicV2)):
		magicLen = len(authMagicV2)
		iterations = authIterV2
	case bytes.HasPrefix(payload, []byte(authMagicV1)):
		magicLen = len(authMagicV1)
		iterations = authIterV1
	default:
		return nil, errors.New("不是有效的加密备份文件")
	}
	if len(payload) < magicLen+authSaltSize+authIVSize {
		return nil, errors.New("加密备份文件已损坏")
	}
	salt := payload[magicLen : magicLen+authSaltSize]
	iv := payload[magicLen+authSaltSize : magicLen+authSaltSize+authIVSize]
	ct := payload[magicLen+authSaltSize+authIVSize:]
	key := pbkdf2HMACSHA256([]byte(passphrase), salt, iterations, authKeyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, iv, ct, nil)
	if err != nil {
		return nil, errors.New("密码错误或备份文件已损坏")
	}
	return plain, nil
}

func isAuthEncrypted(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	payload, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		payload, err = base64.RawStdEncoding.DecodeString(trimmed)
		if err != nil {
			return false
		}
	}
	return bytes.HasPrefix(payload, []byte(authMagicV2)) || bytes.HasPrefix(payload, []byte(authMagicV1))
}

type ipResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

var (
	webdavBlockedV4 = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("224.0.0.0/4"),
		netip.MustParsePrefix("240.0.0.0/4"),
	}
	webdavBlockedV6 = []netip.Prefix{
		netip.MustParsePrefix("::/128"),
		netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("fc00::/7"),
		netip.MustParsePrefix("fe80::/10"),
		netip.MustParsePrefix("ff00::/8"),
		netip.MustParsePrefix("2001:db8::/32"),
	}
	webdavCompatV4 = netip.MustParsePrefix("::/96")
	webdavNat64    = netip.MustParsePrefix("64:ff9b::/96")
)

func isBlockedWebDAVIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok || !addr.IsValid() {
		return true
	}
	addr = addr.Unmap()
	if addr.IsUnspecified() || addr.IsLoopback() || addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() {
		return true
	}
	if addr.Is4() {
		for _, p := range webdavBlockedV4 {
			if p.Contains(addr) {
				return true
			}
		}
		return false
	}
	for _, p := range webdavBlockedV6 {
		if p.Contains(addr) {
			return true
		}
	}
	if webdavCompatV4.Contains(addr) || webdavNat64.Contains(addr) {
		b := addr.As16()
		v4 := netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
		return isBlockedWebDAVIP(v4.AsSlice())
	}
	return false
}

func isBlockedWebDAVHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return isBlockedWebDAVIP(ip)
	}
	return false
}

func validateWebDAVURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return nil, errors.New("请输入有效的 WebDAV 备份文件地址")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, errors.New("WebDAV 地址仅支持 http/https 协议")
	}
	if u.User != nil {
		return nil, errors.New("WebDAV 地址禁止包含用户名和密码，请单独填写")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("WebDAV 地址禁止包含查询参数或锚点")
	}
	if u.Path == "" || strings.HasSuffix(u.Path, "/") {
		return nil, errors.New("请输入完整的 WebDAV 备份文件路径")
	}
	if isBlockedWebDAVHost(u.Hostname()) {
		return nil, errors.New("WebDAV 地址必须使用公网主机")
	}
	return u, nil
}

func newSafeWebDAVClient(resolver ipResolver) *http.Client {
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("ssrf blocked: invalid address %q: %w", addr, err)
			}
			if ip := net.ParseIP(host); ip != nil {
				if isBlockedWebDAVIP(ip) {
					return nil, fmt.Errorf("ssrf blocked: target IP %s is not allowed", ip.String())
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			}
			if isBlockedWebDAVHost(host) {
				return nil, fmt.Errorf("ssrf blocked: host %q is not allowed", host)
			}
			ips, err := resolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("ssrf blocked: no IP resolved for %q", host)
			}
			for _, ipAddr := range ips {
				if isBlockedWebDAVIP(ipAddr.IP) {
					return nil, fmt.Errorf("ssrf blocked: resolved IP %s for %q is not allowed", ipAddr.IP.String(), host)
				}
			}
			var lastErr error
			for _, ipAddr := range ips {
				conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
				if derr == nil {
					return conn, nil
				}
				lastErr = derr
			}
			return nil, lastErr
		},
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &http.Client{
		Timeout:   25 * time.Second,
		Transport: tr,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func isWeakETag(etag string) bool {
	return strings.HasPrefix(strings.TrimSpace(etag), "W/")
}

func isValidETag(etag string) bool {
	trimmed := strings.TrimSpace(etag)
	if trimmed == "" {
		return false
	}
	opaque := strings.TrimPrefix(trimmed, "W/")
	return len(opaque) >= 2 && strings.HasPrefix(opaque, `"`) && strings.HasSuffix(opaque, `"`)
}

type webdavDownloadSettings struct {
	ConnectionsPerTask      int    `json:"connectionsPerTask"`
	MaxConcurrentTasks      int    `json:"maxConcurrentTasks"`
	SpeedLimitBytesPerSec   int64  `json:"speedLimitBytesPerSec"`
	HTTPPolicy              int    `json:"httpPolicy"`
	ProviderSafeCapEnabled  bool   `json:"providerSafeCapEnabled"`
	ProviderThreadOverrides string `json:"providerThreadOverrides"`
}

type webdavBookmark struct {
	ID         string `json:"id,omitempty"`
	Link       string `json:"link"`
	Title      string `json:"title"`
	Platform   string `json:"platform,omitempty"`
	Password   string `json:"pwd,omitempty"`
	Category   string `json:"category,omitempty"`
	HomePinned bool   `json:"homePinned,omitempty"`
	HomeLabel  string `json:"homeLabel,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
}

type webdavSnapshot struct {
	App              string                  `json:"app"`
	Version          int                     `json:"version"`
	ExportedAt       int64                   `json:"exportedAt"`
	Accounts         []map[string]any        `json:"accounts"`
	ExtraAccounts    []map[string]any        `json:"extraAccounts,omitempty"`
	ExternalAccounts []map[string]any        `json:"externalAccounts,omitempty"`
	GitHubToken      string                  `json:"githubToken,omitempty"`
	Bookmarks        []webdavBookmark        `json:"bookmarks,omitempty"`
	DownloadSettings *webdavDownloadSettings `json:"downloadSettings,omitempty"`
}

func encodeBackupAccountRow(acc Account, secret string) map[string]any {
	row := map[string]any{
		"id":        acc.ID,
		"platform":  acc.Platform,
		"nickname":  acc.Nickname,
		"remark":    acc.Remark,
		"updatedAt": acc.UpdatedAt,
	}
	var extra map[string]any
	if strings.HasPrefix(strings.TrimSpace(secret), "{") {
		_ = json.Unmarshal([]byte(secret), &extra)
	}
	getStr := func(keys ...string) string {
		for _, k := range keys {
			if extra != nil {
				if v, ok := extra[k].(string); ok && strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			}
			if acc.Extra != nil {
				if v := strings.TrimSpace(acc.Extra[k]); v != "" {
					return v
				}
			}
		}
		return ""
	}
	switch acc.Platform {
	case "xunlei":
		row["accessToken"] = nonEmptyStr(getStr("accessToken", "access_token"), secret)
		if v := getStr("refreshToken", "refresh_token"); v != "" {
			row["refreshToken"] = v
		}
		if v := getStr("deviceId", "device_id"); v != "" {
			row["deviceId"] = v
		}
		if v := getStr("captchaToken", "captcha_token"); v != "" {
			row["captchaToken"] = v
		}
		if v := getStr("authType", "auth_type"); v != "" {
			row["authType"] = v
		}
	case "c139":
		row["cookie"] = nonEmptyStr(getStr("cookie"), secret)
		if v := getStr("authorization"); v != "" {
			row["authorization"] = v
		}
	case "pan123":
		row["accessToken"] = nonEmptyStr(getStr("accessToken", "token"), secret)
		if v := getStr("account"); v != "" {
			row["account"] = v
		}
	case "guangya":
		row["accessToken"] = nonEmptyStr(getStr("accessToken", "access_token"), secret)
		for _, k := range []string{"refreshToken", "deviceId", "deviceSign", "account"} {
			if v := getStr(k); v != "" {
				row[k] = v
			}
		}
	case "ilanzou":
		row["appToken"] = nonEmptyStr(getStr("appToken"), secret)
		for _, k := range []string{"uuid", "account", "password", "userId"} {
			if v := getStr(k); v != "" {
				row[k] = v
			}
		}
	default:
		row["cookie"] = secret
	}
	return row
}

func decodeBackupAccountRow(row map[string]any) (platform, id, nickname, remark, secret string, extra map[string]string, updatedAt int64, ok bool) {
	strField := func(k string) string {
		if v, exists := row[k]; exists && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	platform = strings.ToLower(strField("platform"))
	if platform == "" {
		return "", "", "", "", "", nil, 0, false
	}
	id = strField("id")
	nickname = strField("nickname")
	remark = strField("remark")
	if uv, exists := row["updatedAt"]; exists {
		switch n := uv.(type) {
		case float64:
			updatedAt = int64(n)
		case int64:
			updatedAt = n
		}
	}
	if updatedAt <= 0 {
		updatedAt = time.Now().UnixMilli()
	}

	switch platform {
	case "xunlei":
		tok := nonEmptyStr(strField("accessToken"), strField("access_token"))
		if tok == "" {
			tok = strField("secret")
		}
		if tok == "" {
			return "", "", "", "", "", nil, 0, false
		}
		rt := nonEmptyStr(strField("refreshToken"), strField("refresh_token"))
		did := nonEmptyStr(strField("deviceId"), strField("device_id"))
		capTok := nonEmptyStr(strField("captchaToken"), strField("captcha_token"))
		at := strField("authType")
		if rt != "" || did != "" || capTok != "" || at != "" {
			obj := map[string]string{"accessToken": tok}
			if rt != "" {
				obj["refreshToken"] = rt
			}
			if did != "" {
				obj["deviceId"] = did
			}
			if capTok != "" {
				obj["captchaToken"] = capTok
			}
			if at != "" {
				obj["authType"] = at
			}
			b, _ := json.Marshal(obj)
			secret = string(b)
			extra = obj
		} else {
			secret = tok
		}
	case "ilanzou":
		tok := strField("appToken")
		if tok == "" {
			tok = strField("secret")
		}
		if tok == "" {
			return "", "", "", "", "", nil, 0, false
		}
		uuid := strField("uuid")
		obj := map[string]string{"appToken": tok}
		if uuid != "" {
			obj["uuid"] = uuid
		}
		for _, k := range []string{"account", "password", "userId"} {
			if v := strField(k); v != "" {
				obj[k] = v
			}
		}
		if len(obj) > 1 {
			b, _ := json.Marshal(obj)
			secret = string(b)
			extra = obj
		} else {
			secret = tok
		}
	case "pan123":
		tok := strField("accessToken")
		if tok == "" {
			tok = strField("secret")
		}
		if tok == "" {
			return "", "", "", "", "", nil, 0, false
		}
		secret = tok
		if acc := strField("account"); acc != "" {
			extra = map[string]string{"account": acc}
		}
	case "guangya":
		tok := strField("accessToken")
		if tok == "" {
			tok = strField("secret")
		}
		if tok == "" {
			return "", "", "", "", "", nil, 0, false
		}
		secret = tok
		ex := map[string]string{}
		for _, k := range []string{"refreshToken", "deviceId", "deviceSign", "account"} {
			if v := strField(k); v != "" {
				ex[k] = v
			}
		}
		if len(ex) > 0 {
			extra = ex
		}
	case "c139":
		ck := strField("cookie")
		if ck == "" {
			ck = strField("secret")
		}
		if ck == "" {
			return "", "", "", "", "", nil, 0, false
		}
		secret = ck
		if auth := strField("authorization"); auth != "" {
			extra = map[string]string{"authorization": auth}
		}
	default:
		ck := nonEmptyStr(strField("cookie"), nonEmptyStr(strField("payload"), nonEmptyStr(strField("accessToken"), strField("secret"))))
		if ck == "" {
			return "", "", "", "", "", nil, 0, false
		}
		secret = ck
	}
	return platform, id, nickname, remark, secret, extra, updatedAt, true
}

func nonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}

func isAndroidExternalPlatform(platform string) bool {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "feijipan", "ctfile", "aliyun", "tianyi", "weiyun", "wopan", "pikpak",
		"douyin", "xhs", "bilibili", "pixiv", "kuaishou", "weibo", "acfun":
		return true
	default:
		return false
	}
}

func (s *Store) buildWebDAVSnapshotJSON() ([]byte, error) {
	s.mu.RLock()
	accountsCopy := make([]Account, len(s.state.Accounts))
	copy(accountsCopy, s.state.Accounts)
	bookmarksCopy := make([]Bookmark, len(s.state.Bookmarks))
	copy(bookmarksCopy, s.state.Bookmarks)
	st := s.state.Settings
	overridesCopy := make(map[string]int, len(st.ProviderThreadOverrides))
	for k, v := range st.ProviderThreadOverrides {
		overridesCopy[k] = v
	}
	s.mu.RUnlock()

	primaryByPlat := make(map[string]Account)
	byPlat := make(map[string][]Account)
	for _, acc := range accountsCopy {
		byPlat[acc.Platform] = append(byPlat[acc.Platform], acc)
		if acc.IsPrimary {
			primaryByPlat[acc.Platform] = acc
		}
	}
	for plat, list := range byPlat {
		if _, ok := primaryByPlat[plat]; !ok && len(list) > 0 {
			primaryByPlat[plat] = list[0]
		}
	}

	mainRows := make([]map[string]any, 0, len(byPlat))
	extraRows := make([]map[string]any, 0)
	var externalRows []map[string]any
	var githubTok string

	for _, acc := range accountsCopy {
		sec, err := s.Decrypt(acc.SecretEnc, "account:"+acc.Platform)
		if err != nil || strings.TrimSpace(sec) == "" {
			continue
		}
		if acc.Platform == "github" {
			if githubTok == "" || acc.IsPrimary {
				githubTok = sec
			}
			continue
		}
		isPrimary := false
		if prim, ok := primaryByPlat[acc.Platform]; ok && prim.ID == acc.ID {
			isPrimary = true
		}
		if isAndroidExternalPlatform(acc.Platform) && isPrimary {
			externalRows = append(externalRows, map[string]any{
				"platform": acc.Platform,
				"nickname": acc.Nickname,
				"payload":  sec,
			})
		}
		if acc.Platform == "feijipan" {
			// feijipan 兼容旧版仅走 externalAccounts（副账号若存在则保留于 extraAccounts）
			if !isPrimary {
				extraRows = append(extraRows, encodeBackupAccountRow(acc, sec))
			}
			continue
		}
		row := encodeBackupAccountRow(acc, sec)
		if isPrimary {
			mainRows = append(mainRows, row)
		} else {
			extraRows = append(extraRows, row)
		}
	}

	bms := make([]webdavBookmark, 0, len(bookmarksCopy))
	for _, b := range bookmarksCopy {
		bms = append(bms, webdavBookmark{
			ID:         b.ID,
			Link:       b.Link,
			Title:      b.Title,
			Platform:   b.Platform,
			Password:   b.Password,
			Category:   b.Category,
			HomePinned: b.HomePinned,
			HomeLabel:  b.HomeLabel,
			CreatedAt:  b.CreatedAt,
		})
	}

	overridesBytes, _ := json.Marshal(overridesCopy)
	snap := webdavSnapshot{
		App:              "yunget_auth_backup",
		Version:          1,
		ExportedAt:       time.Now().UnixMilli(),
		Accounts:         mainRows,
		ExtraAccounts:    extraRows,
		ExternalAccounts: externalRows,
		GitHubToken:      githubTok,
		Bookmarks:        bms,
		DownloadSettings: &webdavDownloadSettings{
			ConnectionsPerTask:      st.GlobalThreads,
			MaxConcurrentTasks:      st.MaxConcurrentTasks,
			SpeedLimitBytesPerSec:   int64(st.SpeedLimitMBPerSec * 1024 * 1024),
			HTTPPolicy:              st.HTTPPolicy,
			ProviderSafeCapEnabled:  st.ProviderSafeCapEnabled,
			ProviderThreadOverrides: string(overridesBytes),
		},
	}
	return json.MarshalIndent(snap, "", "  ")
}

func (s *Store) webdavHTTPClient() *http.Client {
	if s.webdavClient != nil {
		return s.webdavClient
	}
	return newSafeWebDAVClient(nil)
}

func (s *Store) UploadWebDAV(webdavURL, user, password string) error {
	return s.UploadWebDAVEncrypted(webdavURL, user, password, password)
}

func (s *Store) UploadWebDAVEncrypted(webdavURL, user, serverPassword, backupPassword string) error {
	u, err := validateWebDAVURL(webdavURL)
	if err != nil {
		return err
	}
	plainJSON, err := s.buildWebDAVSnapshotJSON()
	if err != nil {
		return err
	}
	encrypted, err := EncryptAuthV2(plainJSON, backupPassword)
	if err != nil {
		return err
	}
	if len(encrypted) > maxBackupLen {
		return errors.New("备份超过大小限制")
	}

	client := s.webdavHTTPClient()
	setAuth := func(req *http.Request) {
		if user != "" || serverPassword != "" {
			req.SetBasicAuth(user, serverPassword)
		}
	}

	getReq, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	setAuth(getReq)
	getResp, err := client.Do(getReq)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(getResp.Body, maxBackupLen))
	getResp.Body.Close()

	var currentETag string
	remoteExists := false
	switch {
	case getResp.StatusCode == http.StatusNotFound:
		remoteExists = false
	case getResp.StatusCode >= 200 && getResp.StatusCode < 300:
		remoteExists = true
		currentETag = strings.TrimSpace(getResp.Header.Get("ETag"))
	default:
		return fmt.Errorf("WebDAV 读取远端状态失败 HTTP %d", getResp.StatusCode)
	}

	doPut := func(condHeader, condValue string) (*http.Response, error) {
		req, rerr := http.NewRequest(http.MethodPut, u.String(), strings.NewReader(encrypted))
		if rerr != nil {
			return nil, rerr
		}
		setAuth(req)
		req.Header.Set("Content-Type", "application/octet-stream")
		if condHeader != "" {
			req.Header.Set(condHeader, condValue)
		}
		return client.Do(req)
	}

	var putResp *http.Response
	if !remoteExists {
		putResp, err = doPut("If-None-Match", "*")
	} else if isValidETag(currentETag) {
		putResp, err = doPut("If-Match", currentETag)
	} else {
		putResp, err = doPut("", "")
	}
	if err != nil {
		return err
	}
	if putResp.StatusCode == http.StatusPreconditionFailed && remoteExists && isWeakETag(currentETag) {
		_, _ = io.Copy(io.Discard, io.LimitReader(putResp.Body, 512))
		putResp.Body.Close()

		// RFC 7232 §3.1 规定 If-Match 必须用强比较，部分服务端（如 Nginx/Caddy）会拒绝弱 ETag 返回 412；
		// 重新读取确认远端 ETag 未变化后再走无条件 PUT。
		chkReq, rerr := http.NewRequest(http.MethodGet, u.String(), nil)
		if rerr != nil {
			return rerr
		}
		setAuth(chkReq)
		chkResp, rerr := client.Do(chkReq)
		if rerr != nil {
			return rerr
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(chkResp.Body, maxBackupLen))
		chkResp.Body.Close()
		if chkResp.StatusCode < 200 || chkResp.StatusCode >= 300 || strings.TrimSpace(chkResp.Header.Get("ETag")) != currentETag {
			return errors.New("远端备份已变化，请重新读取后再上传")
		}
		putResp, err = doPut("", "")
		if err != nil {
			return err
		}
	}
	defer putResp.Body.Close()
	if putResp.StatusCode == http.StatusPreconditionFailed {
		return errors.New("远端备份已变化，请重新读取后再上传")
	}
	if putResp.StatusCode < 200 || putResp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(putResp.Body, 512))
		return fmt.Errorf("WebDAV 上传失败 HTTP %d: %s", putResp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func (s *Store) RestoreWebDAV(webdavURL, user, password string) error {
	return s.RestoreWebDAVEncrypted(webdavURL, user, password, password)
}

func (s *Store) RestoreWebDAVEncrypted(webdavURL, user, serverPassword, backupPassword string) error {
	u, err := validateWebDAVURL(webdavURL)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	if user != "" || serverPassword != "" {
		req.SetBasicAuth(user, serverPassword)
	}
	resp, err := s.webdavHTTPClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("WebDAV 下载失败 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBackupLen+1))
	if err != nil {
		return err
	}
	if len(body) > maxBackupLen {
		return errors.New("备份超过大小限制")
	}

	plain := body
	if isAuthEncrypted(string(body)) {
		plain, err = DecryptAuthV2(string(body), backupPassword)
		if err != nil {
			return err
		}
	}

	var probe struct {
		App     string `json:"app"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(plain, &probe); err != nil {
		return fmt.Errorf("备份 JSON 解析失败: %w", err)
	}
	if probe.App == "yunget_auth_backup" {
		return s.restoreAndroidSnapshot(plain)
	}
	return s.restoreLegacyState(plain)
}

func (s *Store) restoreAndroidSnapshot(plain []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(plain, &raw); err != nil {
		return err
	}
	var snap struct {
		App              string           `json:"app"`
		Version          int              `json:"version"`
		Accounts         []map[string]any `json:"accounts"`
		ExtraAccounts    []map[string]any `json:"extraAccounts"`
		ExternalAccounts []map[string]any `json:"externalAccounts"`
		GitHubToken      string           `json:"githubToken"`
		Bookmarks        []webdavBookmark `json:"bookmarks"`
		DownloadSettings *json.RawMessage `json:"downloadSettings"`
	}
	if err := json.Unmarshal(plain, &snap); err != nil {
		return err
	}
	if snap.App != "yunget_auth_backup" || snap.Version != 1 || snap.Accounts == nil {
		return errors.New("无法识别该云取备份")
	}

	type decodedAcc struct {
		platform  string
		id        string
		nickname  string
		remark    string
		secretEnc string
		plainSec  string
		extra     map[string]string
		isPrimary bool
		updatedAt int64
	}
	var incoming []decodedAcc
	addRow := func(row map[string]any, isPrimary bool) error {
		plat, id, nick, remark, sec, extra, updatedAt, ok := decodeBackupAccountRow(row)
		if !ok {
			return nil
		}
		enc, err := s.Encrypt(sec, "account:"+plat)
		if err != nil {
			return err
		}
		incoming = append(incoming, decodedAcc{
			platform:  plat,
			id:        id,
			nickname:  nick,
			remark:    remark,
			secretEnc: enc,
			plainSec:  sec,
			extra:     extra,
			isPrimary: isPrimary,
			updatedAt: updatedAt,
		})
		return nil
	}
	primaryInAccounts := make(map[string]bool)
	for _, row := range snap.Accounts {
		if plat, _, _, _, _, _, _, ok := decodeBackupAccountRow(row); ok {
			primaryInAccounts[plat] = true
		}
		if err := addRow(row, true); err != nil {
			return err
		}
	}
	for _, row := range snap.ExtraAccounts {
		if err := addRow(row, false); err != nil {
			return err
		}
	}
	for _, row := range snap.ExternalAccounts {
		if plat, _, _, _, _, _, _, ok := decodeBackupAccountRow(row); ok && primaryInAccounts[plat] {
			continue
		}
		if err := addRow(row, true); err != nil {
			return err
		}
	}
	if tok := strings.TrimSpace(snap.GitHubToken); tok != "" {
		enc, err := s.Encrypt(tok, "account:github")
		if err != nil {
			return err
		}
		incoming = append(incoming, decodedAcc{
			platform:  "github",
			id:        "github",
			nickname:  "GitHub",
			secretEnc: enc,
			plainSec:  tok,
			isPrimary: true,
			updatedAt: time.Now().UnixMilli(),
		})
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, inc := range incoming {
		if inc.isPrimary {
			for i := range s.state.Accounts {
				if s.state.Accounts[i].Platform == inc.platform {
					s.state.Accounts[i].IsPrimary = false
				}
			}
			rid := inc.id
			if rid == "" {
				rid = inc.platform
			}
			updated := false
			for i := range s.state.Accounts {
				if s.state.Accounts[i].Platform == inc.platform && (s.state.Accounts[i].ID == rid || len(s.AccountsOfLocked(inc.platform)) == 1 && inc.id == "") {
					s.state.Accounts[i].Nickname = nonEmptyStr(inc.nickname, s.state.Accounts[i].Nickname)
					if inc.remark != "" {
						s.state.Accounts[i].Remark = inc.remark
					}
					s.state.Accounts[i].SecretEnc = inc.secretEnc
					if len(inc.extra) > 0 {
						s.state.Accounts[i].Extra = inc.extra
					}
					s.state.Accounts[i].IsPrimary = true
					s.state.Accounts[i].UpdatedAt = inc.updatedAt
					updated = true
					break
				}
			}
			if !updated {
				s.state.Accounts = append(s.state.Accounts, Account{
					ID:         rid,
					Platform:   inc.platform,
					Nickname:   inc.nickname,
					Remark:     inc.remark,
					SecretEnc:  inc.secretEnc,
					UsedBytes:  -1,
					TotalBytes: -1,
					Extra:      inc.extra,
					IsPrimary:  true,
					UpdatedAt:  inc.updatedAt,
				})
			}
		} else {
			dup := false
			rid := inc.id
			for i := range s.state.Accounts {
				cur := &s.state.Accounts[i]
				if cur.Platform != inc.platform {
					continue
				}
				if rid != "" && cur.ID == rid {
					if !cur.IsPrimary {
						cur.Nickname = nonEmptyStr(inc.nickname, cur.Nickname)
						if inc.remark != "" {
							cur.Remark = inc.remark
						}
						cur.SecretEnc = inc.secretEnc
						if len(inc.extra) > 0 {
							cur.Extra = inc.extra
						}
						cur.UpdatedAt = inc.updatedAt
					}
					dup = true
					break
				}
				if dec, derr := s.Decrypt(cur.SecretEnc, "account:"+cur.Platform); derr == nil && dec == inc.plainSec {
					dup = true
					break
				}
			}
			if !dup {
				if rid == "" {
					rid = fmt.Sprintf("%s-%s", inc.platform, randomHex16()[:8])
				}
				s.state.Accounts = append(s.state.Accounts, Account{
					ID:         rid,
					Platform:   inc.platform,
					Nickname:   inc.nickname,
					Remark:     inc.remark,
					SecretEnc:  inc.secretEnc,
					UsedBytes:  -1,
					TotalBytes: -1,
					Extra:      inc.extra,
					IsPrimary:  false,
					UpdatedAt:  inc.updatedAt,
				})
			}
		}
	}

	if len(snap.Bookmarks) > 0 {
		existingIdx := make(map[string]int, len(s.state.Bookmarks))
		for i, b := range s.state.Bookmarks {
			existingIdx[strings.ToLower(strings.TrimSpace(b.Link))] = i
		}
		for _, bm := range snap.Bookmarks {
			link := strings.TrimSpace(bm.Link)
			if link == "" {
				continue
			}
			key := strings.ToLower(link)
			cat := strings.TrimSpace(bm.Category)
			if cat == "" || cat == "默认" {
				cat = "未分类"
			}
			title := strings.TrimSpace(bm.Title)
			if idx, exists := existingIdx[key]; exists {
				// 已存在同链接书签：用远端最新编辑的中文名称、分类、提取码与主页快捷方式更新，不再静默丢弃
				cur := &s.state.Bookmarks[idx]
				if title != "" {
					cur.Title = title
				}
				if bm.Category != "" {
					cur.Category = cat
				}
				if p := strings.TrimSpace(bm.Password); p != "" {
					cur.Password = p
				}
				if pl := strings.TrimSpace(bm.Platform); pl != "" {
					cur.Platform = pl
				}
				if hl := strings.TrimSpace(bm.HomeLabel); hl != "" {
					cur.HomeLabel = hl
				}
				cur.HomePinned = bm.HomePinned
				continue
			}
			existingIdx[key] = len(s.state.Bookmarks)
			id := strings.TrimSpace(bm.ID)
			if id == "" {
				id = fmt.Sprintf("bm-%s", randomHex16()[:8])
			}
			if title == "" {
				title = link
			}
			createdAt := bm.CreatedAt
			if createdAt <= 0 {
				createdAt = time.Now().UnixMilli()
			}
			s.state.Bookmarks = append(s.state.Bookmarks, Bookmark{
				ID:         id,
				Link:       link,
				Title:      title,
				Platform:   strings.TrimSpace(bm.Platform),
				Password:   strings.TrimSpace(bm.Password),
				Category:   cat,
				HomePinned: bm.HomePinned,
				HomeLabel:  strings.TrimSpace(bm.HomeLabel),
				CreatedAt:  createdAt,
			})
		}
	}

	if snap.DownloadSettings != nil {
		var ds struct {
			ConnectionsPerTask      *int            `json:"connectionsPerTask"`
			MaxConcurrentTasks      *int            `json:"maxConcurrentTasks"`
			SpeedLimitBytesPerSec   *int64          `json:"speedLimitBytesPerSec"`
			HTTPPolicy              *int            `json:"httpPolicy"`
			ProviderSafeCapEnabled  *bool           `json:"providerSafeCapEnabled"`
			ProviderThreadOverrides json.RawMessage `json:"providerThreadOverrides"`
		}
		if err := json.Unmarshal(*snap.DownloadSettings, &ds); err == nil {
			if ds.ConnectionsPerTask != nil {
				n := *ds.ConnectionsPerTask
				if n < 1 {
					n = 1
				} else if n > policy.MaxDownloadThreads {
					n = policy.MaxDownloadThreads
				}
				s.state.Settings.GlobalThreads = n
			}
			if ds.MaxConcurrentTasks != nil {
				n := *ds.MaxConcurrentTasks
				if n < 1 {
					n = 1
				} else if n > 8 {
					n = 8
				}
				s.state.Settings.MaxConcurrentTasks = n
			}
			if ds.SpeedLimitBytesPerSec != nil {
				bps := *ds.SpeedLimitBytesPerSec
				if bps <= 0 {
					s.state.Settings.SpeedLimitMBPerSec = 0
				} else {
					s.state.Settings.SpeedLimitMBPerSec = float64(bps) / (1024.0 * 1024.0)
				}
			}
			if ds.HTTPPolicy != nil {
				p := *ds.HTTPPolicy
				if p >= 0 && p <= 3 {
					s.state.Settings.HTTPPolicy = p
				}
			}
			if ds.ProviderSafeCapEnabled != nil {
				s.state.Settings.ProviderSafeCapEnabled = *ds.ProviderSafeCapEnabled
			}
			if len(ds.ProviderThreadOverrides) > 0 && string(ds.ProviderThreadOverrides) != "null" {
				var overrides map[string]int
				var rawStr string
				if json.Unmarshal(ds.ProviderThreadOverrides, &rawStr) == nil && strings.TrimSpace(rawStr) != "" {
					_ = json.Unmarshal([]byte(rawStr), &overrides)
				} else {
					_ = json.Unmarshal(ds.ProviderThreadOverrides, &overrides)
				}
				if overrides != nil {
					cleaned := make(map[string]int, len(overrides))
					for k, v := range overrides {
						nk := strings.ToLower(strings.TrimSpace(k))
						if nk != "" && (v == 0 || (v >= 1 && v <= policy.MaxDownloadThreads)) {
							cleaned[nk] = v
						}
					}
					s.state.Settings.ProviderThreadOverrides = cleaned
				}
			}
		}
	}

	return s.saveLocked()
}

func (s *Store) AccountsOfLocked(platform string) []Account {
	var out []Account
	for _, a := range s.state.Accounts {
		if a.Platform == platform {
			out = append(out, a)
		}
	}
	return out
}

func (s *Store) restoreLegacyState(plain []byte) error {
	var loaded StateFile
	if err := json.Unmarshal(plain, &loaded); err != nil {
		return err
	}
	s.mu.Lock()
	if loaded.Settings.GlobalThreads > 0 {
		localDownloadDir := s.state.Settings.DownloadDir
		localInstallID := s.state.Settings.InstallID
		localRelayToken := s.state.Settings.RelayToken
		s.state.Settings = loaded.Settings
		// 过滤跨平台不可移植字段
		s.state.Settings.DownloadDir = localDownloadDir
		s.state.Settings.InstallID = localInstallID
		if strings.TrimSpace(s.state.Settings.RelayToken) == "" {
			s.state.Settings.RelayToken = localRelayToken
		}
	}
	if len(loaded.Accounts) > 0 {
		s.state.Accounts = loaded.Accounts
	}
	if len(loaded.Favorites) > 0 {
		s.state.Favorites = loaded.Favorites
	}
	if len(loaded.Bookmarks) > 0 {
		s.state.Bookmarks = loaded.Bookmarks
	}
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) decryptSettingsSecrets(st *Settings) (needsMigrate bool) {
	fields := []struct {
		ptr *string
		aad string
	}{
		{&st.SFTPPassword, "setting:sftpPassword"},
		{&st.SFTPPrivateKey, "setting:sftpPrivateKey"},
		{&st.RelayToken, "setting:relayToken"},
		{&st.PCPushToken, "setting:pcPushToken"},
	}
	for _, f := range fields {
		raw := *f.ptr
		if raw == "" {
			continue
		}
		if !strings.HasPrefix(raw, "ygm:v1:") {
			needsMigrate = true
			continue
		}
		if dec, err := s.Decrypt(raw, f.aad); err == nil {
			*f.ptr = dec
		}
	}
	return needsMigrate
}

func (s *Store) encryptSettingsSecrets(st *Settings) error {
	fields := []struct {
		ptr *string
		aad string
	}{
		{&st.SFTPPassword, "setting:sftpPassword"},
		{&st.SFTPPrivateKey, "setting:sftpPrivateKey"},
		{&st.RelayToken, "setting:relayToken"},
		{&st.PCPushToken, "setting:pcPushToken"},
	}
	for _, f := range fields {
		raw := *f.ptr
		if raw == "" || strings.HasPrefix(raw, "ygm:v1:") {
			continue
		}
		enc, err := s.Encrypt(raw, f.aad)
		if err != nil {
			return err
		}
		*f.ptr = enc
	}
	return nil
}

func (s *Store) normalizeLoadedState(loaded *StateFile) {
	if loaded.Settings.GlobalThreads <= 0 {
		loaded.Settings = defaultSettings(s.dir)
	}
	if loaded.Settings.MaxConcurrentTasks <= 0 {
		loaded.Settings.MaxConcurrentTasks = 1
	}
	if loaded.Settings.SettingsSchemaVer < 2 {
		loaded.Settings.NotificationShowSpeed = true
		loaded.Settings.CloudThumbnails = true
		loaded.Settings.AutoUIDensity = true
		loaded.Settings.PrewarmConnections = true
		loaded.Settings.DynamicSplit = true
		loaded.Settings.TailStealing = true
		loaded.Settings.AdaptiveThroughput = true
		if loaded.Settings.UIFontScale <= 0 {
			loaded.Settings.UIFontScale = 1.0
		}
		if loaded.Settings.UISpacingScale <= 0 {
			loaded.Settings.UISpacingScale = 0.95
		}
		if loaded.Settings.ConnectTimeoutSec <= 0 {
			loaded.Settings.ConnectTimeoutSec = 15
		}
		if loaded.Settings.ReadTimeoutSec <= 0 {
			loaded.Settings.ReadTimeoutSec = 30
		}
		loaded.Settings.SettingsSchemaVer = 2
	}
	if loaded.Settings.SettingsSchemaVer < 3 {
		loaded.Settings.AutoCheckUpdate = true
		loaded.Settings.SettingsSchemaVer = 3
	}
	if loaded.Settings.SettingsSchemaVer < 4 {
		if loaded.Settings.QuickThrottleMB <= 0 {
			loaded.Settings.QuickThrottleMB = 2.0
		}
		if loaded.Settings.ScheduleStartHour == 0 && loaded.Settings.ScheduleEndHour == 0 {
			loaded.Settings.ScheduleEndHour = 7
		}
		loaded.Settings.SettingsSchemaVer = 4
	}
	if loaded.Settings.SettingsSchemaVer < 5 {
		loaded.Settings.AutoRetryFailed = true
		loaded.Settings.AdaptiveThroughput = false
		if loaded.Settings.BlockSizeMB <= 0 {
			loaded.Settings.BlockSizeMB = 16
		}
		loaded.Settings.SettingsSchemaVer = 5
	}
	if loaded.Settings.BlockSizeMB < 1 || loaded.Settings.BlockSizeMB > 64 {
		loaded.Settings.BlockSizeMB = 16
	}
	if loaded.Settings.QuickThrottleMB <= 0 {
		loaded.Settings.QuickThrottleMB = 2.0
	}
	if loaded.Settings.ProviderThreadOverrides == nil {
		loaded.Settings.ProviderThreadOverrides = map[string]int{}
	}
	if loaded.Settings.RelayToken == "" {
		loaded.Settings.RelayToken = randomHex16()
	}
	loaded.Settings.UpdateCheckFrequency = normalizeUpdateCheckFrequency(loaded.Settings.UpdateCheckFrequency)
	loaded.Settings.UpdateRemindWindow = normalizeUpdateRemindWindow(loaded.Settings.UpdateRemindWindow)
}

func writeFileSync(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (s *Store) load() error {
	statePath := filepath.Join(s.dir, "state.json")
	bakPath := filepath.Join(s.dir, "state.json.bak")

	var b []byte
	var err error
	var modTime time.Time
	_ = WithFileLock(statePath, func() error {
		if fi, serr := os.Stat(statePath); serr == nil {
			modTime = fi.ModTime()
		}
		b, err = os.ReadFile(statePath)
		return nil
	})
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if bakBytes, berr := os.ReadFile(bakPath); berr == nil {
				var fromBak StateFile
				if jerr := json.Unmarshal(bakBytes, &fromBak); jerr == nil {
					needsMigrate := s.decryptSettingsSecrets(&fromBak.Settings)
					s.normalizeLoadedState(&fromBak)
					s.state = fromBak
					if needsMigrate {
						_ = s.saveLocked()
					}
					return nil
				}
			}
		}
		return err
	}

	var loaded StateFile
	if uerr := json.Unmarshal(b, &loaded); uerr != nil {
		corruptPath := filepath.Join(s.dir, fmt.Sprintf("state.json.corrupt.%d", time.Now().UnixMilli()))
		_ = writeFileSync(corruptPath, b, 0o600)
		if bakBytes, berr := os.ReadFile(bakPath); berr == nil {
			var fromBak StateFile
			if jerr := json.Unmarshal(bakBytes, &fromBak); jerr == nil {
				needsMigrate := s.decryptSettingsSecrets(&fromBak.Settings)
				s.normalizeLoadedState(&fromBak)
				s.state = fromBak
				if needsMigrate {
					_ = s.saveLocked()
				}
				return nil
			}
		}
		return fmt.Errorf("state.json 解析失败（已备份至 %s）: %w", filepath.Base(corruptPath), uerr)
	}

	needsMigrate := s.decryptSettingsSecrets(&loaded.Settings)
	s.normalizeLoadedState(&loaded)
	s.state = loaded
	s.lastDiskBytes = b
	s.lastModTime = modTime
	if needsMigrate {
		s.hasSavedHash = false
		_ = s.saveLocked()
	} else if rawPlain, perr := json.Marshal(s.state); perr == nil {
		s.lastSavedHash = sha256.Sum256(rawPlain)
		s.hasSavedHash = true
	}
	return nil
}

// ReloadIfChanged checks if state.json was modified externally (e.g. by yunget-cli / MCP) and
// refreshes in-memory settings/accounts/bookmarks without clobbering concurrent changes.
func (s *Store) ReloadIfChanged() bool {
	statePath := filepath.Join(s.dir, "state.json")
	fi, err := os.Stat(statePath)
	if err != nil {
		return false
	}
	// Fast lock-free pre-check: avoid taking an OS exclusive lock every second when disk bytes match.
	probe, perr := os.ReadFile(statePath)
	s.mu.Lock()
	defer s.mu.Unlock()
	if perr == nil && len(probe) > 0 && bytes.Equal(probe, s.lastDiskBytes) {
		s.lastModTime = fi.ModTime()
		return false
	}
	var b []byte
	var rerr error
	if lerr := WithFileLock(statePath, func() error {
		b, rerr = os.ReadFile(statePath)
		return nil
	}); lerr != nil {
		return false
	}
	if rerr != nil || len(b) == 0 || bytes.Equal(b, s.lastDiskBytes) {
		s.lastModTime = fi.ModTime()
		return false
	}
	var loaded StateFile
	if json.Unmarshal(b, &loaded) != nil {
		return false
	}
	_ = s.decryptSettingsSecrets(&loaded.Settings)
	s.normalizeLoadedState(&loaded)
	s.state = loaded
	s.lastDiskBytes = b
	s.lastModTime = fi.ModTime()
	if rawPlain, perr := json.Marshal(s.state); perr == nil {
		s.lastSavedHash = sha256.Sum256(rawPlain)
		s.hasSavedHash = true
	}
	return true
}

func (s *Store) saveLocked() error {
	// 按明文逻辑状态做 SHA-256 脏检查：未发生实质变更时直接跳过随机 nonce 重加密与双次 fsync
	rawPlain, perr := json.Marshal(s.state)
	var plainHash [32]byte
	if perr == nil {
		plainHash = sha256.Sum256(rawPlain)
		if s.hasSavedHash && plainHash == s.lastSavedHash {
			return nil
		}
	}
	diskState := s.state
	diskState.Settings = s.state.Settings
	if err := s.encryptSettingsSecrets(&diskState.Settings); err != nil {
		return err
	}
	b, err := json.MarshalIndent(diskState, "", "  ")
	if err != nil {
		return err
	}
	statePath := filepath.Join(s.dir, "state.json")
	bakPath := filepath.Join(s.dir, "state.json.bak")
	err = WithFileLock(statePath, func() error {
		tmpPath := fmt.Sprintf("%s.%d.tmp", statePath, time.Now().UnixNano())
		if werr := writeFileSync(tmpPath, b, 0o600); werr != nil {
			return werr
		}
		prev := s.lastDiskBytes
		if len(prev) == 0 {
			if diskPrev, rerr := os.ReadFile(statePath); rerr == nil && json.Valid(diskPrev) {
				prev = diskPrev
			}
		}
		bakPayload := prev
		if len(bakPayload) == 0 {
			bakPayload = b
		}
		bakTmp := fmt.Sprintf("%s.%d.tmp", bakPath, time.Now().UnixNano())
		if werr := writeFileSync(bakTmp, bakPayload, 0o600); werr == nil {
			_ = os.Rename(bakTmp, bakPath)
		}
		if rerr := os.Rename(tmpPath, statePath); rerr != nil {
			_ = os.Remove(tmpPath)
			return rerr
		}
		if fi, serr := os.Stat(statePath); serr == nil {
			s.lastModTime = fi.ModTime()
		}
		return nil
	})
	if err != nil {
		return err
	}
	if perr == nil {
		s.lastSavedHash = plainHash
		s.hasSavedHash = true
	}
	s.lastDiskBytes = b
	return nil
}

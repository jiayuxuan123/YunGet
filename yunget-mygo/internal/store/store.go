package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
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
)

type PostDownloadAction string

const (
	PostActionNone       PostDownloadAction = "NONE"
	PostActionOpenFolder PostDownloadAction = "OPEN_FOLDER"
	PostActionShutdownPC PostDownloadAction = "SHUTDOWN_PC"
)

// Settings 与原版 DesktopConfig 1:1 全字段对齐（零删减）。
type Settings struct {
	DownloadDir              string             `json:"downloadDir"`
	ThemeMode                ThemeMode          `json:"themeMode"`
	HTTPPolicy               int                `json:"httpPolicy"` // 0=自动, 1=HTTP/1.1, 2=HTTP/2, 3=HTTP/3
	MaxConcurrentTasks       int                `json:"maxConcurrentTasks"`
	GlobalThreads            int                `json:"globalThreads"`
	SpeedLimitMBPerSec       float64            `json:"speedLimitMbPerSec"`
	ProxyURL                 string             `json:"proxyUrl"`
	DoHURL                   string             `json:"dohUrl"`
	SFTPUsername             string             `json:"sftpUsername"`
	SFTPPassword             string             `json:"sftpPassword"`
	SFTPKnownHosts           string             `json:"sftpKnownHosts"`
	SFTPPublicKey            string             `json:"sftpPublicKey"`
	SFTPPrivateKey           string             `json:"sftpPrivateKey"`
	ConflictPolicy           ConflictPolicy     `json:"conflictPolicy"`
	GitHubMirrorPrefix       string             `json:"githubMirrorPrefix"`
	WindowWidth              int                `json:"windowWidth"`
	WindowHeight             int                `json:"windowHeight"`
	MinimizeToTray           bool               `json:"minimizeToTray"`
	SystemNotifications      bool               `json:"systemNotifications"`
	ClipboardMonitor         bool               `json:"clipboardMonitor"`
	PreventSleepWhileDL      bool               `json:"preventSleepWhileDownloading"`
	PostDownloadAction       PostDownloadAction `json:"postDownloadAction"`
	RelayEnabled             bool               `json:"relayEnabled"`
	RelayPort                int                `json:"relayPort"`
	RelayAllowLan            bool               `json:"relayAllowLan"`
	RelayToken               string             `json:"relayToken"`
	WebDAVURL                string             `json:"webdavUrl"`
	WebDAVUser               string             `json:"webdavUser"`
	WebDAVPasswordEnc        string             `json:"webdavPasswordEnc"`
	ProviderSafeCapEnabled   bool               `json:"providerSafeCapEnabled"`
	ProviderThreadOverrides  map[string]int     `json:"providerThreadOverrides"`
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
	SettingsSchemaVer         int                `json:"settingsSchemaVer,omitempty"`
}

// PresetBookmarkCategories 1:1 复刻 BookmarkEntity.PRESET_CATEGORIES。
var PresetBookmarkCategories = []string{"未分类", "视频", "文档", "软件", "音乐", "图片", "压缩包", "其他"}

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
	State         uint32            `json:"state"`
	ErrorMessage  string            `json:"errorMessage,omitempty"`
	SourceMeta    map[string]string `json:"sourceMeta,omitempty"`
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
	mu    sync.RWMutex
	dir   string
	key   []byte
	state StateFile
	logs  []LogEntry
}

func Open(dataDir string) (*Store, error) {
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
		dir: dataDir,
		key: key,
		state: StateFile{
			Settings:  defaultSettings(dataDir),
			Accounts:  []Account{},
			Tasks:     []DownloadRecord{},
			History:   []HistoryRecord{},
			Favorites: []HistoryRecord{},
		},
	}
	_ = s.load()
	s.AddLog("INFO", "app", "YunGet 数据存储已初始化："+dataDir)
	return s, nil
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
		ThemeColor:                "blue",
		ShowSettingHints:          false,
		FileNameMultiLine:         false,
		CloudThumbnails:           true,
		AutoUIDensity:             true,
		UIFontScale:               1.0,
		UISpacingScale:            0.95,
		RetryCount:                3,
		PrewarmConnections:        true,
		SlowStartEnabled:          false,
		DynamicSplit:              true,
		TailStealing:              true,
		AdaptiveThroughput:        true,
		ConnectTimeoutSec:         15,
		ReadTimeoutSec:            30,
		EngineImpl:                "turbodl",
		AnonymousAnalyticsEnabled: true,
		InstallID:                 randomHex16() + randomHex16(),
		SettingsSchemaVer:         2,
	}
}

func loadOrCreateKey(path string) ([]byte, error) {
	if b, err := os.ReadFile(path); err == nil && len(b) == 32 {
		return b, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, err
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
		s.logs = s.logs[len(s.logs)-300:]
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
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) ExportConfigJSON() (string, error) {
	cfg := s.Settings()
	cfg.SFTPPassword = ""
	cfg.SFTPPrivateKey = ""
	cfg.WebDAVPasswordEnc = ""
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

func (s *Store) UploadWebDAV(webdavURL, user, password string) error {
	if !strings.HasPrefix(webdavURL, "https://") {
		return errors.New("WebDAV 地址必须使用 https://")
	}
	s.mu.RLock()
	payload, err := json.MarshalIndent(s.state, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPut, webdavURL, strings.NewReader(string(payload)))
	if err != nil {
		return err
	}
	req.SetBasicAuth(user, password)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("WebDAV 上传失败 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func (s *Store) RestoreWebDAV(webdavURL, user, password string) error {
	if !strings.HasPrefix(webdavURL, "https://") {
		return errors.New("WebDAV 地址必须使用 https://")
	}
	req, err := http.NewRequest(http.MethodGet, webdavURL, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(user, password)
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("WebDAV 下载失败 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	var loaded StateFile
	if err := json.Unmarshal(body, &loaded); err != nil {
		return err
	}
	s.mu.Lock()
	if loaded.Settings.GlobalThreads > 0 {
		s.state.Settings = loaded.Settings
	}
	if len(loaded.Accounts) > 0 {
		s.state.Accounts = loaded.Accounts
	}
	if len(loaded.Favorites) > 0 {
		s.state.Favorites = loaded.Favorites
	}
	err = s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) load() error {
	b, err := os.ReadFile(filepath.Join(s.dir, "state.json"))
	if err != nil {
		return err
	}
	var loaded StateFile
	if err := json.Unmarshal(b, &loaded); err != nil {
		return err
	}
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
	if loaded.Settings.ProviderThreadOverrides == nil {
		loaded.Settings.ProviderThreadOverrides = map[string]int{}
	}
	if loaded.Settings.RelayToken == "" {
		loaded.Settings.RelayToken = randomHex16()
	}
	s.state = loaded
	return nil
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "state.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "state.json"))
}

package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	MigrationSchemaVersion        = 2
	DefaultMinFreeBytes    uint64 = 16 * 1024 * 1024

	taskStateQueued       uint32 = 0
	taskStateProbing      uint32 = 1
	taskStateTransferring uint32 = 2
	taskStatePausing      uint32 = 3
	taskStatePaused       uint32 = 4
	taskStateVerifying    uint32 = 5
	taskStateCompleted    uint32 = 6
)

// TaskAuditItem 描述单条任务历史在升级自检中的核对结果。
type TaskAuditItem struct {
	TaskID           string `json:"taskId"`
	StableID         string `json:"stableId"`
	DisplayName      string `json:"displayName"`
	SourcePlatform   string `json:"sourcePlatform"`
	LocalPath        string `json:"localPath"`
	State            uint32 `json:"state"`
	FileExists       bool   `json:"fileExists"`
	NeedsReassociate bool   `json:"needsReassociate"`
}

// SelfCheckReport 汇总 Windows 端 2.8.15 升级前/后数据自检结果。
type SelfCheckReport struct {
	AppVersion             string          `json:"appVersion"`
	TotalTasks             int             `json:"totalTasks"`
	ActiveTasks            int             `json:"activeTasks"`
	PausedTasks            int             `json:"pausedTasks"`
	CompletedTasks         int             `json:"completedTasks"`
	MissingFileTasks       int             `json:"missingFileTasks"`
	DownloadDirHealthy     bool            `json:"downloadDirHealthy"`
	DownloadDirSummary     string          `json:"downloadDirSummary"`
	AvailableBytes         uint64          `json:"availableBytes"`
	LowSpace               bool            `json:"lowSpace"`
	InterruptedMigrationID string          `json:"interruptedMigrationId,omitempty"`
	LastBatchSummary       string          `json:"lastBatchSummary,omitempty"`
	TaskRecords            []TaskAuditItem `json:"taskRecords"`
}

// SnapshotExportResult 记录本地非敏感快照导出的结果。
type SnapshotExportResult struct {
	OK           bool   `json:"ok"`
	Skipped      bool   `json:"skipped,omitempty"`
	Path         string `json:"path,omitempty"`
	SHA256       string `json:"sha256,omitempty"`
	MigrationID  string `json:"migrationId"`
	BatchSummary string `json:"batchSummary,omitempty"`
	LowSpace     bool   `json:"lowSpace,omitempty"`
	Error        string `json:"error,omitempty"`
}

// SnapshotRestoreResult 记录从本地快照恢复非敏感设置的结果。
type SnapshotRestoreResult struct {
	OK            bool     `json:"ok"`
	SchemaVersion int      `json:"schemaVersion"`
	RestoredKeys  []string `json:"restoredKeys,omitempty"`
	RolledBack    bool     `json:"rolledBack,omitempty"`
	Error         string   `json:"error,omitempty"`
}

// MigrationBatchSummary 记录最近一次成功导出批次的摘要信息。
type MigrationBatchSummary struct {
	MigrationID   string `json:"migrationId"`
	AppVersion    string `json:"appVersion"`
	CreatedAtUnix int64  `json:"createdAtUnix"`
	FileName      string `json:"fileName"`
	SHA256        string `json:"sha256"`
	TaskCount     int    `json:"taskCount"`
	ExportedKeys  int    `json:"exportedKeys"`
}

// SafeSettingsSnapshot 是严格白名单化的非敏感设置集合（零凭证）。
type SafeSettingsSnapshot struct {
	DownloadDir             string         `json:"downloadDir,omitempty"`
	ThemeMode               ThemeMode      `json:"themeMode,omitempty"`
	HTTPPolicy              int            `json:"httpPolicy"`
	MaxConcurrentTasks      int            `json:"maxConcurrentTasks"`
	GlobalThreads           int            `json:"globalThreads"`
	SpeedLimitMBPerSec      float64        `json:"speedLimitMbPerSec"`
	ConflictPolicy          ConflictPolicy `json:"conflictPolicy,omitempty"`
	GitHubMirrorPrefix      string         `json:"githubMirrorPrefix,omitempty"`
	MinimizeToTray          bool           `json:"minimizeToTray"`
	SystemNotifications     bool           `json:"systemNotifications"`
	ClipboardMonitor        bool           `json:"clipboardMonitor"`
	PreventSleepWhileDL     bool           `json:"preventSleepWhileDownloading"`
	PostDownloadAction      PostDownloadAction `json:"postDownloadAction,omitempty"`
	ProviderSafeCapEnabled  bool           `json:"providerSafeCapEnabled"`
	ProviderThreadOverrides map[string]int `json:"providerThreadOverrides,omitempty"`
	LiquidGlassEnabled      bool           `json:"liquidGlassEnabled"`
	UIStyle                 string         `json:"uiStyle,omitempty"`
	ThemeColor              string         `json:"themeColor,omitempty"`
	ContrastLevel           int            `json:"contrastLevel,omitempty"`
	MotionLevel             int            `json:"motionLevel,omitempty"`
	FileNameMultiLine       bool           `json:"fileNameMultiLine,omitempty"`
	HideUnloggedDrives      bool           `json:"hideUnloggedDrives,omitempty"`
	ShowSettingHints        bool           `json:"showSettingHints,omitempty"`
	CloudThumbnails         bool           `json:"cloudThumbnails,omitempty"`
	DriveOrder              []string       `json:"driveOrder,omitempty"`
	AutoRetryFailed         bool           `json:"autoRetryFailed,omitempty"`
	RetryCount              int            `json:"retryCount,omitempty"`
	DynamicColor            bool           `json:"dynamicColor,omitempty"`
	EngineImpl              string         `json:"engineImpl,omitempty"`
	PrewarmConnections      bool           `json:"prewarmConnections,omitempty"`
	SlowStartEnabled        bool           `json:"slowStartEnabled,omitempty"`
	DynamicSplit            bool           `json:"dynamicSplit,omitempty"`
	TailStealing            bool           `json:"tailStealing,omitempty"`
	AdaptiveThroughput      bool           `json:"adaptiveThroughput,omitempty"`
	BlockSizeMB             int            `json:"blockSizeMb,omitempty"`
	MaxConnectionsPerHost   int            `json:"maxConnectionsPerHost,omitempty"`
	TrustWeakValidator      bool           `json:"trustWeakValidator,omitempty"`
	ConnectTimeoutSec       int            `json:"connectTimeoutSec,omitempty"`
	ReadTimeoutSec          int            `json:"readTimeoutSec,omitempty"`
	NotificationShowSpeed   bool           `json:"notificationShowSpeed"`
	AutoUIDensity           bool           `json:"autoUiDensity"`
	UIFontScale             float64        `json:"uiFontScale,omitempty"`
	UISpacingScale          float64        `json:"uiSpacingScale,omitempty"`
	AppIconVariant          int            `json:"appIconVariant,omitempty"`
	CustomSeedHex           string         `json:"customSeedHex,omitempty"`
	AutoCheckUpdate         bool           `json:"autoCheckUpdate"`
	AcceptPrereleaseUpdate  bool           `json:"acceptPrereleaseUpdate,omitempty"`
	IgnoredUpdateVersion    string         `json:"ignoredUpdateVersion,omitempty"`
	UpdateCheckFrequency    string         `json:"updateCheckFrequency,omitempty"`
	UpdateRemindWindow      string         `json:"updateRemindWindow,omitempty"`
	AutoCategorizeDownloads bool           `json:"autoCategorizeDownloads,omitempty"`
	AutoExtractZip          bool           `json:"autoExtractZip,omitempty"`
	AutoCaptureDirectLinks  bool           `json:"autoCaptureDirectLinks,omitempty"`
	QuickThrottleMB         float64        `json:"quickThrottleMb,omitempty"`
	ScheduleEnabled         bool           `json:"scheduleEnabled,omitempty"`
	ScheduleStartHour       int            `json:"scheduleStartHour,omitempty"`
	ScheduleEndHour         int            `json:"scheduleEndHour,omitempty"`
}

// SafeTaskSnapshot 是脱敏后的任务快照记录（排除所有请求头、账号 ID 及 URL 查询签名）。
type SafeTaskSnapshot struct {
	StableID       string `json:"stableId"`
	DisplayName    string `json:"displayName"`
	SourcePlatform string `json:"sourcePlatform"`
	LocalPath      string `json:"localPath,omitempty"`
	SanitizedURL   string `json:"sanitizedUrl,omitempty"`
	TotalBytes     int64  `json:"totalBytes"`
	Downloaded     uint64 `json:"downloaded"`
	State          uint32 `json:"state"`
	CreatedAt      int64  `json:"createdAt"`
}

// MigrationSnapshot 为 schemaVersion=2 的本地非敏感迁移快照。
type MigrationSnapshot struct {
	SchemaVersion  int                  `json:"schemaVersion"`
	MigrationID    string               `json:"migrationId"`
	AppVersion     string               `json:"appVersion"`
	CreatedAtUnix  int64                `json:"createdAtUnix"`
	Settings       SafeSettingsSnapshot `json:"settings"`
	Tasks          []SafeTaskSnapshot   `json:"tasks"`
	ChecksumSHA256 string               `json:"checksumSha256"`
}

var (
	kernel32Migration       = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpaceExW = kernel32Migration.NewProc("GetDiskFreeSpaceExW")
)

// AvailableDiskBytes 查询目标目录所在磁盘的真实可用字节数（Windows 通过 GetDiskFreeSpaceExW）。
func AvailableDiskBytes(dir string) uint64 {
	target := strings.TrimSpace(dir)
	if target == "" {
		return 0
	}
	target = filepath.Clean(target)
	for {
		if _, err := os.Stat(target); err == nil {
			break
		}
		parent := filepath.Dir(target)
		if parent == target {
			if vol := filepath.VolumeName(dir); vol != "" {
				target = vol + `\`
			}
			break
		}
		target = parent
	}
	if procGetDiskFreeSpaceExW.Find() != nil {
		return 0
	}
	ptr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return 0
	}
	var freeAvail uint64
	r1, _, _ := procGetDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeAvail)),
		0,
		0,
	)
	if r1 == 0 {
		return 0
	}
	return freeAvail
}

func normalizeUpdateCheckFrequency(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "startup":
		return "startup"
	case "weekly":
		return "weekly"
	case "manual":
		return "manual"
	case "daily", "":
		return "daily"
	default:
		return "daily"
	}
}

func normalizeUpdateRemindWindow(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "daytime":
		return "daytime"
	case "evening":
		return "evening"
	case "anytime", "":
		return "anytime"
	default:
		return "anytime"
	}
}

// ShouldAutoCheckUpdate 判断当前时刻与频率/时段设置下是否应自动检查更新（YG-2.8.15-004/009）。
func ShouldAutoCheckUpdate(cfg Settings, now time.Time) bool {
	if !cfg.AutoCheckUpdate {
		return false
	}
	freq := normalizeUpdateCheckFrequency(cfg.UpdateCheckFrequency)
	if freq == "manual" {
		return false
	}
	window := normalizeUpdateRemindWindow(cfg.UpdateRemindWindow)
	hour := now.Hour()
	switch window {
	case "daytime":
		if hour < 9 || hour >= 18 {
			return false
		}
	case "evening":
		if hour < 18 || hour >= 23 {
			return false
		}
	}
	if cfg.LastUpdateCheckUnix <= 0 {
		return true
	}
	elapsed := now.Unix() - cfg.LastUpdateCheckUnix
	if elapsed < 0 {
		return true
	}
	switch freq {
	case "startup":
		return true
	case "daily":
		return elapsed >= 24*3600
	case "weekly":
		return elapsed >= 7*24*3600
	default:
		return elapsed >= 24*3600
	}
}

// IsVersionSkipped 规范化比较当前发布标签是否已被用户跳过（YG-2.8.15-010）。
func IsVersionSkipped(tag, skipped string) bool {
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.TrimPrefix(s, "v")
		return strings.TrimSpace(s)
	}
	nt := norm(tag)
	ns := norm(skipped)
	if nt == "" || ns == "" {
		return false
	}
	return nt == ns
}

func checkDownloadDirHealth(dir string) (bool, string) {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return false, "未配置默认下载目录"
	}
	clean := filepath.Clean(trimmed)
	st, err := os.Stat(clean)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if mkErr := os.MkdirAll(clean, 0o755); mkErr != nil {
				return false, fmt.Sprintf("下载目录不存在且无法创建：%v", mkErr)
			}
		} else {
			return false, fmt.Sprintf("下载目录不可访问：%v", err)
		}
	} else if !st.IsDir() {
		return false, "默认下载路径不是目录"
	}
	probe := filepath.Join(clean, ".yunget-write-probe-"+randomHex16())
	if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
		return false, fmt.Sprintf("下载目录不可写：%v", err)
	}
	_ = os.Remove(probe)
	return true, "下载目录正常且可写：" + clean
}

func stableTaskID(rec DownloadRecord, idx int) string {
	id := strings.TrimSpace(rec.ID)
	if id != "" {
		if strings.HasPrefix(id, "legacy-win-") {
			return id
		}
		return "legacy-win-" + id
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s|%d", idx, rec.FileName, rec.SavePath, rec.CreatedAt)))
	return "legacy-win-" + hex.EncodeToString(h[:6])
}

func inferTaskDisplayName(rec DownloadRecord) string {
	if name := strings.TrimSpace(rec.FileName); name != "" {
		return name
	}
	if p := strings.TrimSpace(rec.SavePath); p != "" {
		if base := filepath.Base(filepath.Clean(p)); base != "" && base != "." && base != string(filepath.Separator) {
			return base
		}
	}
	return "未命名任务"
}

func inferTaskPlatform(rec DownloadRecord) string {
	if p := strings.TrimSpace(rec.Platform); p != "" {
		return p
	}
	if l := strings.TrimSpace(rec.SourceLabel); l != "" {
		return l
	}
	if u, err := url.Parse(strings.TrimSpace(rec.URL)); err == nil && u.Host != "" {
		return strings.ToLower(u.Hostname())
	}
	return "direct"
}

func sanitizeTaskURLForSnapshot(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	return u.String()
}

func formatBatchSummary(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var sum MigrationBatchSummary
	if err := json.Unmarshal([]byte(raw), &sum); err != nil {
		return ""
	}
	shortSHA := sum.SHA256
	if len(shortSHA) > 12 {
		shortSHA = shortSHA[:12]
	}
	return fmt.Sprintf("批次 %s · %d 项任务 · SHA256 %s", sum.MigrationID, sum.TaskCount, shortSHA)
}

func buildSafeSettingsSnapshot(cfg Settings) SafeSettingsSnapshot {
	var overrides map[string]int
	if len(cfg.ProviderThreadOverrides) > 0 {
		overrides = make(map[string]int, len(cfg.ProviderThreadOverrides))
		for k, v := range cfg.ProviderThreadOverrides {
			overrides[k] = v
		}
	}
	var driveOrder []string
	if len(cfg.DriveOrder) > 0 {
		driveOrder = make([]string, len(cfg.DriveOrder))
		copy(driveOrder, cfg.DriveOrder)
	}
	return SafeSettingsSnapshot{
		DownloadDir:             cfg.DownloadDir,
		ThemeMode:               cfg.ThemeMode,
		HTTPPolicy:              cfg.HTTPPolicy,
		MaxConcurrentTasks:      cfg.MaxConcurrentTasks,
		GlobalThreads:           cfg.GlobalThreads,
		SpeedLimitMBPerSec:      cfg.SpeedLimitMBPerSec,
		ConflictPolicy:          cfg.ConflictPolicy,
		GitHubMirrorPrefix:      cfg.GitHubMirrorPrefix,
		MinimizeToTray:          cfg.MinimizeToTray,
		SystemNotifications:     cfg.SystemNotifications,
		ClipboardMonitor:        cfg.ClipboardMonitor,
		PreventSleepWhileDL:     cfg.PreventSleepWhileDL,
		PostDownloadAction:      cfg.PostDownloadAction,
		ProviderSafeCapEnabled:  cfg.ProviderSafeCapEnabled,
		ProviderThreadOverrides: overrides,
		LiquidGlassEnabled:      cfg.LiquidGlassEnabled,
		UIStyle:                 cfg.UIStyle,
		ThemeColor:              cfg.ThemeColor,
		ContrastLevel:           cfg.ContrastLevel,
		MotionLevel:             cfg.MotionLevel,
		FileNameMultiLine:       cfg.FileNameMultiLine,
		HideUnloggedDrives:      cfg.HideUnloggedDrives,
		ShowSettingHints:        cfg.ShowSettingHints,
		CloudThumbnails:         cfg.CloudThumbnails,
		DriveOrder:              driveOrder,
		AutoRetryFailed:         cfg.AutoRetryFailed,
		RetryCount:              cfg.RetryCount,
		DynamicColor:            cfg.DynamicColor,
		EngineImpl:              cfg.EngineImpl,
		PrewarmConnections:      cfg.PrewarmConnections,
		SlowStartEnabled:        cfg.SlowStartEnabled,
		DynamicSplit:            cfg.DynamicSplit,
		TailStealing:            cfg.TailStealing,
		AdaptiveThroughput:      cfg.AdaptiveThroughput,
		BlockSizeMB:             cfg.BlockSizeMB,
		MaxConnectionsPerHost:   cfg.MaxConnectionsPerHost,
		TrustWeakValidator:      cfg.TrustWeakValidator,
		ConnectTimeoutSec:       cfg.ConnectTimeoutSec,
		ReadTimeoutSec:          cfg.ReadTimeoutSec,
		NotificationShowSpeed:   cfg.NotificationShowSpeed,
		AutoUIDensity:           cfg.AutoUIDensity,
		UIFontScale:             cfg.UIFontScale,
		UISpacingScale:          cfg.UISpacingScale,
		AppIconVariant:          cfg.AppIconVariant,
		CustomSeedHex:           cfg.CustomSeedHex,
		AutoCheckUpdate:         cfg.AutoCheckUpdate,
		AcceptPrereleaseUpdate:  cfg.AcceptPrereleaseUpdate,
		IgnoredUpdateVersion:    cfg.IgnoredUpdateVersion,
		UpdateCheckFrequency:    normalizeUpdateCheckFrequency(cfg.UpdateCheckFrequency),
		UpdateRemindWindow:      normalizeUpdateRemindWindow(cfg.UpdateRemindWindow),
		AutoCategorizeDownloads: cfg.AutoCategorizeDownloads,
		AutoExtractZip:          cfg.AutoExtractZip,
		AutoCaptureDirectLinks:  cfg.AutoCaptureDirectLinks,
		QuickThrottleMB:         cfg.QuickThrottleMB,
		ScheduleEnabled:         cfg.ScheduleEnabled,
		ScheduleStartHour:       cfg.ScheduleStartHour,
		ScheduleEndHour:         cfg.ScheduleEndHour,
	}
}

func computeSnapshotChecksum(snap MigrationSnapshot) (string, error) {
	copySnap := snap
	copySnap.ChecksumSHA256 = ""
	raw, err := json.Marshal(copySnap)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func sanitizeMigrationID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "snapshot"
	}
	var b strings.Builder
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), ".")
	if out == "" {
		return "snapshot"
	}
	return out
}

func containsString(list []string, target string) bool {
	for _, x := range list {
		if x == target {
			return true
		}
	}
	return false
}

// RunUpgradeSelfCheck 执行升级自检，核对目录、任务历史、磁盘空间与未完成迁移标记。
func (s *Store) RunUpgradeSelfCheck(appVersion string) SelfCheckReport {
	cfg := s.Settings()
	tasks := s.Tasks()

	healthy, summary := checkDownloadDirHealth(cfg.DownloadDir)
	spaceDir := cfg.DownloadDir
	if strings.TrimSpace(spaceDir) == "" {
		spaceDir = s.dir
	}
	avail := AvailableDiskBytes(spaceDir)
	report := SelfCheckReport{
		AppVersion:             strings.TrimSpace(appVersion),
		TotalTasks:             len(tasks),
		DownloadDirHealthy:     healthy,
		DownloadDirSummary:     summary,
		AvailableBytes:         avail,
		LowSpace:               avail < DefaultMinFreeBytes,
		InterruptedMigrationID: strings.TrimSpace(cfg.PendingMigrationID),
		LastBatchSummary:       formatBatchSummary(cfg.LastMigrationBatchJSON),
		TaskRecords:            make([]TaskAuditItem, 0, len(tasks)),
	}

	for i, rec := range tasks {
		localPath := ""
		if p := strings.TrimSpace(rec.SavePath); p != "" {
			localPath = filepath.Clean(p)
		}
		fileExists := false
		if localPath != "" {
			if st, err := os.Stat(localPath); err == nil && !st.IsDir() {
				fileExists = true
			}
		}
		switch rec.State {
		case taskStateQueued, taskStateProbing, taskStateTransferring, taskStatePausing, taskStateVerifying:
			report.ActiveTasks++
		case taskStatePaused:
			report.PausedTasks++
		case taskStateCompleted:
			report.CompletedTasks++
		}
		needsReassoc := rec.State == taskStateCompleted && !fileExists
		if needsReassoc {
			report.MissingFileTasks++
		}
		report.TaskRecords = append(report.TaskRecords, TaskAuditItem{
			TaskID:           rec.ID,
			StableID:         stableTaskID(rec, i),
			DisplayName:      inferTaskDisplayName(rec),
			SourcePlatform:   inferTaskPlatform(rec),
			LocalPath:        localPath,
			State:            rec.State,
			FileExists:       fileExists,
			NeedsReassociate: needsReassoc,
		})
	}
	return report
}

// ExportLocalSnapshot 以白名单 + SHA-256 + 原子替换导出非敏感本地快照。
func (s *Store) ExportLocalSnapshot(appVersion, migrationID, outDir string, minFreeBytes uint64) SnapshotExportResult {
	migrationID = strings.TrimSpace(migrationID)
	if migrationID == "" {
		migrationID = "mig-" + randomHex16()
	}
	outDir = strings.TrimSpace(outDir)
	if outDir == "" {
		outDir = filepath.Join(s.dir, "migration_snapshots")
	}
	if minFreeBytes == 0 {
		minFreeBytes = DefaultMinFreeBytes
	}

	fileName := "snapshot-" + sanitizeMigrationID(migrationID) + ".json"
	targetPath := filepath.Join(outDir, fileName)

	cfg := s.Settings()
	// 幂等跳过（YG-2.8.15-019）
	if containsString(cfg.CompletedMigrationIDs, migrationID) {
		if existing, err := os.ReadFile(targetPath); err == nil && len(existing) > 0 {
			sum := sha256.Sum256(existing)
			return SnapshotExportResult{
				OK:           true,
				Skipped:      true,
				Path:         targetPath,
				SHA256:       hex.EncodeToString(sum[:]),
				MigrationID:  migrationID,
				BatchSummary: formatBatchSummary(cfg.LastMigrationBatchJSON),
			}
		}
	}

	// 低空间中止保护（YG-2.8.15-016）
	avail := AvailableDiskBytes(outDir)
	if avail < minFreeBytes {
		return SnapshotExportResult{
			OK:          false,
			LowSpace:    true,
			MigrationID: migrationID,
			Error:       fmt.Sprintf("磁盘可用空间不足（剩余 %d 字节，至少需要 %d 字节），已中止导出并保护原数据", avail, minFreeBytes),
		}
	}

	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return SnapshotExportResult{
			OK:          false,
			MigrationID: migrationID,
			Error:       fmt.Sprintf("创建快照目录失败：%v", err),
		}
	}

	// 写入进行中标记（YG-2.8.15-017）
	if err := s.UpdateSettings(func(st *Settings) {
		st.PendingMigrationID = migrationID
	}); err != nil {
		return SnapshotExportResult{
			OK:          false,
			MigrationID: migrationID,
			Error:       fmt.Sprintf("记录迁移标记失败：%v", err),
		}
	}

	rollbackPending := func() {
		_ = s.UpdateSettings(func(st *Settings) {
			if st.PendingMigrationID == migrationID {
				st.PendingMigrationID = ""
			}
		})
	}

	tasks := s.Tasks()
	safeTasks := make([]SafeTaskSnapshot, 0, len(tasks))
	for i, rec := range tasks {
		localPath := ""
		if p := strings.TrimSpace(rec.SavePath); p != "" {
			localPath = filepath.Clean(p)
		}
		safeTasks = append(safeTasks, SafeTaskSnapshot{
			StableID:       stableTaskID(rec, i),
			DisplayName:    inferTaskDisplayName(rec),
			SourcePlatform: inferTaskPlatform(rec),
			LocalPath:      localPath,
			SanitizedURL:   sanitizeTaskURLForSnapshot(rec.URL),
			TotalBytes:     rec.TotalBytes,
			Downloaded:     rec.Downloaded,
			State:          rec.State,
			CreatedAt:      rec.CreatedAt,
		})
	}

	nowUnix := time.Now().Unix()
	snap := MigrationSnapshot{
		SchemaVersion: MigrationSchemaVersion,
		MigrationID:   migrationID,
		AppVersion:    strings.TrimSpace(appVersion),
		CreatedAtUnix: nowUnix,
		Settings:      buildSafeSettingsSnapshot(cfg),
		Tasks:         safeTasks,
	}
	checksum, err := computeSnapshotChecksum(snap)
	if err != nil {
		rollbackPending()
		return SnapshotExportResult{OK: false, MigrationID: migrationID, Error: fmt.Sprintf("计算校验和失败：%v", err)}
	}
	snap.ChecksumSHA256 = checksum

	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		rollbackPending()
		return SnapshotExportResult{OK: false, MigrationID: migrationID, Error: fmt.Sprintf("序列化快照失败：%v", err)}
	}

	// 同目录 .tmp → Sync() → 原子替换（YG-2.8.15-018）
	tmpPath := targetPath + ".tmp"
	if err := writeFileSync(tmpPath, data, 0o600); err != nil {
		_ = os.Remove(tmpPath)
		rollbackPending()
		return SnapshotExportResult{OK: false, MigrationID: migrationID, Error: fmt.Sprintf("写入临时快照失败：%v", err)}
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		rollbackPending()
		return SnapshotExportResult{OK: false, MigrationID: migrationID, Error: fmt.Sprintf("原子替换快照失败：%v", err)}
	}

	batch := MigrationBatchSummary{
		MigrationID:   migrationID,
		AppVersion:    strings.TrimSpace(appVersion),
		CreatedAtUnix: nowUnix,
		FileName:      fileName,
		SHA256:        checksum,
		TaskCount:     len(safeTasks),
		ExportedKeys:  57,
	}
	batchRaw, _ := json.Marshal(batch)
	batchJSON := string(batchRaw)
	if err := s.UpdateSettings(func(st *Settings) {
		st.LastMigrationBatchJSON = batchJSON
		if !containsString(st.CompletedMigrationIDs, migrationID) {
			st.CompletedMigrationIDs = append(st.CompletedMigrationIDs, migrationID)
		}
		if st.PendingMigrationID == migrationID {
			st.PendingMigrationID = ""
		}
	}); err != nil {
		return SnapshotExportResult{
			OK:          false,
			Path:        targetPath,
			SHA256:      checksum,
			MigrationID: migrationID,
			Error:       fmt.Sprintf("快照已写入但更新批次状态失败：%v", err),
		}
	}

	return SnapshotExportResult{
		OK:           true,
		Path:         targetPath,
		SHA256:       checksum,
		MigrationID:  migrationID,
		BatchSummary: formatBatchSummary(batchJSON),
	}
}

func cloneSettings(src Settings) Settings {
	cp := src
	if src.ProviderThreadOverrides != nil {
		cp.ProviderThreadOverrides = make(map[string]int, len(src.ProviderThreadOverrides))
		for k, v := range src.ProviderThreadOverrides {
			cp.ProviderThreadOverrides[k] = v
		}
	}
	if src.DriveOrder != nil {
		cp.DriveOrder = make([]string, len(src.DriveOrder))
		copy(cp.DriveOrder, src.DriveOrder)
	}
	if src.CompletedMigrationIDs != nil {
		cp.CompletedMigrationIDs = make([]string, len(src.CompletedMigrationIDs))
		copy(cp.CompletedMigrationIDs, src.CompletedMigrationIDs)
	}
	return cp
}

// RestoreSettingsFromSnapshot 校验 schemaVersion 与 SHA-256 后白名单恢复非敏感设置，异常自动回滚。
func (s *Store) RestoreSettingsFromSnapshot(rawJSON string) SnapshotRestoreResult {
	var snap MigrationSnapshot
	if err := json.Unmarshal([]byte(rawJSON), &snap); err != nil {
		return SnapshotRestoreResult{OK: false, Error: fmt.Sprintf("快照 JSON 解析失败：%v", err)}
	}
	if snap.SchemaVersion <= 0 || snap.SchemaVersion > MigrationSchemaVersion {
		return SnapshotRestoreResult{
			OK:            false,
			SchemaVersion: snap.SchemaVersion,
			Error:         fmt.Sprintf("不支持的快照 schemaVersion：%d（最大支持 %d）", snap.SchemaVersion, MigrationSchemaVersion),
		}
	}
	expected, err := computeSnapshotChecksum(snap)
	if err != nil {
		return SnapshotRestoreResult{OK: false, SchemaVersion: snap.SchemaVersion, Error: fmt.Sprintf("校验快照哈希失败：%v", err)}
	}
	actual := strings.ToLower(strings.TrimSpace(snap.ChecksumSHA256))
	if actual == "" || actual != expected {
		return SnapshotRestoreResult{
			OK:            false,
			SchemaVersion: snap.SchemaVersion,
			RolledBack:    true,
			Error:         "快照 SHA-256 校验失败，已保持原设置不变",
		}
	}

	s.mu.Lock()
	backup := cloneSettings(s.state.Settings)
	src := snap.Settings
	cur := &s.state.Settings
	var keys []string
	if strings.TrimSpace(src.DownloadDir) != "" {
		cur.DownloadDir = src.DownloadDir
		keys = append(keys, "downloadDir")
	}
	if src.ThemeMode != "" {
		cur.ThemeMode = src.ThemeMode
		keys = append(keys, "themeMode")
	}
	cur.HTTPPolicy = src.HTTPPolicy
	keys = append(keys, "httpPolicy")
	if src.MaxConcurrentTasks > 0 {
		if src.MaxConcurrentTasks > 8 {
			cur.MaxConcurrentTasks = 8
		} else {
			cur.MaxConcurrentTasks = src.MaxConcurrentTasks
		}
		keys = append(keys, "maxConcurrentTasks")
	}
	if src.GlobalThreads > 0 {
		cur.GlobalThreads = src.GlobalThreads
		keys = append(keys, "globalThreads")
	}
	cur.SpeedLimitMBPerSec = src.SpeedLimitMBPerSec
	if src.ConflictPolicy != "" {
		cur.ConflictPolicy = src.ConflictPolicy
		keys = append(keys, "conflictPolicy")
	}
	cur.GitHubMirrorPrefix = src.GitHubMirrorPrefix
	cur.MinimizeToTray = src.MinimizeToTray
	cur.SystemNotifications = src.SystemNotifications
	cur.ClipboardMonitor = src.ClipboardMonitor
	cur.PreventSleepWhileDL = src.PreventSleepWhileDL
	if src.PostDownloadAction != "" {
		cur.PostDownloadAction = src.PostDownloadAction
		keys = append(keys, "postDownloadAction")
	}
	cur.ProviderSafeCapEnabled = src.ProviderSafeCapEnabled
	if src.ProviderThreadOverrides != nil {
		cp := make(map[string]int, len(src.ProviderThreadOverrides))
		for k, v := range src.ProviderThreadOverrides {
			cp[k] = v
		}
		cur.ProviderThreadOverrides = cp
		keys = append(keys, "providerThreadOverrides")
	}
	cur.LiquidGlassEnabled = src.LiquidGlassEnabled
	if src.UIStyle != "" {
		cur.UIStyle = src.UIStyle
	}
	if src.ThemeColor != "" {
		cur.ThemeColor = src.ThemeColor
	}
	cur.ContrastLevel = src.ContrastLevel
	cur.MotionLevel = src.MotionLevel
	cur.FileNameMultiLine = src.FileNameMultiLine
	cur.HideUnloggedDrives = src.HideUnloggedDrives
	cur.ShowSettingHints = src.ShowSettingHints
	cur.CloudThumbnails = src.CloudThumbnails
	if src.DriveOrder != nil {
		cur.DriveOrder = make([]string, len(src.DriveOrder))
		copy(cur.DriveOrder, src.DriveOrder)
	}
	cur.AutoRetryFailed = src.AutoRetryFailed
	cur.RetryCount = src.RetryCount
	cur.DynamicColor = src.DynamicColor
	if src.EngineImpl != "" {
		cur.EngineImpl = src.EngineImpl
		keys = append(keys, "engineImpl")
	}
	cur.PrewarmConnections = src.PrewarmConnections
	cur.SlowStartEnabled = src.SlowStartEnabled
	cur.DynamicSplit = src.DynamicSplit
	cur.TailStealing = src.TailStealing
	cur.AdaptiveThroughput = src.AdaptiveThroughput
	if src.BlockSizeMB >= 1 && src.BlockSizeMB <= 64 {
		cur.BlockSizeMB = src.BlockSizeMB
	}
	cur.MaxConnectionsPerHost = src.MaxConnectionsPerHost
	cur.TrustWeakValidator = src.TrustWeakValidator
	if src.ConnectTimeoutSec > 0 {
		cur.ConnectTimeoutSec = src.ConnectTimeoutSec
	}
	if src.ReadTimeoutSec > 0 {
		cur.ReadTimeoutSec = src.ReadTimeoutSec
	}
	cur.NotificationShowSpeed = src.NotificationShowSpeed
	cur.AutoUIDensity = src.AutoUIDensity
	if src.UIFontScale > 0 {
		cur.UIFontScale = src.UIFontScale
	}
	if src.UISpacingScale > 0 {
		cur.UISpacingScale = src.UISpacingScale
	}
	cur.AppIconVariant = src.AppIconVariant
	cur.CustomSeedHex = src.CustomSeedHex
	cur.AutoCheckUpdate = src.AutoCheckUpdate
	cur.AcceptPrereleaseUpdate = src.AcceptPrereleaseUpdate
	cur.IgnoredUpdateVersion = src.IgnoredUpdateVersion
	cur.UpdateCheckFrequency = normalizeUpdateCheckFrequency(src.UpdateCheckFrequency)
	cur.UpdateRemindWindow = normalizeUpdateRemindWindow(src.UpdateRemindWindow)
	keys = append(keys, "updateCheckFrequency", "updateRemindWindow")
	cur.AutoCategorizeDownloads = src.AutoCategorizeDownloads
	cur.AutoExtractZip = src.AutoExtractZip
	cur.AutoCaptureDirectLinks = src.AutoCaptureDirectLinks
	if src.QuickThrottleMB > 0 {
		cur.QuickThrottleMB = src.QuickThrottleMB
	}
	cur.ScheduleEnabled = src.ScheduleEnabled
	if src.ScheduleStartHour >= 0 && src.ScheduleStartHour <= 23 {
		cur.ScheduleStartHour = src.ScheduleStartHour
	}
	if src.ScheduleEndHour >= 0 && src.ScheduleEndHour <= 23 {
		cur.ScheduleEndHour = src.ScheduleEndHour
	}

	if err := s.saveLocked(); err != nil {
		s.state.Settings = backup
		s.mu.Unlock()
		return SnapshotRestoreResult{
			OK:            false,
			SchemaVersion: snap.SchemaVersion,
			RolledBack:    true,
			Error:         fmt.Sprintf("写入恢复设置失败，已回滚：%v", err),
		}
	}
	s.mu.Unlock()
	return SnapshotRestoreResult{
		OK:            true,
		SchemaVersion: snap.SchemaVersion,
		RestoredKeys:  keys,
	}
}

// ResetSafeSettingsToDefault 将下载/引擎/更新等安全设置恢复为推荐默认值，绝不动账号与历史记录。
func (s *Store) ResetSafeSettingsToDefault() error {
	return s.UpdateSettings(func(cur *Settings) {
		def := defaultSettings(s.dir)
		cur.DownloadDir = def.DownloadDir
		cur.ThemeMode = def.ThemeMode
		cur.HTTPPolicy = def.HTTPPolicy
		cur.MaxConcurrentTasks = def.MaxConcurrentTasks
		cur.GlobalThreads = def.GlobalThreads
		cur.SpeedLimitMBPerSec = def.SpeedLimitMBPerSec
		cur.ConflictPolicy = def.ConflictPolicy
		cur.GitHubMirrorPrefix = def.GitHubMirrorPrefix
		cur.MinimizeToTray = def.MinimizeToTray
		cur.SystemNotifications = def.SystemNotifications
		cur.ClipboardMonitor = def.ClipboardMonitor
		cur.PreventSleepWhileDL = def.PreventSleepWhileDL
		cur.PostDownloadAction = def.PostDownloadAction
		cur.ProviderSafeCapEnabled = def.ProviderSafeCapEnabled
		cur.ProviderThreadOverrides = map[string]int{}
		cur.LiquidGlassEnabled = def.LiquidGlassEnabled
		cur.UIStyle = def.UIStyle
		cur.ThemeColor = def.ThemeColor
		cur.ContrastLevel = def.ContrastLevel
		cur.MotionLevel = def.MotionLevel
		cur.FileNameMultiLine = def.FileNameMultiLine
		cur.HideUnloggedDrives = def.HideUnloggedDrives
		cur.ShowSettingHints = def.ShowSettingHints
		cur.CloudThumbnails = def.CloudThumbnails
		cur.AutoRetryFailed = def.AutoRetryFailed
		cur.RetryCount = def.RetryCount
		cur.DynamicColor = def.DynamicColor
		cur.EngineImpl = def.EngineImpl
		cur.PrewarmConnections = def.PrewarmConnections
		cur.SlowStartEnabled = def.SlowStartEnabled
		cur.DynamicSplit = def.DynamicSplit
		cur.TailStealing = def.TailStealing
		cur.AdaptiveThroughput = def.AdaptiveThroughput
		cur.BlockSizeMB = def.BlockSizeMB
		cur.MaxConnectionsPerHost = def.MaxConnectionsPerHost
		cur.TrustWeakValidator = def.TrustWeakValidator
		cur.ConnectTimeoutSec = def.ConnectTimeoutSec
		cur.ReadTimeoutSec = def.ReadTimeoutSec
		cur.NotificationShowSpeed = def.NotificationShowSpeed
		cur.AutoUIDensity = def.AutoUIDensity
		cur.UIFontScale = def.UIFontScale
		cur.UISpacingScale = def.UISpacingScale
		cur.AppIconVariant = def.AppIconVariant
		cur.CustomSeedHex = def.CustomSeedHex
		cur.AutoCheckUpdate = def.AutoCheckUpdate
		cur.AcceptPrereleaseUpdate = def.AcceptPrereleaseUpdate
		cur.IgnoredUpdateVersion = def.IgnoredUpdateVersion
		cur.UpdateCheckFrequency = def.UpdateCheckFrequency
		cur.UpdateRemindWindow = def.UpdateRemindWindow
		cur.AutoCategorizeDownloads = def.AutoCategorizeDownloads
		cur.AutoExtractZip = def.AutoExtractZip
		cur.AutoCaptureDirectLinks = def.AutoCaptureDirectLinks
		cur.QuickThrottleMB = def.QuickThrottleMB
		cur.QuickThrottleActive = def.QuickThrottleActive
		cur.ScheduleEnabled = def.ScheduleEnabled
		cur.ScheduleStartHour = def.ScheduleStartHour
		cur.ScheduleEndHour = def.ScheduleEndHour
	})
}

// ReassociateTaskFile 更新单条任务的本地文件关联路径并持久化（YG-2.8.15-007）。
func (s *Store) ReassociateTaskFile(taskID, newLocalPath string) error {
	taskID = strings.TrimSpace(taskID)
	newLocalPath = strings.TrimSpace(newLocalPath)
	if taskID == "" {
		return errors.New("taskID 不能为空")
	}
	if newLocalPath == "" {
		return errors.New("newLocalPath 不能为空")
	}
	cleanPath := filepath.Clean(newLocalPath)
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.state.Tasks {
		if s.state.Tasks[i].ID == taskID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("任务不存在：%s", taskID)
	}
	prev := s.state.Tasks[idx].SavePath
	s.state.Tasks[idx].SavePath = cleanPath
	if err := s.saveLocked(); err != nil {
		s.state.Tasks[idx].SavePath = prev
		return err
	}
	return nil
}

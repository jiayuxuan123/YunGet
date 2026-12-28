package uiapp

import (
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
	"github.com/jiayuxuan123/yunget-mygo/internal/updater"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	_ = st.UpdateSettings(func(s *store.Settings) {
		s.ConcurrencyNoticeSeenVer = policy.ConcurrencyNoticeVersion
		s.LastSeenWhatsNewVersion = version.Current
	})
	a := NewApp()
	a.mu.Lock()
	a.store = st
	a.tasks = nil
	a.showWhatsNew = false
	a.mu.Unlock()
	return a
}

func TestDesktopAndMobileLayoutsAllTabsAndModals(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	// 1. Desktop 1180x780：测试全部 4 个 Tab 与核心弹窗
	desktop := ui.NewTester(a.view, 1180, 780)
	for _, tab := range []int{TabResolve, TabDrive, TabDownload, TabSettings} {
		a.mu.Lock()
		a.currentTab = tab
		a.mu.Unlock()
		desktop.ClickAt(2, 2) // 触发重新布局
	}

	// 验证分盘并发弹窗、Ctrl+K 命令面板、账号管理弹窗、新建任务弹窗均无键冲突/零崩溃
	a.mu.Lock()
	a.showProviderConcurrency = true
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	a.showProviderConcurrency = false
	a.showCommandPalette = true
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	a.showCommandPalette = false
	a.openAccountDialogLocked("quark")
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	a.accountDialogKey = ""
	a.showNewDownload = true
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	// 验证深色 Astryx 主题 + 经典风格双色板 + Phase 2 弹窗（书签/公告/社区/插件市场）
	a.mu.Lock()
	a.showNewDownload = false
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.ThemeMode = store.ThemeDark
		s.UIStyle = "classic"
	})
	a.showBookmarks = true
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	a.showBookmarks = false
	a.showAnnouncements = true
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	a.showAnnouncements = false
	a.showCommunity = true
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	a.showCommunity = false
	a.showPluginMarket = true
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	a.showPluginMarket = false
	a.mu.Unlock()

	// 2. Mobile 390x844（Android 1:1 移动端界面）：测试全部 4 个底栏主 Tab 与全屏推入式二级页面
	mobile := ui.NewTester(a.view, 390, 844)
	for _, tab := range []int{TabResolve, TabDrive, TabDownload, TabSettings} {
		a.mu.Lock()
		a.mobileStack = nil
		a.currentTab = tab
		a.mu.Unlock()
		mobile.ClickAt(2, 2)
	}

	subPages := []string{
		"resolve_result", "theme", "engine", "engine_advanced",
		"network_config", "provider_concurrency", "add_download",
		"account_manager", "drive_order", "bookmarks", "history",
		"announcements", "community", "plugins", "plugin_editor",
		"webdav", "auth_backup", "logs", "about", "support",
		"onboarding", "update_page",
	}
	for _, sp := range subPages {
		a.mu.Lock()
		a.mobileStack = nil
		a.pushMobilePage(sp)
		a.mu.Unlock()
		mobile.ClickAt(2, 2)
	}

	// 验证直链导出与 PC 推送页、账号登录子页及 10 种主题色切换
	a.mu.Lock()
	a.mobileStack = nil
	a.exportLinkItem = &parser.ResolvedItem{Name: "demo.zip", Size: 1024 * 1024, Platform: "quark", URL: "https://example.com/demo.zip"}
	a.pushMobilePage("link_export")
	a.mu.Unlock()
	mobile.ClickAt(2, 2)

	a.mu.Lock()
	a.mobileStack = nil
	a.exportLinkItem = nil
	a.openAccountDialogLocked("quark")
	a.pushMobilePage("account_login")
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.ThemeMode = store.ThemeLight
		s.ThemeColor = "teal"
	})
	a.mu.Unlock()
	mobile.ClickAt(2, 2)

	// 3. 验证 2.7.48 经典风格 4 Tab、下载页 PageView 切换及全局 Sheet（批量菜单 / 删除确认 / 隐藏开发菜单）
	a.mu.Lock()
	a.mobileStack = nil
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.UIStyle = "classic"
		s.ThemeMode = store.ThemeSystem
	})
	a.mu.Unlock()
	for _, tab := range []int{TabResolve, TabDrive, TabDownload, TabSettings} {
		a.mu.Lock()
		a.currentTab = tab
		a.mu.Unlock()
		mobile.ClickAt(2, 2)
	}

	a.mu.Lock()
	_ = a.store.UpdateSettings(func(s *store.Settings) { s.UIStyle = "modern" })
	a.currentTab = TabDownload
	a.dlMoreMenuOpen = true
	a.mu.Unlock()
	mobile.ClickAt(2, 2)

	a.mu.Lock()
	a.dlMoreMenuOpen = false
	a.dlDeleteTargetID = "demo-task"
	a.mu.Unlock()
	mobile.ClickAt(2, 2)

	a.mu.Lock()
	a.dlDeleteTargetID = ""
	a.dlDeleteAllOpen = true
	a.mu.Unlock()
	mobile.ClickAt(2, 2)

	a.mu.Lock()
	a.dlDeleteAllOpen = false
	a.showDevMenu = true
	a.mu.Unlock()
	mobile.ClickAt(2, 2)
}

func TestDefaultSettingsParity2748(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	cfg := st.Settings()
	if cfg.ThemeMode != store.ThemeSystem {
		t.Errorf("ThemeMode = %q, want system", cfg.ThemeMode)
	}
	if cfg.MaxConcurrentTasks != 1 || cfg.GlobalThreads != 16 || cfg.RetryCount != 3 {
		t.Errorf("concurrency/retry = (%d,%d,%d), want (1,16,3)", cfg.MaxConcurrentTasks, cfg.GlobalThreads, cfg.RetryCount)
	}
	if !cfg.PrewarmConnections || cfg.SlowStartEnabled || !cfg.ClipboardMonitor || !cfg.PreventSleepWhileDL ||
		!cfg.NotificationShowSpeed || !cfg.CloudThumbnails || !cfg.AnonymousAnalyticsEnabled ||
		!cfg.ProviderSafeCapEnabled || cfg.ShowSettingHints || cfg.FileNameMultiLine || !cfg.AutoUIDensity {
		t.Errorf("2.7.48 default toggles mismatch: %+v", cfg)
	}
}

func TestRenderMobileScreenshots(t *testing.T) {
	outDir := os.Getenv("YUNGET_DUMP_SCREENSHOTS")
	if outDir == "" {
		return
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t)
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	// 注入与官网预览同等的演示账号与任务，便于逐像素对照官网 6 张实机截图
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.ThemeMode = store.ThemeSystem
		s.UIStyle = "modern"
		s.ThemeColor = "blue"
		s.PrewarmConnections = true
		s.RetryCount = 3
		s.EngineImpl = "turbodl"
	})
	_ = a.store.SaveAccountEx("quark", "工作资料", "主账号", "demo-ck-1", 96*1024*1024*1024, 512*1024*1024*1024, false)
	_ = a.store.SaveAccountEx("baidu", "照片与日常备份", "", "demo-ck-2", 320*1024*1024*1024, 1024*1024*1024*1024, false)
	a.mu.Lock()
	a.tasks = []store.DownloadRecord{
		{
			ID: "demo-1", FileName: "Ubuntu-24.04.2-desktop-amd64.iso", Platform: "quark", SourceLabel: "夸克网盘",
			TotalBytes: 6200 * 1024 * 1024, Downloaded: 3820 * 1024 * 1024, SpeedBytesSec: 48 * 1024 * 1024,
			ActiveConns: 16, Connections: 16, State: turbodl.StateTransferring,
		},
		{
			ID: "demo-2", FileName: "DesignAssets_2026_Final.zip", Platform: "baidu", SourceLabel: "百度网盘",
			TotalBytes: 1450 * 1024 * 1024, Downloaded: 620 * 1024 * 1024, SpeedBytesSec: 0,
			ActiveConns: 0, Connections: 4, State: turbodl.StatePaused,
		},
	}
	a.mu.Unlock()

	dump := func(name string) {
		img := ui.Render(a.view, 390, 844, 2.0)
		f, err := os.Create(filepath.Join(outDir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	shots := []struct {
		name    string
		tab     int
		sub     string
		classic bool
	}{
		{"resolve", TabResolve, "", false},
		{"drive", TabDrive, "", false},
		{"downloads", TabDownload, "", false},
		{"settings", TabSettings, "", false},
		{"theme", TabSettings, "theme", false},
		{"engine", TabSettings, "engine", false},
		{"classic_settings", TabSettings, "", true},
	}
	for _, sh := range shots {
		a.mu.Lock()
		_ = a.store.UpdateSettings(func(s *store.Settings) {
			if sh.classic {
				s.UIStyle = "classic"
			} else {
				s.UIStyle = "modern"
			}
		})
		a.currentTab = sh.tab
		a.mobileRouter = ui.NewRouter("/")
		a.mobileStack = nil
		if sh.sub != "" {
			a.mobileRouter.Replace("/" + sh.sub)
			a.mobileStack = []string{sh.sub}
		}
		a.mu.Unlock()
		dump(sh.name)
	}
}

type stubUIEngine struct {
	mu        sync.Mutex
	nextID    uint64
	submitted []turbodl.TaskOptions
	forgotten []uint64
	events    []turbodl.Event
	states    map[uint64]uint32
}

func newStubUIEngine() *stubUIEngine {
	return &stubUIEngine{states: map[uint64]uint32{}}
}

func (e *stubUIEngine) BackendName() string  { return "stub-ui" }
func (e *stubUIEngine) NativeLoaded() bool   { return true }
func (e *stubUIEngine) Capabilities() string { return "{}" }
func (e *stubUIEngine) Submit(_ context.Context, opts turbodl.TaskOptions) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.nextID++
	id := e.nextID
	e.submitted = append(e.submitted, opts)
	e.states[id] = turbodl.StateQueued
	return id, nil
}
func (e *stubUIEngine) SubmitMedia(ctx context.Context, opts turbodl.TaskOptions, _ uint32, _ uint32) (uint64, error) {
	return e.Submit(ctx, opts)
}
func (e *stubUIEngine) SubmitTorrent(_ context.Context, _, destDir, _ string, _ uint32) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.nextID++
	e.submitted = append(e.submitted, turbodl.TaskOptions{Destination: destDir})
	e.states[e.nextID] = turbodl.StateQueued
	return e.nextID, nil
}
func (e *stubUIEngine) ReplaceSource(uint64, string, map[string]string) error { return nil }
func (e *stubUIEngine) Control(taskID uint64, command uint32) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if command == turbodl.CmdCancel {
		e.states[taskID] = turbodl.StateCancelled
	}
	return nil
}
func (e *stubUIEngine) Forget(taskID uint64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.forgotten = append(e.forgotten, taskID)
	delete(e.states, taskID)
	return nil
}
func (e *stubUIEngine) Query(taskID uint64) (turbodl.Snapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	st, ok := e.states[taskID]
	if !ok {
		return turbodl.Snapshot{}, os.ErrNotExist
	}
	return turbodl.Snapshot{TaskID: taskID, State: st}, nil
}
func (e *stubUIEngine) Poll(maxEvents int) ([]turbodl.Event, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.events) == 0 {
		return nil, nil
	}
	n := min(maxEvents, len(e.events))
	out := append([]turbodl.Event(nil), e.events[:n]...)
	e.events = e.events[n:]
	return out, nil
}
func (e *stubUIEngine) SetSpeedLimit(uint64) error                           { return nil }
func (e *stubUIEngine) SetTaskSpeedLimit(uint64, uint64) error               { return nil }
func (e *stubUIEngine) ApplyTaskPolicy(uint64, turbodl.TaskPolicyUpdate) error { return nil }
func (e *stubUIEngine) SetMaxActiveTasks(uint32) error                       { return nil }
func (e *stubUIEngine) NotifyNetworkChanged() error                          { return nil }
func (e *stubUIEngine) QueryTransferStats(uint64) (turbodl.TransferStats, error) {
	return turbodl.TransferStats{}, nil
}
func (e *stubUIEngine) QueryHTTPMetrics(uint64) (turbodl.HTTPMetrics, error) {
	return turbodl.HTTPMetrics{}, nil
}
func (e *stubUIEngine) Close() error                                         { return nil }

func TestSanitizeDownloadFileName255RunesAndReserved(t *testing.T) {
	longBase := strings.Repeat("云", 280) + ".tar.gz"
	got := sanitizeDownloadFileName(longBase)
	if utf8.RuneCountInString(got) > 255 {
		t.Fatalf("expected <=255 runes, got %d", utf8.RuneCountInString(got))
	}
	if !strings.HasSuffix(got, ".gz") {
		t.Fatalf("expected extension preserved, got %q", got)
	}
	if res := sanitizeDownloadFileName("CON.txt"); !strings.HasPrefix(res, "_") {
		t.Fatalf("expected reserved name prefixed, got %q", res)
	}
}

func TestEnqueueUniqueKeysConflictKeepExistingAndBTFallbackDir(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		a.stopPollLoop()
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	stub := newStubUIEngine()
	a.mu.Lock()
	if a.engine != nil {
		_ = a.engine.Close()
	}
	a.engine = stub
	dlDir := t.TempDir()
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.DownloadDir = dlDir
		s.ConflictPolicy = store.ConflictAutoRename
	})
	for i := 0; i < 4; i++ {
		a.enqueueItemLocked(parser.ResolvedItem{Name: "batch.bin", URL: "https://example.com/batch.bin", Platform: "direct"})
	}
	if len(a.tasks) != 4 {
		t.Fatalf("expected 4 tasks queued, got %d", len(a.tasks))
	}
	seenIDs := map[string]bool{}
	seenPaths := map[string]bool{}
	for _, tk := range a.tasks {
		if seenIDs[tk.ID] {
			t.Fatalf("duplicate StableKey/ID: %q", tk.ID)
		}
		seenIDs[tk.ID] = true
		if seenPaths[tk.SavePath] {
			t.Fatalf("duplicate SavePath for in-flight tasks: %q", tk.SavePath)
		}
		seenPaths[tk.SavePath] = true
	}

	// ConflictKeepExisting 应跳过已存在文件
	keepFile := filepath.Join(dlDir, "already.bin")
	if err := os.WriteFile(keepFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.ConflictPolicy = store.ConflictKeepExisting
	})
	a.enqueueItemLocked(parser.ResolvedItem{Name: "already.bin", URL: "https://example.com/already.bin", Platform: "direct"})
	if len(a.tasks) != 4 || !strings.Contains(a.toastText, "已跳过已存在文件") {
		t.Fatalf("expected ConflictKeepExisting skip toast, tasks=%d toast=%q", len(a.tasks), a.toastText)
	}

	// BT 下载在 DownloadDir 为空时使用回退后的 dlDir（在 DataDir/downloads 下）
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.DownloadDir = ""
	})
	a.enqueueItemLocked(parser.ResolvedItem{Name: "demo.torrent", URL: "magnet:?xt=urn:btih:123456", Platform: "magnet"})
	a.mu.Unlock()

	stub.mu.Lock()
	btDst := stub.submitted[len(stub.submitted)-1].Destination
	stub.mu.Unlock()
	if !strings.HasPrefix(btDst, filepath.Join(a.store.DataDir(), "downloads")) {
		t.Fatalf("expected BT dir under fallback dlDir, got %q", btDst)
	}
}

func TestUIAppAsyncCancelForgetDeleteAndNoFirstFrameSpeedSpike(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		a.stopPollLoop()
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	stub := newStubUIEngine()
	a.mu.Lock()
	if a.engine != nil {
		_ = a.engine.Close()
	}
	a.engine = stub
	dlDir := t.TempDir()
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.DownloadDir = dlDir
	})
	a.enqueueItemLocked(parser.ResolvedItem{Name: "spike.bin", URL: "https://example.com/spike.bin", Platform: "direct"})
	rec := a.tasks[0]
	a.mu.Unlock()

	// 首帧断点恢复直接汇报 100MB 时不应算出速度尖峰
	stub.mu.Lock()
	stub.events = append(stub.events, turbodl.Event{
		Kind: turbodl.EventProgress,
		Snapshot: turbodl.Snapshot{
			TaskID:          rec.EngineTaskID,
			State:           turbodl.StateTransferring,
			DownloadedBytes: 100 << 20,
		},
	})
	stub.mu.Unlock()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		gotDL := a.tasks[0].Downloaded
		gotSpd := a.tasks[0].SpeedBytesSec
		a.mu.Unlock()
		if gotDL == 100<<20 {
			if gotSpd != 0 {
				t.Fatalf("expected first frame baseline speed=0, got %d", gotSpd)
			}
			break
		}
		time.Sleep(30 * time.Millisecond)
	}

	// 测试异步取消后终态再 Forget 与删除本地文件
	if err := os.WriteFile(rec.SavePath, []byte("part"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.speedHistory[rec.ID] = []uint64{100}
	a.autoRefreshed[rec.ID] = 1
	a.removeTaskByIDLocked(rec.ID, true)
	_, histLeft := a.speedHistory[rec.ID]
	_, refLeft := a.autoRefreshed[rec.ID]
	a.mu.Unlock()
	if histLeft || refLeft {
		t.Fatalf("expected speedHistory and autoRefreshed cleaned on remove")
	}

	stub.mu.Lock()
	stub.events = append(stub.events, turbodl.Event{
		Kind: turbodl.EventState,
		Snapshot: turbodl.Snapshot{
			TaskID: rec.EngineTaskID,
			State:  turbodl.StateCancelled,
		},
	})
	stub.mu.Unlock()

	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		stub.mu.Lock()
		fg := len(stub.forgotten)
		stub.mu.Unlock()
		_, statErr := os.Stat(rec.SavePath)
		if fg >= 1 && os.IsNotExist(statErr) {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("expected async Forget and local file deletion after StateCancelled")
}

func TestVersionPolicyUIEnforcementModes(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		a.stopPollLoop()
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	desktop := ui.NewTester(a.view, 1180, 780)
	mobile := ui.NewTester(a.view, 390, 844)

	// 1. warn 模式：宽窗和窄窗均可渲染顶部安全提示条
	a.mu.Lock()
	// 此处验证固定的策略视图，启动时的远端刷新可能覆盖测试数据。
	a.versionPolicyCheckedAt = time.Now()
	a.versionPolicy = updater.VersionPolicyVerdict{
		Status:            updater.PolicyStatusWarn,
		Title:             "发现安全修复更新",
		Message:           "建议尽快升级至 v2.9.0",
		TargetVersion:     "2.9.0",
		DownloadUrl:       "https://yunget.yunl.us.ci/download/",
		AllowBackupExport: true,
		TTLSeconds:        1800,
	}
	a.mu.Unlock()
	desktop.ClickAt(2, 2)
	mobile.ClickAt(2, 2)

	// 2. restrict 模式：禁用插件市场弹窗，核心设置页/窄屏渲染正常
	a.mu.Lock()
	a.versionPolicy.Status = updater.PolicyStatusRestrict
	a.currentTab = TabSettings
	a.showPluginMarket = true
	a.mu.Unlock()
	desktop.ClickAt(2, 2)
	a.mu.Lock()
	if a.showPluginMarket {
		a.mu.Unlock()
		t.Fatalf("expected showPluginMarket auto-closed under restrict policy")
	}
	a.mu.Unlock()
	mobile.ClickAt(2, 2)

	// 3. block / retire 模式：宽窗与窄窗展示阻断遮罩页、锁定解析、Esc 不关闭
	for _, st := range []string{updater.PolicyStatusBlock, updater.PolicyStatusRetire} {
		a.mu.Lock()
		a.versionPolicy = updater.VersionPolicyVerdict{
			Status:            st,
			Title:             "发现安全修复更新",
			Message:           "当前版本存在安全风险，请先备份再升级",
			TargetVersion:     "2.9.0",
			DownloadUrl:       "https://yunget.yunl.us.ci/download/",
			AllowBackupExport: true,
			TTLSeconds:        300,
		}
		a.rawInput = "https://pan.quark.cn/s/demo"
		a.startResolveLocked("")
		blockedBusy := a.resolveBusy
		a.mu.Unlock()
		if blockedBusy {
			t.Fatalf("expected startResolveLocked blocked under %s policy", st)
		}
		desktop.ClickAt(2, 2)
		mobile.ClickAt(2, 2)
		if !desktop.HasText("立即下载并安全升级") || !desktop.HasText("导出配置与加密备份") || !desktop.HasText("重新检查状态") {
			t.Fatalf("expected 3 action buttons on wide block overlay (%s)", st)
		}
		if !mobile.HasText("立即下载并安全升级") || !mobile.HasText("导出配置与加密备份") || !mobile.HasText("重新检查状态") {
			t.Fatalf("expected 3 action buttons on narrow block overlay (%s)", st)
		}
		desktop.Key(0, ui.KeyEscape)
		if !desktop.HasText("立即下载并安全升级") {
			t.Fatalf("expected Esc not to close %s overlay", st)
		}
		a.mu.Lock()
		stillBlocked := a.isPolicyBlockedLocked()
		a.mu.Unlock()
		if !stillBlocked {
			t.Fatalf("expected Esc not to dismiss %s overlay", st)
		}
	}

	// 4. 备份导出按钮：导出本地配置并打开 WebDAV 弹窗
	dlDir := t.TempDir()
	a.mu.Lock()
	_ = a.store.UpdateSettings(func(s *store.Settings) { s.DownloadDir = dlDir })
	a.openPolicyBackupExportLocked(a.store.Settings())
	showWD := a.showWebDAV
	a.mu.Unlock()
	if !showWD {
		t.Fatalf("expected WebDAV modal opened by openPolicyBackupExportLocked")
	}
	if _, err := os.Stat(filepath.Join(dlDir, "yunget-config-backup.json")); err != nil {
		t.Fatalf("expected local config backup exported: %v", err)
	}

	// 5. 重新检查状态：服务端放行后秒解阻断
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok","allowBackupExport":true,"ttlSeconds":1800}`))
	}))
	defer srv.Close()

	a.mu.Lock()
	a.showWebDAV = false
	a.versionPolicyBaseURL = srv.URL
	a.checkVersionPolicyLocked(true)
	a.mu.Unlock()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		blk := a.isPolicyBlockedLocked()
		a.mu.Unlock()
		if !blk {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected recheck to clear block policy")
}

func TestBuildDownloadTaskOptionsHonorsAdvancedEngineSettings(t *testing.T) {
	cfg := store.Settings{
		HTTPPolicy:            0,
		PrewarmConnections:    false,
		SlowStartEnabled:      false,
		AdaptiveThroughput:    false,
		DynamicSplit:          true,
		TailStealing:          true,
		BlockSizeMB:           8,
		MaxConnectionsPerHost: 32,
		AutoRetryFailed:       true,
		RetryCount:            7,
		ConnectTimeoutSec:     12,
		ReadTimeoutSec:        45,
		TrustWeakValidator:    false,
		IgnoreSSLCert:         true,
		CustomUserAgent:       "CustomAgent/1.0",
	}
	opts := buildDownloadTaskOptions(cfg, "https://example.com/a.bin", "a.bin", "k1", "", "cg", map[string]string{"Referer": "https://example.com/"}, 64)
	if opts.TransferFlags&turbodl.TransferAutoConcurrency != 0 {
		t.Fatalf("expected auto concurrency OFF when both AdaptiveThroughput & SlowStartEnabled are false")
	}
	if opts.TransferFlags&turbodl.TransferDisableDynamicSplit != 0 {
		t.Fatalf("expected dynamic split enabled")
	}
	if opts.TransferFlags&turbodl.TransferDisableTailAssist != 0 {
		t.Fatalf("expected tail assist enabled")
	}
	if opts.TransferFlags&turbodl.TransferRestartUnverifiableCache == 0 {
		t.Fatalf("expected restart unverifiable cache flag when TrustWeakValidator=false")
	}
	if opts.RequestWindowBytes != 8<<20 || opts.MaxConnectionsPerHost != 32 || opts.RetryCount != 7 || !opts.InsecureTLS {
		t.Fatalf("unexpected advanced options: %+v", opts)
	}
	if opts.Headers["User-Agent"] != "CustomAgent/1.0" {
		t.Fatalf("expected custom UA injected when absent, got %q", opts.Headers["User-Agent"])
	}

	// Platform-specific UA must never be overwritten by CustomUserAgent, and disabling switches sets disable flags.
	cfg.AdaptiveThroughput = true
	cfg.DynamicSplit = false
	cfg.TailStealing = false
	cfg.AutoRetryFailed = false
	cfg.TrustWeakValidator = true
	opts2 := buildDownloadTaskOptions(cfg, "https://dl.quark.cn/x.zip", "x.zip", "k2", "", "quark", map[string]string{"User-Agent": "QuarkPC/1.0"}, 64)
	if opts2.Headers["User-Agent"] != "QuarkPC/1.0" {
		t.Fatalf("expected platform UA preserved, got %q", opts2.Headers["User-Agent"])
	}
	if opts2.TransferFlags&turbodl.TransferAutoConcurrency == 0 ||
		opts2.TransferFlags&turbodl.TransferDisableDynamicSplit == 0 ||
		opts2.TransferFlags&turbodl.TransferDisableTailAssist == 0 ||
		opts2.TransferFlags&turbodl.TransferRestartUnverifiableCache != 0 {
		t.Fatalf("unexpected transfer flags: %d", opts2.TransferFlags)
	}
	if opts2.RetryCount != 0 {
		t.Fatalf("expected RetryCount=0 when AutoRetryFailed=false, got %d", opts2.RetryCount)
	}
}

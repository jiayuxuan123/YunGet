package uiapp

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	_ = st.UpdateSettings(func(s *store.Settings) {
		s.ConcurrencyNoticeSeenVer = policy.ConcurrencyNoticeVersion
	})
	a := NewApp()
	a.store = st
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

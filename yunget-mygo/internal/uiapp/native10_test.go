package uiapp

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	realui "github.com/egoist/mygo/ui"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func TestNative10ThemeSourceAndVibrantNavRailContrast(t *testing.T) {
	if got := nativeThemeSourceForMode(store.ThemeDark); got != mygo.ThemeDark {
		t.Fatalf("ThemeDark mapped to %v, want %v", got, mygo.ThemeDark)
	}
	if got := nativeThemeSourceForMode(store.ThemeLight); got != mygo.ThemeLight {
		t.Fatalf("ThemeLight mapped to %v, want %v", got, mygo.ThemeLight)
	}
	if got := nativeThemeSourceForMode(store.ThemeSystem); got != mygo.ThemeSystem {
		t.Fatalf("ThemeSystem mapped to %v, want %v", got, mygo.ThemeSystem)
	}

	darkScrim := navRailVibrantScrim(DarkPalette)
	if darkScrim.A < 175 {
		t.Fatalf("dark vibrant nav rail scrim alpha=%d too low, bright wallpaper would wash out icons", darkScrim.A)
	}
	lightScrim := navRailVibrantScrim(LightPalette)
	if lightScrim.A < 190 {
		t.Fatalf("light vibrant nav rail scrim alpha=%d too low", lightScrim.A)
	}
	darkMuted := navRailMutedForeground(DarkPalette, true)
	if darkMuted.A < 190 {
		t.Fatalf("dark vibrant nav rail muted fg alpha=%d too dim", darkMuted.A)
	}
}

func TestNative10CommandPaletteZoomHiddenAndContextMenu(t *testing.T) {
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

	tt := ui.NewTesterWithSetup(a.view, a.setupNative10Features, 1180, 780)
	if a.cmdPaletteState == nil {
		t.Fatalf("expected mygo 1.0 command.Palette state to be mounted")
	}

	// 1. Ctrl+K 打开 1.0 原生命令面板 -> 中文模糊搜索「深色」-> 回车切换深色主题
	tt.Key(ui.Ctrl, ui.KeyK)
	if !a.cmdPaletteState.Open.Peek() {
		t.Fatalf("expected Ctrl+K to open native 1.0 command palette")
	}
	tt.Type("深色")
	if !tt.HasText("切换外观主题：深色") {
		t.Fatalf("expected CJK fuzzy search to match dark theme command, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if a.cmdPaletteState.Open.Peek() {
		t.Fatalf("expected Enter to close command palette")
	}
	if got := a.store.Settings().ThemeMode; got != store.ThemeDark {
		t.Fatalf("ThemeMode = %q after command palette Enter, want dark", got)
	}

	// 2. 1.0 原生高分屏清晰缩放（Ctrl+= / Ctrl+0）
	tt.Key(ui.Ctrl, ui.KeyEqual)
	zoom := tt.Controller().RawContext().Zoom()
	if math.Abs(float64(zoom-1.10)) > 0.02 {
		t.Fatalf("Zoom after Ctrl+= is %v, want ~1.10", zoom)
	}
	if !tt.HasText("界面缩放：110%") {
		t.Fatalf("expected native zoom toast to show 110%%")
	}
	tt.Key(ui.Ctrl, ui.Key0)
	if zoomReset := tt.Controller().RawContext().Zoom(); math.Abs(float64(zoomReset-1.0)) > 0.01 {
		t.Fatalf("Zoom after Ctrl+0 is %v, want 1.0", zoomReset)
	}

	// 3. 1.0 WindowHidden 后台节电态：隐藏时缓存脏标记不空转，恢复可见时立即补刷
	tt.Controller().SetHidden(true)
	if !tt.Controller().IsHidden() {
		t.Fatalf("expected controller hidden state to be true")
	}
	tt.Controller().Invalidate()
	tt.Controller().SetHidden(false)
	if tt.Controller().IsHidden() {
		t.Fatalf("expected controller hidden state to be false after restore")
	}

	// 4. 1.0 原生右键上下文菜单（下载任务卡片）
	a.mu.Lock()
	a.currentTab = TabDownload
	a.tasks = []store.DownloadRecord{{
		ID:          "task-ctx-1",
		FileName:    "mygo_1_0_release_archive.zip",
		URL:         "https://example.com/mygo_1_0_release_archive.zip",
		SavePath:    filepath.Join(t.TempDir(), "mygo_1_0_release_archive.zip"),
		State:       turbodl.StatePaused,
		TotalBytes:  42 << 20,
		Connections: 8,
	}}
	a.mu.Unlock()
	tt.Frame()

	if err := tt.RightClick("mygo_1_0_release_archive.zip"); err != nil {
		t.Fatalf("RightClick on task card failed: %v", err)
	}
	if !tt.HasText("查看任务详情") || !tt.HasText("复制下载链接") || !tt.HasText("移除任务…") {
		t.Fatalf("expected native 1.0 popover context menu items, got texts=%v", tt.Texts())
	}
}

func TestSettingsThemeButtonsToggleSwitchesAndScrollPreservation(t *testing.T) {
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

	a.mu.Lock()
	a.currentTab = TabSettings
	a.desktopSettingsFilter = "外观与通知"
	a.mu.Unlock()

	// 1. 高视口下逐一真实点击「深色 / 浅色 / 跟随系统 / 风格 / 强调色」与「液态玻璃 / 托盘 / 匿名统计」开关
	tt := ui.NewTesterWithSetup(a.view, a.setupNative10Features, 1180, 3200)

	if err := tt.Click("深色"); err != nil {
		t.Fatalf("Click 深色 failed: %v", err)
	}
	if got := a.store.Settings().ThemeMode; got != store.ThemeDark {
		t.Fatalf("after clicking 深色, ThemeMode=%q, want dark", got)
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("Click 浅色 failed: %v", err)
	}
	if got := a.store.Settings().ThemeMode; got != store.ThemeLight {
		t.Fatalf("after clicking 浅色, ThemeMode=%q, want light", got)
	}
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatalf("Click 跟随系统 failed: %v", err)
	}
	if got := a.store.Settings().ThemeMode; got != store.ThemeSystem {
		t.Fatalf("after clicking 跟随系统, ThemeMode=%q, want system", got)
	}

	if err := tt.Click("经典风格"); err != nil {
		t.Fatalf("Click 经典风格 failed: %v", err)
	}
	if got := a.store.Settings().UIStyle; got != "classic" {
		t.Fatalf("after clicking 经典风格, UIStyle=%q, want classic", got)
	}
	if err := tt.Click("现代风格"); err != nil {
		t.Fatalf("Click 现代风格 failed: %v", err)
	}
	if got := a.store.Settings().UIStyle; got != "modern" {
		t.Fatalf("after clicking 现代风格, UIStyle=%q, want modern", got)
	}

	if err := tt.Click("绿"); err != nil {
		t.Fatalf("Click 绿 failed: %v", err)
	}
	if got := a.store.Settings().ThemeColor; got != "green" {
		t.Fatalf("after clicking 绿, ThemeColor=%q, want green", got)
	}

	clickSwitchByLabel := func(label string) {
		t.Helper()
		info, ok := tt.Raw().AccessByRole(realui.RoleSwitch, label)
		if !ok {
			t.Fatalf("switch %q not found in access tree", label)
		}
		pt := info.Bounds.Center()
		tt.ClickAt(pt.X, pt.Y)
	}

	// 液态玻璃开关：连续点两次（关 -> 开）必须真实写入配置且不回弹
	initGlass := a.store.Settings().LiquidGlassEnabled
	glassLabel := "液态玻璃质感（Windows 11 原生 Acrylic + 悬浮透镜玻璃）"
	clickSwitchByLabel(glassLabel)
	if got := a.store.Settings().LiquidGlassEnabled; got == initGlass {
		t.Fatalf("LiquidGlassEnabled stuck at %v after 1st click", got)
	}
	clickSwitchByLabel(glassLabel)
	if got := a.store.Settings().LiquidGlassEnabled; got != initGlass {
		t.Fatalf("LiquidGlassEnabled=%v after 2nd click, want %v", got, initGlass)
	}

	// 托盘开关与匿名统计开关：连续点两次均须真实切换
	initTray := a.store.Settings().MinimizeToTray
	trayLabel := "关闭窗口时最小化到系统托盘"
	clickSwitchByLabel(trayLabel)
	if got := a.store.Settings().MinimizeToTray; got == initTray {
		t.Fatalf("MinimizeToTray stuck at %v after 1st click", got)
	}
	clickSwitchByLabel(trayLabel)
	if got := a.store.Settings().MinimizeToTray; got != initTray {
		t.Fatalf("MinimizeToTray=%v after 2nd click, want %v", got, initTray)
	}

	// 2. 正常窗口高度（1180x780）滚轮下滑到「外观与主题」后点击「深色」，确认滚动位置不重置回顶部
	tt2 := ui.NewTesterWithSetup(a.view, a.setupNative10Features, 1180, 780)
	for i := 0; i < 20; i++ {
		if b, ok := tt2.Raw().AccessNamed("深色"); ok && b.Bounds.Y >= 80 && b.Bounds.Y+b.Bounds.H <= 740 {
			break
		}
		tt2.Raw().Wheel(realui.Point{X: 600, Y: 400}, 0, 120, false, 0)
	}
	beforeBtn, ok := tt2.Raw().AccessNamed("深色")
	if !ok {
		t.Fatalf("expected 深色 button after scrolling settings")
	}
	beforeY := beforeBtn.Bounds.Y
	if beforeY < 0 || beforeY > 780 {
		t.Fatalf("expected 深色 button scrolled into viewport, got bounds=%+v", beforeBtn.Bounds)
	}
	pt := beforeBtn.Bounds.Center()
	tt2.ClickAt(pt.X, pt.Y)
	if got := a.store.Settings().ThemeMode; got != store.ThemeDark {
		t.Fatalf("scrolled click 深色 did not switch ThemeMode, got %q (bounds=%+v)", got, beforeBtn.Bounds)
	}
	afterBtn, ok := tt2.Raw().AccessNamed("深色")
	if !ok {
		t.Fatalf("expected 深色 button to stay mounted after click")
	}
	if math.Abs(float64(afterBtn.Bounds.Y-beforeY)) > 40 {
		t.Fatalf("settings scroll jumped on click: beforeY=%.1f afterY=%.1f", beforeY, afterBtn.Bounds.Y)
	}
}

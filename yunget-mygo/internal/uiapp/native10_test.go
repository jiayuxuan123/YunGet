package uiapp

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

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

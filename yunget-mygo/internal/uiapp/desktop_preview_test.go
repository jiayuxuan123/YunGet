package uiapp

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func TestDesktopPreviews(t *testing.T) {
	dir := os.Getenv("YUNGET_DESKTOP_PREVIEWS")
	if dir == "" {
		t.Skip("set YUNGET_DESKTOP_PREVIEWS to export desktop renders")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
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
	const mib = 1 << 20
	a.tasks = []store.DownloadRecord{
		{ID: "iso", FileName: "Ubuntu-24.04.2-desktop-amd64.iso", SourceLabel: "直链下载", TotalBytes: 6200 * mib, Downloaded: 3820 * mib, SpeedBytesSec: 48 * mib, ActiveConns: 16, Connections: 16, State: turbodl.StateTransferring},
		{ID: "movie", FileName: "川西旅行 · 稻城亚丁 4K 影像合集.mp4", SourceLabel: "夸克网盘", TotalBytes: 2340 * mib, Downloaded: 560 * mib, SpeedBytesSec: 12 * mib, ActiveConns: 8, Connections: 16, State: turbodl.StateTransferring},
		{ID: "zip", FileName: "设计素材与项目归档 2026.zip", SourceLabel: "百度网盘", TotalBytes: 1450 * mib, Downloaded: 620 * mib, Connections: 4, State: turbodl.StatePaused},
		{ID: "pdf", FileName: "数字摄影后期基础教程.pdf", SourceLabel: "阿里云盘", TotalBytes: 82 * mib, Downloaded: 35 * mib, State: turbodl.StateFailed, ErrorMessage: "下载链接已过期，请刷新链接后重试"},
		{ID: "audio", FileName: "暮色中的森林.flac", SourceLabel: "直链下载", TotalBytes: 36 * mib, Downloaded: 36 * mib, State: turbodl.StateCompleted},
		{ID: "app", FileName: "Studio-for-Windows-x64-Setup.exe", SourceLabel: "GitHub", TotalBytes: 157 * mib, Downloaded: 157 * mib, State: turbodl.StateCompleted},
	}
	a.toastText = ""
	a.dlDirInput = `D:\Downloads`
	for _, speed := range []uint64{12, 21, 18, 32, 26, 24, 28, 32, 34, 28, 35, 36, 39, 32, 35, 39, 40, 36, 43, 39, 45, 40, 37, 38, 45, 40, 46, 46, 44, 47, 49, 46, 44, 46, 45, 48} {
		a.speedHistory["iso"] = append(a.speedHistory["iso"], speed*mib)
	}
	for i := range a.tasks {
		a.tasks[i].SavePath = filepath.Join(`D:\Downloads`, a.tasks[i].FileName)
	}
	for _, shot := range []struct {
		name            string
		tab, w, h       int
		dark            bool
		setFilter       string
		showWhatsNew    bool
		showSupport     bool
		showThemeStudio bool
	}{
		{"downloads", TabDownload, 1200, 800, false, "下载与引擎", false, false, false},
		{"dark", TabDownload, 1260, 800, true, "下载与引擎", false, false, false},
		{"resolve", TabResolve, 1200, 800, false, "下载与引擎", false, false, false},
		{"drive", TabDrive, 1200, 800, false, "下载与引擎", false, false, false},
		{"settings-engine", TabSettings, 1200, 800, false, "下载与引擎", false, false, false},
		{"settings-backup", TabSettings, 1200, 800, false, "备份与迁移", false, false, false},
		{"settings-about", TabSettings, 1200, 800, false, "关于云取", false, false, false},
		{"settings-dark", TabSettings, 1200, 800, true, "关于云取", false, false, false},
		{"settings-engine-dark", TabSettings, 1200, 800, true, "下载与引擎", false, false, false},
		{"whats-new", TabDownload, 1200, 800, false, "下载与引擎", true, false, false},
		{"whats-new-dark", TabDownload, 1200, 800, true, "下载与引擎", true, false, false},
		{"support", TabSettings, 1200, 800, false, "关于云取", false, true, false},
		{"pc-theme-studio-light", TabSettings, 1240, 820, false, "外观与通知", false, false, true},
		{"pc-theme-studio-dark", TabSettings, 1240, 820, true, "外观与通知", false, false, true},
	} {
		a.currentTab = shot.tab
		a.desktopSettingsFilter = shot.setFilter
		a.showWhatsNew = shot.showWhatsNew
		a.showSupport = shot.showSupport
		a.showThemeStudio = false
		a.themeStudio = nil
		if err := a.store.UpdateSettings(func(s *store.Settings) {
			s.ThemeMode = store.ThemeLight
			if shot.dark {
				s.ThemeMode = store.ThemeDark
			}
			s.UIStyle = "modern"
			s.DownloadDir = `D:\Downloads`
			s.CustomHomeLayoutEnabled = shot.showThemeStudio
		}); err != nil {
			t.Fatal(err)
		}
		if shot.showThemeStudio {
			a.mu.Lock()
			a.openThemeStudioLocked()
			a.themeStudio.editingDark = shot.dark
			a.themeStudio.draftLayoutEnabled = true
			a.themeStudio.draftLayout = WorkbenchTemplate("quick_hub")
			a.themeStudio.syncRoleHexFromSelection()
			a.themeStudio.syncJSONDraft()
			a.mu.Unlock()
		}
		img := ui.Render(a.view, shot.w, shot.h, 1)
		f, err := os.Create(filepath.Join(dir, shot.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, img)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

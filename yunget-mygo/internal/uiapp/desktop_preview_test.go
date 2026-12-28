package uiapp

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/batch"
	"github.com/jiayuxuan123/yunget-mygo/internal/collection"
	"github.com/jiayuxuan123/yunget-mygo/internal/modmgr"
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

func TestDesktopV3Previews(t *testing.T) {
	dir := os.Getenv("YUNGET_V3_PREVIEWS")
	if dir == "" {
		t.Skip("set YUNGET_V3_PREVIEWS to export 3.0 desktop renders")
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

	save := func(name string, w, h int, dark bool) {
		_ = a.store.UpdateSettings(func(s *store.Settings) {
			s.ThemeMode = store.ThemeLight
			if dark {
				s.ThemeMode = store.ThemeDark
			}
			s.UIStyle = "modern"
			s.DownloadDir = `D:\Downloads`
		})
		img := ui.Render(a.view, w, h, 1)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	// 1. 云取清单 + 检查并补齐 3 桶结果
	col := &collection.Collection{
		SchemaVersion: 1,
		ID:            "course-2026",
		Name:          "Go 与分布式实战课程包",
		Template:      "course",
		TargetDir:     `D:\Downloads\Course`,
		Items: []collection.CollectionItem{
			{ID: "i1", FileName: "01_架构总览.mp4", ProviderID: "quark", ExpectedSize: 320 << 20, LocalState: collection.StateSaved},
			{ID: "i2", FileName: "02_存储引擎.mp4", ProviderID: "quark", ExpectedSize: 410 << 20, LocalState: collection.StateMoved, LocalPath: `D:\Downloads\Moved\02_存储引擎.mp4`},
			{ID: "i3", FileName: "03_网络模型.mp4", ProviderID: "quark", ExpectedSize: 390 << 20, LocalState: collection.StateMissing},
			{ID: "i4", FileName: "04_源码与讲义.zip", ProviderID: "github", ExpectedSize: 48 << 20, LocalState: collection.StateMissing},
		},
	}
	_ = a.collections.Upsert(col)
	a.selectedCollectionID = col.ID
	a.colCheckPlan = &collection.CheckAndCompletePlan{
		Reusable:   col.Items[:2],
		ToDownload: col.Items[2:],
	}
	a.currentTab = TabCollections
	save("v3_collections_light", 1240, 800, false)

	// 2. 混合批量下载一次确认
	a.currentTab = TabResolve
	a.activeBatchPlan = batch.BuildPlan(
		"https://pan.quark.cn/s/course01\n提取码：ab12\nhttps://pan.quark.cn/s/course01\nhttps://mirror1.example.com/lesson.mp4\nhttps://mirror2.example.com/lesson.mp4\nhttps://github.com/jiayuxuan123/TurboDL/releases/download/v0.8.3/turbodl-cli.jar",
		nil,
		20<<30,
		map[string]int64{
			"https://mirror1.example.com/lesson.mp4": 420 << 20,
			"https://mirror2.example.com/lesson.mp4": 420 << 20,
		},
		"混合批量下载",
	)
	save("v3_batch_confirm_light", 1240, 800, false)
	a.activeBatchPlan = nil

	// 3. 设置全局搜索 + 下载引擎卡片
	a.currentTab = TabSettings
	a.desktopSettingsFilter = "下载与引擎"
	a.settingsSearchQuery = "引擎"
	save("v3_settings_search_engines_light", 1240, 820, false)
	a.settingsSearchQuery = ""

	// 4. 插件与模组：加载顺序 / 配置方案 / 安全模式（深色）
	_ = a.modMgr.UpsertMod(modmgr.ModEntry{ID: "provider.quark", Name: "夸克网盘插件", Version: "2.0.0", Enabled: true, Category: "provider"})
	_ = a.modMgr.UpsertMod(modmgr.ModEntry{ID: "provider.baidu", Name: "百度网盘插件", Version: "2.0.0", Enabled: true, Category: "provider"})
	_ = a.modMgr.UpsertMod(modmgr.ModEntry{ID: "strategy.smart-cloud-tuning", Name: "智能风控调优策略", Version: "2.0.0", Enabled: true, Category: "strategy"})
	a.showPluginMarket = true
	a.pluginModalTab = 1
	save("v3_plugins_mods_dark", 1240, 820, true)
	a.showPluginMarket = false

	// 5. 26.12.28 更新内容弹窗
	a.currentTab = TabDownload
	a.showWhatsNew = true
	save("v3_whatsnew_261228_light", 1200, 800, false)
}

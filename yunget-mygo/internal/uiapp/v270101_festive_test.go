package uiapp

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/collection"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
	"github.com/jiayuxuan123/yunget-mygo/internal/updater"
)

func TestV270101_NewYearDayAndSpringFestiveWindowsAndPalette(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	if !isNewYearDayWindowActive(time.Date(2026, 12, 31, 16, 0, 0, 0, cst)) {
		t.Fatal("expected 2026-12-31 CST to be inside New Year's Day window")
	}
	if !isNewYearDayWindowActive(time.Date(2027, 1, 1, 0, 0, 0, 0, cst)) {
		t.Fatal("expected 2027-01-01 CST to be inside New Year's Day window")
	}
	if isNewYearDayWindowActive(time.Date(2027, 1, 10, 12, 0, 0, 0, cst)) {
		t.Fatal("expected 2027-01-10 CST to be outside New Year's Day window")
	}
	if !isNewYearWindowActive(time.Date(2027, 2, 6, 12, 0, 0, 0, cst)) {
		t.Fatal("expected 2027-02-06 CST to be inside Spring Festival window")
	}

	cfg := store.Settings{UIStyle: "modern", ThemeColor: "blue"}
	light := desktopPalette(LightPalette, cfg, SeasonalSkinNewYearDay)
	wantLight := ui.RGB(NewYearDayFestiveLightTokens.Accent.R, NewYearDayFestiveLightTokens.Accent.G, NewYearDayFestiveLightTokens.Accent.B)
	if light.Primary != wantLight || light.ActionPrimary != wantLight {
		t.Fatalf("expected New Year's Day light accent %+v, got %+v / %+v", wantLight, light.Primary, light.ActionPrimary)
	}
	dark := desktopPalette(DarkPalette, cfg, SeasonalSkinNewYearDay)
	wantDark := ui.RGB(NewYearDayFestiveDarkTokens.Accent.R, NewYearDayFestiveDarkTokens.Accent.G, NewYearDayFestiveDarkTokens.Accent.B)
	if dark.Primary != wantDark || dark.ActionPrimary != wantDark {
		t.Fatalf("expected New Year's Day dark accent %+v, got %+v / %+v", wantDark, dark.Primary, dark.ActionPrimary)
	}
	if dark.Background == ui.RGB(0, 0, 0) {
		t.Fatal("New Year's Day dark canvas must not be pure black")
	}
}

func TestV270101_RemoteConfigFestiveOverrideAndOptOut(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()
	a.remoteConfig = &updater.RemoteConfig{
		FestiveSkin: updater.RemoteFestiveSkin{Mode: "force_newyear_day", BadgeText: "元旦特辑"},
	}
	cfg := store.Settings{UIStyle: "modern"}
	if got := a.resolveSeasonalSkinLocked(cfg); got != SeasonalSkinNewYearDay {
		t.Fatalf("expected force_newyear_day -> %q, got %q", SeasonalSkinNewYearDay, got)
	}
	if badge := a.seasonalBadgeTextLocked(cfg, SeasonalSkinNewYearDay); badge != "元旦特辑" {
		t.Fatalf("expected custom badge text, got %q", badge)
	}

	a.remoteConfig.FestiveSkin.Mode = "force_off"
	if got := a.resolveSeasonalSkinLocked(cfg); got != SeasonalSkinNone {
		t.Fatalf("expected force_off -> none, got %q", got)
	}

	// User opt-out disables festive override even when remote says force_newyear_day.
	a.remoteConfig.FestiveSkin.Mode = "force_newyear_day"
	a.seasonalOptOut = true
	if got := a.resolveSeasonalSkinLocked(cfg); got != SeasonalSkinNone {
		t.Fatalf("expected user opt-out to suppress seasonal skin, got %q", got)
	}
	a.seasonalOptOut = false
	cfg.SeasonalSkinDisabled = true
	if got := a.resolveSeasonalSkinLocked(cfg); got != SeasonalSkinNone {
		t.Fatal("stored opt-out must suppress forced skin after restart")
	}
	if got := a.seasonalBadgeTextLocked(cfg, SeasonalSkinNone); got != "" {
		t.Fatal("inactive skin must not display remote badge")
	}
	cfg.SeasonalSkinDisabled = false

	// RemoteConfigDisabled ignores remote force_newyear.
	cfg.RemoteConfigDisabled = true
	a.remoteConfig.FestiveSkin.Mode = "force_newyear"
	if got := a.resolveSeasonalSkinLocked(cfg); got == SeasonalSkinNewYear {
		t.Fatal("expected RemoteConfigDisabled to ignore remote force_newyear")
	}
}

func TestStartupRecoverySuppressesAutomaticSeasonalThemeAndRemoteConfig(t *testing.T) {
	a := &App{seasonalPreviewOverride: SeasonalSkinNewYearDay}
	cfg := store.Settings{UIStyle: "modern"}
	if got := a.activeSeasonalSkinLocked(cfg); got != SeasonalSkinNone {
		t.Fatalf("recovery draft exposed seasonal skin: %q", got)
	}
	a.checkRemoteConfigLocked(false) // Must return before accessing even a store.
	a.scheduleRemoteConfigPollLocked()
	if a.remoteConfig != nil || a.remoteConfigBusy {
		t.Fatal("recovery draft initialized remote configuration")
	}
}

func TestV270101_RenderNewYearDayPreviews(t *testing.T) {
	if startupOptionalFeaturesDisabled {
		t.Skip("seasonal previews intentionally isolated by the recovery draft")
	}
	dir := os.Getenv("YUNGET_V270101_PREVIEWS")
	if dir == "" {
		t.Skip("set YUNGET_V270101_PREVIEWS to render 2027 New Year's Day theme previews")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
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
		{ID: "audio", FileName: "暮色中的森林.flac", SourceLabel: "直链下载", TotalBytes: 36 * mib, Downloaded: 36 * mib, State: turbodl.StateCompleted},
	}
	a.toastText = ""
	a.dlDirInput = `D:\Downloads`

	for _, spec := range []struct{ id, name, ver string }{
		{"provider.quark", "夸克网盘", "2.1.1"},
		{"provider.baidu", "百度网盘", "2.1.1"},
		{"provider.feijipan", "小飞机网盘", "2.0.0"},
		{"provider.ctfile", "城通网盘", "2.0.0"},
		{"provider.lanzou", "蓝奏云", "2.1.1"},
		{"provider.guangya", "光鸭网盘", "2.1.0"},
	} {
		js := "plugin.defineMeta({id:\"" + spec.id + "\",name:\"" + spec.name + "\",version:\"" + spec.ver + "\"});plugin.registerParser({parse(){return null;}});"
		_, _ = a.pluginRepo.InstallScript(spec.id, spec.name, spec.ver, js, "official", "https://example.com/"+spec.id+".js", "official", nil)
	}
	_ = a.pluginRepo.AddSource("官方源", "https://example.com/plugins.json", "")
	idx := &plugin.MarketIndex{
		Plugins: []plugin.MarketPlugin{
			{ID: "provider.baidu", Name: "百度网盘", Description: "支持分享解析、目录浏览与转存下载", Versions: []plugin.MarketVersion{{Version: "2.1.2"}}},
			{ID: "provider.aliyun", Name: "阿里云盘", Description: "支持公开分享浏览与高速直链解析", Versions: []plugin.MarketVersion{{Version: "2.1.0"}}},
		},
	}
	a.marketIndexes = map[string]*plugin.MarketIndex{}
	for _, s := range a.pluginRepo.ListSources() {
		a.marketIndexes[s.ID] = idx
	}
	_ = a.collections.Upsert(&collection.Collection{
		SchemaVersion: 1,
		ID:            "demo-col",
		Name:          "常用开发工具清单",
		TargetDir:     `D:\Downloads\Tools`,
		Items:         []collection.CollectionItem{{ID: "i1", FileName: "go1.24.zip", ProviderID: "github", ExpectedSize: 80 << 20, LocalState: collection.StateSaved}},
	})

	saveSettled := func(name string, w, h int, dark bool) {
		_ = a.store.UpdateSettings(func(s *store.Settings) {
			s.ThemeMode = store.ThemeLight
			if dark {
				s.ThemeMode = store.ThemeDark
			}
			s.UIStyle = "modern"
			s.ThemeColor = "blue"
			s.MotionLevel = 2 // 渲染静态审查图时关闭过渡动画，确保 100% 实色清晰
			s.DownloadDir = `D:\Downloads`
		})
		// Warmup once so layout/pill positions settle cleanly.
		_ = ui.Render(a.view, w, h, 1)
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

	// 1 & 2: 2027 元旦限定（晨曦曜蓝·香槟鎏金 / 星夜深靛·星辉香槟金）
	a.remoteConfig = nil
	a.currentTab = TabDownload
	a.seasonalPreviewOverride = SeasonalSkinNewYearDay
	saveSettled("v270101_newyearday_downloads_light", 1240, 800, false)
	saveSettled("v270101_newyearday_downloads_dark", 1240, 800, true)

	// 3: 元旦扩展中心（浅色）
	a.currentTab = TabPlugins
	a.pluginModalTab = 0
	a.pluginMarketSubTab = 1
	saveSettled("v270101_newyearday_plugins_light", 1240, 800, false)

	// 4: 元旦浅色 + OTA 热修条 + 节日公告横幅同屏
	a.currentTab = TabDownload
	a.remoteConfig = &updater.RemoteConfig{
		Revision:    1,
		FestiveSkin: updater.RemoteFestiveSkin{Mode: "force_newyear_day", BadgeText: "2027 元旦"},
		Banner: &updater.RemoteBanner{
			ID:          "bn_nyd_2027",
			Tone:        "festive",
			Title:       "2027 元旦快乐",
			Message:     "限定「朝日绯霞 · 晨曦鎏金」主题已开启，点右上角「常规皮肤」可随时切回。",
			Dismissible: true,
		},
		ActiveHotfix: &updater.RemoteHotfix{
			ID:            "hf_270101_a",
			Title:         "发现快速热修复补丁 v27.01.02（修复解析偶发超时）",
			Platform:      "windows",
			BaseVersion:   "27.01.01",
			TargetVersion: "27.01.02",
			DeltaURL:      "https://github.com/jiayuxuan123/YunGet/releases/download/v27.01.02/win.ygdp",
			DeltaSHA256:   "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			DeltaSize:     1480 * 1024,
		},
	}
	saveSettled("v270101_newyearday_hotfix_banner_light", 1240, 800, false)

	// 5: 春节对照（100% 实色浅色）
	a.remoteConfig = nil
	a.seasonalPreviewOverride = SeasonalSkinNewYear
	saveSettled("v270101_spring_downloads_light", 1240, 800, false)
	a.seasonalPreviewOverride = ""
}

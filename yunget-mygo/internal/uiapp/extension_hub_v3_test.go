package uiapp

import (
	"context"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/creator"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func TestExtensionHubZeroNoiseAndWorkflows(t *testing.T) {
	rec := plugin.InstalledRecord{
		ID:             "provider.quark",
		Name:           "provider.quark",
		Version:        "2.1.0",
		SourceKind:     "modpack",
		TrustLevel:     "official",
		Enabled:        true,
		ScriptSHA256:   "abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890",
		ApprovedGrants: []string{"http", "account"},
	}
	row := BuildExtensionListRow(rec, false, "", "")
	joined := row.DisplayName + " " + row.SourceBadge + " " + row.StatusBadge + " " + row.Summary
	for _, forbidden := range []string{"provider.", "SHA-256", "sha-256", "storage", "account", "webview", "strategy"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("main list row leaked technical noise %q: %q", forbidden, joined)
		}
	}
	if row.DisplayName != "夸克网盘" || row.SourceBadge != "官方" || row.StatusBadge != "运行中" {
		t.Fatalf("unexpected row VM: %+v", row)
	}

	// Upgrade diff highlights new domains & high-risk permissions.
	warn := BuildUpgradeDiffWarning([]string{"http"}, []string{"http", "account"}, []string{"pan.quark.cn"}, []string{"pan.quark.cn", "new.example.org"})
	if !warn.RequiresConfirmation || len(warn.AddedCapabilities) != 1 || len(warn.AddedHosts) != 1 {
		t.Fatalf("unexpected upgrade warning: %+v", warn)
	}

	// Cancellable install rolls back cleanly on cancel.
	ctrl := NewInstallOpController()
	rolledBack := false
	err := ctrl.Run(context.Background(), func(ctx context.Context, log func(stage, line string)) error {
		log("校验签名", "正在校验扩展包签名…")
		ctrl.Cancel()
		return ctx.Err()
	}, func() {
		rolledBack = true
	})
	if err == nil || !rolledBack || ctrl.Snapshot().Stage != "已取消并还原" {
		t.Fatalf("expected cancel + rollback, err=%v rolledBack=%v snap=%+v", err, rolledBack, ctrl.Snapshot())
	}

	// Local install preview classifies formats honestly.
	if p := InspectLocalInstallPreview("starter.ygpack"); !p.AllowInstall || p.FormatLabel != "整合包" {
		t.Fatalf("unexpected ygpack preview: %+v", p)
	}
	if p := InspectLocalInstallPreview("helper.wasm"); !p.AllowInstall || p.FormatLabel != "编译扩展模块" {
		t.Fatalf("unexpected wasm preview: %+v", p)
	}
	if p := InspectLocalInstallPreview("custom.dll"); p.AllowInstall || !p.Experimental {
		t.Fatalf("native dll preview must be disabled by default & experimental: %+v", p)
	}

	// Detail drawer isolates technical ID, SHA-256, and DevTools Waterfall.
	wf := creator.NewDevToolsWaterfall(16)
	wf.Record(creator.WaterfallSpan{PluginID: rec.ID, Operation: "resolve", Stage: "ok", Status: "ok"})
	drawer := BuildExtensionDetailDrawer(rec, []string{"account", "storage"}, true, wf)
	if drawer.TechnicalID != "provider.quark" || drawer.SHA256 == "" || len(drawer.Spans) != 1 {
		t.Fatalf("unexpected drawer VM: %+v", drawer)
	}
}

func imageDiffPixels(a, b *image.RGBA) int {
	ba := a.Bounds()
	bb := b.Bounds()
	if ba != bb {
		return -1
	}
	diff := 0
	for y := ba.Min.Y; y < ba.Max.Y; y += 2 {
		for x := ba.Min.X; x < ba.Max.X; x += 2 {
			i := a.PixOffset(x, y)
			j := b.PixOffset(x, y)
			if a.Pix[i] != b.Pix[j] || a.Pix[i+1] != b.Pix[j+1] || a.Pix[i+2] != b.Pix[j+2] {
				diff++
			}
		}
	}
	return diff
}

func downsampleHalf(src *image.RGBA) *image.RGBA {
	w := src.Bounds().Dx() / 2
	h := src.Bounds().Dy() / 2
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, b, al int
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					i := src.PixOffset(x*2+dx, y*2+dy)
					r += int(src.Pix[i])
					g += int(src.Pix[i+1])
					b += int(src.Pix[i+2])
					al += int(src.Pix[i+3])
				}
			}
			di := dst.PixOffset(x, y)
			dst.Pix[di] = uint8(r / 4)
			dst.Pix[di+1] = uint8(g / 4)
			dst.Pix[di+2] = uint8(b / 4)
			dst.Pix[di+3] = uint8(al / 4)
		}
	}
	return dst
}

func TestDesktopMotionTransitions(t *testing.T) {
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
		{ID: "zip", FileName: "设计素材与项目归档 2026.zip", SourceLabel: "百度网盘", TotalBytes: 1450 * mib, Downloaded: 620 * mib, Connections: 4, State: turbodl.StatePaused},
		{ID: "audio", FileName: "暮色中的森林.flac", SourceLabel: "直链下载", TotalBytes: 36 * mib, Downloaded: 36 * mib, State: turbodl.StateCompleted},
	}
	a.currentTab = TabResolve
	a.dlFilter = DlFilterAll

	var lastCtx *ui.Context
	wrapped := func(c *ui.Context) {
		lastCtx = c
		a.view(c)
	}
	tt := ui.NewTester(wrapped, 1280, 840)

	// 1. Initial frame stays completely at rest (no cold-start jump).
	_, y0, _, op0 := lastCtx.MotionState("page")
	if y0 != 0 || op0 != 1 {
		t.Fatalf("expected initial page motion at rest (y=0, op=1), got y=%v op=%v", y0, op0)
	}
	beforeNav := tt.Image()

	// 2. Navigate from 链接解析 -> 下载管理 and verify mid-transition interpolation + final settle.
	if err := tt.Click("下载管理"); err != nil {
		t.Fatalf("click 下载管理: %v", err)
	}
	tt.Advance(45 * time.Millisecond)
	_, yMid, _, opMid := lastCtx.MotionState("page")
	if yMid == 0 || opMid <= 0 || opMid >= 1 {
		t.Fatalf("expected mid-transition page motion at 45ms, got y=%v op=%v", yMid, opMid)
	}
	midImg := tt.Image()
	if d := imageDiffPixels(beforeNav, midImg); d <= 0 {
		t.Fatalf("expected visible pixel diff during nav transition, got %d", d)
	}
	tt.Advance(240 * time.Millisecond)
	_, yEnd, _, opEnd := lastCtx.MotionState("page")
	if yEnd != 0 || opEnd != 1 {
		t.Fatalf("expected page motion settled after 285ms, got y=%v op=%v", yEnd, opEnd)
	}

	// 3. Switch download filters: 全部 -> 进行中 -> 已完成 -> 全部.
	if err := tt.Click("进行中"); err != nil {
		t.Fatalf("click 进行中: %v", err)
	}
	tt.Advance(45 * time.Millisecond)
	xMid, _, _, dlOpMid := lastCtx.MotionState("dl-list")
	if xMid == 0 || dlOpMid <= 0 || dlOpMid >= 1 {
		t.Fatalf("expected mid-transition dl-list motion at 45ms, got x=%v op=%v", xMid, dlOpMid)
	}
	tt.Advance(220 * time.Millisecond)
	xEnd, _, _, dlOpEnd := lastCtx.MotionState("dl-list")
	if xEnd != 0 || dlOpEnd != 1 {
		t.Fatalf("expected dl-list motion settled, got x=%v op=%v", xEnd, dlOpEnd)
	}
	if err := tt.Click("已完成"); err != nil {
		t.Fatalf("click 已完成: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	if err := tt.Click("全部"); err != nil {
		t.Fatalf("click 全部: %v", err)
	}
	tt.Advance(220 * time.Millisecond)

	// 4. Repeated polling rebuilds on same tab/filter must NOT re-trigger motion.
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	px, py, _, pop := lastCtx.MotionState("page")
	dx, dy, _, dop := lastCtx.MotionState("dl-list")
	if px != 0 || py != 0 || pop != 1 || dx != 0 || dy != 0 || dop != 1 {
		t.Fatalf("polling rebuild erroneously triggered motion: page=(%v,%v,%v) dl=(%v,%v,%v)", px, py, pop, dx, dy, dop)
	}

	// 5. Rapid multi-tab switching must settle cleanly without panic.
	for _, label := range []string{"我的网盘", "扩展中心", "设置"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("rapid click %s: %v", label, err)
		}
		tt.Advance(30 * time.Millisecond)
	}
	tt.Advance(300 * time.Millisecond)
	if a.currentTab != TabSettings {
		t.Fatalf("expected final tab TabSettings, got %d", a.currentTab)
	}
}

func savePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()
}

func TestP3ExtensionHubPreviews(t *testing.T) {
	dir := os.Getenv("YUNGET_P3_PREVIEWS")
	if dir == "" {
		t.Skip("set YUNGET_P3_PREVIEWS to export P3 Extension Hub PNG renders")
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

	seedPlugins := []struct {
		id, name, ver, src, trust string
		enabled                   bool
	}{
		{"provider.quark", "夸克网盘", "2.1.0", "modpack", "official", true},
		{"provider.lanzou", "蓝奏云", "2.0.3", "modpack", "official", true},
		{"provider.baidu", "百度网盘", "2.0.1", "official", "official", false},
		{"wasm.filename-sanitizer", "文件名清洗与分卷识别", "1.0.0", "official", "official", true},
		{"engine.aria2-bridge", "aria2 下载引擎", "1.2.0", "local", "verified", true},
	}
	for _, sp := range seedPlugins {
		script := "plugin.requires({ abiMajor: 2, permissions: [] }); plugin.defineMeta({ id: '" + sp.id + "', name: '" + sp.name + "', version: '" + sp.ver + "' });"
		if _, err := a.pluginRepo.InstallScript(sp.id, sp.name, sp.ver, script, sp.src, "fixture://"+sp.id, sp.trust, []string{"http", "account"}); err != nil {
			t.Fatalf("seed %s: %v", sp.id, err)
		}
		_ = a.pluginRepo.SetEnabled(sp.id, sp.enabled)
	}
	_ = a.pluginRepo.SetPluginGrants("provider.quark", []string{"http", "account"})
	const mib = 1 << 20
	a.tasks = []store.DownloadRecord{
		{ID: "iso", FileName: "Ubuntu-24.04.2-desktop-amd64.iso", SourceLabel: "直链下载", TotalBytes: 6200 * mib, Downloaded: 3820 * mib, SpeedBytesSec: 48 * mib, ActiveConns: 16, Connections: 16, State: turbodl.StateTransferring},
		{ID: "movie", FileName: "川西旅行 · 稻城亚丁 4K 影像合集.mp4", SourceLabel: "夸克网盘", TotalBytes: 2340 * mib, Downloaded: 560 * mib, SpeedBytesSec: 12 * mib, ActiveConns: 8, Connections: 16, State: turbodl.StateTransferring},
		{ID: "zip", FileName: "设计素材与项目归档 2026.zip", SourceLabel: "百度网盘", TotalBytes: 1450 * mib, Downloaded: 620 * mib, Connections: 4, State: turbodl.StatePaused},
		{ID: "audio", FileName: "暮色中的森林.flac", SourceLabel: "直链下载", TotalBytes: 36 * mib, Downloaded: 36 * mib, State: turbodl.StateCompleted},
	}

	a.showPluginMarket = false
	a.pluginModalTab = 0
	a.pluginStatusFilter = ""
	a.pluginSourceFilter = ""
	a.pluginOnlyEnabled = false
	a.pluginMarketCat = ""
	a.pluginMarketSearch = ""
	a.desktopSettingsFilter = "下载与引擎"
	a.toastText = ""

	shots := []struct {
		name           string
		tab            int
		dark           bool
		modalTab       int
		subTab         int
		detailID       string
		settingsFilter string
		rawInput       string
	}{
		{"win_modern_resolve_light", TabResolve, false, 0, 1, "", "下载与引擎", ""},
		{"win_modern_resolve_linkbox_light", TabResolve, false, 0, 1, "", "下载与引擎", "https://example.com/archive.part1.rar\nhttps://example.com/archive.part2.rar\nhttps://pan.baidu.com/s/1demoShare\nhttps://example.com/archive.part1.rar?utm_source=chat"},
		{"win_modern_downloads_light", TabDownload, false, 0, 1, "", "下载与引擎", ""},
		{"win_modern_downloads_dark", TabDownload, true, 0, 1, "", "下载与引擎", ""},
		{"win_modern_extensions_light", TabPlugins, false, 0, 1, "", "下载与引擎", ""},
		{"win_modern_extensions_dark", TabPlugins, true, 0, 1, "", "下载与引擎", ""},
		{"win_modern_extensions_detail_light", TabPlugins, false, 0, 1, "provider.quark", "下载与引擎", ""},
		{"win_modern_extensions_discover_light", TabPlugins, false, 0, 0, "", "下载与引擎", ""},
		{"win_modern_extensions_creator_light", TabPlugins, false, 4, 0, "", "下载与引擎", ""},
		{"win_modern_settings_light", TabSettings, false, 0, 1, "", "下载与引擎", ""},
		{"win_modern_settings_isolation_light", TabSettings, false, 0, 1, "", "网络与扩展", ""},
		{"win_modern_settings_migration_light", TabSettings, false, 0, 1, "", "备份与迁移", ""},
	}
	for _, sh := range shots {
		a.currentTab = sh.tab
		a.pluginModalTab = sh.modalTab
		a.pluginMarketSubTab = sh.subTab
		a.pluginDetailID = sh.detailID
		a.desktopSettingsFilter = sh.settingsFilter
		a.rawInput = sh.rawInput
		a.linkboxRaw = ""
		a.linkboxSession = nil
		a.animInited = false
		var uerr error
		for attempt := 0; attempt < 5; attempt++ {
			uerr = a.store.UpdateSettings(func(s *store.Settings) {
				s.ThemeMode = store.ThemeLight
				if sh.dark {
					s.ThemeMode = store.ThemeDark
				}
				s.UIStyle = "modern"
				s.YunUIThemeID = YunUIDefaultThemeID
				s.YunUIStyleJSON = ""
			})
			if uerr == nil {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		if uerr != nil {
			t.Fatal(uerr)
		}
		ttShot := ui.NewTester(a.view, 1280, 840)
		ttShot.Advance(250 * time.Millisecond)
		savePNG(t, filepath.Join(dir, sh.name+".png"), ttShot.Image())
	}

	// Render 4-frame motion contact sheet (t=0ms / 50ms / 110ms / 240ms) during 全部 -> 进行中 switch.
	a.currentTab = TabDownload
	a.dlFilter = DlFilterAll
	a.animInited = false
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.ThemeMode = store.ThemeLight
		s.UIStyle = "modern"
		s.YunUIThemeID = YunUIDefaultThemeID
		s.YunUIStyleJSON = ""
	})
	tt := ui.NewTester(a.view, 1280, 840)
	f0 := downsampleHalf(tt.Image())
	if err := tt.Click("进行中"); err != nil {
		t.Fatalf("motion strip click 进行中: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	f1 := downsampleHalf(tt.Image())
	tt.Advance(60 * time.Millisecond)
	f2 := downsampleHalf(tt.Image())
	tt.Advance(130 * time.Millisecond)
	f3 := downsampleHalf(tt.Image())

	strip := image.NewRGBA(image.Rect(0, 0, 1280, 840))
	draw.Draw(strip, image.Rect(0, 0, 640, 420), f0, image.Point{}, draw.Src)
	draw.Draw(strip, image.Rect(640, 0, 1280, 420), f1, image.Point{}, draw.Src)
	draw.Draw(strip, image.Rect(0, 420, 640, 840), f2, image.Point{}, draw.Src)
	draw.Draw(strip, image.Rect(640, 420, 1280, 840), f3, image.Point{}, draw.Src)
	savePNG(t, filepath.Join(dir, "win_modern_motion_strip.png"), strip)
}

func TestExtensionWorkbenchUpdateDetectionAndVersionDiff(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()
	_, err := a.pluginRepo.InstallScript(
		"provider.quark",
		"夸克网盘",
		"2.0.0",
		"plugin.defineMeta({ id: 'provider.quark', name: '夸克网盘', version: '2.0.0' });",
		"market",
		"official",
		"official",
		[]string{"http"},
	)
	if err != nil {
		t.Fatal(err)
	}
	src := a.pluginRepo.ListSources()[0]
	a.marketIndexes = map[string]*plugin.MarketIndex{
		src.ID: {
			SchemaVersion: 2,
			SourceID:      src.ID,
			Plugins: []plugin.MarketPlugin{
				{
					ID:          "provider.quark",
					Name:        "夸克网盘",
					Permissions: []string{"http", "account"},
					Versions: []plugin.MarketVersion{
						{Version: "2.1.0", ScriptURL: "https://example.com/q210.js"},
						{Version: "2.0.0", ScriptURL: "https://example.com/q200.js"},
					},
				},
			},
		},
	}
	lookup, updates := a.buildExtensionMarketLookupLocked(a.pluginRepo.ListInstalled(), map[string]string{"provider.quark": "2.0.0"})
	if _, ok := lookup["provider.quark"]; !ok {
		t.Fatalf("expected quark in market lookup")
	}
	upd, ok := updates["provider.quark"]
	if !ok || upd.latest.Version != "2.1.0" {
		t.Fatalf("expected update to 2.1.0, got ok=%v ver=%q", ok, upd.latest.Version)
	}
	warn := BuildUpgradeDiffWarning([]string{"http"}, upd.plugin.Permissions, nil, nil)
	if !warn.RequiresConfirmation || len(warn.AddedCapabilities) != 1 {
		t.Fatalf("expected 1 added cap warning, got %+v", warn)
	}
}

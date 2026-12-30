package uiapp

import (
	"context"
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

	shots := []struct {
		name     string
		tab      int
		dark     bool
		subTab   int
		detailID string
	}{
		{"win_fluent_extensions_light", TabPlugins, false, 1, ""},
		{"win_fluent_extensions_dark", TabPlugins, true, 1, ""},
		{"win_fluent_extensions_detail_light", TabPlugins, false, 1, "provider.quark"},
		{"win_fluent_extensions_discover_light", TabPlugins, false, 0, ""},
		{"win_fluent_downloads_light", TabDownload, false, 1, ""},
		{"win_fluent_downloads_dark", TabDownload, true, 1, ""},
	}
	for _, sh := range shots {
		a.currentTab = sh.tab
		a.pluginMarketSubTab = sh.subTab
		a.pluginDetailID = sh.detailID
		var uerr error
		for attempt := 0; attempt < 5; attempt++ {
			uerr = a.store.UpdateSettings(func(s *store.Settings) {
				s.ThemeMode = store.ThemeLight
				if sh.dark {
					s.ThemeMode = store.ThemeDark
				}
				s.UIStyle = "modern"
			})
			if uerr == nil {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		if uerr != nil {
			t.Fatal(uerr)
		}
		img := ui.Render(a.view, 1280, 840, 1)
		out := filepath.Join(dir, sh.name+".png")
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}
}

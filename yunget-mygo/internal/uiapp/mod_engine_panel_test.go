package uiapp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/modmgr"
	"github.com/jiayuxuan123/yunget-mygo/internal/modpack"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
)

func TestEngineHubModManagerAndModpackWiring(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	if a.engineHub == nil {
		t.Fatalf("expected engineHub initialized on App")
	}
	if a.engine != a.engineHub {
		t.Fatalf("expected App.engine to wrap engineHub")
	}
	if a.modMgr == nil {
		t.Fatalf("expected modMgr initialized on App")
	}

	// Render Desktop Settings -> 下载与引擎 (exercises renderDownloadEnginesCard)
	desktop := ui.NewTester(a.view, 1180, 780)
	a.mu.Lock()
	a.currentTab = TabSettings
	a.desktopSettingsFilter = "下载与引擎"
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	// Install a plugin, sync into modMgr, test profile switch sync back to pluginRepo
	script := `plugin.defineMeta({id:"parser.test.sync",name:"同步测试插件",version:"1.0.0"});plugin.requires({permissions:["log"],abiMajor:1});plugin.registerParser({priority:100,parse(){return null;}});`
	if _, err := a.pluginRepo.InstallScript("parser.test.sync", "同步测试插件", "1.0.0", script, "paste", "test", "community", nil); err != nil {
		t.Fatalf("InstallScript: %v", err)
	}
	syncInstalledToModMgr(a.pluginRepo, a.modMgr)

	if err := a.modMgr.SaveProfile("全关方案"); err != nil {
		t.Fatalf("SaveProfile: %v", err)
	}
	if err := a.modMgr.SwitchProfile("全关方案"); err != nil {
		t.Fatalf("SwitchProfile: %v", err)
	}
	if err := a.modMgr.SetEnabled("parser.test.sync", false); err != nil {
		t.Fatalf("SetEnabled false: %v", err)
	}
	a.mu.Lock()
	a.syncProfileEnabledToPluginRepoLocked()
	a.mu.Unlock()
	for _, rec := range a.pluginRepo.ListInstalled() {
		if rec.ID == "parser.test.sync" && rec.Enabled {
			t.Fatalf("expected pluginRepo enabled=false after syncing profile")
		}
	}

	// Switch back to default profile -> should re-enable in pluginRepo
	if err := a.modMgr.SwitchProfile("默认方案"); err != nil {
		t.Fatalf("SwitchProfile default: %v", err)
	}
	a.mu.Lock()
	a.syncProfileEnabledToPluginRepoLocked()
	a.mu.Unlock()
	for _, rec := range a.pluginRepo.ListInstalled() {
		if rec.ID == "parser.test.sync" && !rec.Enabled {
			t.Fatalf("expected pluginRepo enabled=true after switching back to 默认方案")
		}
	}

	// Quarantine + conflict rendering in 插件与模组 -> 加载与方案 tab
	_ = a.modMgr.UpsertMod(modmgr.ModEntry{
		ID:        "parser.test.conflict",
		Name:      "冲突插件",
		Version:   "1.0.0",
		Enabled:   true,
		Conflicts: []string{"parser.test.sync"},
	})
	_, _ = a.modMgr.RecordCrash("parser.test.conflict", "测试异常")
	_, _ = a.modMgr.RecordCrash("parser.test.conflict", "测试异常")

	a.mu.Lock()
	a.showPluginMarket = true
	a.pluginModalTab = 1
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	// Switch to 整合包 tab and verify render + export/import roundtrip helper
	a.mu.Lock()
	a.pluginModalTab = 2
	packPath := filepath.Join(t.TempDir(), "test.ygpack")
	a.modpackPathInput = packPath
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	if err := modpack.Export(packPath, modpack.ExportInput{
		Manifest: modpack.Manifest{
			ID:        "yunget.test.pack",
			Name:      "测试整合包",
			Version:   "1.0.0",
			Author:    "test",
			TrustTier: modpack.TrustCommunity,
			Platforms: []string{"windows"},
		},
		Plugins: []modpack.ExportPlugin{{
			ID:        "parser.test.sync",
			Version:   "1.0.0",
			Platforms: []string{"windows"},
			Content:   []byte(script),
		}},
		RawConfig: map[string]any{"themeMode": "dark", "cookie": "must-be-stripped"},
	}); err != nil {
		t.Fatalf("modpack.Export: %v", err)
	}
	if _, err := os.Stat(packPath); err != nil {
		t.Fatalf("expected exported pack file: %v", err)
	}
}

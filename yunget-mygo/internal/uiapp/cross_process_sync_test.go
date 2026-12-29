package uiapp

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/modmgr"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/relay"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

func TestBidirectionalCLIToGUIHotSyncInstantAndFallback(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Configure dedicated test relay port & token
	_ = st.UpdateSettings(func(s *store.Settings) {
		s.RelayEnabled = true
		s.RelayPort = 27893
		s.RelayToken = "test-sync-token-123"
	})

	pm := plugin.NewManagerMinimal()
	prepo, err := plugin.OpenRepositoryMetadataOnly(dir, pm)
	if err != nil {
		t.Fatal(err)
	}
	mm, err := modmgr.Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	app := &App{
		store:            st,
		plugins:          pm,
		pluginRepo:       prepo,
		modMgr:           mm,
		pluginPanelNodes: map[string][]YunIRNode{"stale": {{Type: "heading"}}},
		pluginPanelErr:   map[string]string{"stale": "old err"},
		pluginPanelBusy:  map[string]bool{},
	}
	app.syncRelayServer(st.Settings())
	defer func() {
		if app.relaySrv != nil {
			app.relaySrv.Stop()
		}
	}()

	// 1. Unauthorized loopback push MUST be rejected (401)
	reqBad, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/api/v1/internal/sync", 27893), strings.NewReader(`{"reason":"spoof"}`))
	reqBad.Header.Set("X-YunGet-Token", "wrong-token")
	respBad, err := http.DefaultClient.Do(reqBad)
	if err != nil {
		t.Fatalf("loopback sync request failed: %v", err)
	}
	respBad.Body.Close()
	if respBad.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong token, got %d", respBad.StatusCode)
	}

	// 2. Simulate external yunget-cli / MCP process installing a brand-new CloudProvider plugin into the SAME dataDir
	cliPM := plugin.NewManagerMinimal()
	cliRepo, err := plugin.OpenRepositoryMetadataOnly(dir, cliPM)
	if err != nil {
		t.Fatal(err)
	}
	cliMM, err := modmgr.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	sampleProviderJS := `
plugin.requires({ abiMajor: 2, permissions: ['http', 'crypto', 'log', 'time'] });
plugin.defineMeta({ id: 'provider.cli_live_test', name: 'CLI 热同步测试盘', version: '1.0.0', author: 'test' });
plugin.registerCloudProvider({
  id: 'cli_live_test',
  name: 'CLI 热同步测试盘',
  matchPatterns: ['https://cli-live.example.com/*'],
  resolveShare: function() { return { title: 'ok', items: [] }; },
  getDownloadLink: function() { return { url: 'https://cli-live.example.com/a.bin', headers: {} }; }
});
`
	rec, err := cliRepo.InstallScript("provider.cli_live_test", "CLI 热同步测试盘", "1.0.0", sampleProviderJS, "local-studio", "mcp://install", "community", []string{"http", "crypto", "log", "time"})
	if err != nil {
		t.Fatalf("CLI InstallScript failed: %v", err)
	}
	_ = cliMM.UpsertMod(modmgr.ModEntry{ID: rec.ID, Name: rec.Name, Version: rec.Version, Category: "provider", Enabled: true, TrustLevel: "community"})

	// Push instant loopback notification just like yunget-cli notifyRunningGUI()
	reqOK, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/api/v1/internal/sync", 27893), strings.NewReader(`{"reason":"MCP 安装插件 CLI 热同步测试盘"}`))
	reqOK.Header.Set("Content-Type", "application/json")
	reqOK.Header.Set("X-YunGet-Token", "test-sync-token-123")
	respOK, err := http.DefaultClient.Do(reqOK)
	if err != nil {
		t.Fatalf("authenticated sync push failed: %v", err)
	}
	respOK.Body.Close()
	if respOK.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on authenticated sync push, got %d", respOK.StatusCode)
	}

	// Wait briefly for goroutine hot-reload
	deadline := time.Now().Add(2 * time.Second)
	foundLive := false
	for time.Now().Before(deadline) {
		app.mu.Lock()
		for _, ent := range app.availableDriveEntriesLocked() {
			if ent.ID == "cli_live_test" && ent.IsPlugin {
				foundLive = true
				break
			}
		}
		toast := app.toastText
		staleCleared := len(app.pluginPanelNodes) == 0
		app.mu.Unlock()
		if foundLive && staleCleared && strings.Contains(toast, "CLI 热同步测试盘") {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !foundLive {
		t.Fatalf("running GUI App did not hot-reload plugin installed by CLI/MCP")
	}

	// 3. Simulate external CLI uninstall WITHOUT HTTP push -> fallback SHA-256 watcher must detect & prune immediately!
	cliRepo.Uninstall("provider.cli_live_test")
	_ = cliMM.RemoveMod("provider.cli_live_test")
	if !app.syncExternalChanges("", false) {
		t.Fatalf("fallback syncExternalChanges missed CLI uninstall")
	}
	app.mu.Lock()
	for _, ent := range app.availableDriveEntriesLocked() {
		if ent.ID == "cli_live_test" {
			app.mu.Unlock()
			t.Fatalf("uninstalled plugin still appeared in GUI availableDriveEntriesLocked")
		}
	}
	if len(app.modMgr.ListMods()) != 0 {
		mods := app.modMgr.ListMods()
		app.mu.Unlock()
		t.Fatalf("uninstalled plugin left ghost mod in modMgr: %+v", mods)
	}
	app.mu.Unlock()
	_ = relay.PrimaryLANIP()
}

func TestDynamicPluginDriveKindNeverFallsBackToQuark(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	repo, err := plugin.OpenRepositoryMetadataOnly(dir, nil)
	if err != nil {
		t.Fatalf("plugin.OpenRepositoryMetadataOnly: %v", err)
	}
	mgr := plugin.NewManagerMinimal()
	mgr.SetGrant("account", true)
	script := `
plugin.defineMeta({ id: "provider.gdrive", name: "Google Drive", version: "2.1.0", apiMajor: 2 });
plugin.requires({ abiMajor: 2, permissions: ["http", "account", "log"] });
plugin.registerCloudProvider({
  id: "gdrive",
  name: "Google Drive",
  loginSpec: {
    methods: ["oauth", "token"],
    placeholder: "粘贴 Google Drive OAuth access_token",
    hint: "请输入 OAuth access_token"
  },
  listDir: function() { return { items: [] }; }
});
`
	if _, err := mgr.LoadScriptWithGrants("provider.gdrive", "test:gdrive", script, []string{"http", "account", "log", "time"}); err != nil {
		t.Fatalf("LoadScriptWithGrants: %v", err)
	}
	mm, err := modmgr.Open(dir)
	if err != nil {
		t.Fatalf("modmgr.Open: %v", err)
	}
	app := &App{
		store:      st,
		pluginRepo: repo,
		plugins:    mgr,
		modMgr:     mm,
	}

	app.mu.Lock()
	defer app.mu.Unlock()

	app.openAccountDialogLocked("gdrive")
	if app.accountDialogKey != "gdrive" {
		t.Fatalf("expected accountDialogKey=gdrive, got %q (must NOT fall back to quark)", app.accountDialogKey)
	}
	if app.accMode != 0 {
		t.Fatalf("expected accMode=0 for oauth/token-only plugin without webLoginUrl, got %d", app.accMode)
	}
	kind := app.findDriveKindOrPluginLocked("gdrive")
	if kind.Key != "gdrive" || kind.DisplayName != "Google Drive" {
		t.Fatalf("unexpected kind for gdrive: %+v", kind)
	}
	if kind.WebLoginURL != "" {
		t.Fatalf("expected empty WebLoginURL for oauth/token-only plugin, got %q", kind.WebLoginURL)
	}
	if kind.CredentialLabel != "粘贴 Google Drive OAuth access_token" {
		t.Fatalf("unexpected CredentialLabel: %q", kind.CredentialLabel)
	}

	// Unknown / unloaded dynamic key must also NEVER silently fall back to quark
	app.openAccountDialogLocked("custom.unloaded.cloud")
	if app.accountDialogKey != "custom.unloaded.cloud" {
		t.Fatalf("unloaded dynamic key fell back to %q instead of preserving key", app.accountDialogKey)
	}

	// Canonical alias resolution: mobile139 -> c139
	aliasKind := app.findDriveKindOrPluginLocked("mobile139")
	if aliasKind.Key != "c139" {
		t.Fatalf("expected canonical alias mobile139 -> c139, got %+v", aliasKind)
	}
}

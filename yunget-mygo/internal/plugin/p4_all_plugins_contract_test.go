package plugin

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func resolveOfficialPluginsRoot() string {
	if root := strings.TrimSpace(os.Getenv("YUNGET_PLUGINS_DIR")); root != "" {
		return filepath.Join(root, "plugins")
	}
	return filepath.Join("..", "..", "..", "..", "YunGet-Plugins", "plugins")
}

func TestP4AllPluginsContractAndParityMatrix(t *testing.T) {
	pluginsRoot := resolveOfficialPluginsRoot()
	entries, err := os.ReadDir(pluginsRoot)
	if err != nil {
		t.Fatalf("read YunGet-Plugins/plugins: %v", err)
	}

	var providerDirs, companionDirs, wasmDirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		switch {
		case strings.HasPrefix(name, "provider."):
			providerDirs = append(providerDirs, name)
		case strings.HasPrefix(name, "wasm."):
			wasmDirs = append(wasmDirs, name)
		default:
			companionDirs = append(companionDirs, name)
		}
	}
	sort.Strings(providerDirs)
	sort.Strings(companionDirs)
	sort.Strings(wasmDirs)

	if len(providerDirs) != 22 {
		t.Fatalf("expected 22 provider.* plugins, got %d: %v", len(providerDirs), providerDirs)
	}
	if len(companionDirs) != 8 {
		t.Fatalf("expected 8 companion plugins, got %d: %v", len(companionDirs), companionDirs)
	}
	if len(wasmDirs) != 2 {
		t.Fatalf("expected 2 official wasm.* plugins, got %d: %v", len(wasmDirs), wasmDirs)
	}

	// Load ALL 30 JS plugins (22 providers + 8 companions) into moejs runtime and audit capability flags.
	jsDirs := append(append([]string(nil), providerDirs...), companionDirs...)
	pm := NewManagerMinimal()
	defer pm.UnloadAll()

	type capAudit struct {
		ID      string
		Refresh bool
		Upload  bool
		Mkdir   bool
		Rename  bool
		Move    bool
		Delete  bool
		Share   bool
		Save    bool
	}
	var audits []capAudit

	testGrants := []string{"http", "crypto", "time", "log", "account", "ui", "storage", "strategy", "webview", "fs", "timer", "secrets", "settings"}
	pm.SetStorageDir(filepath.Join(t.TempDir(), "storage"))
	for _, g := range testGrants {
		pm.SetGrant(g, true)
	}
	for _, dir := range jsDirs {
		jsPath := filepath.Join(pluginsRoot, dir, dir+".js")
		raw, err := os.ReadFile(jsPath)
		if err != nil {
			t.Fatalf("missing JS entry %s: %v", jsPath, err)
		}
		if _, err := pm.LoadScriptWithGrants(dir, "file://"+jsPath, string(raw), testGrants); err != nil {
			t.Fatalf("moejs failed to load plugin %s: %v", dir, err)
		}
		if strings.HasPrefix(dir, "provider.") {
			src := string(raw)
			audits = append(audits, capAudit{
				ID:      dir,
				Refresh: strings.Contains(src, "onRefreshDownloadLink"),
				Upload:  strings.Contains(src, "upload"),
				Mkdir:   strings.Contains(src, "createDir") || strings.Contains(src, "mkdir"),
				Rename:  strings.Contains(src, "rename"),
				Move:    strings.Contains(src, "move"),
				Delete:  strings.Contains(src, "delete"),
				Share:   strings.Contains(src, "createShare"),
				Save:    strings.Contains(src, "saveShare") || strings.Contains(src, "SaveShare"),
			})
		}
	}

	provs := pm.CloudProviders()
	if len(provs) < 22 {
		t.Fatalf("expected >= 22 registered CloudProviders from 22 provider.* plugins, got %d", len(provs))
	}
	for _, p := range provs {
		if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Name) == "" {
			t.Fatalf("invalid registered CloudProvider: %+v", p)
		}
	}

	t.Logf("INVENTORY OK: %d provider.* + %d companion JS + %d wasm.* = %d total dirs; %d CloudProviders registered in moejs",
		len(providerDirs), len(companionDirs), len(wasmDirs), len(providerDirs)+len(companionDirs)+len(wasmDirs), len(provs))
	for _, a := range audits {
		t.Logf("PARITY %-20s refresh=%v upload=%v mkdir=%v rename=%v move=%v del=%v share=%v save=%v",
			a.ID, a.Refresh, a.Upload, a.Mkdir, a.Rename, a.Move, a.Delete, a.Share, a.Save)
	}
	for _, w := range wasmDirs {
		if _, err := os.Stat(filepath.Join(pluginsRoot, w, "plugin.wasm")); err != nil {
			t.Fatalf("missing wasm binary for %s: %v", w, err)
		}
	}
}

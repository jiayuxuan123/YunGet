package plugin_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/modpack"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
	"github.com/jiayuxuan123/yunget-mygo/internal/uiapp"
)

func TestLiveQA_All25PluginsInRealGoja(t *testing.T) {
	if os.Getenv("YUNGET_RUN_LIVE_QA") != "1" {
		t.Skip("set YUNGET_RUN_LIVE_QA=1")
	}
	pluginsRoot := `c:\Users\38476\Desktop\yunluo\YunGet-Plugins\plugins`
	entries, err := os.ReadDir(pluginsRoot)
	if err != nil {
		t.Fatalf("read plugins root: %v", err)
	}

	allGrants := []string{"http", "crypto", "log", "time", "account", "storage", "timer", "strategy", "webview", "ui", "fs"}

	pm := plugin.NewManagerMinimal()
	pm.SetStorageDir(filepath.Join(t.TempDir(), "storage"))
	for _, g := range allGrants {
		pm.SetGrant(g, true)
	}

	loadedCount := 0
	var failures []string

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid := e.Name()
		mfPath := filepath.Join(pluginsRoot, pid, "turbodl-plugin.json")
		rawMf, err := os.ReadFile(mfPath)
		if err != nil {
			continue
		}
		var mf struct {
			ID    string `json:"id"`
			Entry struct {
				Language    string `json:"language"`
				PluginClass string `json:"pluginClass"`
			} `json:"entry"`
		}
		if err := json.Unmarshal(rawMf, &mf); err != nil {
			failures = append(failures, fmt.Sprintf("%s: bad manifest: %v", pid, err))
			continue
		}
		jsPath := filepath.Join(pluginsRoot, pid, mf.Entry.PluginClass)
		jsBytes, err := os.ReadFile(jsPath)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: missing js %s: %v", pid, jsPath, err))
			continue
		}
		if _, err := pm.LoadScriptWithGrants(pid, jsPath, string(jsBytes), allGrants); err != nil {
			failures = append(failures, fmt.Sprintf("%s: Goja LoadScriptWithGrants FAILED: %v", pid, err))
			continue
		}
		loadedCount++
	}

	t.Logf("Loaded %d / 25 plugins into real Goja runtime", loadedCount)
	if len(failures) > 0 {
		for _, f := range failures {
			t.Errorf("PLUGIN FAILURE: %s", f)
		}
	}

	providers := pm.CloudProviders()
	t.Logf("Registered CloudProviders: %d", len(providers))
	if len(providers) < 17 {
		t.Errorf("expected >= 17 CloudProviders registered, got %d", len(providers))
	}
	requiredAll := []string{"resolveShare", "getDownloadLink", "getDownloadUrl", "verifyAccount", "fetchQuota", "listDir"}
	for _, spec := range providers {
		for _, m := range requiredAll {
			if !pm.CloudProviderHasMethod(spec.ID, m) {
				t.Errorf("CloudProvider %s (%s) MISSING required method %q", spec.ID, spec.PluginID, m)
			}
		}
		if spec.PluginID == "provider.xunlei" || spec.PluginID == "provider.guangya" {
			for _, smsM := range []string{"sendSmsCode", "verifySmsLogin"} {
				if !pm.CloudProviderHasMethod(spec.ID, smsM) {
					t.Errorf("CloudProvider %s (%s) MISSING sms method %q", spec.ID, spec.PluginID, smsM)
				}
			}
		}
	}
	t.Logf("ALL %d CloudProviders verified to register resolveShare + getDownloadLink/Url + verifyAccount + fetchQuota + listDir (plus SMS for xunlei/guangya)", len(providers))

	panels := pm.UiPanels("")
	t.Logf("Registered UI Panels: %d", len(panels))
	for _, p := range panels {
		irRaw, err := pm.RenderUiPanel(context.Background(), p.PluginID, p.ID, map[string]any{})
		if err != nil {
			t.Errorf("RenderUiPanel(%s/%s) failed: %v", p.PluginID, p.ID, err)
			continue
		}
		nodes, err := uiapp.DecodeYunIR(string(irRaw))
		if err != nil || len(nodes) == 0 {
			t.Errorf("DecodeYunIR(%s/%s) failed: err=%v len=%d raw=%s", p.PluginID, p.ID, err, len(nodes), string(irRaw))
		}
	}

	dir, err := pm.EvalStrategy("cdn.example.com", "strategy", map[string]any{
		"phase":              "http_error",
		"taskId":             "qa-1",
		"url":                "https://cdn.example.com/big.bin",
		"host":               "cdn.example.com",
		"httpStatus":         429,
		"currentConnections": 16,
	})
	if err != nil {
		t.Errorf("EvalStrategy failed: %v", err)
	} else if dir.MaxConnections == 0 && dir.RetryBackoffMs == 0 {
		t.Errorf("expected non-empty 429 StrategyDirective from strategy.smart-cloud-tuning, got %+v", dir)
	} else {
		t.Logf("Strategy 429 directive: %+v", dir)
	}

	wvs := pm.WebViewScriptsForURL("https://example.com/video/123")
	t.Logf("Matched WebViewScripts for https://example.com/video/123: %d", len(wvs))
	if len(wvs) == 0 {
		t.Errorf("expected userscript.web-media-helper WebView script matched")
	}
}

func TestLiveQA_RealTurboDL083DLLAndPolicy(t *testing.T) {
	if os.Getenv("YUNGET_RUN_LIVE_QA") != "1" {
		t.Skip("set YUNGET_RUN_LIVE_QA=1")
	}
	dllPath := `C:\Users\38476\AppData\Local\Programs\YunGet\turbodl_engine.dll`
	payload := bytes.Repeat([]byte("YunGet-3.0-TurboDL-0.8.3-Real-QA!"), 128*1024) // ~4.2 MiB
	wantSum := sha256.Sum256(payload)
	wantHex := hex.EncodeToString(wantSum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "qa_test.bin", time.Unix(1700000000, 0), bytes.NewReader(payload))
	}))
	defer srv.Close()

	eng, err := turbodl.OpenDLL(dllPath, turbodl.EngineOptions{
		CheckpointDir:       filepath.Join(t.TempDir(), "cp"),
		MaxActiveTasks:      4,
		MaxTotalConnections: 16,
		BufferBudgetBytes:   32 << 20,
		AllowLoopback:       true,
	})
	if err != nil {
		t.Fatalf("OpenDLL(%s) failed: %v", dllPath, err)
	}
	defer eng.Close()

	if !eng.NativeLoaded() {
		t.Fatalf("expected NativeLoaded() == true")
	}
	t.Logf("Loaded real native DLL: backend=%s caps=%s", eng.BackendName(), eng.Capabilities())

	dst := filepath.Join(t.TempDir(), "qa_test.bin")
	tid, err := eng.Submit(context.Background(), turbodl.TaskOptions{
		URL:            srv.URL + "/qa_test.bin",
		Destination:    dst,
		StableKey:      "live-qa-1",
		ExpectedSHA256: wantHex,
		Connections:    8,
	})
	if err != nil {
		t.Fatalf("Submit failed: %v", err)
	}

	if err := eng.ApplyTaskPolicy(tid, turbodl.TaskPolicyUpdate{
		Mask:            turbodl.PolicyMaskConnections | turbodl.PolicyMaskSpeedLimit,
		Connections:     4,
		SpeedLimitBytes: 50 << 20,
	}); err != nil {
		t.Fatalf("ApplyTaskPolicy live call on 0.8.3 DLL failed: %v", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		snap, err := eng.Query(tid)
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		if snap.State == turbodl.StateCompleted {
			raw, err := os.ReadFile(dst)
			if err != nil {
				t.Fatalf("read downloaded file: %v", err)
			}
			gotSum := sha256.Sum256(raw)
			if hex.EncodeToString(gotSum[:]) != wantHex {
				t.Fatalf("downloaded file SHA-256 mismatch!")
			}
			t.Logf("Real TurboDL 0.8.3 DLL download completed & SHA-256 verified (%d bytes)", len(raw))
			return
		}
		if snap.State == turbodl.StateFailed {
			t.Fatalf("download failed: %s (err=%d http=%d)", snap.Message, snap.Error, snap.HTTPStatus)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("download timed out")
}

func TestLiveQA_OfficialStarterModpackVerify(t *testing.T) {
	if os.Getenv("YUNGET_RUN_LIVE_QA") != "1" {
		t.Skip("set YUNGET_RUN_LIVE_QA=1")
	}
	pubPEM, err := os.ReadFile(`c:\Users\38476\Desktop\yunluo\YunGet-Plugins\keys\official-2026.pub`)
	if err != nil {
		t.Fatalf("read pubkey: %v", err)
	}
	block, _ := pem.Decode(pubPEM)
	if block == nil {
		t.Fatalf("bad pem")
	}
	pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatalf("parse pkix: %v", err)
	}
	pubKey := pubAny.(ed25519.PublicKey)

	for _, tc := range []struct {
		path      string
		wantCount int
	}{
		{`c:\Users\38476\Desktop\yunluo\YunGet-Plugins\packs\starter-power-pack.ygpack`, 11},
		{`c:\Users\38476\Desktop\yunluo\YunGet-Plugins\packs\all-cloud-drives.ygpack`, 23},
	} {
		rep, err := modpack.Inspect(tc.path, "windows", pubKey)
		if err != nil {
			t.Fatalf("Inspect(%s) FAILED: %v", tc.path, err)
		}
		if !rep.SignatureValid || len(rep.CompatibleIDs) != tc.wantCount {
			t.Fatalf("Inspect(%s) unexpected: sig=%v count=%d want=%d", tc.path, rep.SignatureValid, len(rep.CompatibleIDs), tc.wantCount)
		}
		res, err := modpack.VerifyAndInstall(tc.path, filepath.Join(t.TempDir(), "installed"), "windows", pubKey, true)
		if err != nil {
			t.Fatalf("VerifyAndInstall(%s) FAILED: %v", tc.path, err)
		}
		if !res.SignatureValid || len(res.InstalledIDs) != tc.wantCount {
			t.Fatalf("VerifyAndInstall(%s) unexpected: sig=%v count=%d", tc.path, res.SignatureValid, len(res.InstalledIDs))
		}
		t.Logf("Official %s Ed25519 signature + %d SHA-256 pins VERIFIED OK", filepath.Base(tc.path), len(res.InstalledIDs))
	}
}

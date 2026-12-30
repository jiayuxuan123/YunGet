package wasmrt

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
)

func loadOfficialWasm(t *testing.T, pluginDir string) []byte {
	t.Helper()
	base := filepath.Join("..", "..", "..", "..", "YunGet-Plugins", "plugins")
	if root := strings.TrimSpace(os.Getenv("YUNGET_PLUGINS_DIR")); root != "" {
		base = filepath.Join(root, "plugins")
	}
	p := filepath.Join(base, pluginDir, "plugin.wasm")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read official wasm %s: %v", p, err)
	}
	return raw
}

func TestOfficialFilenameSanitizerWasm(t *testing.T) {
	ctx := context.Background()
	wasmBytes := loadOfficialWasm(t, "wasm.filename-sanitizer")
	mod, err := LoadModule(ctx, "wasm.filename-sanitizer", wasmBytes, extkernel.NewCapabilityGranter(), nil, Config{})
	if err != nil {
		t.Fatalf("LoadModule: %v", err)
	}
	defer mod.Close(ctx)

	man, err := mod.Manifest(ctx)
	if err != nil || man == "" {
		t.Fatalf("Manifest failed: %q %v", man, err)
	}

	raw, err := mod.Invoke(ctx, "sanitizeFilename", `{"name":"CON.txt"}`)
	if err != nil {
		t.Fatalf("sanitizeFilename CON.txt: %v", err)
	}
	var out struct {
		OK        bool   `json:"ok"`
		Sanitized string `json:"sanitized"`
		Changed   bool   `json:"changed"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || !out.OK || out.Sanitized != "_CON.txt" || !out.Changed {
		t.Fatalf("unexpected CON.txt output: %s err=%v", raw, err)
	}

	raw2, err := mod.Invoke(ctx, "sanitizeFilename", `{"name":"a<b>c:d\"e/f\\g|h?i*j.  "}`)
	if err != nil {
		t.Fatalf("sanitizeFilename illegal: %v", err)
	}
	if err := json.Unmarshal([]byte(raw2), &out); err != nil || !out.OK || out.Sanitized != "a_b_c_d_e_f_g_h_i_j" {
		t.Fatalf("unexpected illegal output: %s err=%v", raw2, err)
	}

	var vol struct {
		OK            bool   `json:"ok"`
		IsMultiVolume bool   `json:"isMultiVolume"`
		BaseName      string `json:"baseName"`
		PartIndex     int    `json:"partIndex"`
		Format        string `json:"format"`
	}
	vRaw, err := mod.Invoke(ctx, "detectVolumeGroup", `{"name":"movie.part03.rar"}`)
	if err != nil || json.Unmarshal([]byte(vRaw), &vol) != nil || !vol.IsMultiVolume || vol.BaseName != "movie" || vol.PartIndex != 3 || vol.Format != "rar_part" {
		t.Fatalf("unexpected rar volume: %s err=%v", vRaw, err)
	}
	vRaw2, err := mod.Invoke(ctx, "detectVolumeGroup", `{"name":"archive.7z.002"}`)
	if err != nil || json.Unmarshal([]byte(vRaw2), &vol) != nil || !vol.IsMultiVolume || vol.BaseName != "archive" || vol.PartIndex != 2 || vol.Format != "7z_split" {
		t.Fatalf("unexpected 7z volume: %s err=%v", vRaw2, err)
	}
	vRaw3, err := mod.Invoke(ctx, "detectVolumeGroup", `{"name":"video.mkv"}`)
	if err != nil || json.Unmarshal([]byte(vRaw3), &vol) != nil || vol.IsMultiVolume {
		t.Fatalf("plain mkv should not be multi-volume: %s err=%v", vRaw3, err)
	}
}

func TestOfficialLinkFingerprintWasmAndCapabilityMediation(t *testing.T) {
	ctx := context.Background()
	wasmBytes := loadOfficialWasm(t, "wasm.link-fingerprint")
	granter := extkernel.NewCapabilityGranter()
	granter.SetPolicy(extkernel.GrantPolicy{
		PluginID:         "wasm.link-fingerprint",
		AllowedHTTPHosts: []string{".quark.cn"},
	})
	mod, err := LoadModule(ctx, "wasm.link-fingerprint", wasmBytes, granter, func(_ context.Context, req HostCallRequest) ([]byte, error) {
		return []byte(`status=ok:` + req.URL), nil
	}, Config{})
	if err != nil {
		t.Fatalf("LoadModule: %v", err)
	}
	defer mod.Close(ctx)

	f1, err := mod.Invoke(ctx, "fingerprint", `{"url":"HTTPS://PAN.QUARK.CN/s/abc123?utm_source=x&pwd=9999&spm=1#top"}`)
	if err != nil {
		t.Fatalf("fingerprint 1: %v", err)
	}
	f2, err := mod.Invoke(ctx, "fingerprint", `{"url":"https://pan.quark.cn/s/abc123?pwd=9999"}`)
	if err != nil {
		t.Fatalf("fingerprint 2: %v", err)
	}
	var fp1, fp2 struct {
		OK         bool   `json:"ok"`
		Normalized string `json:"normalized"`
		SHA256     string `json:"sha256"`
	}
	if json.Unmarshal([]byte(f1), &fp1) != nil || json.Unmarshal([]byte(f2), &fp2) != nil {
		t.Fatalf("bad json: %s | %s", f1, f2)
	}
	if !fp1.OK || fp1.Normalized != "https://pan.quark.cn/s/abc123?pwd=9999" || fp1.SHA256 != fp2.SHA256 || len(fp1.SHA256) != 64 {
		t.Fatalf("fingerprint mismatch: %+v vs %+v", fp1, fp2)
	}

	// Authorized hostProbe succeeds.
	okProbe, err := mod.Invoke(ctx, "hostProbe", `{"url":"https://pan.quark.cn/s/abc123"}`)
	if err != nil {
		t.Fatalf("hostProbe allowed: %v", err)
	}
	var pr struct {
		OK         bool   `json:"ok"`
		HostResult string `json:"hostResult"`
		Error      string `json:"error"`
	}
	if json.Unmarshal([]byte(okProbe), &pr) != nil || !pr.OK {
		t.Fatalf("expected allowed hostProbe ok, got %s", okProbe)
	}

	// Unauthorized hostProbe denied by CapabilityGranter.
	denyProbe, err := mod.Invoke(ctx, "hostProbe", `{"url":"https://evil.example.com/steal"}`)
	if err != nil {
		t.Fatalf("hostProbe deny call failed: %v", err)
	}
	pr = struct {
		OK         bool   `json:"ok"`
		HostResult string `json:"hostResult"`
		Error      string `json:"error"`
	}{}
	if json.Unmarshal([]byte(denyProbe), &pr) != nil || pr.OK || pr.Error != "capability_denied" {
		t.Fatalf("expected capability_denied, got %s", denyProbe)
	}

	// Loopback SSRF denied by CapabilityGranter.
	ssrfProbe, err := mod.Invoke(ctx, "hostProbe", `{"url":"http://127.0.0.1:8080/secret"}`)
	if err != nil {
		t.Fatalf("hostProbe ssrf call failed: %v", err)
	}
	if json.Unmarshal([]byte(ssrfProbe), &pr) != nil || pr.OK || pr.Error != "capability_denied" {
		t.Fatalf("expected SSRF capability_denied, got %s", ssrfProbe)
	}
}

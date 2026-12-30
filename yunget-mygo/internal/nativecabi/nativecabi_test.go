package nativecabi

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
)

func findZig(t *testing.T) string {
	t.Helper()
	known := `D:\CodexResearch\toolchains\zig-0.14.1\zig-x86_64-windows-0.14.1\zig.exe`
	if _, err := os.Stat(known); err == nil {
		return known
	}
	if p, err := exec.LookPath("zig"); err == nil {
		return p
	}
	t.Skip("zig compiler not available")
	return ""
}

func TestNativeCABIGateTamperRevocationAndCrashSafeMode(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows DLL compilation test")
	}
	zig := findZig(t)
	src := filepath.Join("..", "..", "templates", "native_cabi_example", "plugin.c")
	dllPath := filepath.Join(t.TempDir(), "example_plugin.dll")
	cmd := exec.Command(zig, "cc", "-shared", "-O2", src, "-o", dllPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("zig cc build failed: %v\n%s", err, string(out))
	}

	raw, err := os.ReadFile(dllPath)
	if err != nil {
		t.Fatalf("read dll: %v", err)
	}
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	sig := ed25519.Sign(priv, raw)

	dataDir := t.TempDir()
	gate := NewExperimentalNativeGate()
	rev := extkernel.NewRevocationStore(map[string]ed25519.PublicKey{"root": pub})
	loader := NewLoader(dataDir, gate, map[string]ed25519.PublicKey{"k1": pub}, rev)
	art := Artifact{
		PluginID:        "native.example-cabi",
		Path:            dllPath,
		ExpectedSHA256:  digest,
		KeyID:           "k1",
		SignatureBase64: base64.StdEncoding.EncodeToString(sig),
	}

	// 1. Default OFF + external overrides MUST NOT bypass gate.
	for _, srcName := range []string{"plugin_manifest", "ygpack_settings", "cli_flag", "env:YUNGET_ENABLE_NATIVE_CABI", "mcp_tool"} {
		if err := gate.TryOverrideFromExternal(srcName); err == nil {
			t.Fatalf("external override %q must be rejected", srcName)
		}
	}
	if gate.IsEnabled() {
		t.Fatal("gate must remain disabled")
	}
	if _, err := loader.Load(art); err == nil {
		t.Fatal("expected load to fail while gate is OFF")
	}

	// 2. Explicit user enable -> loads and invokes real compiled DLL.
	gate.SetUserConfirmedEnabled(true)
	lp, err := loader.Load(art)
	if err != nil {
		t.Fatalf("Load valid signed DLL failed: %v", err)
	}
	if lp.ABIVersion() != 1 || lp.ID() != "native.example-cabi" {
		_ = lp.Close()
		t.Fatalf("unexpected abi/id: %d / %q", lp.ABIVersion(), lp.ID())
	}
	resp, err := lp.Invoke("ping", "{}")
	if err != nil || !strings.Contains(resp, `"pong":true`) {
		_ = lp.Close()
		t.Fatalf("Invoke ping failed: %q err=%v", resp, err)
	}
	_ = lp.Close()

	// 3. 1-byte tamper rejected BEFORE loading.
	tampered := append([]byte(nil), raw...)
	tampered[len(tampered)-1] ^= 0xff
	tamperedPath := filepath.Join(t.TempDir(), "tampered.dll")
	if err := os.WriteFile(tamperedPath, tampered, 0o644); err != nil {
		t.Fatalf("write tampered dll: %v", err)
	}
	badArt := art
	badArt.Path = tamperedPath
	if _, err := loader.Load(badArt); err == nil {
		t.Fatal("expected 1-byte tampered DLL rejected before load")
	}

	// 4. Revoked DLL rejected BEFORE loading.
	srl, err := extkernel.SignRevocationList("root", priv, extkernel.RevocationPayload{
		Version:       1,
		IssuedAt:      time.Now().UTC().Format(time.RFC3339),
		RevokedSHA256: []string{digest},
		Reasons:       map[string]string{digest: "security advisory"},
	})
	if err != nil {
		t.Fatalf("SignRevocationList: %v", err)
	}
	if err := rev.Apply(srl); err != nil {
		t.Fatalf("Apply revocation: %v", err)
	}
	if _, err := loader.Load(art); err == nil {
		t.Fatal("expected revoked DLL rejected before load")
	}

	// 5. Two crashes automatically persist safe_mode.flag and block subsequent loads.
	revClean := extkernel.NewRevocationStore(map[string]ed25519.PublicKey{"root": pub})
	loader2 := NewLoader(dataDir, gate, map[string]ed25519.PublicKey{"k1": pub}, revClean)
	triggered, err := loader2.RecordCrash("native.example-cabi", "segfault-1")
	if err != nil || triggered {
		t.Fatalf("1st crash should not trigger safe mode yet: triggered=%v err=%v", triggered, err)
	}
	triggered, err = loader2.RecordCrash("native.example-cabi", "segfault-2")
	if err != nil || !triggered {
		t.Fatalf("2nd crash must trigger safe mode: triggered=%v err=%v", triggered, err)
	}
	if !extkernel.DetectSafeMode(nil, dataDir).Active {
		t.Fatal("safe_mode.flag must be active after 2 crashes")
	}
	if _, err := loader2.Load(art); err == nil {
		t.Fatal("expected safe mode to block native DLL load")
	}
}

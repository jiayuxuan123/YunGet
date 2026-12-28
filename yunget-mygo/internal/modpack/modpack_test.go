package modpack

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestModpackSignStripPlatformFilterAndTamperGuard(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	dir := t.TempDir()
	packPath := filepath.Join(dir, "starter.ygpack")

	err = Export(packPath, ExportInput{
		Manifest: Manifest{
			ID:        "starter-power-pack",
			Name:      "云取推荐整合包",
			Version:   "26.12.28",
			Author:    "YunGet",
			TrustTier: TrustOfficial,
		},
		Plugins: []ExportPlugin{
			{ID: "provider.quark", Version: "2.0.0", Platforms: []string{"windows", "android"}, Content: []byte("/* quark */")},
			{ID: "engine.aria2-bridge", Version: "2.0.0", Platforms: []string{"windows"}, Content: []byte("/* win only */")},
		},
		RawConfig: map[string]any{
			"maxConnections": 16,
			"quarkCookie":    "MUST_NOT_LEAK",
			"githubToken":    "ghp_secret",
			"nested": map[string]any{
				"theme":         "dark",
				"accountSecret": "MUST_NOT_LEAK_2",
			},
		},
		PrivateKey: priv,
		KeyID:      "official-2026",
	})
	if err != nil {
		t.Fatalf("Export: %v", err)
	}

	// Install on Android target: skips windows-only engine bridge, verifies signature & strips credentials
	androidDir := filepath.Join(dir, "android_plugins")
	res, err := VerifyAndInstall(packPath, androidDir, "android", pub, true)
	if err != nil {
		t.Fatalf("VerifyAndInstall android: %v", err)
	}
	if !res.SignatureValid || len(res.InstalledIDs) != 1 || res.InstalledIDs[0] != "provider.quark" || len(res.SkippedIDs) != 1 {
		t.Fatalf("unexpected android install result: %+v", res)
	}
	if _, leaked := res.Manifest.Settings["quarkCookie"]; leaked {
		t.Fatalf("cookie leaked into exported modpack settings!")
	}
	if _, leaked := res.Manifest.Settings["githubToken"]; leaked {
		t.Fatalf("token leaked into exported modpack settings!")
	}
	if nested, ok := res.Manifest.Settings["nested"].(map[string]any); ok {
		if _, leaked := nested["accountSecret"]; leaked {
			t.Fatalf("nested secret leaked into exported modpack settings!")
		}
	}

	// Tampering with a plugin file inside the ZIP must fail SHA-256 lock verification
	tampered := filepath.Join(dir, "tampered.ygpack")
	tamperZipFile(t, packPath, tampered, "plugins/provider.quark.js", []byte("/* evil */"))
	if _, err := VerifyAndInstall(tampered, filepath.Join(dir, "out2"), "windows", pub, true); err == nil {
		t.Fatalf("tampered modpack must be rejected")
	}
}

func tamperZipFile(t *testing.T, src, dst, target string, replacement []byte) {
	t.Helper()
	zr, err := zip.OpenReader(src)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer zr.Close()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		w, _ := zw.Create(f.Name)
		if f.Name == target {
			_, _ = w.Write(replacement)
		} else {
			rc, _ := f.Open()
			_, _ = io.Copy(w, rc)
			_ = rc.Close()
		}
	}
	_ = zw.Close()
	if err := os.WriteFile(dst, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write tampered zip: %v", err)
	}
}

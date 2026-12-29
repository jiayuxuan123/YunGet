package modpack

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModpackRejectsUnsignedOfficialSpoofAndPreservesNameCamelCaseJSON(t *testing.T) {
	dir := t.TempDir()
	spoofPath := filepath.Join(dir, "spoof.ygpack")
	err := Export(spoofPath, ExportInput{
		Manifest: Manifest{
			ID:        "fake.official",
			Name:      "假官方包",
			Version:   "1.0.0",
			Author:    "attacker",
			TrustTier: TrustOfficial,
			Platforms: []string{"windows", "android"},
		},
		Plugins: []ExportPlugin{
			{ID: "provider.demo", Name: "示例网盘", Version: "1.0.0", Platforms: []string{"windows"}, Content: []byte("plugin.defineMeta({id:'provider.demo',version:'1.0.0'});")},
		},
	})
	if err != nil {
		t.Fatalf("export failed: %v", err)
	}
	if _, err := Inspect(spoofPath, "windows", nil); err == nil || !strings.Contains(err.Error(), "official") {
		t.Fatalf("unsigned trustTier=official MUST be rejected, got err=%v", err)
	}

	okPath := filepath.Join(dir, "community.ygpack")
	if err := Export(okPath, ExportInput{
		Manifest: Manifest{
			ID:        "comm.pack",
			Name:      "社区包",
			Version:   "1.0.0",
			Author:    "dev",
			TrustTier: TrustCommunity,
			Platforms: []string{"windows"},
		},
		Plugins: []ExportPlugin{
			{ID: "provider.demo", Name: "示例网盘", Version: "1.0.0", Platforms: []string{"windows"}, Content: []byte("plugin.defineMeta({id:'provider.demo',version:'1.0.0'});")},
		},
	}); err != nil {
		t.Fatal(err)
	}
	rep, err := Inspect(okPath, "windows", nil)
	if err != nil {
		t.Fatalf("inspect community pack: %v", err)
	}
	if len(rep.Lock.Entries) != 1 || rep.Lock.Entries[0].Name != "示例网盘" {
		t.Fatalf("expected ExportPlugin.Name preserved in LockEntry, got %+v", rep.Lock.Entries)
	}
	raw, _ := json.Marshal(rep)
	if !strings.Contains(string(raw), `"compatibleIds"`) || !strings.Contains(string(raw), `"signatureValid"`) {
		t.Fatalf("expected camelCase JSON tags on InspectReport, got %s", string(raw))
	}

	// Entry count limit (Zip Bomb guard)
	bombPath := filepath.Join(dir, "bomb.ygpack")
	f, _ := os.Create(bombPath)
	zw := zip.NewWriter(f)
	for i := 0; i < 520; i++ {
		w, _ := zw.Create("f" + string(rune('a'+(i%26))) + filepath.Base(dir) + "_" + strings.Repeat("x", i%5+1))
		_, _ = w.Write([]byte("1"))
	}
	_ = zw.Close()
	_ = f.Close()
	if _, err := Inspect(bombPath, "windows", nil); err == nil {
		t.Fatalf("expected zip with >512 entries to be rejected")
	}
}

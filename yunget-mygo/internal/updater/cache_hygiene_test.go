package updater

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneStaleUpdateCacheIn(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	oldTime := now.Add(-5 * 24 * time.Hour)
	freshTime := now.Add(-6 * time.Hour)

	oldVerDir := filepath.Join(root, "yunget-updates", "2.8.10")
	freshVerDir := filepath.Join(root, "yunget-updates", "2.8.15")
	stageOld := filepath.Join(root, "yunget-stage-1234-1")
	applyLog := filepath.Join(root, "yunget-updates", "apply.log")
	oldScript := filepath.Join(root, "yunget-apply-1234.ps1")
	unrelated := filepath.Join(root, "other-app.tmp")

	for _, dir := range []string{oldVerDir, freshVerDir, stageOld} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	_ = os.WriteFile(filepath.Join(oldVerDir, "YunGet.exe"), make([]byte, 4096), 0o644)
	_ = os.WriteFile(filepath.Join(freshVerDir, "YunGet.exe"), make([]byte, 2048), 0o644)
	_ = os.WriteFile(filepath.Join(stageOld, "tmp.bin"), make([]byte, 1024), 0o644)
	_ = os.WriteFile(applyLog, []byte("ok\n"), 0o644)
	_ = os.WriteFile(oldScript, []byte("# ps1"), 0o644)
	_ = os.WriteFile(unrelated, []byte("keep"), 0o644)

	_ = os.Chtimes(oldVerDir, oldTime, oldTime)
	_ = os.Chtimes(freshVerDir, freshTime, freshTime)
	_ = os.Chtimes(stageOld, oldTime, oldTime)
	_ = os.Chtimes(applyLog, oldTime, oldTime)
	_ = os.Chtimes(oldScript, oldTime, oldTime)
	_ = os.Chtimes(unrelated, oldTime, oldTime)

	removed, reclaimed := PruneStaleUpdateCacheIn(root, 3*24*time.Hour, now)
	if removed != 3 {
		t.Fatalf("expected 3 stale update items removed, got %d", removed)
	}
	if reclaimed < 4096+1024 {
		t.Fatalf("expected reclaimed >= 5120 bytes, got %d", reclaimed)
	}
	if _, err := os.Stat(oldVerDir); !os.IsNotExist(err) {
		t.Fatalf("expected oldVerDir removed")
	}
	if _, err := os.Stat(freshVerDir); err != nil {
		t.Fatalf("expected freshVerDir preserved: %v", err)
	}
	if _, err := os.Stat(applyLog); err != nil {
		t.Fatalf("expected apply.log preserved: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("expected unrelated file preserved: %v", err)
	}
}

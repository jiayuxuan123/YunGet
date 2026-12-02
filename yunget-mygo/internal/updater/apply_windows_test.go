//go:build windows

package updater

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyUpdatePortableGeneratesCmdAndRequiresExe(t *testing.T) {
	tmp := t.TempDir()
	goodZip := filepath.Join(tmp, "portable.zip")
	if err := writeTestZip(goodZip, map[string]string{
		"YunGet.exe":      "binary",
		"data/readme.txt": "hello",
	}); err != nil {
		t.Fatal(err)
	}

	targetExeDir := filepath.Join(tmp, "安装目录_中文")
	_ = os.MkdirAll(targetExeDir, 0o755)
	pid := 987654
	scriptPath := filepath.Join(os.TempDir(), "yunget-apply-987654.cmd")
	t.Cleanup(func() { _ = os.Remove(scriptPath) })

	if err := applyUpdateInDir(InstallModePortable, goodZip, targetExeDir, pid, false); err != nil {
		t.Fatalf("applyUpdateInDir portable failed: %v", err)
	}
	scriptBytes, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("expected generated cmd script at %s: %v", scriptPath, err)
	}
	sc := string(scriptBytes)
	if !strings.Contains(sc, "@echo off\nchcp 65001 >nul") || !strings.Contains(sc, "xcopy /E /Y /I") || !strings.Contains(sc, "YunGet.exe") || !strings.Contains(sc, "987654") || !strings.Contains(sc, "安装目录_中文") {
		t.Fatalf("unexpected cmd script content:\n%s", sc)
	}

	noExeZip := filepath.Join(tmp, "noexe.zip")
	if err := writeTestZip(noExeZip, map[string]string{"readme.txt": "no exe"}); err != nil {
		t.Fatal(err)
	}
	if err := applyUpdateInDir(InstallModePortable, noExeZip, targetExeDir, pid, false); err == nil {
		t.Fatal("expected error when portable zip lacks YunGet.exe")
	}
}

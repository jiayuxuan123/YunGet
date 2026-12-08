//go:build windows

package updater

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestApplyUpdatePortableGeneratesPowerShellAndRequiresExe(t *testing.T) {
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
	scriptPath := filepath.Join(os.TempDir(), "yunget-apply-987654.ps1")
	t.Cleanup(func() { _ = os.Remove(scriptPath) })

	if err := applyUpdateInDir(InstallModePortable, goodZip, targetExeDir, pid, false); err != nil {
		t.Fatalf("applyUpdateInDir portable failed: %v", err)
	}
	scriptBytes, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("expected generated ps1 script at %s: %v", scriptPath, err)
	}
	if len(scriptBytes) < 3 || scriptBytes[0] != 0xEF || scriptBytes[1] != 0xBB || scriptBytes[2] != 0xBF {
		t.Fatalf("expected UTF-8 BOM in generated ps1 script for Chinese path safety")
	}
	sc := string(scriptBytes[3:])
	if !strings.Contains(sc, "WaitForExit(30000)") || !strings.Contains(sc, "Copy-Item") || !strings.Contains(sc, "YunGet.exe") || !strings.Contains(sc, "987654") || !strings.Contains(sc, "安装目录_中文") {
		t.Fatalf("unexpected ps1 script content:\n%s", sc)
	}
	if strings.Contains(sc, "tasklist") || strings.Contains(sc, "| find ") {
		t.Fatalf("script must not rely on fragile tasklist|find pipe:\n%s", sc)
	}

	noExeZip := filepath.Join(tmp, "noexe.zip")
	if err := writeTestZip(noExeZip, map[string]string{"readme.txt": "no exe"}); err != nil {
		t.Fatal(err)
	}
	if err := applyUpdateInDir(InstallModePortable, noExeZip, targetExeDir, pid, false); err == nil {
		t.Fatal("expected error when portable zip lacks YunGet.exe")
	}
}

func TestApplySingleExeLivePowerShellSwapWithChinesePath(t *testing.T) {
	tmp := t.TempDir()
	dstDir := filepath.Join(tmp, "云取 安装目录")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dstExe := filepath.Join(dstDir, "YunGet.exe")
	srcExe := filepath.Join(tmp, "YunGet-merged.exe")
	logPath := filepath.Join(tmp, "apply.log")

	oldContent := []byte("OLD-YUNGET-2.8.6.1-BINARY-PAYLOAD")
	newContent := []byte("NEW-YUNGET-2.8.8-MERGED-BINARY-PAYLOAD-WITH-EXTRA-BYTES")
	if err := os.WriteFile(dstExe, oldContent, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcExe, newContent, 0o644); err != nil {
		t.Fatal(err)
	}

	scriptPath := filepath.Join(tmp, "swap-live.ps1")
	script := buildSingleExeApplyScript(99999999, srcExe, dstExe, logPath, false)
	if err := writeUTF8BOMFile(scriptPath, script); err != nil {
		t.Fatal(err)
	}
	if err := startHiddenPowerShellScript(scriptPath); err != nil {
		t.Fatalf("startHiddenPowerShellScript failed: %v", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		got, err := os.ReadFile(dstExe)
		if err == nil && bytes.Equal(got, newContent) {
			if _, statErr := os.Stat(srcExe); os.IsNotExist(statErr) {
				return
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	got, _ := os.ReadFile(dstExe)
	logBytes, _ := os.ReadFile(logPath)
	t.Fatalf("live PowerShell single_exe swap did not complete in time; dst=%q log=\n%s", string(got), string(logBytes))
}

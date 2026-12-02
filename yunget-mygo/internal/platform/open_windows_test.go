//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestOpenURLValidationAndShellExecute(t *testing.T) {
	orig := shellExecuteFunc
	defer func() { shellExecuteFunc = orig }()

	var calledWith string
	shellExecuteFunc = func(target string) error {
		calledWith = target
		return nil
	}

	badURLs := []string{
		"",
		"   ",
		"javascript:alert(1)",
		"file:///C:/Windows/win.ini",
		"cmd:/c calc",
		"https://example.com/path\r\n&calc.exe",
		"https://example.com/path\x00",
		"ftp://example.com/a.zip",
	}
	for _, raw := range badURLs {
		calledWith = ""
		if err := OpenURL(raw); err == nil {
			t.Fatalf("OpenURL(%q) succeeded, want error", raw)
		}
		if calledWith != "" {
			t.Fatalf("OpenURL(%q) invoked shellExecuteFunc with %q", raw, calledWith)
		}
	}

	valid := "https://example.com/watch?v=1&list=2"
	if err := OpenURL(valid); err != nil {
		t.Fatalf("OpenURL(%q) failed: %v", valid, err)
	}
	if calledWith != valid {
		t.Fatalf("OpenURL target = %q, want %q", calledWith, valid)
	}
}

func TestOpenFileValidation(t *testing.T) {
	orig := shellExecuteFunc
	defer func() { shellExecuteFunc = orig }()

	var calledWith string
	shellExecuteFunc = func(target string) error {
		calledWith = target
		return nil
	}

	if err := OpenFile(""); err == nil {
		t.Fatal("OpenFile(\"\") succeeded, want error")
	}
	if err := OpenFile("C:\\temp\\a\x00b.txt"); err == nil {
		t.Fatal("OpenFile with NUL succeeded, want error")
	}

	sample := `C:\Users\test\Downloads\a & b\movie.mp4`
	if err := OpenFile(sample); err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	if calledWith != filepath.Clean(sample) {
		t.Fatalf("OpenFile target = %q, want %q", calledWith, filepath.Clean(sample))
	}
}

func TestBuildRevealCmdLineHandlesSpacesAndCommas(t *testing.T) {
	target := `C:\Users\test\My Downloads, 2026\..\My Downloads, 2026\video final.mp4`
	cmdLine, err := buildRevealCmdLine(target)
	if err != nil {
		t.Fatalf("buildRevealCmdLine failed: %v", err)
	}
	want := `explorer.exe /select,"C:\Users\test\My Downloads, 2026\video final.mp4"`
	if cmdLine != want {
		t.Fatalf("cmdLine = %q, want %q", cmdLine, want)
	}

	if _, err := buildRevealCmdLine(`C:\bad"path\a.txt`); err == nil {
		t.Fatal("buildRevealCmdLine accepted quote char, want error")
	}
}

func TestSetPreventSleepRunsOnSingleLockedOSThread(t *testing.T) {
	const workers = 6
	var wg sync.WaitGroup
	tids := make(chan uint32, workers*2)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			tids <- setPreventSleepSync(idx%2 == 0)
			tids <- setPreventSleepSync(false)
		}(i)
	}
	wg.Wait()
	close(tids)

	var first uint32
	for tid := range tids {
		if tid == 0 {
			t.Fatal("GetCurrentThreadId returned 0")
		}
		if first == 0 {
			first = tid
		} else if tid != first {
			t.Fatalf("SetPreventSleep executed on multiple OS threads: %d vs %d", first, tid)
		}
	}
	SetPreventSleep(false)
}

func TestCancelScheduledShutdownReturnsRealErrorWhenNoneScheduled(t *testing.T) {
	// 当系统当前没有待执行的定时关机任务时，shutdown /a 返回非零退出码（1116）
	if err := CancelScheduledShutdown(); err == nil {
		t.Fatal("CancelScheduledShutdown() returned nil when no shutdown is scheduled, want real exit error")
	}
}

func TestFindChromiumBrowserIncludesLocalAppDataPaths(t *testing.T) {
	root := t.TempDir()
	localAppData := filepath.Join(root, "LocalAppData")
	pf := filepath.Join(root, "ProgramFiles")
	pf86 := filepath.Join(root, "ProgramFilesX86")

	// 1. 仅存在用户级 Chrome
	chromeUser := filepath.Join(localAppData, "Google", "Chrome", "Application", "chrome.exe")
	if err := os.MkdirAll(filepath.Dir(chromeUser), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(chromeUser, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findChromiumBrowserWithEnv(localAppData, pf, pf86); got != chromeUser {
		t.Fatalf("got %q, want %q", got, chromeUser)
	}

	// 2. 存在用户级 Edge 时也能定位
	edgeUser := filepath.Join(localAppData, "Microsoft", "Edge", "Application", "msedge.exe")
	if err := os.MkdirAll(filepath.Dir(edgeUser), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(edgeUser, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findChromiumBrowserWithEnv(localAppData, pf, pf86); got != edgeUser {
		t.Fatalf("got %q, want %q", got, edgeUser)
	}
}

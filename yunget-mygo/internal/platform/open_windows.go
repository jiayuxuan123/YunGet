//go:build windows

package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
	swShowNormal     = 1
	maxOpenTargetLen = 16384
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procSetThreadExecState = kernel32.NewProc("SetThreadExecutionState")
	procGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")

	shell32           = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")

	shellExecuteFunc = defaultShellExecuteOpen
)

type sleepRequest struct {
	prevent bool
	done    chan uint32
}

var (
	preventSleepOnce sync.Once
	preventSleepCh   chan sleepRequest
)

func initPreventSleepWorker() {
	preventSleepCh = make(chan sleepRequest, 16)
	go func() {
		runtime.LockOSThread()
		for req := range preventSleepCh {
			applyThreadExecutionState(req.prevent)
			var tid uint32
			if procGetCurrentThreadID.Find() == nil {
				r1, _, _ := procGetCurrentThreadID.Call()
				tid = uint32(r1)
			}
			req.done <- tid
		}
	}()
}

func applyThreadExecutionState(prevent bool) {
	if procSetThreadExecState.Find() != nil {
		return
	}
	flags := uintptr(esContinuous)
	if prevent {
		flags |= esSystemRequired
	}
	_, _, _ = procSetThreadExecState.Call(flags)
}

func hasControlChar(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func validateHTTPURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("empty url")
	}
	if len(trimmed) > maxOpenTargetLen {
		return "", errors.New("url too long")
	}
	if hasControlChar(trimmed) {
		return "", errors.New("url contains control characters")
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "", errors.New("only http and https urls are allowed")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return "", errors.New("invalid http url")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("only http and https urls are allowed")
	}
	return trimmed, nil
}

func validateLocalTarget(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", errors.New("empty path")
	}
	if len(trimmed) > maxOpenTargetLen {
		return "", errors.New("path too long")
	}
	if hasControlChar(trimmed) {
		return "", errors.New("path contains control characters")
	}
	return filepath.Clean(trimmed), nil
}

func defaultShellExecuteOpen(target string) error {
	if err := procShellExecuteW.Find(); err != nil {
		return err
	}
	verbPtr, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	r1, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(targetPtr)),
		0,
		0,
		swShowNormal,
	)
	if r1 <= 32 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("ShellExecuteW failed (code=%d): %w", r1, callErr)
		}
		return fmt.Errorf("ShellExecuteW failed with code %d", r1)
	}
	return nil
}

func buildRevealCmdLine(target string) (string, error) {
	cleanTarget, err := validateLocalTarget(target)
	if err != nil {
		return "", err
	}
	if strings.ContainsRune(cleanTarget, '"') {
		return "", errors.New("path contains unsupported quote character")
	}
	return fmt.Sprintf(`explorer.exe /select,"%s"`, cleanTarget), nil
}

func OpenFolder(dir string) error {
	cleanDir, err := validateLocalTarget(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cleanDir, 0o755); err != nil {
		return err
	}
	return exec.Command("explorer.exe", cleanDir).Start()
}

func RevealInExplorer(target string) error {
	cleanTarget, err := validateLocalTarget(target)
	if err != nil {
		return err
	}
	st, statErr := os.Stat(cleanTarget)
	if statErr == nil && !st.IsDir() {
		cmdLine, err := buildRevealCmdLine(cleanTarget)
		if err != nil {
			return err
		}
		cmd := exec.Command("explorer.exe")
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: cmdLine}
		return cmd.Start()
	}
	dir := cleanTarget
	if statErr != nil {
		dir = filepath.Dir(cleanTarget)
	}
	return OpenFolder(dir)
}

func OpenFile(path string) error {
	cleanPath, err := validateLocalTarget(path)
	if err != nil {
		return err
	}
	return shellExecuteFunc(cleanPath)
}

func OpenURL(raw string) error {
	validURL, err := validateHTTPURL(raw)
	if err != nil {
		return err
	}
	return shellExecuteFunc(validURL)
}

func setPreventSleepSync(prevent bool) uint32 {
	preventSleepOnce.Do(initPreventSleepWorker)
	done := make(chan uint32, 1)
	preventSleepCh <- sleepRequest{prevent: prevent, done: done}
	return <-done
}

func SetPreventSleep(prevent bool) {
	_ = setPreventSleepSync(prevent)
}

func runShutdownCommand(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "shutdown", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := string(bytes.TrimSpace(out))
		if msg != "" {
			return fmt.Errorf("shutdown %s failed: %w (%s)", strings.Join(args, " "), err, msg)
		}
		return fmt.Errorf("shutdown %s failed: %w", strings.Join(args, " "), err)
	}
	return nil
}

func ScheduleShutdown60s() error {
	return runShutdownCommand("/s", "/t", "60", "/c", "YunGet 全部下载已完成，将在 60 秒后自动关机")
}

func CancelScheduledShutdown() error {
	return runShutdownCommand("/a")
}

func findChromiumBrowserWithEnv(localAppData, programFiles, programFilesX86 string) string {
	var candidates []string
	addIfBase := func(base string, relParts ...string) {
		base = strings.TrimSpace(base)
		if base == "" {
			return
		}
		parts := append([]string{base}, relParts...)
		candidates = append(candidates, filepath.Join(parts...))
	}

	if programFilesX86 == "" {
		programFilesX86 = `C:\Program Files (x86)`
	}
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}

	// Edge（系统级 + 用户级）
	addIfBase(programFilesX86, "Microsoft", "Edge", "Application", "msedge.exe")
	addIfBase(programFiles, "Microsoft", "Edge", "Application", "msedge.exe")
	addIfBase(localAppData, "Microsoft", "Edge", "Application", "msedge.exe")

	// Chrome（系统级 + 用户级）
	addIfBase(programFiles, "Google", "Chrome", "Application", "chrome.exe")
	addIfBase(programFilesX86, "Google", "Chrome", "Application", "chrome.exe")
	addIfBase(localAppData, "Google", "Chrome", "Application", "chrome.exe")

	// 常见 Chromium 衍生浏览器用户级/系统级安装路径
	addIfBase(localAppData, "Chromium", "Application", "chrome.exe")
	addIfBase(programFiles, "Chromium", "Application", "chrome.exe")
	addIfBase(localAppData, "BraveSoftware", "Brave-Browser", "Application", "brave.exe")
	addIfBase(programFiles, "BraveSoftware", "Brave-Browser", "Application", "brave.exe")
	addIfBase(localAppData, "Vivaldi", "Application", "vivaldi.exe")
	addIfBase(programFiles, "Vivaldi", "Application", "vivaldi.exe")

	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func FindChromiumBrowser() string {
	return findChromiumBrowserWithEnv(
		os.Getenv("LOCALAPPDATA"),
		os.Getenv("ProgramFiles"),
		os.Getenv("ProgramFiles(x86)"),
	)
}

func LocalLanAddresses() []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil || ipNet.IP.IsLoopback() {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil {
				continue
			}
			s := v4.String()
			if !strings.HasPrefix(s, "169.254.") {
				ips = append(ips, s)
			}
		}
	}
	return ips
}

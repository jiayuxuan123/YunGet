//go:build windows

package platform

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procSetThreadExecState = kernel32.NewProc("SetThreadExecutionState")
)

func OpenFolder(dir string) error {
	_ = os.MkdirAll(dir, 0o755)
	return exec.Command("explorer.exe", dir).Start()
}

func RevealInExplorer(target string) error {
	st, err := os.Stat(target)
	if err == nil && !st.IsDir() {
		return exec.Command("explorer.exe", "/select,"+target).Start()
	}
	dir := target
	if err != nil {
		dir = filepath.Dir(target)
	}
	return OpenFolder(dir)
}

func OpenFile(path string) error {
	return exec.Command("cmd", "/c", "start", "", path).Start()
}

func OpenURL(raw string) error {
	return exec.Command("cmd", "/c", "start", "", raw).Start()
}

func SetPreventSleep(prevent bool) {
	if procSetThreadExecState.Find() != nil {
		return
	}
	flags := uintptr(esContinuous)
	if prevent {
		flags |= esSystemRequired
	}
	_, _, _ = procSetThreadExecState.Call(flags)
}

func ScheduleShutdown60s() error {
	return exec.Command("shutdown", "/s", "/t", "60", "/c", "YunGet 全部下载已完成，将在 60 秒后自动关机").Start()
}

func CancelScheduledShutdown() error {
	return exec.Command("shutdown", "/a").Start()
}

func FindChromiumBrowser() string {
	candidates := []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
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

//go:build !windows && !android

package platform

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func OpenFolder(dir string) error {
	_ = os.MkdirAll(dir, 0o755)
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", dir).Start()
	case "linux":
		return exec.Command("xdg-open", dir).Start()
	default:
		return nil
	}
}

func RevealInExplorer(target string) error {
	return OpenFolder(filepath.Dir(target))
}

func OpenFile(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "linux":
		return exec.Command("xdg-open", path).Start()
	default:
		return nil
	}
}

func OpenURL(raw string) error { return OpenFile(raw) }

func SetPreventSleep(bool) {}

func ScheduleShutdown60s() error { return nil }

func CancelScheduledShutdown() error { return nil }

func FindChromiumBrowser() string { return "" }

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
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok && ipNet.IP != nil {
				if v4 := ipNet.IP.To4(); v4 != nil && !strings.HasPrefix(v4.String(), "169.254.") {
					ips = append(ips, v4.String())
				}
			}
		}
	}
	return ips
}

//go:build android

package platform

import (
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

func OpenFolder(dir string) error {
	_ = os.MkdirAll(dir, 0o755)
	return mygo.Shell.OpenPath(dir)
}

func RevealInExplorer(target string) error {
	return OpenFolder(filepath.Dir(target))
}

func OpenFile(path string) error {
	return mygo.Shell.OpenPath(path)
}

func OpenURL(raw string) error {
	return mygo.Shell.OpenExternal(raw)
}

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

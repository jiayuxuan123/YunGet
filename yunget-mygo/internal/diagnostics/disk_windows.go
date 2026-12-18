//go:build windows

package diagnostics

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32Diag           = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpaceEx = kernel32Diag.NewProc("GetDiskFreeSpaceExW")
)

func FreeDiskSpaceBytes(dir string) (uint64, bool) {
	return freeDiskSpaceBytes(dir)
}

func freeDiskSpaceBytes(dir string) (uint64, bool) {
	target := strings.TrimSpace(dir)
	if target == "" {
		return 0, false
	}
	target = filepath.Clean(target)
	for {
		if _, err := os.Stat(target); err == nil {
			break
		}
		parent := filepath.Dir(target)
		if parent == target {
			if vol := filepath.VolumeName(dir); vol != "" {
				target = vol + `\`
			}
			break
		}
		target = parent
	}
	if procGetDiskFreeSpaceEx.Find() != nil {
		return 0, false
	}
	ptr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return 0, false
	}
	var freeAvail uint64
	r1, _, _ := procGetDiskFreeSpaceEx.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeAvail)),
		0,
		0,
	)
	if r1 == 0 {
		return 0, false
	}
	return freeAvail, true
}

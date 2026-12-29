//go:build windows

package store

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

var (
	modKernel32      = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = modKernel32.NewProc("LockFileEx")
	procUnlockFileEx = modKernel32.NewProc("UnlockFileEx")
)

const (
	lockfileExclusiveLock   = 0x00000002
	lockfileFailImmediately = 0x00000001
)

// WithFileLock acquires an exclusive OS-level cross-process file lock on targetPath+".lock"
// (bounded retry up to 3s) so GUI (YunGet.exe) and CLI/MCP (yunget-cli.exe) never clobber
// each other's JSON persistence files. Fails closed if lock acquisition times out.
func WithFileLock(targetPath string, fn func() error) error {
	if targetPath == "" {
		return fn()
	}
	lockPath := targetPath + ".lock"
	_ = os.MkdirAll(filepath.Dir(lockPath), 0o755)
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open file lock %s: %w", lockPath, err)
	}
	defer f.Close()

	var ov syscall.Overlapped
	locked := false
	deadline := time.Now().Add(3 * time.Second)
	for {
		r1, _, _ := procLockFileEx.Call(
			f.Fd(),
			uintptr(lockfileExclusiveLock|lockfileFailImmediately),
			0,
			1,
			0,
			uintptr(unsafe.Pointer(&ov)),
		)
		if r1 != 0 {
			locked = true
			break
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !locked {
		return fmt.Errorf("timed out waiting for exclusive file lock %s", lockPath)
	}
	defer func() {
		var uov syscall.Overlapped
		_, _, _ = procUnlockFileEx.Call(
			f.Fd(),
			0,
			1,
			0,
			uintptr(unsafe.Pointer(&uov)),
		)
	}()
	return fn()
}

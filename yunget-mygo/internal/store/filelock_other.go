//go:build !windows

package store

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// WithFileLock acquires an exclusive OS-level cross-process file lock on targetPath+".lock"
// (bounded retry up to 3s). Fails closed if lock acquisition times out.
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

	locked := false
	deadline := time.Now().Add(3 * time.Second)
	for {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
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
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	return fn()
}

//go:build windows

package platform

import (
	"strings"
	"syscall"
	"unsafe"
)

var (
	siKernel32            = syscall.NewLazyDLL("kernel32.dll")
	siProcCreateMutexW    = siKernel32.NewProc("CreateMutexW")
	siProcCloseHandle     = siKernel32.NewProc("CloseHandle")
	siUser32              = syscall.NewLazyDLL("user32.dll")
	siProcEnumWindows     = siUser32.NewProc("EnumWindows")
	siProcGetWindowTextW  = siUser32.NewProc("GetWindowTextW")
	siProcShowWindow      = siUser32.NewProc("ShowWindow")
	siProcSetForeground   = siUser32.NewProc("SetForegroundWindow")
	siProcIsIconic        = siUser32.NewProc("IsIconic")
	siProcIsWindowVisible = siUser32.NewProc("IsWindowVisible")
)

const (
	siErrorAlreadyExists = 183
	siSwShow             = 5
	siSwRestore          = 9
)

// SingleInstanceGuard 持有 Windows 命名互斥量，防止用户重复双击快捷方式导致多个进程与多个托盘图标堆积。
type SingleInstanceGuard struct {
	handle uintptr
}

// Release 释放互斥量句柄。
func (g *SingleInstanceGuard) Release() {
	if g == nil || g.handle == 0 {
		return
	}
	_, _, _ = siProcCloseHandle.Call(g.handle)
	g.handle = 0
}

// AcquireSingleInstance 尝试抢占全局唯一桌面实例锁。
// 若已有实例正在运行，则唤醒并显示其主窗口后返回 (nil, true)。
func AcquireSingleInstance(mutexName, windowTitlePrefix string) (guard *SingleInstanceGuard, alreadyRunning bool) {
	namePtr, err := syscall.UTF16PtrFromString(mutexName)
	if err != nil {
		return &SingleInstanceGuard{}, false
	}
	h, _, callErr := siProcCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if h == 0 {
		return &SingleInstanceGuard{}, false
	}
	if callErr == syscall.Errno(siErrorAlreadyExists) {
		_, _, _ = siProcCloseHandle.Call(h)
		if windowTitlePrefix != "" {
			activateExistingWindowByPrefix(windowTitlePrefix)
		}
		return nil, true
	}
	return &SingleInstanceGuard{handle: h}, false
}

func activateExistingWindowByPrefix(prefix string) {
	var target uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var buf [256]uint16
		n, _, _ := siProcGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n > 0 {
			title := syscall.UTF16ToString(buf[:n])
			if strings.HasPrefix(title, prefix) {
				target = hwnd
				return 0 // stop enumeration
			}
		}
		return 1
	})
	_, _, _ = siProcEnumWindows.Call(cb, 0)
	if target == 0 {
		return
	}
	iconic, _, _ := siProcIsIconic.Call(target)
	visible, _, _ := siProcIsWindowVisible.Call(target)
	if iconic != 0 || visible == 0 {
		_, _, _ = siProcShowWindow.Call(target, siSwRestore)
	} else {
		_, _, _ = siProcShowWindow.Call(target, siSwShow)
	}
	_, _, _ = siProcSetForeground.Call(target)
}

//go:build windows

package platform

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// TaskbarState 表示 Windows 任务栏按钮的进度条状态。
type TaskbarState int

const (
	TaskbarNone TaskbarState = iota
	TaskbarNormal
	TaskbarPaused
	TaskbarError
	TaskbarIndeterminate
)

const (
	tbpfNoProgress    uintptr = 0x00000000
	tbpfIndeterminate uintptr = 0x00000001
	tbpfNormal        uintptr = 0x00000002
	tbpfError         uintptr = 0x00000004
	tbpfPaused        uintptr = 0x00000008

	coinitApartmentThreaded uintptr = 0x2
	clsctxInprocServer      uintptr = 0x1
	gwOwner                 uintptr = 4

	tbHrInit           = 3
	tbSetProgressValue = 9
	tbSetProgressState = 10
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type taskbarVtbl [16]uintptr

type taskbarObj struct {
	vtbl *taskbarVtbl
}

var (
	// CLSID_TaskbarList: {56FDF344-FD6D-11D0-958A-006097C9A090}
	clsidTaskbarList = comGUID{
		Data1: 0x56FDF344,
		Data2: 0xFD6D,
		Data3: 0x11D0,
		Data4: [8]byte{0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90},
	}
	// IID_ITaskbarList3: {EA1AFB91-9E28-4B86-90E9-9E9F8A5EEFAF}
	iidITaskbarList3 = comGUID{
		Data1: 0xEA1AFB91,
		Data2: 0x9E28,
		Data3: 0x4B86,
		Data4: [8]byte{0x90, 0xE9, 0x9E, 0x9F, 0x8A, 0x5E, 0xEF, 0xAF},
	}

	ole32                  = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx     = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance   = ole32.NewProc("CoCreateInstance")
	user32                 = syscall.NewLazyDLL("user32.dll")
	procEnumWindows        = user32.NewProc("EnumWindows")
	procGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procGetWindow          = user32.NewProc("GetWindow")
	procGetCurrentProcID   = kernel32.NewProc("GetCurrentProcessId")
)

type taskbarReq struct {
	state     TaskbarState
	completed uint64
	total     uint64
	done      chan taskbarResult
}

type taskbarResult struct {
	tid uint32
	ok  bool
}

var (
	taskbarOnce    sync.Once
	taskbarReqCh   chan taskbarReq
	taskbarStateMu sync.Mutex
	pendingTBReq   *taskbarReq
	pendingTBSig   chan struct{}

	enumMu            sync.Mutex
	enumCBOnce        sync.Once
	enumCB            uintptr
	enumTargetPID     uint32
	enumOwnerlessHWND uintptr
	enumAnyHWND       uintptr

	taskbarHWndOverride uintptr
)

func taskbarFlags(state TaskbarState) uintptr {
	switch state {
	case TaskbarNormal:
		return tbpfNormal
	case TaskbarPaused:
		return tbpfPaused
	case TaskbarError:
		return tbpfError
	case TaskbarIndeterminate:
		return tbpfIndeterminate
	default:
		return tbpfNoProgress
	}
}

func enumWindowsProc(hwnd, _ uintptr) uintptr {
	var pid uint32
	_, _, _ = procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid != enumTargetPID {
		return 1
	}
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return 1
	}
	owner, _, _ := procGetWindow.Call(hwnd, gwOwner)
	if owner == 0 {
		if enumOwnerlessHWND == 0 {
			enumOwnerlessHWND = hwnd
		}
		return 0
	}
	if enumAnyHWND == 0 {
		enumAnyHWND = hwnd
	}
	return 1
}

func findMainWindowHWND() uintptr {
	if taskbarHWndOverride != 0 {
		return taskbarHWndOverride
	}
	if procEnumWindows.Find() != nil || procGetCurrentProcID.Find() != nil {
		return 0
	}
	enumCBOnce.Do(func() {
		enumCB = syscall.NewCallback(enumWindowsProc)
	})
	pidR, _, _ := procGetCurrentProcID.Call()
	pid := uint32(pidR)
	if pid == 0 {
		return 0
	}
	enumMu.Lock()
	defer enumMu.Unlock()
	enumTargetPID = pid
	enumOwnerlessHWND = 0
	enumAnyHWND = 0
	_, _, _ = procEnumWindows.Call(enumCB, 0)
	if enumOwnerlessHWND != 0 {
		return enumOwnerlessHWND
	}
	return enumAnyHWND
}

func comTaskbarCall(tl *taskbarObj, method int, args ...uintptr) uintptr {
	if tl == nil || tl.vtbl == nil {
		return 0x80004005 // E_FAIL
	}
	fn := tl.vtbl[method]
	if fn == 0 {
		return 0x80004001 // E_NOTIMPL
	}
	var callArgs [8]uintptr
	callArgs[0] = uintptr(unsafe.Pointer(tl))
	n := copy(callArgs[1:], args)
	r1, _, _ := syscall.SyscallN(fn, callArgs[:1+n]...)
	return r1
}

func initTaskbarWorker() {
	taskbarReqCh = make(chan taskbarReq, 16)
	pendingTBSig = make(chan struct{}, 1)
	go func() {
		// COM STA 必须绑定单一锁定 OS 线程
		runtime.LockOSThread()
		if procCoInitializeEx.Find() == nil {
			_, _, _ = procCoInitializeEx.Call(0, coinitApartmentThreaded)
		}

		var tl *taskbarObj
		ensureTaskbar := func() *taskbarObj {
			if tl != nil {
				return tl
			}
			if procCoCreateInstance.Find() != nil {
				return nil
			}
			var created *taskbarObj
			hr, _, _ := procCoCreateInstance.Call(
				uintptr(unsafe.Pointer(&clsidTaskbarList)),
				0,
				clsctxInprocServer,
				uintptr(unsafe.Pointer(&iidITaskbarList3)),
				uintptr(unsafe.Pointer(&created)),
			)
			if int32(hr) < 0 || created == nil {
				return nil
			}
			if int32(comTaskbarCall(created, tbHrInit)) < 0 {
				return nil
			}
			tl = created
			return tl
		}

		apply := func(req taskbarReq) taskbarResult {
			var tid uint32
			if procGetCurrentThreadID.Find() == nil {
				r1, _, _ := procGetCurrentThreadID.Call()
				tid = uint32(r1)
			}
			hwnd := findMainWindowHWND()
			if hwnd == 0 {
				return taskbarResult{tid: tid, ok: false}
			}
			obj := ensureTaskbar()
			if obj == nil {
				return taskbarResult{tid: tid, ok: false}
			}
			flags := taskbarFlags(req.state)
			_ = comTaskbarCall(obj, tbSetProgressState, hwnd, flags)
			if req.state != TaskbarNone && req.state != TaskbarIndeterminate {
				if unsafe.Sizeof(uintptr(0)) == 8 {
					_ = comTaskbarCall(obj, tbSetProgressValue, hwnd, uintptr(req.completed), uintptr(req.total))
				} else {
					_ = comTaskbarCall(
						obj,
						tbSetProgressValue,
						hwnd,
						uintptr(uint32(req.completed)),
						uintptr(req.completed>>32),
						uintptr(uint32(req.total)),
						uintptr(req.total>>32),
					)
				}
			}
			return taskbarResult{tid: tid, ok: true}
		}

		for {
			select {
			case req := <-taskbarReqCh:
				res := apply(req)
				if req.done != nil {
					req.done <- res
				}
			case <-pendingTBSig:
				taskbarStateMu.Lock()
				reqPtr := pendingTBReq
				pendingTBReq = nil
				taskbarStateMu.Unlock()
				if reqPtr != nil {
					_ = apply(*reqPtr)
				}
			}
		}
	}()
}

// SetTaskbarProgress 异步更新当前主窗口的任务栏进度条状态与进度值。
func SetTaskbarProgress(state TaskbarState, completed, total uint64) {
	taskbarOnce.Do(initTaskbarWorker)
	taskbarStateMu.Lock()
	pendingTBReq = &taskbarReq{
		state:     state,
		completed: completed,
		total:     total,
	}
	taskbarStateMu.Unlock()
	select {
	case pendingTBSig <- struct{}{}:
	default:
	}
}

func setTaskbarProgressSync(state TaskbarState, completed, total uint64) taskbarResult {
	taskbarOnce.Do(initTaskbarWorker)
	done := make(chan taskbarResult, 1)
	taskbarReqCh <- taskbarReq{
		state:     state,
		completed: completed,
		total:     total,
		done:      done,
	}
	return <-done
}

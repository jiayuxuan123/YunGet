//go:build windows

package cdp

import (
	"sync"
	"syscall"
	"unsafe"
)

const (
	jobObjectInfoClassExtendedLimit = 9
	jobObjectLimitKillOnJobClose    = 0x00002000
	processTerminate                = 0x0001
	processSetQuota                 = 0x0100
)

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW        = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObj   = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject      = kernel32.NewProc("TerminateJobObject")
)

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobObjectBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type jobObjectExtendedLimitInformation struct {
	BasicLimitInformation jobObjectBasicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

type processJob struct {
	mu     sync.Mutex
	handle syscall.Handle
}

// attachProcessJob 在 Windows 下用 Job Object（JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE）绑定浏览器进程树。
func attachProcessJob(pid int) *processJob {
	if pid <= 0 {
		return nil
	}
	hJobRaw, _, _ := procCreateJobObjectW.Call(0, 0)
	if hJobRaw == 0 {
		return nil
	}
	hJob := syscall.Handle(hJobRaw)

	var info jobObjectExtendedLimitInformation
	info.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	r1, _, _ := procSetInformationJobObject.Call(
		uintptr(hJob),
		uintptr(jobObjectInfoClassExtendedLimit),
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
	)
	if r1 == 0 {
		_ = syscall.CloseHandle(hJob)
		return nil
	}

	hProc, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(pid))
	if err != nil {
		_ = syscall.CloseHandle(hJob)
		return nil
	}
	defer syscall.CloseHandle(hProc)

	r2, _, _ := procAssignProcessToJobObj.Call(uintptr(hJob), uintptr(hProc))
	if r2 == 0 {
		_ = syscall.CloseHandle(hJob)
		return nil
	}
	return &processJob{handle: hJob}
}

func (j *processJob) Close() {
	if j == nil {
		return
	}
	j.mu.Lock()
	h := j.handle
	j.handle = 0
	j.mu.Unlock()
	if h == 0 {
		return
	}
	_, _, _ = procTerminateJobObject.Call(uintptr(h), 1)
	_ = syscall.CloseHandle(h)
}

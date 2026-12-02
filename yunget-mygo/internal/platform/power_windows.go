//go:build windows

package platform

import (
	"fmt"
	"syscall"
)

var (
	powrprof            = syscall.NewLazyDLL("powrprof.dll")
	procSetSuspendState = powrprof.NewProc("SetSuspendState")
	setSuspendStateFunc = defaultSetSuspendState
)

func defaultSetSuspendState(hibernate, force, wakeupEventsDisabled bool) error {
	if err := procSetSuspendState.Find(); err != nil {
		return fmt.Errorf("SetSuspendState unavailable: %w", err)
	}
	var bHib, bForce, bWake uintptr
	if hibernate {
		bHib = 1
	}
	if force {
		bForce = 1
	}
	if wakeupEventsDisabled {
		bWake = 1
	}
	r1, _, callErr := procSetSuspendState.Call(bHib, bForce, bWake)
	if r1 == 0 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("SetSuspendState failed: %w", callErr)
		}
		return fmt.Errorf("SetSuspendState returned FALSE")
	}
	return nil
}

// SleepSystem 将 Windows 系统挂起到睡眠（Suspend）状态。
func SleepSystem() error {
	return setSuspendStateFunc(false, false, false)
}

// HibernateSystem 将 Windows 系统进入休眠（Hibernate）状态。
func HibernateSystem() error {
	return setSuspendStateFunc(true, false, false)
}

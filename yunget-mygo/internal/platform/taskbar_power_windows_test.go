//go:build windows

package platform

import (
	"sync"
	"testing"
)

func TestTaskbarProgressRunsOnSingleLockedSTAOSThread(t *testing.T) {
	const workers = 6
	var wg sync.WaitGroup
	tids := make(chan uint32, workers*2)

	states := []TaskbarState{
		TaskbarNormal,
		TaskbarPaused,
		TaskbarError,
		TaskbarIndeterminate,
		TaskbarNone,
	}

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res1 := setTaskbarProgressSync(states[idx%len(states)], uint64(idx+1)*10, 100)
			res2 := setTaskbarProgressSync(TaskbarNone, 0, 0)
			tids <- res1.tid
			tids <- res2.tid
		}(i)
	}
	wg.Wait()
	close(tids)

	var first uint32
	for tid := range tids {
		if tid == 0 {
			t.Fatal("GetCurrentThreadId returned 0")
		}
		if first == 0 {
			first = tid
		} else if tid != first {
			t.Fatalf("Taskbar COM worker executed on multiple OS threads: %d vs %d", first, tid)
		}
	}

	// 验证异步入口不阻塞且不崩溃
	SetTaskbarProgress(TaskbarNormal, 50, 100)
	SetTaskbarProgress(TaskbarNone, 0, 0)
}

func TestPowerSleepAndHibernateWrapper(t *testing.T) {
	orig := setSuspendStateFunc
	defer func() { setSuspendStateFunc = orig }()

	type callArgs struct {
		hibernate bool
		force     bool
		wake      bool
	}
	var calls []callArgs
	setSuspendStateFunc = func(hibernate, force, wakeupEventsDisabled bool) error {
		calls = append(calls, callArgs{hibernate: hibernate, force: force, wake: wakeupEventsDisabled})
		return nil
	}

	if err := SleepSystem(); err != nil {
		t.Fatalf("SleepSystem failed: %v", err)
	}
	if err := HibernateSystem(); err != nil {
		t.Fatalf("HibernateSystem failed: %v", err)
	}

	if len(calls) != 2 {
		t.Fatalf("expected 2 SetSuspendState calls, got %d", len(calls))
	}
	if calls[0] != (callArgs{hibernate: false, force: false, wake: false}) {
		t.Fatalf("SleepSystem args = %+v, want (false, false, false)", calls[0])
	}
	if calls[1] != (callArgs{hibernate: true, force: false, wake: false}) {
		t.Fatalf("HibernateSystem args = %+v, want (true, false, false)", calls[1])
	}
}

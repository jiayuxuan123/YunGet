package uiapp

import (
	"fmt"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func TestTaskIndexTracksQueueEdits(t *testing.T) {
	a := App{tasks: []store.DownloadRecord{{ID: "active", EngineTaskID: 7}}}
	assertIndex := func(id uint64, want int) {
		t.Helper()
		i, ok := a.findTaskByEngineIDLocked(id)
		if ok != (want >= 0) || (ok && i != want) {
			t.Fatalf("lookup %d = %d, %t, want index %d", id, i, ok, want)
		}
	}
	assertIndex(7, 0)
	a.replaceTasksLocked(append([]store.DownloadRecord{{ID: "new", EngineTaskID: 8}}, a.tasks...))
	assertIndex(7, 1)
	assertIndex(8, 0)
	a.setTaskEngineIDLocked(1, 9)
	assertIndex(7, -1)
	assertIndex(9, 1)
	a.replaceTasksLocked(a.tasks[1:])
	assertIndex(8, -1)
	assertIndex(9, 0)
	a.setTaskEngineIDLocked(0, 0)
	assertIndex(9, -1)
	assertIndex(0, -1)
}

func TestLateSourceRefreshLeavesDeletedOrReplacedTaskAlone(t *testing.T) {
	old := store.DownloadRecord{ID: "task", EngineTaskID: 7, State: turbodl.StateFailed}
	engine := newStubUIEngine()
	a := App{engine: engine}
	a.applyRefreshedSourceLocked(old, "https://example.com/new", nil, nil)
	a.replaceTasksLocked([]store.DownloadRecord{{ID: old.ID, EngineTaskID: 8, State: turbodl.StateQueued}})
	a.applyRefreshedSourceLocked(old, "https://example.com/new", nil, nil)
	if len(engine.submitted) != 0 || len(engine.forgotten) != 0 || a.tasks[0].EngineTaskID != 8 || a.tasks[0].URL != "" {
		t.Fatalf("stale refresh changed the engine or current task: %+v", a.tasks)
	}
}

func TestPolledProgressCoalescesWritesAndFlushesStateChanges(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := App{store: st, tasks: []store.DownloadRecord{{ID: "progress", State: turbodl.StateTransferring, Downloaded: 1}}}
	start := time.Now()
	a.persistPolledTasksLocked(start, true, false)
	for i := 1; i < 5; i++ {
		a.tasks[0].Downloaded++
		a.persistPolledTasksLocked(start.Add(time.Duration(i)*400*time.Millisecond), true, false)
	}
	if got := st.Tasks()[0].Downloaded; got != 1 {
		t.Fatalf("intermediate updates reached disk early: %d", got)
	}
	a.persistPolledTasksLocked(start.Add(2*time.Second), false, false)
	if got := st.Tasks()[0].Downloaded; got != 5 {
		t.Fatalf("pending progress was not flushed on an idle tick: %d", got)
	}
	a.tasks[0].State = turbodl.StateCompleted
	a.persistPolledTasksLocked(start.Add(2400*time.Millisecond), true, true)
	if got := st.Tasks()[0].State; got != turbodl.StateCompleted {
		t.Fatalf("terminal state was not committed immediately: %d", got)
	}
}

func BenchmarkTaskEventLookup(b *testing.B) {
	for _, count := range []int{128, 5000, 50000} {
		a := App{tasks: make([]store.DownloadRecord, count)}
		for i := 0; i < 64; i++ {
			a.tasks[count-1-i].EngineTaskID = uint64(i + 1)
		}
		a.findTaskByEngineIDLocked(1)
		b.Run(fmt.Sprintf("%d/scan", count), func(b *testing.B) {
			for i := 0; b.Loop(); i++ {
				id := uint64(i%64 + 1)
				found := -1
				for j := range a.tasks {
					if a.tasks[j].EngineTaskID == id {
						found = j
					}
				}
				if found != count-int(id) {
					b.Fatal(found)
				}
			}
		})
		b.Run(fmt.Sprintf("%d/index", count), func(b *testing.B) {
			for i := 0; b.Loop(); i++ {
				id := uint64(i%64 + 1)
				if found, ok := a.findTaskByEngineIDLocked(id); !ok || found != count-int(id) {
					b.Fatal(found)
				}
			}
		})
	}
}

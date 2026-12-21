package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveTasksSkipsDiskWriteWhenStateUnchanged(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	tasks := []DownloadRecord{
		{ID: "t1", FileName: "demo.zip", URL: "https://example.com/demo.zip", TotalBytes: 1024},
	}
	if err := st.SaveTasks(tasks); err != nil {
		t.Fatalf("first SaveTasks: %v", err)
	}
	statePath := filepath.Join(dir, "state.json")
	info1, err := os.Stat(statePath)
	if err != nil {
		t.Fatalf("stat state.json: %v", err)
	}
	time.Sleep(25 * time.Millisecond)

	// 连续保存完全一致的任务状态，应直接命中脏检查零落盘
	for i := 0; i < 20; i++ {
		if err := st.SaveTasks(tasks); err != nil {
			t.Fatalf("repeat SaveTasks[%d]: %v", i, err)
		}
	}
	info2, err := os.Stat(statePath)
	if err != nil {
		t.Fatalf("stat state.json after repeats: %v", err)
	}
	if !info1.ModTime().Equal(info2.ModTime()) {
		t.Fatalf("expected unchanged SaveTasks to skip disk rewrite, modTime changed %v -> %v", info1.ModTime(), info2.ModTime())
	}
}

func TestAddLogKeepsBoundedRingWithoutUnboundedGrowth(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	for i := 0; i < 2000; i++ {
		st.AddLog("INFO", "bench", "entry")
	}
	logs := st.Logs()
	if len(logs) != 300 {
		t.Fatalf("expected 300 bounded logs, got %d", len(logs))
	}
	st.mu.RLock()
	capLogs := cap(st.logs)
	st.mu.RUnlock()
	if capLogs > 1024 {
		t.Fatalf("expected bounded log slice backing capacity <= 1024, got %d", capLogs)
	}
}

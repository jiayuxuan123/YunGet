package uiapp

import (
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

func TestPR26DeleteLastTaskPersistsEmptyList(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	rec := store.DownloadRecord{
		ID:       "task-last-1",
		FileName: "demo.zip",
		URL:      "https://example.com/demo.zip",
		SavePath: dir + "/demo.zip",
	}
	if err := st.SaveTasks([]store.DownloadRecord{rec}); err != nil {
		t.Fatalf("seed task: %v", err)
	}

	app := &App{
		store:       st,
		tasks:       []store.DownloadRecord{rec},
		taskSaveCh:  make(chan []store.DownloadRecord, 1),
	}
	go app.taskSaveLoop()

	// 清空最后一条任务并异步落盘，不应因为空切片被当成 nil 跳过。
	app.tasks = app.tasks[:0]
	app.saveTasksAsyncLocked()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		reloaded, err := store.Open(dir)
		if err == nil && len(reloaded.Tasks()) == 0 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	reloaded, _ := store.Open(dir)
	t.Fatalf("expected empty task list after deleting last task, got %d tasks", len(reloaded.Tasks()))
}

func TestClassifyDiskOperationFailedIsLocal(t *testing.T) {
	info := ClassifyTaskFailure(store.DownloadRecord{
		Platform:     "direct",
		FailureStage: "probing",
		ErrorMessage: "Disk operation failed; prior checkpoint retained",
	}, time.Now())
	if info.Origin != FailureOriginLocal {
		t.Fatalf("expected FailureOriginLocal, got %q", info.Origin)
	}
	if info.Category != FailStoragePerm {
		t.Fatalf("expected FailStoragePerm, got %q", info.Category)
	}
}

func TestExpiredSourceFailureForXunlei400AndQuark412(t *testing.T) {
	if !policy.IsExpiredSourceFailureForSource(400, "HTTP 400", "xunlei") {
		t.Fatal("xunlei HTTP 400 should trigger source refresh")
	}
	if policy.IsExpiredSourceFailureForSource(400, "HTTP 400", "direct") {
		t.Fatal("direct HTTP 400 should not trigger source refresh")
	}
	if !policy.IsExpiredSourceFailureForSource(412, "HTTP 412", "quark") {
		t.Fatal("quark HTTP 412 should trigger source refresh")
	}
}

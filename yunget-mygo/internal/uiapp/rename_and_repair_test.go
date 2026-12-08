package uiapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func TestCommitRenameLocked_CompletedTaskAndSafetyGuards(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}

	oldPath := filepath.Join(dir, "文件.zip")
	if err := os.WriteFile(oldPath, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	existingPath := filepath.Join(dir, "taken.zip")
	if err := os.WriteFile(existingPath, []byte("occupied"), 0o644); err != nil {
		t.Fatalf("write existing: %v", err)
	}

	app := &App{
		store: st,
		tasks: []store.DownloadRecord{
			{
				ID:       "t-1",
				FileName: "文件.zip",
				SavePath: oldPath,
				State:    turbodl.StateCompleted,
			},
		},
	}

	// 1. 路径穿越应被拒绝
	app.openRenameTaskLocked(app.tasks[0])
	app.dlRenameInput = "../evil.zip"
	app.commitRenameLocked()
	if !strings.Contains(app.dlRenameErr, "路径分隔符") {
		t.Fatalf("expected path separator rejection, got err=%q", app.dlRenameErr)
	}

	// 2. 同名冲突应被拒绝
	app.dlRenameInput = "taken.zip"
	app.commitRenameLocked()
	if !strings.Contains(app.dlRenameErr, "已存在同名文件") {
		t.Fatalf("expected collision rejection, got err=%q", app.dlRenameErr)
	}

	// 3. 合法重命名成功落盘并更新任务记录
	app.dlRenameInput = "RealArchive.zip"
	app.commitRenameLocked()
	if app.dlRenameErr != "" {
		t.Fatalf("unexpected rename error: %s", app.dlRenameErr)
	}
	if app.dlRenameTaskID != "" {
		t.Fatalf("expected modal closed after rename")
	}
	wantPath := filepath.Join(dir, "RealArchive.zip")
	if app.tasks[0].FileName != "RealArchive.zip" || app.tasks[0].SavePath != wantPath {
		t.Fatalf("task not updated: %+v", app.tasks[0])
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("renamed file missing on disk: %v", err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old file should no longer exist")
	}
}

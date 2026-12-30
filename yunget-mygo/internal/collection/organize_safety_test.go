package collection

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOrganizeDryRunOverwriteMarkAndUndoSHA256Gate(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mp4")
	content := []byte("original-video-bytes-0123456789")
	if err := os.WriteFile(src, content, 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Dry-run detects existing destination and marks Overwrite / Irreversible
	existingDst := filepath.Join(dir, "视频", "clip.mp4")
	if err := os.MkdirAll(filepath.Dir(existingDst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existingDst, []byte("pre-existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	previewConflict := PlanOrganize(dir, []CollectionItem{
		{ID: "c1", FileName: "clip.mp4", LocalPath: src},
	}, OrganizeRule{Mode: OrganizeByType})
	if len(previewConflict.Moves) != 1 {
		t.Fatalf("expected 1 move in dry-run preview, got %d", len(previewConflict.Moves))
	}
	if !previewConflict.Moves[0].Overwrite || !previewConflict.Moves[0].Irreversible {
		t.Fatalf("dry-run must mark overwrite/irreversible on collision: %+v", previewConflict.Moves[0])
	}
	if _, err := ExecuteOrganize(previewConflict); err == nil {
		t.Fatal("expected ExecuteOrganize to refuse conflicting preview")
	}

	// 2. Clean execute records SHA-256 and Undo succeeds when file is unmodified
	_ = os.Remove(existingDst)
	previewOK := PlanOrganize(dir, []CollectionItem{
		{ID: "c1", FileName: "clip.mp4", LocalPath: src},
	}, OrganizeRule{Mode: OrganizeByType})
	journal, err := ExecuteOrganize(previewOK)
	if err != nil {
		t.Fatalf("ExecuteOrganize: %v", err)
	}
	if len(journal.Completed) != 1 || journal.Completed[0].SHA256 == "" {
		t.Fatalf("expected SHA256 recorded in journal: %+v", journal.Completed)
	}
	if err := UndoOrganize(journal); err != nil {
		t.Fatalf("UndoOrganize failed on unmodified file: %v", err)
	}
	if got, err := os.ReadFile(src); err != nil || string(got) != string(content) {
		t.Fatalf("undo did not restore original file accurately: err=%v", err)
	}

	// 3. External modification after execute MUST cause Undo to abort with conflict error
	journal2, err := ExecuteOrganize(PlanOrganize(dir, []CollectionItem{
		{ID: "c1", FileName: "clip.mp4", LocalPath: src},
	}, OrganizeRule{Mode: OrganizeByType}))
	if err != nil {
		t.Fatalf("second ExecuteOrganize: %v", err)
	}
	movedPath := journal2.Completed[0].ToPath
	if err := os.WriteFile(movedPath, []byte("tampered-by-external-app"), 0o644); err != nil {
		t.Fatal(err)
	}
	undoErr := UndoOrganize(journal2)
	if undoErr == nil {
		t.Fatal("expected UndoOrganize to abort when target file SHA-256 changed externally")
	}
	if !strings.Contains(undoErr.Error(), "SHA-256") && !strings.Contains(undoErr.Error(), "冲突") {
		t.Fatalf("expected clear conflict error message, got: %v", undoErr)
	}
	// Modified file must remain untouched at movedPath, and original src must not be created
	if _, err := os.Stat(movedPath); err != nil {
		t.Fatalf("modified target file must remain intact: %v", err)
	}
	if _, err := os.Stat(src); err == nil {
		t.Fatal("original path must not be restored on SHA-256 conflict")
	}
}

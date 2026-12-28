package uiapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/batch"
)

func TestBatchConfirmModalStateAndRetry(t *testing.T) {
	a := &App{}
	raw := strings.Join([]string{
		"https://example.com/a.mp4",
		"https://example.com/a.mp4",
		"https://pan.quark.cn/s/demo123 提取码: ab12",
		"https://example.com/b.zip",
	}, "\n")

	if batch.IsSingleFastPath(raw) {
		t.Fatal("expected multi-link input to exit single fast path")
	}
	if !batch.IsSingleFastPath("https://example.com/only.zip") {
		t.Fatal("expected single link to keep single fast path")
	}

	a.openBatchConfirmLocked(raw, "批量下载确认")
	if a.activeBatchPlan == nil {
		t.Fatal("expected activeBatchPlan to be populated")
	}
	if got := len(a.activeBatchPlan.Items); got != 4 {
		t.Fatalf("expected 4 items, got %d", got)
	}
	if a.activeBatchPlan.Items[1].Status != batch.StatusDuplicateSkipped {
		t.Fatalf("expected second item duplicate_skipped, got %s", a.activeBatchPlan.Items[1].Status)
	}
	if got := batchSelectedReadyCount(a.activeBatchPlan); got != 3 {
		t.Fatalf("expected 3 selected ready items, got %d", got)
	}
	if !batchItemMatchesCategory(a.activeBatchPlan.Items[0], "视频") {
		t.Fatalf("expected a.mp4 to match 视频 category, got %q", a.activeBatchPlan.Items[0].Category)
	}

	outcomes := []batch.BatchItemOutcome{
		{ItemID: "item_1", FileName: "a.mp4", SourceURL: "https://example.com/a.mp4", Succeeded: true, BytesDownloaded: 1024},
		{ItemID: "item_2", FileName: "a.mp4", SourceURL: "https://example.com/a.mp4", SkippedDuplicate: true},
		{ItemID: "item_3", FileName: "demo123", SourceURL: "https://pan.quark.cn/s/demo123", Succeeded: false, ErrorMessage: "timeout"},
	}
	rep := buildBatchReportFromOutcomes(a.activeBatchPlan, outcomes, 150*time.Millisecond)
	if rep.SucceededCount != 1 || rep.SkippedCount != 1 || rep.FailedCount != 1 || rep.TotalBytes != 1024 {
		t.Fatalf("unexpected report counts: %+v", rep)
	}

	a.batchLastReport = rep
	a.batchLastCodes = map[string]string{"https://pan.quark.cn/s/demo123": "ab12"}
	a.showBatchReport = true
	a.retryFailedBatchItemsLocked()
	if a.showBatchReport {
		t.Fatal("expected showBatchReport to close after retry")
	}
	if a.activeBatchPlan == nil || len(a.activeBatchPlan.Items) != 1 {
		t.Fatalf("expected retry plan with 1 item, got %+v", a.activeBatchPlan)
	}
	if a.activeBatchPlan.Items[0].ExtractCode != "ab12" {
		t.Fatalf("expected retry item to keep extract code ab12, got %q", a.activeBatchPlan.Items[0].ExtractCode)
	}
}

func TestBatchImportTxtMultiLink(t *testing.T) {
	dir := t.TempDir()
	txtPath := filepath.Join(dir, "links.txt")
	content := "\uFEFFhttps://example.com/1.zip\nhttps://example.com/2.mp3\n"
	if err := os.WriteFile(txtPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write txt: %v", err)
	}

	a := &App{}
	if err := a.importBatchTxtFromPathLocked(txtPath); err != nil {
		t.Fatalf("importBatchTxtFromPathLocked: %v", err)
	}
	if a.activeBatchPlan == nil || len(a.activeBatchPlan.Items) != 2 {
		t.Fatalf("expected 2 imported items in activeBatchPlan, got %+v", a.activeBatchPlan)
	}
	if a.batchCodeDrafts == nil {
		t.Fatal("expected batchCodeDrafts initialized")
	}
}

package uiapp

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/diagnostics"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func TestFailureClassificationOriginStageAndSanitizedCopy(t *testing.T) {
	now := time.Unix(1700000000, 0)
	cases := []struct {
		name       string
		rec        store.DownloadRecord
		wantCat    FailureCategory
		wantOrigin FailureOrigin
		wantAction string
	}{
		{
			name: "rate_limited_with_retry_after",
			rec: store.DownloadRecord{
				FileName: "secret-movie.mp4", Platform: "xunlei", FailureHTTP: 429, FailureStage: "transfer",
				ErrorMessage: "Source rate limited (retry_after=90s); saved bytes retained",
			},
			wantCat: FailRateLimited, wantOrigin: FailureOriginRemote, wantAction: "cancel_wait",
		},
		{
			name: "expired_link_403",
			rec: store.DownloadRecord{
				FileName: "course.zip", Platform: "quark", FailureHTTP: 403, FailureStage: "probe",
				ErrorMessage: "HTTP 403 expired signature https://dl.quark.cn/a?token=supersecret",
			},
			wantCat: FailExpiredLink, wantOrigin: FailureOriginRemote, wantAction: "replace_link",
		},
		{
			name: "storage_space_local",
			rec: store.DownloadRecord{
				FileName: "iso.img", Platform: "direct", FailureStage: "save",
				ErrorMessage: "write failed: ENOSPC no space left on device",
			},
			wantCat: FailStorageSpace, wantOrigin: FailureOriginLocal, wantAction: "switch_dir",
		},
		{
			name: "write_conflict_local",
			rec: store.DownloadRecord{
				FileName: "setup.exe", Platform: "direct", FailureStage: "probe",
				ErrorMessage: "目标文件正在由另一任务写入或任务繁忙 (td_task_submit rc=3)",
			},
			wantCat: FailWriteConflict, wantOrigin: FailureOriginLocal, wantAction: "switch_dir",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			info := ClassifyTaskFailure(tc.rec, now)
			if info.Category != tc.wantCat || info.Origin != tc.wantOrigin || info.NextAction != tc.wantAction {
				t.Fatalf("got %+v, want cat=%s origin=%s action=%s", info, tc.wantCat, tc.wantOrigin, tc.wantAction)
			}
			sanitized := SanitizedFailureReason(tc.rec, now)
			if strings.Contains(sanitized, tc.rec.FileName) || strings.Contains(sanitized, "supersecret") || strings.Contains(sanitized, "https://") {
				t.Fatalf("sanitized copy leaked sensitive data: %s", sanitized)
			}
		})
	}
}

func TestParseRetryAfterSecondsTagAndHTTPDate(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	if got := ParseRetryAfter("120", now); got != 120*time.Second {
		t.Fatalf("integer seconds: got %v", got)
	}
	if got := ParseRetryAfter("Source rate limited (retry_after=45s); saved bytes retained", now); got != 45*time.Second {
		t.Fatalf("tag seconds: got %v", got)
	}
	future := now.Add(75 * time.Second).Format(http.TimeFormat)
	if got := ParseRetryAfter(future, now); got != 75*time.Second {
		t.Fatalf("http date: got %v", got)
	}
}

func TestRetryFailedProtectsCompletedAndBlocksDuplicateWrite(t *testing.T) {
	a := newTestApp(t)
	donePath := filepath.Join(t.TempDir(), "done.zip")
	sharedPath := filepath.Join(t.TempDir(), "shared.bin")
	a.tasks = []store.DownloadRecord{
		{ID: "done1", FileName: "done.zip", URL: "https://example.com/done.zip", SavePath: donePath, State: turbodl.StateCompleted, Downloaded: 1024, TotalBytes: 1024},
		{ID: "act1", FileName: "shared.bin", URL: "https://example.com/shared.bin", SavePath: sharedPath, State: turbodl.StateTransferring, Downloaded: 100, TotalBytes: 1000},
		{ID: "fail1", FileName: "shared.bin", URL: "https://example.com/shared.bin", SavePath: sharedPath, State: turbodl.StateFailed, Downloaded: 0, TotalBytes: 1000, ErrorMessage: "network timeout"},
	}

	// YG-2.8.14-016 & 017: retryFailedLocked must never touch StateCompleted and must block duplicate write on sharedPath
	a.retryFailedLocked()
	if a.tasks[0].State != turbodl.StateCompleted || a.tasks[0].Downloaded != 1024 {
		t.Fatalf("completed task was mutated: %+v", a.tasks[0])
	}
	if a.tasks[2].State != turbodl.StateFailed || !strings.Contains(a.tasks[2].ErrorMessage, "重复写入") {
		t.Fatalf("expected duplicate write guard on fail1, got state=%d err=%q", a.tasks[2].State, a.tasks[2].ErrorMessage)
	}
}

func TestAccountRevocationStopsRequestsAndReloginIsolatesAccount(t *testing.T) {
	a := newTestApp(t)
	_ = a.store.SaveAccountEx("quark", "主号A", "工作", "secret-cookie-aaa", -1, -1, false)
	accA := a.store.PrimaryAccountID("quark")
	_ = a.store.SaveAccountEx("quark", "小号B", "备份", "secret-cookie-bbb", -1, -1, true)
	accs := a.store.AccountsOf("quark")
	var accB string
	for _, ac := range accs {
		if ac.ID != accA {
			accB = ac.ID
		}
	}

	a.tasks = []store.DownloadRecord{
		{ID: "tA", FileName: "a.zip", URL: "https://dl.quark.cn/a", Platform: "quark", AccountID: accA, SavePath: filepath.Join(t.TempDir(), "a.zip"), State: turbodl.StateTransferring},
		{ID: "tB", FileName: "b.zip", URL: "https://dl.quark.cn/b", Platform: "quark", AccountID: accB, SavePath: filepath.Join(t.TempDir(), "b.zip"), State: turbodl.StateTransferring},
	}

	// YG-2.8.14-018: revoking accA stops ONLY tA, never touches accB's active task
	stopped := a.pauseTasksForRevokedAccountLocked("quark", accA)
	if stopped != 1 || a.tasks[0].State != turbodl.StateFailed || a.tasks[1].State != turbodl.StateTransferring {
		t.Fatalf("unexpected revocation isolation: stopped=%d tA=%d tB=%d", stopped, a.tasks[0].State, a.tasks[1].State)
	}

	// YG-2.8.14-005: diagnostics preview strips filename, share URL, account nickname and secret
	a.store.SaveTasks(a.tasks)
	prev := diagnostics.BuildSanitizedPreview(a.store, a.engine)
	for _, leak := range []string{"secret-cookie-aaa", "secret-cookie-bbb", "主号A", "a.zip", "https://dl.quark.cn/a"} {
		if strings.Contains(prev, leak) {
			t.Fatalf("diagnostics preview leaked %q:\n%s", leak, prev)
		}
	}
}

func TestSlowStartAndAdaptiveThroughputFlagsAreIndependent(t *testing.T) {
	base := store.Settings{DynamicSplit: true, TailStealing: true, BlockSizeMB: 4}

	onlySlow := base
	onlySlow.SlowStartEnabled = true
	optsSlow := buildDownloadTaskOptions(onlySlow, "https://example.com/x.bin", "x.bin", "k1", "", "cg", nil, 32)
	if optsSlow.TransferFlags&turbodl.TransferSlowStart == 0 || optsSlow.TransferFlags&turbodl.TransferAutoConcurrency != 0 {
		t.Fatalf("slow-start only should set TransferSlowStart without TransferAutoConcurrency, got flags=%d", optsSlow.TransferFlags)
	}

	onlyAdap := base
	onlyAdap.AdaptiveThroughput = true
	optsAdap := buildDownloadTaskOptions(onlyAdap, "https://example.com/x.bin", "x.bin", "k2", "", "cg", nil, 32)
	if optsAdap.TransferFlags&turbodl.TransferAutoConcurrency == 0 || optsAdap.TransferFlags&turbodl.TransferSlowStart != 0 {
		t.Fatalf("adaptive only should set TransferAutoConcurrency without TransferSlowStart, got flags=%d", optsAdap.TransferFlags)
	}

	if optsAdap.RequestWindowBytes != 4<<20 {
		t.Fatalf("expected block size 4 MiB passed to RequestWindowBytes, got %d", optsAdap.RequestWindowBytes)
	}
}

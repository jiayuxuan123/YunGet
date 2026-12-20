//go:build windows

package turbodl

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSanitizeHeaderEntryBlocksForbiddenAndCRLF(t *testing.T) {
	forbidden := []string{"Range", "if-range", "Host", "Content-Length", "Accept-Encoding", "Bad Header", ""}
	for _, k := range forbidden {
		if _, _, ok := sanitizeHeaderEntry(k, "val"); ok {
			t.Fatalf("expected header %q to be rejected", k)
		}
	}
	k, v, ok := sanitizeHeaderEntry("  Cookie ", "a=1;\r\nb=2\n")
	if !ok || k != "Cookie" || v != "a=1;b=2" {
		t.Fatalf("unexpected sanitized header: ok=%v k=%q v=%q", ok, k, v)
	}
}

func TestBuildCSourceOptionsSanitizesURLAndHeaders(t *testing.T) {
	cSrc, keepAlive, cHdrs, err := buildCSourceOptions("  https://example.com/file\r\n?x=1\n ", map[string]string{
		"Range":         "bytes=0-1",
		"Bad Header":    "1",
		"Authorization": "Bearer abc\r\ndef",
	})
	if err != nil {
		t.Fatalf("buildCSourceOptions failed: %v", err)
	}
	if len(keepAlive) == 0 || cArrayToString(keepAlive[0]) != "https://example.com/file?x=1" {
		t.Fatalf("unexpected sanitized URL: %q", cArrayToString(keepAlive[0]))
	}
	if cSrc.HeaderCount != 1 || len(cHdrs) != 1 {
		t.Fatalf("expected 1 sanitized header, got count=%d len=%d", cSrc.HeaderCount, len(cHdrs))
	}
	if _, _, _, err := buildCSourceOptions(" \r\n ", nil); err == nil {
		t.Fatalf("expected empty URL to fail")
	}
}

func TestWindowsCapabilitiesSafeWhenClosed(t *testing.T) {
	var eng windowsNativeEngine
	if got := eng.Capabilities(); got != "{}" {
		t.Fatalf("Capabilities on zero engine = %q, want {}", got)
	}
	_ = eng.Close()
	if got := eng.Capabilities(); got != "{}" {
		t.Fatalf("Capabilities after Close = %q, want {}", got)
	}
}

func TestFindWindowsDLLDoesNotUseHardcodedDevPath(t *testing.T) {
	t.Setenv("TURBODL_ENGINE_DLL", "")
	tmp := t.TempDir()
	origWD, _ := os.Getwd()
	_ = os.Chdir(tmp)
	defer func() { _ = os.Chdir(origWD) }()

	p, err := findWindowsDLL()
	if err == nil && strings.Contains(strings.ToLower(p), "codexresearch") {
		t.Fatalf("findWindowsDLL returned hardcoded dev path: %q", p)
	}

	fakeDLL := filepath.Join(tmp, "turbodl_engine.dll")
	if err := os.WriteFile(fakeDLL, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := findWindowsDLL()
	if err != nil {
		t.Fatalf("expected findWindowsDLL to find local dll, got err=%v", err)
	}
	if got != fakeDLL {
		t.Fatalf("findWindowsDLL = %q, want %q", got, fakeDLL)
	}
}

func TestSubmitInternalErrorRetriesNormalizedPathAndFallsBack(t *testing.T) {
	// 场景 1：首次 rc=6，规整 Destination 后第二次成功
	var eng windowsNativeEngine
	var calls []string
	tid, err := eng.submitWithRetryAndFallback(context.Background(), TaskOptions{
		URL:         "https://example.com/a.bin",
		Destination: filepath.Join(t.TempDir(), "sub", "..", "out", "a.bin"),
		Connections: 4,
	}, func(o TaskOptions) (int32, uint64, string, uint32, uint32) {
		calls = append(calls, o.Destination)
		if len(calls) == 1 {
			return ResultInternal, 0, "temp io error", 4, 0
		}
		return ResultOK, 42, "", 4, 0
	})
	if err != nil || tid != 42 || len(calls) != 2 {
		t.Fatalf("expected retry success: tid=%d err=%v calls=%v", tid, err, calls)
	}

	// 场景 2：非 rc=6 错误必须附带 td_last_error 详情且不触发回退
	_, err = eng.submitWithRetryAndFallback(context.Background(), TaskOptions{
		URL:         "https://example.com/b.bin",
		Destination: filepath.Join(t.TempDir(), "b.bin"),
	}, func(o TaskOptions) (int32, uint64, string, uint32, uint32) {
		return ResultInvalid, 0, "bad scheme xyz", 4, 1
	})
	if err == nil || !strings.Contains(err.Error(), "detail=bad scheme xyz") {
		t.Fatalf("expected detail in error, got: %v", err)
	}

	// 场景 3：持续 rc=6 自动无缝路由到内置纯 Go fallbackEngine，Query/Control/Poll/Forget 均一致
	payload := bytes.Repeat([]byte("YunGet-Fallback-OK!"), 128)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "fallback.bin")
	fbTID, err := eng.submitWithRetryAndFallback(context.Background(), TaskOptions{
		URL:         srv.URL + "/fallback.bin",
		Destination: dst,
	}, func(o TaskOptions) (int32, uint64, string, uint32, uint32) {
		return ResultInternal, 0, "legacy dll crash", 4, 0
	})
	if err != nil {
		t.Fatalf("expected fallback takeover on persistent rc=6, got err=%v", err)
	}
	if !isFallbackTaskID(fbTID) {
		t.Fatalf("expected fallbackTaskIDBit set on task ID, got %#x", fbTID)
	}
	defer func() { _ = eng.Close() }()

	deadline := time.Now().Add(5 * time.Second)
	var finalSnap Snapshot
	var sawTaggedEvent bool
	for time.Now().Before(deadline) {
		evs, _ := eng.Poll(32)
		for _, ev := range evs {
			if ev.Snapshot.TaskID == fbTID {
				sawTaggedEvent = true
			}
		}
		snap, qerr := eng.Query(fbTID)
		if qerr != nil {
			t.Fatalf("Query(fallback task) failed: %v", qerr)
		}
		if snap.TaskID != fbTID {
			t.Fatalf("Query snapshot TaskID=%#x, want %#x", snap.TaskID, fbTID)
		}
		finalSnap = snap
		if snap.State == StateCompleted || snap.State == StateFailed {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalSnap.State != StateCompleted {
		t.Fatalf("expected fallback task completed, got state=%d msg=%q", finalSnap.State, finalSnap.Message)
	}
	if !sawTaggedEvent {
		t.Fatalf("expected Poll() to emit event tagged with fallbackTaskIDBit")
	}
	got, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("fallback download content mismatch: err=%v len=%d", err, len(got))
	}
	if err := eng.Control(fbTID, CmdPause); err != nil {
		t.Fatalf("Control(fallback task) failed: %v", err)
	}
	if err := eng.Forget(fbTID); err != nil {
		t.Fatalf("Forget(fallback task) failed: %v", err)
	}
}

//go:build windows

package turbodl

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWindowsNativeSubmitAndDownloadEndToEnd(t *testing.T) {
	payload := bytes.Repeat([]byte("YunGet-TurboDL-Native-Verify-2749!"), 16384) // ~557 KB
	sum := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"yunget-test-v1"`)
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, "sample.bin", time.Unix(1700000000, 0), bytes.NewReader(payload))
	}))
	defer srv.Close()

	dir := t.TempDir()
	eng, err := Open(EngineOptions{
		CheckpointDir:       filepath.Join(dir, "cp"),
		MaxActiveTasks:      4,
		MaxTotalConnections: 64,
		BufferBudgetBytes:   32 << 20,
		AllowLoopback:       true,
	})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer eng.Close()

	if !eng.NativeLoaded() {
		t.Skip("turbodl_engine.dll not present in test environment")
	}

	dst := filepath.Join(dir, "out", "sample.bin")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	tid, err := eng.Submit(context.Background(), TaskOptions{
		URL:            srv.URL + "/sample.bin",
		Destination:    dst,
		StableKey:      "test-native-submit-1",
		ExpectedSHA256: wantSHA,
		Headers:        map[string]string{"X-Test": "1"},
		Connections:    8,
		CooldownGroup:  "direct",
		RetryCount:     3,
		ConnectTimeout: 15, // 秒级输入也必须自动转换为 15000ms
		ReadTimeout:    30,
	})
	if err != nil {
		t.Fatalf("Submit failed (regression rc=1?): %v", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	var finalSnap Snapshot
	for time.Now().Before(deadline) {
		_, _ = eng.Poll(32)
		snap, qerr := eng.Query(tid)
		if qerr != nil {
			t.Fatalf("Query failed: %v", qerr)
		}
		finalSnap = snap
		if snap.State == StateCompleted || snap.State == StateFailed || snap.State == StateCancelled {
			break
		}
		time.Sleep(80 * time.Millisecond)
	}
	if finalSnap.State != StateCompleted {
		t.Fatalf("expected StateCompleted, got state=%d (%s) http=%d err=%d msg=%q",
			finalSnap.State, StateLabel(finalSnap.State), finalSnap.HTTPStatus, finalSnap.Error, finalSnap.Message)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("downloaded content mismatch: got %d bytes, want %d", len(got), len(payload))
	}
	if err := eng.Forget(tid); err != nil {
		t.Fatalf("Forget failed: %v", err)
	}
	// 同目标路径在 Forget 之后可再次提交，不应报 TD_BUSY
	tid2, err := eng.Submit(context.Background(), TaskOptions{
		URL:         srv.URL + "/sample.bin",
		Destination: dst,
		StableKey:   fmt.Sprintf("test-native-submit-2-%d", time.Now().UnixNano()),
		Connections: 4,
	})
	if err != nil {
		t.Fatalf("second Submit after Forget failed: %v", err)
	}
	_ = eng.Control(tid2, CmdCancel)
}

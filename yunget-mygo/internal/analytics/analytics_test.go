package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCoalescingAndAnalyticsEngineUpload(t *testing.T) {
	var gotHeader string
	var gotBody struct {
		InstallID string  `json:"install_id"`
		Events    []Event `json:"events"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-YunGet-Analytics")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	cl := NewClient("install-uuid-001", "3.0.0", true)
	defer cl.Close()
	cl.endpoint = srv.URL

	cl.Track("resolve_success", map[string]any{"source": "quark"})
	cl.Track("resolve_success", map[string]any{"source": "quark"})
	cl.Track("download_completed", map[string]any{"source": "baidu", "engine": "turbodl"})

	if !cl.Flush(context.Background()) {
		t.Fatal("expected Flush to succeed")
	}
	if gotHeader != "1" {
		t.Fatalf("missing X-YunGet-Analytics header: %q", gotHeader)
	}
	if gotBody.InstallID != "install-uuid-001" || len(gotBody.Events) != 2 {
		t.Fatalf("unexpected payload: %+v", gotBody)
	}
	if occ, _ := gotBody.Events[0].Properties["occurrences"].(float64); int(occ) != 2 {
		t.Fatalf("expected coalesced occurrences=2, got %v", gotBody.Events[0].Properties["occurrences"])
	}
}

func TestFlushRetryOverflowCapAndCloseSyncFlush(t *testing.T) {
	var failMode atomic.Bool
	failMode.Store(true)
	var receivedBatches [][]Event

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failMode.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var body struct {
			Events []Event `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		receivedBatches = append(receivedBatches, body.Events)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	cl := NewClient("install-uuid-002", "3.0.0", true)
	cl.endpoint = srv.URL

	// 入队 75 条不同事件（超过单批 50 上限）
	for i := 0; i < 75; i++ {
		cl.Track("resolve_fail", map[string]any{"error": fmt.Sprintf("e-%03d", i)})
	}

	// 服务端失败时不能丢事件
	if cl.Flush(context.Background()) {
		t.Fatal("expected Flush to return false on HTTP 500")
	}
	cl.mu.Lock()
	keptAfterFail := len(cl.order)
	cl.mu.Unlock()
	if keptAfterFail != 75 {
		t.Fatalf("expected all 75 events preserved on Flush failure, got %d", keptAfterFail)
	}

	// 服务端恢复：第一批只出队 50 条，剩余 25 条保留
	failMode.Store(false)
	if !cl.Flush(context.Background()) {
		t.Fatal("expected first Flush to succeed")
	}
	cl.mu.Lock()
	rem := len(cl.order)
	cl.mu.Unlock()
	if rem != 25 {
		t.Fatalf("expected 25 events remaining after 50-item batch, got %d", rem)
	}

	// Close() 必须立即中断 loop 并同步执行最终 Flush 清空剩余 25 条
	start := time.Now()
	cl.Close()
	if time.Since(start) > 800*time.Millisecond {
		t.Fatalf("expected Close() to interrupt 1.2s debounce promptly, took %v", time.Since(start))
	}
	if len(receivedBatches) != 2 || len(receivedBatches[0]) != 50 || len(receivedBatches[1]) != 25 {
		t.Fatalf("unexpected batches delivered: %d", len(receivedBatches))
	}

	// 超过 maxPending=120 时限制队列上限防 OOM
	cl2 := NewClient("install-uuid-003", "3.0.0", true)
	defer cl2.Close()
	cl2.endpoint = srv.URL
	for i := 0; i < 200; i++ {
		cl2.Track("resolve_success", map[string]any{"error": fmt.Sprintf("cap-%03d", i)})
	}
	cl2.mu.Lock()
	qlen := len(cl2.order)
	cl2.mu.Unlock()
	if qlen != maxPending {
		t.Fatalf("expected queue capped at %d, got %d", maxPending, qlen)
	}
}

func TestBlackboxEventsAndDownloadErrorClassification(t *testing.T) {
	var gotBody struct {
		Events []Event `json:"events"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	cl := NewClient("install-uuid-bb-001", "3.0.0", true)
	defer cl.Close()
	cl.endpoint = srv.URL

	cl.Track("app_crash", map[string]any{"source": "unknown", "stage": "startup", "error": "crash_other"})
	cl.Track("ui_freeze", map[string]any{"source": "unknown", "stage": "ui", "error": "anr_freeze"})
	cl.Track("task_anomaly", map[string]any{"source": "quark", "stage": "watchdog", "error": "stuck_99"})
	cl.Track("http_anomaly", map[string]any{"source": "baidu", "stage": "http_wire", "error": "http_502", "http_status": 502})
	cl.Track("download_failed", map[string]any{"source": "xunlei", "engine": "turbodl", "error": "write D:/big.iso: no space left on device"})

	if !cl.Flush(context.Background()) {
		t.Fatal("expected Flush to succeed")
	}
	if len(gotBody.Events) != 5 {
		t.Fatalf("expected all 5 events flushed, got %d", len(gotBody.Events))
	}
	if gotBody.Events[2].Properties["stage"] != "watchdog" || gotBody.Events[2].Properties["error"] != "stuck_99" {
		t.Fatalf("unexpected task_anomaly props: %+v", gotBody.Events[2].Properties)
	}
	if gotBody.Events[4].Properties["error"] != "enospc" {
		t.Fatalf("expected auto-classified enospc for download_failed, got %+v", gotBody.Events[4].Properties)
	}

	cases := []struct {
		status int
		msg    string
		want   string
	}{
		{0, "dial tcp: i/o timeout", "timeout"},
		{0, "lookup pan.quark.cn: no such host", "dns"},
		{0, "tls: failed to verify certificate: x509: certificate signed by unknown authority", "tls"},
		{0, "unexpected EOF while reading body", "eof"},
		{0, "read tcp: connection reset by peer", "reset"},
		{0, "There is not enough space on the disk (enospc)", "enospc"},
		{429, "HTTP 429", "rate_limited"},
		{502, "bad gateway", "http_502"},
	}
	for _, tc := range cases {
		if got := ClassifyDownloadError(tc.status, tc.msg); got != tc.want {
			t.Fatalf("ClassifyDownloadError(%d, %q) = %q, want %q", tc.status, tc.msg, got, tc.want)
		}
	}
}

func TestExtendedDebounceAndUrgentCrashFlush(t *testing.T) {
	delivered := make(chan int, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Events []Event `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		delivered <- len(body.Events)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	cl := NewClient("install-uuid-debounce", "2.8.17", true)
	defer cl.Close()
	cl.endpoint = srv.URL
	cl.urgentDelay = 30 * time.Millisecond

	if cl.debounceDelay < 60*time.Second {
		t.Fatalf("expected debounceDelay >= 60s, got %v", cl.debounceDelay)
	}
	if cl.periodicFlush < 5*time.Minute {
		t.Fatalf("expected periodicFlush >= 5m, got %v", cl.periodicFlush)
	}
	// 普通事件在 60s 防抖窗口内不应立刻发起 HTTP 请求
	cl.Track("download_completed", map[string]any{"source": "quark", "engine": "turbodl"})
	select {
	case n := <-delivered:
		t.Fatalf("normal event flushed too early (%d events) during 60s debounce", n)
	case <-time.After(150 * time.Millisecond):
	}
	// 崩溃事件应通过 urgentWake 绕过 60s 防抖，连同之前的普通事件一次合批发出
	cl.Track("app_crash", map[string]any{"source": "unknown", "stage": "startup", "error": "crash_other"})
	select {
	case n := <-delivered:
		if n != 2 {
			t.Fatalf("expected 2 coalesced events in urgent batch, got %d", n)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("expected app_crash to trigger urgent flush promptly")
	}
}

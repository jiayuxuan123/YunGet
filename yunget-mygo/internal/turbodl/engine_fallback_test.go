package turbodl

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestFallbackEngineRangeResume206And200Truncate(t *testing.T) {
	payload := bytes.Repeat([]byte("0123456789ABCDEF"), 4096) // 64 KB
	var sawRange atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rng := r.Header.Get("Range")
		if rng == "bytes=16384-" {
			sawRange.Store(true)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 16384-%d/%d", len(payload)-1, len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[16384:])
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	eng := newFallbackEngine(EngineOptions{}, "test-fallback")
	defer eng.Close()

	dir := t.TempDir()
	dst206 := filepath.Join(dir, "resume206.bin")
	if err := os.WriteFile(dst206+".part", payload[:16384], 0o644); err != nil {
		t.Fatal(err)
	}
	tid, err := eng.Submit(context.Background(), TaskOptions{URL: srv.URL + "/file.bin", Destination: dst206})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	waitFallbackTerminal(t, eng, tid, StateCompleted)
	if !sawRange.Load() {
		t.Fatalf("expected Range header on .part resume")
	}
	got, err := os.ReadFile(dst206)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("206 resume content mismatch: got %d bytes want %d", len(got), len(payload))
	}

	// 服务器返回 200 时必须截断重写，不能追加导致文件变长
	dst200 := filepath.Join(dir, "trunc200.bin")
	if err := os.WriteFile(dst200+".part", []byte("stale-prefix-12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	tid2, err := eng.Submit(context.Background(), TaskOptions{URL: srv.URL + "/file.bin", Destination: dst200})
	if err != nil {
		t.Fatalf("Submit 200: %v", err)
	}
	waitFallbackTerminal(t, eng, tid2, StateCompleted)
	got2, err := os.ReadFile(dst200)
	if err != nil {
		t.Fatalf("ReadFile 200: %v", err)
	}
	if !bytes.Equal(got2, payload) {
		t.Fatalf("200 fallback content mismatch: got %d bytes want %d", len(got2), len(payload))
	}
}

func TestFallbackEnginePauseAndResumeGuard(t *testing.T) {
	firstReqStarted := make(chan struct{})
	releaseFirstReq := make(chan struct{})
	var reqCount atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := reqCount.Add(1)
		if n == 1 {
			w.Header().Set("Content-Length", "1024")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(bytes.Repeat([]byte("A"), 256))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			close(firstReqStarted)
			select {
			case <-releaseFirstReq:
			case <-r.Context().Done():
			}
			return
		}
		if r.Header.Get("Range") != "" {
			w.Header().Set("Content-Range", "bytes 256-1023/1024")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(bytes.Repeat([]byte("A"), 768))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("A"), 1024))
	}))
	defer srv.Close()
	defer close(releaseFirstReq)

	eng := newFallbackEngine(EngineOptions{}, "test-fallback")
	defer eng.Close()

	dst := filepath.Join(t.TempDir(), "pause.bin")
	tid, err := eng.Submit(context.Background(), TaskOptions{URL: srv.URL + "/p.bin", Destination: dst})
	if err != nil {
		t.Fatal(err)
	}
	<-firstReqStarted
	time.Sleep(50 * time.Millisecond)

	// 运行态下重复 Resume 不应拉起第二个并发请求
	if err := eng.Control(tid, CmdResume); err != nil {
		t.Fatal(err)
	}
	time.Sleep(40 * time.Millisecond)
	if reqCount.Load() != 1 {
		t.Fatalf("expected CmdResume while running to be no-op, reqCount=%d", reqCount.Load())
	}

	if err := eng.Control(tid, CmdPause); err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	snap, err := eng.Query(tid)
	if err != nil {
		t.Fatal(err)
	}
	if snap.State != StatePaused {
		t.Fatalf("expected StatePaused after pause, got %d", snap.State)
	}

	if err := eng.Control(tid, CmdResume); err != nil {
		t.Fatal(err)
	}
	waitFallbackTerminal(t, eng, tid, StateCompleted)
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 1024 {
		t.Fatalf("expected 1024 bytes after resume, got %d", len(data))
	}
}

func TestFallbackEnginePauseAtEOFDoesNotMarkCompleted(t *testing.T) {
	// 无 Content-Length 分块流式传输：客户端收满首批数据后调用 CmdPause，同时服务端结束响应触发 EOF，
	// 验证 CmdPause 取消后即使读到 EOF 也不会误标为 StateCompleted。
	sentChunk := make(chan struct{})
	allowEOF := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, string(bytes.Repeat([]byte("Z"), 128)))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-sentChunk:
		default:
			close(sentChunk)
		}
		<-allowEOF
	}))
	defer srv.Close()

	eng := newFallbackEngine(EngineOptions{}, "test-fallback")
	defer eng.Close()

	dst := filepath.Join(t.TempDir(), "eofpause.bin")
	tid, err := eng.Submit(context.Background(), TaskOptions{URL: srv.URL + "/e.bin", Destination: dst})
	if err != nil {
		t.Fatal(err)
	}
	<-sentChunk
	time.Sleep(30 * time.Millisecond)
	if err := eng.Control(tid, CmdPause); err != nil {
		t.Fatal(err)
	}
	close(allowEOF)
	time.Sleep(60 * time.Millisecond)
	snap, err := eng.Query(tid)
	if err != nil {
		t.Fatal(err)
	}
	if snap.State != StatePaused {
		t.Fatalf("expected StatePaused, got %d", snap.State)
	}
}

func waitFallbackTerminal(t *testing.T, eng Engine, tid uint64, want uint32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, _ = eng.Poll(32)
		snap, err := eng.Query(tid)
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		if snap.State == StateCompleted || snap.State == StateFailed || snap.State == StateCancelled {
			if snap.State != want {
				t.Fatalf("unexpected terminal state %d (msg=%q), want %d", snap.State, snap.Message, want)
			}
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for task %d to reach state %d", tid, want)
}

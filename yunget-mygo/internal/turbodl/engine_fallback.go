package turbodl

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

type fallbackTask struct {
	id         uint64
	opts       TaskOptions
	cancel     context.CancelFunc
	mu         sync.Mutex
	snap       Snapshot
	paused     bool
}

type fallbackEngine struct {
	mu       sync.Mutex
	label    string
	nextID   atomic.Uint64
	tasks    map[uint64]*fallbackTask
	events   []Event
	seq      atomic.Uint64
	client   *http.Client
	closed   bool
}

func newFallbackEngine(_ EngineOptions, label string) Engine {
	return &fallbackEngine{
		label:  label,
		tasks:  make(map[uint64]*fallbackTask),
		client: &http.Client{Timeout: 0},
	}
}

func (e *fallbackEngine) BackendName() string  { return e.label }
func (e *fallbackEngine) NativeLoaded() bool   { return false }
func (e *fallbackEngine) Capabilities() string { return `{"backend":"pure-go-http","range":true}` }

func (e *fallbackEngine) Submit(_ context.Context, opts TaskOptions) (uint64, error) {
	id := e.nextID.Add(1)
	ctx, cancel := context.WithCancel(context.Background())
	t := &fallbackTask{
		id:     id,
		opts:   opts,
		cancel: cancel,
		snap: Snapshot{
			TaskID:     id,
			Generation: 1,
			State:      StateQueued,
			TotalBytes: -1,
		},
	}
	e.mu.Lock()
	e.tasks[id] = t
	e.mu.Unlock()
	e.emit(EventState, t.snap)
	go e.runTask(ctx, t)
	return id, nil
}

func (e *fallbackEngine) runTask(ctx context.Context, t *fallbackTask) {
	if err := os.MkdirAll(filepath.Dir(t.opts.Destination), 0o755); err != nil {
		e.fail(t, 0, err.Error())
		return
	}
	t.mu.Lock()
	t.snap.State = StateTransferring
	t.snap.ActiveRequests = 1
	snap := t.snap
	t.mu.Unlock()
	e.emit(EventState, snap)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.opts.URL, nil)
	if err != nil {
		e.fail(t, 0, err.Error())
		return
	}
	for k, v := range t.opts.Headers {
		req.Header.Set(k, v)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "YunGet/"+version.Current)
	}

	resp, err := e.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		e.fail(t, 0, err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		e.fail(t, uint32(resp.StatusCode), fmt.Sprintf("HTTP %d", resp.StatusCode))
		return
	}

	f, err := os.Create(t.opts.Destination)
	if err != nil {
		e.fail(t, 0, err.Error())
		return
	}
	defer f.Close()

	t.mu.Lock()
	t.snap.TotalBytes = resp.ContentLength
	t.snap.HTTPStatus = uint32(resp.StatusCode)
	t.mu.Unlock()

	buf := make([]byte, 64*1024)
	lastEmit := time.Now()
	var written uint64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				e.fail(t, 0, werr.Error())
				return
			}
			written += uint64(n)
			if time.Since(lastEmit) >= 200*time.Millisecond {
				t.mu.Lock()
				t.snap.DownloadedBytes = written
				t.snap.DurableBytes = written
				t.snap.WireBytes = written
				s := t.snap
				t.mu.Unlock()
				e.emit(EventProgress, s)
				lastEmit = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			if ctx.Err() != nil {
				return
			}
			e.fail(t, 0, rerr.Error())
			return
		}
	}

	t.mu.Lock()
	t.snap.DownloadedBytes = written
	t.snap.DurableBytes = written
	t.snap.WireBytes = written
	if t.snap.TotalBytes <= 0 {
		t.snap.TotalBytes = int64(written)
	}
	t.snap.ActiveRequests = 0
	t.snap.State = StateCompleted
	s := t.snap
	t.mu.Unlock()
	e.emit(EventState, s)
}

func (e *fallbackEngine) fail(t *fallbackTask, status uint32, msg string) {
	t.mu.Lock()
	t.snap.State = StateFailed
	t.snap.ActiveRequests = 0
	t.snap.HTTPStatus = status
	t.snap.Message = msg
	s := t.snap
	t.mu.Unlock()
	e.emit(EventState, s)
}

func (e *fallbackEngine) Control(taskID uint64, command uint32) error {
	e.mu.Lock()
	t, ok := e.tasks[taskID]
	e.mu.Unlock()
	if !ok {
		return fmt.Errorf("task %d not found", taskID)
	}
	switch command {
	case CmdPause:
		t.cancel()
		t.mu.Lock()
		t.paused = true
		t.snap.State = StatePaused
		t.snap.ActiveRequests = 0
		s := t.snap
		t.mu.Unlock()
		e.emit(EventState, s)
	case CmdCancel:
		t.cancel()
		t.mu.Lock()
		t.snap.State = StateCancelled
		t.snap.ActiveRequests = 0
		s := t.snap
		t.mu.Unlock()
		e.emit(EventState, s)
	case CmdResume:
		ctx, cancel := context.WithCancel(context.Background())
		t.mu.Lock()
		t.cancel = cancel
		t.paused = false
		t.snap.Generation++
		t.mu.Unlock()
		go e.runTask(ctx, t)
	}
	return nil
}

func (e *fallbackEngine) Forget(taskID uint64) error {
	e.mu.Lock()
	delete(e.tasks, taskID)
	e.mu.Unlock()
	return nil
}

func (e *fallbackEngine) Query(taskID uint64) (Snapshot, error) {
	e.mu.Lock()
	t, ok := e.tasks[taskID]
	e.mu.Unlock()
	if !ok {
		return Snapshot{}, fmt.Errorf("task %d not found", taskID)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snap, nil
}

func (e *fallbackEngine) Poll(maxEvents int) ([]Event, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.events) == 0 {
		return nil, nil
	}
	if maxEvents <= 0 || maxEvents > len(e.events) {
		maxEvents = len(e.events)
	}
	out := make([]Event, maxEvents)
	copy(out, e.events[:maxEvents])
	e.events = e.events[maxEvents:]
	return out, nil
}

func (e *fallbackEngine) SubmitMedia(ctx context.Context, opts TaskOptions, _ uint32, _ uint32) (uint64, error) {
	return e.Submit(ctx, opts)
}

func (e *fallbackEngine) SubmitTorrent(_ context.Context, _ string, _ string, _ string, _ uint32) (uint64, error) {
	return 0, fmt.Errorf("纯 Go 回退引擎不支持 BT/磁力下载，请确保加载原生 TurboDL 内核")
}

func (e *fallbackEngine) ReplaceSource(taskID uint64, newURL string, headers map[string]string) error {
	e.mu.Lock()
	t, ok := e.tasks[taskID]
	e.mu.Unlock()
	if !ok {
		return fmt.Errorf("task %d not found", taskID)
	}
	t.mu.Lock()
	t.opts.URL = newURL
	if len(headers) > 0 {
		t.opts.Headers = headers
	}
	t.mu.Unlock()
	return nil
}

func (e *fallbackEngine) SetSpeedLimit(uint64) error { return nil }

func (e *fallbackEngine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	for _, t := range e.tasks {
		t.cancel()
	}
	return nil
}

func (e *fallbackEngine) emit(kind uint32, snap Snapshot) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	e.events = append(e.events, Event{
		Sequence: e.seq.Add(1),
		Kind:     kind,
		Snapshot: snap,
	})
}

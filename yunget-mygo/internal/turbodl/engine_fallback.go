package turbodl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

func normalizeWindowBytes(w uint64) uint64 {
	const (
		minWindow     = 8192
		defaultWindow = 4 << 20 // 4 MiB
		maxWindow     = 67108864
	)
	if w == 0 {
		return defaultWindow
	}
	if w < minWindow {
		return minWindow
	}
	if w > maxWindow {
		return maxWindow
	}
	return w
}

func normalizeTimeoutMs(v uint32) uint32 {
	if v == 0 {
		return 0
	}
	if v < 1000 {
		return v * 1000
	}
	return v
}

func normalizeConnections(n, def uint32) uint32 {
	if n == 0 {
		n = def
	}
	if n < 1 {
		n = 1
	}
	if n > 512 {
		n = 512
	}
	return n
}

func sanitizeCleanURL(rawURL string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(rawURL, "\r", ""), "\n", ""))
}

func sanitizeExpectedSHA256(raw string) string {
	sha := strings.ToLower(strings.TrimSpace(raw))
	if len(sha) != 64 {
		return ""
	}
	for i := 0; i < len(sha); i++ {
		ch := sha[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return ""
		}
	}
	return sha
}

func sanitizeHeaderEntry(rawKey, rawVal string) (string, string, bool) {
	k := strings.TrimSpace(rawKey)
	if k == "" {
		return "", "", false
	}
	for i := 0; i < len(k); i++ {
		ch := k[i]
		ok := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_'
		if !ok {
			return "", "", false
		}
	}
	switch strings.ToLower(k) {
	case "range", "if-range", "host", "content-length", "accept-encoding":
		return "", "", false
	}
	v := strings.ReplaceAll(strings.ReplaceAll(rawVal, "\r", ""), "\n", "")
	v = strings.TrimSpace(v)
	return k, v, true
}

type fallbackTask struct {
	id      uint64
	opts    TaskOptions
	cancel  context.CancelFunc
	mu      sync.Mutex
	snap    Snapshot
	paused  bool
	running bool
	doneCh  chan struct{}
}

type fallbackEngine struct {
	mu     sync.Mutex
	label  string
	nextID atomic.Uint64
	tasks  map[uint64]*fallbackTask
	events []Event
	seq    atomic.Uint64
	client *http.Client
	closed bool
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
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return 0, errors.New("engine closed")
	}
	e.mu.Unlock()

	opts.URL = sanitizeCleanURL(opts.URL)
	if opts.URL == "" {
		return 0, errors.New("empty download url")
	}

	id := e.nextID.Add(1)
	ctx, cancel := context.WithCancel(context.Background())
	doneCh := make(chan struct{})
	t := &fallbackTask{
		id:      id,
		opts:    opts,
		cancel:  cancel,
		running: true,
		doneCh:  doneCh,
		snap: Snapshot{
			TaskID:     id,
			Generation: 1,
			State:      StateQueued,
			TotalBytes: -1,
		},
	}
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		cancel()
		close(doneCh)
		return 0, errors.New("engine closed")
	}
	e.tasks[id] = t
	e.mu.Unlock()
	e.emit(EventState, t.snap)
	go e.runTask(ctx, t, 1, doneCh)
	return id, nil
}

func parseContentRangeTotal(hdr string) int64 {
	idx := strings.LastIndex(hdr, "/")
	if idx < 0 || idx+1 >= len(hdr) {
		return -1
	}
	s := strings.TrimSpace(hdr[idx+1:])
	if s == "" || s == "*" {
		return -1
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		return -1
	}
	return v
}

func (e *fallbackEngine) runTask(ctx context.Context, t *fallbackTask, gen uint64, doneCh chan struct{}) {
	defer func() {
		t.mu.Lock()
		if t.doneCh == doneCh {
			t.running = false
		}
		t.mu.Unlock()
		close(doneCh)
	}()

	if ctx.Err() != nil {
		return
	}

	t.mu.Lock()
	opts := t.opts
	t.snap.State = StateTransferring
	t.snap.ActiveRequests = 1
	snap := t.snap
	t.mu.Unlock()
	e.emit(EventState, snap)

	if err := os.MkdirAll(filepath.Dir(opts.Destination), 0o755); err != nil {
		e.failIfActive(ctx, t, gen, 0, err.Error())
		return
	}

	partPath := opts.Destination + ".part"
	writePath := partPath
	var existingSize int64
	if st, err := os.Stat(partPath); err == nil && !st.IsDir() {
		existingSize = st.Size()
		writePath = partPath
	} else if st, err := os.Stat(opts.Destination); err == nil && !st.IsDir() && st.Size() > 0 {
		existingSize = st.Size()
		writePath = opts.Destination
	}

	doRequest := func(offset int64) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, opts.URL, nil)
		if err != nil {
			return nil, err
		}
		for k, v := range opts.Headers {
			if ck, cv, ok := sanitizeHeaderEntry(k, v); ok {
				req.Header.Set(ck, cv)
			}
		}
		if req.Header.Get("User-Agent") == "" {
			req.Header.Set("User-Agent", "YunGet/"+version.Current)
		}
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		return e.client.Do(req)
	}

	resp, err := doRequest(existingSize)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		e.failIfActive(ctx, t, gen, 0, err.Error())
		return
	}
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && existingSize > 0 {
		crTotal := parseContentRangeTotal(resp.Header.Get("Content-Range"))
		resp.Body.Close()
		if crTotal == existingSize {
			if ctx.Err() != nil {
				return
			}
			if writePath != opts.Destination {
				if rerr := os.Rename(writePath, opts.Destination); rerr != nil {
					e.failIfActive(ctx, t, gen, 0, rerr.Error())
					return
				}
			}
			e.completeIfActive(ctx, t, gen, uint64(existingSize), crTotal)
			return
		}
		existingSize = 0
		resp, err = doRequest(0)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			e.failIfActive(ctx, t, gen, 0, err.Error())
			return
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		e.failIfActive(ctx, t, gen, uint32(resp.StatusCode), fmt.Sprintf("HTTP %d", resp.StatusCode))
		return
	}

	appendMode := resp.StatusCode == http.StatusPartialContent && existingSize > 0
	openFlags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	var written uint64
	totalBytes := resp.ContentLength
	if appendMode {
		openFlags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
		written = uint64(existingSize)
		if crTotal := parseContentRangeTotal(resp.Header.Get("Content-Range")); crTotal > 0 {
			totalBytes = crTotal
		} else if resp.ContentLength >= 0 {
			totalBytes = existingSize + resp.ContentLength
		} else {
			totalBytes = -1
		}
	}

	f, err := os.OpenFile(writePath, openFlags, 0o644)
	if err != nil {
		e.failIfActive(ctx, t, gen, 0, err.Error())
		return
	}
	fileClosed := false
	defer func() {
		if !fileClosed {
			_ = f.Close()
		}
	}()

	t.mu.Lock()
	if t.snap.Generation == gen && !t.paused && t.snap.State != StateCancelled {
		t.snap.TotalBytes = totalBytes
		t.snap.HTTPStatus = uint32(resp.StatusCode)
		t.snap.DownloadedBytes = written
		t.snap.DurableBytes = written
		t.snap.WireBytes = written
	}
	t.mu.Unlock()

	buf := make([]byte, 64*1024)
	lastEmit := time.Now()
	for {
		if ctx.Err() != nil {
			return
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				if ctx.Err() != nil {
					return
				}
				e.failIfActive(ctx, t, gen, 0, werr.Error())
				return
			}
			written += uint64(n)
			if ctx.Err() == nil && time.Since(lastEmit) >= 200*time.Millisecond {
				t.mu.Lock()
				if t.snap.Generation == gen && !t.paused && t.snap.State == StateTransferring {
					t.snap.DownloadedBytes = written
					t.snap.DurableBytes = written
					t.snap.WireBytes = written
					s := t.snap
					t.mu.Unlock()
					e.emit(EventProgress, s)
				} else {
					t.mu.Unlock()
				}
				lastEmit = time.Now()
			}
		}
		if rerr == io.EOF {
			if ctx.Err() != nil {
				return
			}
			break
		}
		if rerr != nil {
			if ctx.Err() != nil {
				return
			}
			e.failIfActive(ctx, t, gen, 0, rerr.Error())
			return
		}
	}

	if ctx.Err() != nil {
		return
	}
	fileClosed = true
	if err := f.Close(); err != nil {
		if ctx.Err() != nil {
			return
		}
		e.failIfActive(ctx, t, gen, 0, err.Error())
		return
	}
	if ctx.Err() != nil {
		return
	}
	if writePath != opts.Destination {
		if err := os.Rename(writePath, opts.Destination); err != nil {
			e.failIfActive(ctx, t, gen, 0, err.Error())
			return
		}
	}
	e.completeIfActive(ctx, t, gen, written, totalBytes)
}

func (e *fallbackEngine) completeIfActive(ctx context.Context, t *fallbackTask, gen uint64, written uint64, totalBytes int64) {
	t.mu.Lock()
	if ctx.Err() != nil || t.paused || t.snap.Generation != gen || t.snap.State == StatePaused || t.snap.State == StateCancelled {
		t.mu.Unlock()
		return
	}
	t.snap.DownloadedBytes = written
	t.snap.DurableBytes = written
	t.snap.WireBytes = written
	if totalBytes > 0 {
		t.snap.TotalBytes = totalBytes
	} else if t.snap.TotalBytes <= 0 {
		t.snap.TotalBytes = int64(written)
	}
	t.snap.ActiveRequests = 0
	t.snap.State = StateCompleted
	s := t.snap
	t.mu.Unlock()
	e.emit(EventState, s)
}

func (e *fallbackEngine) failIfActive(ctx context.Context, t *fallbackTask, gen uint64, status uint32, msg string) {
	t.mu.Lock()
	if ctx.Err() != nil || t.paused || t.snap.Generation != gen || t.snap.State == StatePaused || t.snap.State == StateCancelled {
		t.mu.Unlock()
		return
	}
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
		t.mu.Lock()
		if t.snap.State == StateCompleted || t.snap.State == StateCancelled {
			t.mu.Unlock()
			return nil
		}
		cancel := t.cancel
		t.paused = true
		t.snap.State = StatePaused
		t.snap.ActiveRequests = 0
		s := t.snap
		t.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		e.emit(EventState, s)
	case CmdCancel:
		t.mu.Lock()
		cancel := t.cancel
		t.paused = false
		t.snap.State = StateCancelled
		t.snap.ActiveRequests = 0
		s := t.snap
		t.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		e.emit(EventState, s)
	case CmdResume:
		t.mu.Lock()
		if t.snap.State == StateCompleted || t.snap.State == StateCancelled {
			t.mu.Unlock()
			return nil
		}
		if t.running {
			if !t.paused && (t.snap.State == StateQueued || t.snap.State == StateProbing || t.snap.State == StateTransferring) {
				t.mu.Unlock()
				return nil
			}
			waitCh := t.doneCh
			t.mu.Unlock()
			if waitCh != nil {
				<-waitCh
			}
			t.mu.Lock()
			if t.running || t.snap.State == StateCompleted || t.snap.State == StateCancelled {
				t.mu.Unlock()
				return nil
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		doneCh := make(chan struct{})
		t.cancel = cancel
		t.paused = false
		t.running = true
		t.doneCh = doneCh
		t.snap.Generation++
		gen := t.snap.Generation
		t.snap.State = StateQueued
		t.snap.Message = ""
		s := t.snap
		t.mu.Unlock()
		e.emit(EventState, s)
		go e.runTask(ctx, t, gen, doneCh)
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
	cleanURL := sanitizeCleanURL(newURL)
	if cleanURL == "" {
		return errors.New("replace source: empty url")
	}
	e.mu.Lock()
	t, ok := e.tasks[taskID]
	e.mu.Unlock()
	if !ok {
		return fmt.Errorf("task %d not found", taskID)
	}
	t.mu.Lock()
	t.opts.URL = cleanURL
	if len(headers) > 0 {
		filtered := make(map[string]string, len(headers))
		for k, v := range headers {
			if ck, cv, valid := sanitizeHeaderEntry(k, v); valid {
				filtered[ck] = cv
			}
		}
		t.opts.Headers = filtered
	}
	t.mu.Unlock()
	return nil
}

func (e *fallbackEngine) SetSpeedLimit(uint64) error                          { return nil }
func (e *fallbackEngine) SetTaskSpeedLimit(uint64, uint64) error              { return nil }
func (e *fallbackEngine) ApplyTaskPolicy(uint64, TaskPolicyUpdate) error      { return nil }
func (e *fallbackEngine) SetMaxActiveTasks(uint32) error                      { return nil }
func (e *fallbackEngine) NotifyNetworkChanged() error                         { return nil }
func (e *fallbackEngine) QueryTransferStats(uint64) (TransferStats, error)    { return TransferStats{}, nil }
func (e *fallbackEngine) QueryHTTPMetrics(uint64) (HTTPMetrics, error)        { return HTTPMetrics{}, nil }

func (e *fallbackEngine) Close() error {
	e.mu.Lock()
	e.closed = true
	tasks := make([]*fallbackTask, 0, len(e.tasks))
	for _, t := range e.tasks {
		tasks = append(tasks, t)
	}
	e.mu.Unlock()
	for _, t := range tasks {
		t.mu.Lock()
		cancel := t.cancel
		t.mu.Unlock()
		if cancel != nil {
			cancel()
		}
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

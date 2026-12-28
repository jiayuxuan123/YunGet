package enginehub

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

// GopeedRESTEngine adapts a local Gopeed HTTP REST daemon onto turbodl.Engine.
type GopeedRESTEngine struct {
	desc     Descriptor
	baseURL  string
	token    string
	client   *http.Client
	mu       sync.Mutex
	nextID   atomic.Uint64
	seq      atomic.Uint64
	idToGID  map[uint64]string
	lastSnap map[uint64]turbodl.Snapshot
}

var _ turbodl.Engine = (*GopeedRESTEngine)(nil)

func NewGopeedRESTProvider(id, name, endpoint, token string) (*GopeedRESTEngine, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(endpoint), "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("enginehub: invalid gopeed endpoint %q", endpoint)
	}
	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return nil, fmt.Errorf("enginehub: gopeed endpoint must be localhost/loopback, got %q", host)
	}
	e := &GopeedRESTEngine{
		desc: Descriptor{
			ID:       id,
			Name:     name,
			Kind:     KindGopeedREST,
			Version:  "gopeed-rest-v1",
			Endpoint: u.String(),
			Secret:   token,
		},
		baseURL:  u.String(),
		token:    token,
		client:   &http.Client{Timeout: 8 * time.Second},
		idToGID:  map[uint64]string{},
		lastSnap: map[uint64]turbodl.Snapshot{},
	}
	e.nextID.Store(2_000_000)
	return e, nil
}

func (e *GopeedRESTEngine) Descriptor() Descriptor { return e.desc }
func (e *GopeedRESTEngine) Engine() turbodl.Engine { return e }
func (e *GopeedRESTEngine) BackendName() string    { return "gopeed-rest" }
func (e *GopeedRESTEngine) NativeLoaded() bool     { return false }
func (e *GopeedRESTEngine) Capabilities() string   { return "http,https,bt,rest-v1" }

func (e *GopeedRESTEngine) Healthy() bool {
	req, err := http.NewRequest(http.MethodGet, e.baseURL+"/api/v1/info", nil)
	if err != nil {
		return false
	}
	if e.token != "" {
		req.Header.Set("X-Api-Token", e.token)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode < 500
}

func (e *GopeedRESTEngine) doJSON(ctx context.Context, method, path string, payload any) (json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var bodyReader *bytes.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, e.baseURL+path, bodyReader)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if e.token != "" {
		req.Header.Set("X-Api-Token", e.token)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("gopeed http %d", resp.StatusCode)
	}
	var env struct {
		Code int             `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return nil, err
	}
	if env.Code != 0 {
		return nil, fmt.Errorf("gopeed error %d: %s", env.Code, env.Msg)
	}
	return env.Data, nil
}

func (e *GopeedRESTEngine) Submit(ctx context.Context, opts turbodl.TaskOptions) (uint64, error) {
	extra := map[string]any{}
	if len(opts.Headers) > 0 {
		extra["header"] = opts.Headers
	}
	reqBody := map[string]any{
		"req": map[string]any{
			"url":   opts.URL,
			"extra": extra,
		},
		"opt": map[string]any{
			"name": filepath.Base(opts.Destination),
			"path": filepath.Dir(opts.Destination),
			"extra": map[string]any{
				"connections": opts.Connections,
			},
		},
	}
	data, err := e.doJSON(ctx, http.MethodPost, "/api/v1/tasks", reqBody)
	if err != nil {
		return 0, err
	}
	var gid string
	if err := json.Unmarshal(data, &gid); err != nil || gid == "" {
		return 0, errors.New("gopeed: empty task id")
	}
	id := e.nextID.Add(1)
	e.mu.Lock()
	e.idToGID[id] = gid
	e.mu.Unlock()
	return id, nil
}

func (e *GopeedRESTEngine) SubmitMedia(ctx context.Context, opts turbodl.TaskOptions, _ uint32, _ uint32) (uint64, error) {
	return e.Submit(ctx, opts)
}

func (e *GopeedRESTEngine) SubmitTorrent(ctx context.Context, torrentOrMagnet, destDir, _ string, _ uint32) (uint64, error) {
	return e.Submit(ctx, turbodl.TaskOptions{URL: torrentOrMagnet, Destination: filepath.Join(destDir, "torrent")})
}

func (e *GopeedRESTEngine) ReplaceSource(taskID uint64, newURL string, headers map[string]string) error {
	_ = e.Control(taskID, turbodl.CmdCancel)
	_, err := e.Submit(context.Background(), turbodl.TaskOptions{URL: newURL, Headers: headers})
	return err
}

func (e *GopeedRESTEngine) Control(taskID uint64, command uint32) error {
	e.mu.Lock()
	gid, ok := e.idToGID[taskID]
	e.mu.Unlock()
	if !ok {
		return fmt.Errorf("gopeed: unknown task %d", taskID)
	}
	switch command {
	case turbodl.CmdPause:
		_, err := e.doJSON(context.Background(), http.MethodPut, "/api/v1/tasks/"+gid+"/pause", nil)
		return err
	case turbodl.CmdResume:
		_, err := e.doJSON(context.Background(), http.MethodPut, "/api/v1/tasks/"+gid+"/continue", nil)
		return err
	case turbodl.CmdCancel:
		_, err := e.doJSON(context.Background(), http.MethodDelete, "/api/v1/tasks/"+gid, nil)
		return err
	default:
		return fmt.Errorf("gopeed: unsupported command %d", command)
	}
}

func (e *GopeedRESTEngine) Query(taskID uint64) (turbodl.Snapshot, error) {
	e.mu.Lock()
	gid, ok := e.idToGID[taskID]
	e.mu.Unlock()
	if !ok {
		return turbodl.Snapshot{}, fmt.Errorf("gopeed: unknown task %d", taskID)
	}
	data, err := e.doJSON(context.Background(), http.MethodGet, "/api/v1/tasks/"+gid, nil)
	if err != nil {
		return turbodl.Snapshot{}, err
	}
	var task struct {
		Status   string `json:"status"`
		Meta     struct{ Res struct{ Size int64 `json:"size"` } `json:"res"` } `json:"meta"`
		Progress struct {
			Downloaded uint64 `json:"downloaded"`
		} `json:"progress"`
	}
	if err := json.Unmarshal(data, &task); err != nil {
		return turbodl.Snapshot{}, err
	}
	state := turbodl.StateQueued
	switch strings.ToLower(task.Status) {
	case "ready", "wait":
		state = turbodl.StateQueued
	case "running":
		state = turbodl.StateTransferring
	case "pause":
		state = turbodl.StatePaused
	case "done":
		state = turbodl.StateCompleted
	case "error":
		state = turbodl.StateFailed
	}
	return turbodl.Snapshot{
		TaskID:          taskID,
		State:           state,
		TotalBytes:      task.Meta.Res.Size,
		DownloadedBytes: task.Progress.Downloaded,
		DurableBytes:    task.Progress.Downloaded,
	}, nil
}

func (e *GopeedRESTEngine) Poll(maxEvents int) ([]turbodl.Event, error) {
	e.mu.Lock()
	ids := make([]uint64, 0, len(e.idToGID))
	for id := range e.idToGID {
		ids = append(ids, id)
	}
	e.mu.Unlock()
	var evs []turbodl.Event
	for _, id := range ids {
		snap, err := e.Query(id)
		if err != nil {
			continue
		}
		e.mu.Lock()
		prev, ok := e.lastSnap[id]
		e.lastSnap[id] = snap
		e.mu.Unlock()
		if !ok || prev.State != snap.State {
			evs = append(evs, turbodl.Event{Sequence: e.seq.Add(1), Kind: turbodl.EventState, Snapshot: snap})
		} else if prev.DownloadedBytes != snap.DownloadedBytes {
			evs = append(evs, turbodl.Event{Sequence: e.seq.Add(1), Kind: turbodl.EventProgress, Snapshot: snap})
		}
		if maxEvents > 0 && len(evs) >= maxEvents {
			break
		}
	}
	return evs, nil
}

func (e *GopeedRESTEngine) Forget(taskID uint64) error {
	e.mu.Lock()
	delete(e.idToGID, taskID)
	delete(e.lastSnap, taskID)
	e.mu.Unlock()
	return nil
}
func (e *GopeedRESTEngine) SetSpeedLimit(uint64) error                               { return nil }
func (e *GopeedRESTEngine) SetTaskSpeedLimit(uint64, uint64) error                   { return nil }
func (e *GopeedRESTEngine) ApplyTaskPolicy(uint64, turbodl.TaskPolicyUpdate) error   { return nil }
func (e *GopeedRESTEngine) SetMaxActiveTasks(uint32) error                           { return nil }
func (e *GopeedRESTEngine) NotifyNetworkChanged() error                              { return nil }
func (e *GopeedRESTEngine) QueryTransferStats(uint64) (turbodl.TransferStats, error) { return turbodl.TransferStats{}, nil }
func (e *GopeedRESTEngine) QueryHTTPMetrics(uint64) (turbodl.HTTPMetrics, error)     { return turbodl.HTTPMetrics{}, nil }
func (e *GopeedRESTEngine) Close() error                                             { return nil }

// YtDlpCLIEngine adapts a local yt-dlp executable for streaming/video downloads with live progress
// parsing and pause/resume via process cancellation + --continue.
type YtDlpCLIEngine struct {
	desc         Descriptor
	exePath      string
	formatPreset string

	mu     sync.Mutex
	nextID atomic.Uint64
	seq    atomic.Uint64
	tasks  map[uint64]*ytTask
	events []turbodl.Event
}

type ytTask struct {
	opts   turbodl.TaskOptions
	cancel context.CancelFunc
	snap   turbodl.Snapshot
}

var _ turbodl.Engine = (*YtDlpCLIEngine)(nil)

func NewYtDlpCLIProvider(id, name, exePath, formatPreset string) (*YtDlpCLIEngine, error) {
	exe := strings.TrimSpace(exePath)
	if exe == "" {
		exe = "yt-dlp"
	}
	if formatPreset == "" {
		formatPreset = "bv*+ba/b"
	}
	e := &YtDlpCLIEngine{
		desc: Descriptor{
			ID:           id,
			Name:         name,
			Kind:         KindYtDlpCLI,
			Version:      "yt-dlp-cli",
			Endpoint:     exe,
			FormatPreset: formatPreset,
		},
		exePath:      exe,
		formatPreset: formatPreset,
		tasks:        map[uint64]*ytTask{},
	}
	e.nextID.Store(3_000_000)
	return e, nil
}

func (e *YtDlpCLIEngine) Descriptor() Descriptor { return e.desc }
func (e *YtDlpCLIEngine) Engine() turbodl.Engine { return e }
func (e *YtDlpCLIEngine) BackendName() string    { return "yt-dlp-cli" }
func (e *YtDlpCLIEngine) NativeLoaded() bool     { return false }
func (e *YtDlpCLIEngine) Capabilities() string   { return "video,hls,dash,yt-dlp" }

func (e *YtDlpCLIEngine) Healthy() bool {
	_, err := exec.LookPath(e.exePath)
	return err == nil
}

func (e *YtDlpCLIEngine) Submit(ctx context.Context, opts turbodl.TaskOptions) (uint64, error) {
	if !e.Healthy() {
		return 0, fmt.Errorf("yt-dlp executable %q not found", e.exePath)
	}
	id := e.nextID.Add(1)
	task := &ytTask{
		opts: opts,
		snap: turbodl.Snapshot{TaskID: id, State: turbodl.StateQueued},
	}
	e.mu.Lock()
	e.tasks[id] = task
	e.mu.Unlock()
	e.launchTask(id, task)
	return id, nil
}

func (e *YtDlpCLIEngine) launchTask(id uint64, task *ytTask) {
	runCtx, cancel := context.WithCancel(context.Background())
	e.mu.Lock()
	task.cancel = cancel
	task.snap.State = turbodl.StateTransferring
	e.events = append(e.events, turbodl.Event{Sequence: e.seq.Add(1), Kind: turbodl.EventState, Snapshot: task.snap})
	e.mu.Unlock()

	args := []string{
		"--newline", "--continue",
		"-f", e.formatPreset,
		"--progress-template", "download:YUNGET_PROG|%(progress.downloaded_bytes)s|%(progress.total_bytes)s",
	}
	if task.opts.Destination != "" {
		args = append(args, "-o", task.opts.Destination)
	}
	for k, v := range task.opts.Headers {
		args = append(args, "--add-header", k+":"+v)
	}
	args = append(args, task.opts.URL)

	go func() {
		cmd := exec.CommandContext(runCtx, e.exePath, args...)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			e.finishTask(id, turbodl.StateFailed, err.Error())
			return
		}
		if err := cmd.Start(); err != nil {
			e.finishTask(id, turbodl.StateFailed, err.Error())
			return
		}
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "YUNGET_PROG|") {
				parts := strings.Split(line, "|")
				if len(parts) >= 3 {
					done, _ := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 64)
					total, _ := strconv.ParseInt(strings.TrimSpace(parts[2]), 10, 64)
					e.mu.Lock()
					if t, ok := e.tasks[id]; ok {
						t.snap.DownloadedBytes = done
						t.snap.TotalBytes = total
						e.events = append(e.events, turbodl.Event{Sequence: e.seq.Add(1), Kind: turbodl.EventProgress, Snapshot: t.snap})
					}
					e.mu.Unlock()
				}
			}
		}
		waitErr := cmd.Wait()
		if runCtx.Err() != nil {
			return // paused or cancelled explicitly
		}
		if waitErr != nil {
			e.finishTask(id, turbodl.StateFailed, waitErr.Error())
			return
		}
		e.finishTask(id, turbodl.StateCompleted, "")
	}()
}

func (e *YtDlpCLIEngine) finishTask(id uint64, state uint32, msg string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	t, ok := e.tasks[id]
	if !ok {
		return
	}
	t.snap.State = state
	t.snap.Message = msg
	e.events = append(e.events, turbodl.Event{Sequence: e.seq.Add(1), Kind: turbodl.EventState, Snapshot: t.snap})
}

func (e *YtDlpCLIEngine) SubmitMedia(ctx context.Context, opts turbodl.TaskOptions, _ uint32, _ uint32) (uint64, error) {
	return e.Submit(ctx, opts)
}
func (e *YtDlpCLIEngine) SubmitTorrent(context.Context, string, string, string, uint32) (uint64, error) {
	return 0, errors.New("yt-dlp does not support BitTorrent")
}
func (e *YtDlpCLIEngine) ReplaceSource(taskID uint64, newURL string, headers map[string]string) error {
	e.mu.Lock()
	t, ok := e.tasks[taskID]
	if ok {
		if t.cancel != nil {
			t.cancel()
		}
		t.opts.URL = newURL
		if len(headers) > 0 {
			t.opts.Headers = headers
		}
	}
	e.mu.Unlock()
	if !ok {
		return fmt.Errorf("yt-dlp: unknown task %d", taskID)
	}
	e.launchTask(taskID, t)
	return nil
}

func (e *YtDlpCLIEngine) Control(taskID uint64, command uint32) error {
	e.mu.Lock()
	t, ok := e.tasks[taskID]
	if !ok {
		e.mu.Unlock()
		return fmt.Errorf("yt-dlp: unknown task %d", taskID)
	}
	switch command {
	case turbodl.CmdPause:
		if t.cancel != nil {
			t.cancel()
		}
		t.snap.State = turbodl.StatePaused
		e.events = append(e.events, turbodl.Event{Sequence: e.seq.Add(1), Kind: turbodl.EventState, Snapshot: t.snap})
		e.mu.Unlock()
		return nil
	case turbodl.CmdCancel:
		if t.cancel != nil {
			t.cancel()
		}
		t.snap.State = turbodl.StateCancelled
		e.events = append(e.events, turbodl.Event{Sequence: e.seq.Add(1), Kind: turbodl.EventState, Snapshot: t.snap})
		e.mu.Unlock()
		return nil
	case turbodl.CmdResume:
		e.mu.Unlock()
		e.launchTask(taskID, t)
		return nil
	default:
		e.mu.Unlock()
		return fmt.Errorf("yt-dlp: unsupported command %d", command)
	}
}

func (e *YtDlpCLIEngine) Query(taskID uint64) (turbodl.Snapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	t, ok := e.tasks[taskID]
	if !ok {
		return turbodl.Snapshot{}, fmt.Errorf("yt-dlp: unknown task %d", taskID)
	}
	return t.snap, nil
}

func (e *YtDlpCLIEngine) Poll(maxEvents int) ([]turbodl.Event, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.events) == 0 {
		return nil, nil
	}
	n := len(e.events)
	if maxEvents > 0 && n > maxEvents {
		n = maxEvents
	}
	out := append([]turbodl.Event(nil), e.events[:n]...)
	e.events = e.events[n:]
	return out, nil
}

func (e *YtDlpCLIEngine) Forget(taskID uint64) error {
	e.mu.Lock()
	if t, ok := e.tasks[taskID]; ok && t.cancel != nil {
		t.cancel()
	}
	delete(e.tasks, taskID)
	e.mu.Unlock()
	return nil
}
func (e *YtDlpCLIEngine) SetSpeedLimit(uint64) error                               { return nil }
func (e *YtDlpCLIEngine) SetTaskSpeedLimit(uint64, uint64) error                   { return nil }
func (e *YtDlpCLIEngine) ApplyTaskPolicy(uint64, turbodl.TaskPolicyUpdate) error   { return nil }
func (e *YtDlpCLIEngine) SetMaxActiveTasks(uint32) error                           { return nil }
func (e *YtDlpCLIEngine) NotifyNetworkChanged() error                              { return nil }
func (e *YtDlpCLIEngine) QueryTransferStats(uint64) (turbodl.TransferStats, error) { return turbodl.TransferStats{}, nil }
func (e *YtDlpCLIEngine) QueryHTTPMetrics(uint64) (turbodl.HTTPMetrics, error)     { return turbodl.HTTPMetrics{}, nil }
func (e *YtDlpCLIEngine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, t := range e.tasks {
		if t.cancel != nil {
			t.cancel()
		}
	}
	return nil
}

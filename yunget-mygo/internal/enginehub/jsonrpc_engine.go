package enginehub

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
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

// JSONRPCEngine adapts a standard local aria2c (or compatible JSON-RPC 2.0) daemon onto the exact
// turbodl.Engine interface, including managed local daemon startup, unified snapshot polling,
// BitTorrent/magnet submission, source replacement, and speed/policy controls.
type JSONRPCEngine struct {
	desc     Descriptor
	endpoint string
	secret   string
	client   *http.Client
	cmd      *exec.Cmd // optional managed local aria2c child process

	mu        sync.Mutex
	nextID    atomic.Uint64
	seq       atomic.Uint64
	idToGID   map[uint64]string
	idToOpts  map[uint64]turbodl.TaskOptions
	lastSnaps map[uint64]turbodl.Snapshot
}

var _ turbodl.Engine = (*JSONRPCEngine)(nil)

func NewAria2JSONRPCProvider(id, name, endpoint, secret string) (*JSONRPCEngine, error) {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("enginehub: invalid jsonrpc endpoint %q", endpoint)
	}
	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return nil, fmt.Errorf("enginehub: jsonrpc endpoint must be localhost/loopback, got %q", host)
	}
	e := &JSONRPCEngine{
		desc: Descriptor{
			ID:       id,
			Name:     name,
			Kind:     KindAria2RPC,
			Version:  "aria2-jsonrpc-2.0",
			Endpoint: u.String(),
			Secret:   secret,
		},
		endpoint:  u.String(),
		secret:    secret,
		client:    &http.Client{Timeout: 8 * time.Second},
		idToGID:   map[uint64]string{},
		idToOpts:  map[uint64]turbodl.TaskOptions{},
		lastSnaps: map[uint64]turbodl.Snapshot{},
	}
	e.nextID.Store(1_000_000)
	return e, nil
}

// StartManagedAria2 spawns a local aria2c daemon bound exclusively to 127.0.0.1 with an
// auto-generated RPC secret and returns a ready JSONRPCEngine that terminates the child on Close().
func StartManagedAria2(id, name, exePath string, port int, downloadDir string) (*JSONRPCEngine, error) {
	if port <= 0 {
		port = 6800
	}
	secretBytes := make([]byte, 16)
	_, _ = rand.Read(secretBytes)
	secret := hex.EncodeToString(secretBytes)
	args := []string{
		"--enable-rpc=true",
		"--rpc-listen-all=false",
		fmt.Sprintf("--rpc-listen-port=%d", port),
		"--rpc-secret=" + secret,
		"--continue=true",
		"--max-connection-per-server=16",
		"--split=16",
		"--min-split-size=1M",
		"--allow-overwrite=true",
		"--auto-file-renaming=false",
	}
	if downloadDir != "" {
		args = append(args, "--dir="+downloadDir)
	}
	cmd := exec.Command(exePath, args...)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("enginehub: start aria2c: %w", err)
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/jsonrpc", port)
	eng, err := NewAria2JSONRPCProvider(id, name, endpoint, secret)
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, err
	}
	eng.cmd = cmd
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if eng.Healthy() {
			return eng, nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	_ = eng.Close()
	return nil, errors.New("enginehub: managed aria2c did not become ready in time")
}

func (e *JSONRPCEngine) Descriptor() Descriptor { return e.desc }
func (e *JSONRPCEngine) Engine() turbodl.Engine { return e }
func (e *JSONRPCEngine) BackendName() string    { return "aria2-jsonrpc" }
func (e *JSONRPCEngine) NativeLoaded() bool     { return false }
func (e *JSONRPCEngine) Capabilities() string   { return "http,https,ftp,bt,magnet,rpc-2.0" }

func (e *JSONRPCEngine) Healthy() bool {
	_, err := e.rpcCall(context.Background(), "aria2.getVersion")
	return err == nil
}

func (e *JSONRPCEngine) Close() error {
	if e.cmd != nil && e.cmd.Process != nil {
		_, _ = e.rpcCall(context.Background(), "aria2.shutdown")
		_ = e.cmd.Process.Kill()
		_, _ = e.cmd.Process.Wait()
		e.cmd = nil
	}
	return nil
}

func (e *JSONRPCEngine) rpcCall(ctx context.Context, method string, params ...any) (json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	args := make([]any, 0, len(params)+1)
	if e.secret != "" {
		args = append(args, "token:"+e.secret)
	}
	args = append(args, params...)
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      "yunget",
		"method":  method,
		"params":  args,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("jsonrpc http %d", resp.StatusCode)
	}
	var envelope struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return nil, err
	}
	if envelope.Error != nil {
		return nil, fmt.Errorf("jsonrpc error %d: %s", envelope.Error.Code, envelope.Error.Message)
	}
	return envelope.Result, nil
}

func (e *JSONRPCEngine) Submit(ctx context.Context, opts turbodl.TaskOptions) (uint64, error) {
	ariaOpts := buildAria2Options(opts)
	raw, err := e.rpcCall(ctx, "aria2.addUri", []string{opts.URL}, ariaOpts)
	if err != nil {
		return 0, err
	}
	var gid string
	if err := json.Unmarshal(raw, &gid); err != nil || gid == "" {
		return 0, errors.New("jsonrpc: empty gid returned by aria2.addUri")
	}
	taskID := e.nextID.Add(1)
	e.mu.Lock()
	e.idToGID[taskID] = gid
	e.idToOpts[taskID] = opts
	e.mu.Unlock()
	return taskID, nil
}

func (e *JSONRPCEngine) SubmitMedia(ctx context.Context, opts turbodl.TaskOptions, _ uint32, _ uint32) (uint64, error) {
	return e.Submit(ctx, opts)
}

func (e *JSONRPCEngine) SubmitTorrent(ctx context.Context, torrentOrMagnet, destDir, _ string, peerLimit uint32) (uint64, error) {
	ariaOpts := map[string]any{}
	if destDir != "" {
		ariaOpts["dir"] = destDir
	}
	if peerLimit > 0 {
		ariaOpts["bt-max-peers"] = strconv.FormatUint(uint64(peerLimit), 10)
	}
	raw, err := e.rpcCall(ctx, "aria2.addUri", []string{torrentOrMagnet}, ariaOpts)
	if err != nil {
		return 0, err
	}
	var gid string
	if err := json.Unmarshal(raw, &gid); err != nil || gid == "" {
		return 0, errors.New("jsonrpc: empty gid returned for magnet")
	}
	taskID := e.nextID.Add(1)
	e.mu.Lock()
	e.idToGID[taskID] = gid
	e.idToOpts[taskID] = turbodl.TaskOptions{URL: torrentOrMagnet, Destination: destDir}
	e.mu.Unlock()
	return taskID, nil
}

func (e *JSONRPCEngine) ReplaceSource(taskID uint64, newURL string, headers map[string]string) error {
	e.mu.Lock()
	oldGID, ok := e.idToGID[taskID]
	opts := e.idToOpts[taskID]
	e.mu.Unlock()
	if !ok {
		return fmt.Errorf("jsonrpc: unknown task %d", taskID)
	}
	_, _ = e.rpcCall(context.Background(), "aria2.forceRemove", oldGID)
	opts.URL = newURL
	if len(headers) > 0 {
		opts.Headers = headers
	}
	raw, err := e.rpcCall(context.Background(), "aria2.addUri", []string{opts.URL}, buildAria2Options(opts))
	if err != nil {
		return err
	}
	var gid string
	if err := json.Unmarshal(raw, &gid); err != nil || gid == "" {
		return errors.New("jsonrpc: empty gid on ReplaceSource")
	}
	e.mu.Lock()
	e.idToGID[taskID] = gid
	e.idToOpts[taskID] = opts
	e.mu.Unlock()
	return nil
}

func buildAria2Options(opts turbodl.TaskOptions) map[string]any {
	ariaOpts := map[string]any{
		"continue": "true",
	}
	if opts.Destination != "" {
		ariaOpts["dir"] = filepath.Dir(opts.Destination)
		ariaOpts["out"] = filepath.Base(opts.Destination)
	}
	if opts.Connections > 0 {
		c := strconv.Itoa(int(opts.Connections))
		ariaOpts["split"] = c
		ariaOpts["max-connection-per-server"] = c
	}
	if opts.ProxyURL != "" {
		ariaOpts["all-proxy"] = opts.ProxyURL
	}
	if len(opts.Headers) > 0 {
		hdrs := make([]string, 0, len(opts.Headers))
		for k, v := range opts.Headers {
			hdrs = append(hdrs, k+": "+v)
		}
		ariaOpts["header"] = hdrs
	}
	return ariaOpts
}

func (e *JSONRPCEngine) gid(taskID uint64) (string, error) {
	e.mu.Lock()
	g, ok := e.idToGID[taskID]
	e.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("jsonrpc: unknown task %d", taskID)
	}
	return g, nil
}

func (e *JSONRPCEngine) Control(taskID uint64, command uint32) error {
	g, err := e.gid(taskID)
	if err != nil {
		return err
	}
	switch command {
	case turbodl.CmdPause:
		_, err = e.rpcCall(context.Background(), "aria2.pause", g)
	case turbodl.CmdResume:
		_, err = e.rpcCall(context.Background(), "aria2.unpause", g)
	case turbodl.CmdCancel:
		_, err = e.rpcCall(context.Background(), "aria2.forceRemove", g)
	default:
		return fmt.Errorf("jsonrpc: unsupported command %d", command)
	}
	return err
}

func (e *JSONRPCEngine) Query(taskID uint64) (turbodl.Snapshot, error) {
	g, err := e.gid(taskID)
	if err != nil {
		return turbodl.Snapshot{}, err
	}
	raw, err := e.rpcCall(context.Background(), "aria2.tellStatus", g)
	if err != nil {
		return turbodl.Snapshot{}, err
	}
	var st struct {
		Status          string `json:"status"`
		TotalLength     string `json:"totalLength"`
		CompletedLength string `json:"completedLength"`
		DownloadSpeed   string `json:"downloadSpeed"`
		Connections     string `json:"connections"`
		ErrorCode       string `json:"errorCode"`
		ErrorMessage    string `json:"errorMessage"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return turbodl.Snapshot{}, err
	}
	total, _ := strconv.ParseInt(st.TotalLength, 10, 64)
	done, _ := strconv.ParseUint(st.CompletedLength, 10, 64)
	conns, _ := strconv.ParseUint(st.Connections, 10, 32)
	errCode, _ := strconv.ParseUint(st.ErrorCode, 10, 32)
	return turbodl.Snapshot{
		TaskID:          taskID,
		State:           mapAria2Status(st.Status),
		Error:           uint32(errCode),
		TotalBytes:      total,
		DownloadedBytes: done,
		DurableBytes:    done,
		WireBytes:       done,
		ActiveRequests:  uint32(conns),
		Message:         st.ErrorMessage,
	}, nil
}

func mapAria2Status(s string) uint32 {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "waiting":
		return turbodl.StateQueued
	case "active":
		return turbodl.StateTransferring
	case "paused":
		return turbodl.StatePaused
	case "complete":
		return turbodl.StateCompleted
	case "error":
		return turbodl.StateFailed
	case "removed":
		return turbodl.StateCancelled
	default:
		return turbodl.StateQueued
	}
}

func (e *JSONRPCEngine) Poll(maxEvents int) ([]turbodl.Event, error) {
	e.mu.Lock()
	ids := make([]uint64, 0, len(e.idToGID))
	for id := range e.idToGID {
		ids = append(ids, id)
	}
	e.mu.Unlock()

	var events []turbodl.Event
	for _, id := range ids {
		snap, err := e.Query(id)
		if err != nil {
			continue
		}
		e.mu.Lock()
		prev, hadPrev := e.lastSnaps[id]
		e.lastSnaps[id] = snap
		e.mu.Unlock()
		if !hadPrev || prev.State != snap.State {
			events = append(events, turbodl.Event{
				Sequence: e.seq.Add(1),
				Kind:     turbodl.EventState,
				Snapshot: snap,
			})
		} else if prev.DownloadedBytes != snap.DownloadedBytes {
			events = append(events, turbodl.Event{
				Sequence: e.seq.Add(1),
				Kind:     turbodl.EventProgress,
				Snapshot: snap,
			})
		}
		if maxEvents > 0 && len(events) >= maxEvents {
			break
		}
	}
	return events, nil
}

func (e *JSONRPCEngine) Forget(taskID uint64) error {
	e.mu.Lock()
	g, ok := e.idToGID[taskID]
	delete(e.idToGID, taskID)
	delete(e.idToOpts, taskID)
	delete(e.lastSnaps, taskID)
	e.mu.Unlock()
	if ok {
		_, _ = e.rpcCall(context.Background(), "aria2.removeDownloadResult", g)
	}
	return nil
}

func (e *JSONRPCEngine) SetSpeedLimit(limit uint64) error {
	_, err := e.rpcCall(context.Background(), "aria2.changeGlobalOption", map[string]string{
		"max-overall-download-limit": strconv.FormatUint(limit, 10),
	})
	return err
}

func (e *JSONRPCEngine) SetTaskSpeedLimit(taskID uint64, limit uint64) error {
	g, err := e.gid(taskID)
	if err != nil {
		return err
	}
	_, err = e.rpcCall(context.Background(), "aria2.changeOption", g, map[string]string{
		"max-download-limit": strconv.FormatUint(limit, 10),
	})
	return err
}

func (e *JSONRPCEngine) ApplyTaskPolicy(taskID uint64, policy turbodl.TaskPolicyUpdate) error {
	if policy.Mask&turbodl.PolicyMaskSpeedLimit != 0 {
		return e.SetTaskSpeedLimit(taskID, policy.SpeedLimitBytes)
	}
	return nil
}

func (e *JSONRPCEngine) SetMaxActiveTasks(n uint32) error {
	_, err := e.rpcCall(context.Background(), "aria2.changeGlobalOption", map[string]string{
		"max-concurrent-downloads": strconv.FormatUint(uint64(n), 10),
	})
	return err
}

func (e *JSONRPCEngine) NotifyNetworkChanged() error { return nil }
func (e *JSONRPCEngine) QueryTransferStats(uint64) (turbodl.TransferStats, error) {
	return turbodl.TransferStats{}, nil
}
func (e *JSONRPCEngine) QueryHTTPMetrics(uint64) (turbodl.HTTPMetrics, error) {
	return turbodl.HTTPMetrics{}, nil
}

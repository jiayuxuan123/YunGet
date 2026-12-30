package sidecar

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
)

// Config configures a managed L2a Sidecar subprocess.
//
// Security boundary notice:
// Running a plugin or engine adapter in a Sidecar subprocess provides **crash isolation**
// (a child panic/crash cannot tear down the host process), NOT OS privilege isolation.
// Do NOT treat Sidecar execution as equivalent to a sandboxed OS account/container.
type Config struct {
	PluginID          string
	Command           string
	Args              []string
	WorkDir           string
	AllowedEnvKeys    []string
	ExtraEnv          []string
	HeartbeatInterval time.Duration
	CallTimeout       time.Duration
	MaxRestarts       int
}

type pendingCall struct {
	ch chan Response
}

// Supervisor launches, monitors, heartbeats, and restarts a NDJSON stdin/stdout Sidecar process.
type Supervisor struct {
	cfg     Config
	granter *extkernel.CapabilityGranter

	mu        sync.Mutex
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	writeMu   sync.Mutex
	pending   map[int64]*pendingCall
	nextID    atomic.Int64
	restarts  int
	closed    bool
	hbCancel  context.CancelFunc
	readyOnce bool
}

func NewSupervisor(cfg Config, granter *extkernel.CapabilityGranter) *Supervisor {
	if cfg.HeartbeatInterval <= 0 {
		cfg.HeartbeatInterval = 5 * time.Second
	}
	if cfg.CallTimeout <= 0 {
		cfg.CallTimeout = 5 * time.Second
	}
	if cfg.MaxRestarts <= 0 {
		cfg.MaxRestarts = 3
	}
	return &Supervisor{
		cfg:     cfg,
		granter: granter,
		pending: map[int64]*pendingCall{},
	}
}

// Start verifies process permission via CapabilityGranter and launches the Sidecar process.
func (s *Supervisor) Start(ctx context.Context) error {
	if s.granter != nil {
		if err := s.granter.CheckProcess(s.cfg.PluginID, s.cfg.Command); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("sidecar: supervisor is closed")
	}
	if s.cmd != nil && s.cmd.Process != nil {
		return nil
	}
	return s.spawnLocked(ctx)
}

func (s *Supervisor) spawnLocked(_ context.Context) error {
	workDir := strings.TrimSpace(s.cfg.WorkDir)
	if workDir != "" {
		if err := os.MkdirAll(workDir, 0o755); err != nil {
			return fmt.Errorf("sidecar: create workdir: %w", err)
		}
	}
	cmd := exec.Command(s.cfg.Command, s.cfg.Args...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	// Strip environment to minimal allowlist so host secrets/tokens never leak to child processes.
	cmd.Env = buildStrippedEnv(s.cfg.AllowedEnvKeys, s.cfg.ExtraEnv)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return err
	}
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return fmt.Errorf("sidecar: start %q: %w", s.cfg.Command, err)
	}
	s.cmd = cmd
	s.stdin = stdin
	s.readyOnce = true

	go s.readLoop(cmd, stdout)
	go s.waitLoop(cmd)

	hbCtx, hbCancel := context.WithCancel(context.Background())
	if s.hbCancel != nil {
		s.hbCancel()
	}
	s.hbCancel = hbCancel
	go s.heartbeatLoop(hbCtx, s.cfg.HeartbeatInterval)
	return nil
}

func (s *Supervisor) readLoop(cmd *exec.Cmd, stdout io.ReadCloser) {
	defer stdout.Close()
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var resp Response
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			continue
		}
		s.mu.Lock()
		pc := s.pending[resp.ID]
		if pc != nil {
			delete(s.pending, resp.ID)
		}
		s.mu.Unlock()
		if pc != nil {
			pc.ch <- resp
			close(pc.ch)
		}
	}
	_ = cmd
}

func (s *Supervisor) waitLoop(cmd *exec.Cmd) {
	err := cmd.Wait()
	s.mu.Lock()
	// Fail all pending requests on this exited process immediately.
	for id, pc := range s.pending {
		delete(s.pending, id)
		pc.ch <- Response{ID: id, Error: &RPCError{Code: -32000, Message: fmt.Sprintf("sidecar exited: %v", err)}}
		close(pc.ch)
	}
	isCurrent := s.cmd == cmd
	if isCurrent {
		s.cmd = nil
		s.stdin = nil
	}
	shouldRestart := isCurrent && !s.closed && s.readyOnce && s.restarts < s.cfg.MaxRestarts
	if shouldRestart {
		s.restarts++
	}
	attempt := s.restarts
	s.mu.Unlock()

	if !shouldRestart {
		return
	}
	time.Sleep(time.Duration(attempt*80) * time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.cmd != nil {
		return
	}
	_ = s.spawnLocked(context.Background())
}

func (s *Supervisor) heartbeatLoop(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pCtx, cancel := context.WithTimeout(ctx, interval)
			_, _ = s.Call(pCtx, "ping", nil)
			cancel()
		}
	}
}

// Call sends one NDJSON RPC request and awaits its matching response.
func (s *Supervisor) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.cfg.CallTimeout)
		defer cancel()
	}

	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		rawParams = b
	}

	id := s.nextID.Add(1)
	pc := &pendingCall{ch: make(chan Response, 1)}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errors.New("sidecar: supervisor closed")
	}
	if s.cmd == nil || s.stdin == nil {
		if err := s.spawnLocked(ctx); err != nil {
			s.mu.Unlock()
			return nil, err
		}
	}
	stdin := s.stdin
	s.pending[id] = pc
	s.mu.Unlock()

	frame, err := json.Marshal(Request{ID: id, Method: method, Params: rawParams})
	if err != nil {
		s.removePending(id)
		return nil, err
	}
	frame = append(frame, '\n')

	s.writeMu.Lock()
	_, werr := stdin.Write(frame)
	s.writeMu.Unlock()
	if werr != nil {
		s.removePending(id)
		return nil, fmt.Errorf("sidecar: write request: %w", werr)
	}

	select {
	case <-ctx.Done():
		s.removePending(id)
		return nil, ctx.Err()
	case resp := <-pc.ch:
		if resp.Error != nil {
			return nil, resp.Error
		}
		return resp.Result, nil
	}
}

// ProcessPID returns the active child PID (0 if stopped). Useful for crash-recovery testing.
func (s *Supervisor) ProcessPID() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil || s.cmd.Process == nil {
		return 0
	}
	return s.cmd.Process.Pid
}

// RestartCount returns how many times the supervisor has restarted a crashed child.
func (s *Supervisor) RestartCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.restarts
}

// Close shuts down the Sidecar subprocess and cancels its heartbeat loop.
func (s *Supervisor) Close() error {
	s.mu.Lock()
	s.closed = true
	if s.hbCancel != nil {
		s.hbCancel()
		s.hbCancel = nil
	}
	cmd := s.cmd
	stdin := s.stdin
	s.cmd = nil
	s.stdin = nil
	for id, pc := range s.pending {
		delete(s.pending, id)
		pc.ch <- Response{ID: id, Error: &RPCError{Code: -32001, Message: "supervisor closed"}}
		close(pc.ch)
	}
	s.mu.Unlock()

	if stdin != nil {
		_ = stdin.Close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	return nil
}

func (s *Supervisor) removePending(id int64) {
	s.mu.Lock()
	delete(s.pending, id)
	s.mu.Unlock()
}

func buildStrippedEnv(allowedKeys, extra []string) []string {
	defaults := map[string]bool{
		"SYSTEMROOT": true, // required on Windows for Winsock/DLL init
		"WINDIR":     true,
		"TEMP":       true,
		"TMP":        true,
	}
	for _, k := range allowedKeys {
		trimmed := strings.ToUpper(strings.TrimSpace(k))
		if trimmed != "" {
			defaults[trimmed] = true
		}
	}
	var env []string
	for _, kv := range os.Environ() {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToUpper(kv[:eq])
		if defaults[key] {
			env = append(env, kv)
		}
	}
	env = append(env, extra...)
	if filepath.Separator == '\\' && len(env) == 0 {
		env = append(env, "SYSTEMROOT="+os.Getenv("SYSTEMROOT"))
	}
	return env
}

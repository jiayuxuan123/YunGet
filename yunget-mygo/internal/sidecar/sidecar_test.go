package sidecar

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
)

func TestHelperSidecarProcess(t *testing.T) {
	if os.Getenv("YG_SIDECAR_HELPER") != "1" {
		return
	}
	sc := bufio.NewScanner(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		switch req.Method {
		case "ping":
			_ = enc.Encode(Response{ID: req.ID, Result: json.RawMessage(`{"pong":true}`)})
		case "getenv":
			var p struct {
				Key string `json:"key"`
			}
			_ = json.Unmarshal(req.Params, &p)
			val, _ := json.Marshal(map[string]string{"value": os.Getenv(p.Key)})
			_ = enc.Encode(Response{ID: req.ID, Result: val})
		case "echo":
			_ = enc.Encode(Response{ID: req.ID, Result: req.Params})
		default:
			_ = enc.Encode(Response{ID: req.ID, Error: &RPCError{Code: -32601, Message: "unknown method"}})
		}
	}
	os.Exit(0)
}

func TestSidecarRPCCrashRecoveryAndEnvStripping(t *testing.T) {
	t.Setenv("YUNGET_SECRET_HOST_TOKEN", "TOP_SECRET_MUST_NOT_LEAK")
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	// Process denied when not granted by CapabilityGranter.
	granter := extkernel.NewCapabilityGranter()
	deniedSup := NewSupervisor(Config{
		PluginID: "engine.aria2-sidecar",
		Command:  exe,
		Args:     []string{"-test.run=TestHelperSidecarProcess"},
		WorkDir:  t.TempDir(),
	}, granter)
	if err := deniedSup.Start(context.Background()); err == nil {
		_ = deniedSup.Close()
		t.Fatal("expected ungranted sidecar process start to fail")
	}

	// Grant process and verify normal RPC + stripped env + crash recovery.
	granter.SetPolicy(extkernel.GrantPolicy{
		PluginID:         "engine.aria2-sidecar",
		AllowedProcesses: []string{exe},
	})
	sup := NewSupervisor(Config{
		PluginID:          "engine.aria2-sidecar",
		Command:           exe,
		Args:              []string{"-test.run=TestHelperSidecarProcess"},
		WorkDir:           t.TempDir(),
		ExtraEnv:          []string{"YG_SIDECAR_HELPER=1"},
		HeartbeatInterval: 2 * time.Second,
		CallTimeout:       5 * time.Second,
		MaxRestarts:       3,
	}, granter)
	defer sup.Close()

	if err := sup.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	raw, err := sup.Call(context.Background(), "echo", map[string]string{"hello": "sidecar"})
	if err != nil || !strings.Contains(string(raw), `"sidecar"`) {
		t.Fatalf("echo failed: %s err=%v", raw, err)
	}

	// Verify host secret env var was stripped from child process.
	envRaw, err := sup.Call(context.Background(), "getenv", map[string]string{"key": "YUNGET_SECRET_HOST_TOKEN"})
	if err != nil {
		t.Fatalf("getenv failed: %v", err)
	}
	var envOut struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(envRaw, &envOut); err != nil || envOut.Value != "" {
		t.Fatalf("host secret leaked to sidecar env: %q err=%v", envOut.Value, err)
	}

	// Force-kill child process and confirm supervisor restarts and serves RPC again.
	oldPID := sup.ProcessPID()
	if oldPID <= 0 {
		t.Fatal("expected active child PID")
	}
	proc, err := os.FindProcess(oldPID)
	if err != nil {
		t.Fatalf("FindProcess: %v", err)
	}
	if err := proc.Kill(); err != nil {
		t.Fatalf("Kill child: %v", err)
	}

	var recovered bool
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(150 * time.Millisecond)
		if sup.RestartCount() >= 1 {
			if r, cerr := sup.Call(context.Background(), "ping", nil); cerr == nil && strings.Contains(string(r), "pong") {
				recovered = true
				break
			}
		}
	}
	if !recovered {
		t.Fatalf("sidecar did not recover after force kill (restarts=%d pid=%d)", sup.RestartCount(), sup.ProcessPID())
	}
}

package enginehub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

type stubBuiltinEngine struct {
	submitted int
	paused    bool
}

func (s *stubBuiltinEngine) BackendName() string { return "turbodl-stub" }
func (s *stubBuiltinEngine) NativeLoaded() bool  { return true }
func (s *stubBuiltinEngine) Capabilities() string {
	return "http,https,hls,dash,bt"
}
func (s *stubBuiltinEngine) Submit(context.Context, turbodl.TaskOptions) (uint64, error) {
	s.submitted++
	return uint64(100 + s.submitted), nil
}
func (s *stubBuiltinEngine) SubmitMedia(ctx context.Context, opts turbodl.TaskOptions, _ uint32, _ uint32) (uint64, error) {
	return s.Submit(ctx, opts)
}
func (s *stubBuiltinEngine) SubmitTorrent(context.Context, string, string, string, uint32) (uint64, error) {
	s.submitted++
	return uint64(200 + s.submitted), nil
}
func (s *stubBuiltinEngine) ReplaceSource(uint64, string, map[string]string) error { return nil }
func (s *stubBuiltinEngine) Control(_ uint64, cmd uint32) error {
	if cmd == turbodl.CmdPause {
		s.paused = true
	}
	return nil
}
func (s *stubBuiltinEngine) Query(id uint64) (turbodl.Snapshot, error) {
	st := turbodl.StateTransferring
	if s.paused {
		st = turbodl.StatePaused
	}
	return turbodl.Snapshot{TaskID: id, State: st, TotalBytes: 1024, DownloadedBytes: 512}, nil
}
func (s *stubBuiltinEngine) Forget(uint64) error                                     { return nil }
func (s *stubBuiltinEngine) Poll(int) ([]turbodl.Event, error)                       { return nil, nil }
func (s *stubBuiltinEngine) SetSpeedLimit(uint64) error                              { return nil }
func (s *stubBuiltinEngine) SetTaskSpeedLimit(uint64, uint64) error                  { return nil }
func (s *stubBuiltinEngine) ApplyTaskPolicy(uint64, turbodl.TaskPolicyUpdate) error  { return nil }
func (s *stubBuiltinEngine) SetMaxActiveTasks(uint32) error                          { return nil }
func (s *stubBuiltinEngine) NotifyNetworkChanged() error                             { return nil }
func (s *stubBuiltinEngine) QueryTransferStats(uint64) (turbodl.TransferStats, error) {
	return turbodl.TransferStats{}, nil
}
func (s *stubBuiltinEngine) QueryHTTPMetrics(uint64) (turbodl.HTTPMetrics, error) {
	return turbodl.HTTPMetrics{}, nil
}
func (s *stubBuiltinEngine) Close() error { return nil }

func TestHubUnifiedSemanticsPersistenceAndFailover(t *testing.T) {
	ariaStatus := "active"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "aria2.getVersion":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"version": "1.37.0"}})
		case "aria2.addUri":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": "gid-001"})
		case "aria2.pause":
			ariaStatus = "paused"
			_ = json.NewEncoder(w).Encode(map[string]any{"result": "gid-001"})
		case "aria2.unpause":
			ariaStatus = "active"
			_ = json.NewEncoder(w).Encode(map[string]any{"result": "gid-001"})
		case "aria2.tellStatus":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{
				"status":          ariaStatus,
				"totalLength":     "2048",
				"completedLength": "1024",
				"downloadSpeed":   "512",
				"connections":     "4",
			}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"result": "OK"})
		}
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	builtin := &stubBuiltinEngine{}
	hub := NewHub(NewBuiltinProvider(builtin, "0.8.3"), dataDir, turbodl.EngineOptions{})

	// Non-loopback RPC endpoint must be rejected
	if _, err := NewAria2JSONRPCProvider("bad", "bad", "http://192.168.1.99:6800/jsonrpc", ""); err == nil {
		t.Fatalf("expected non-loopback jsonrpc endpoint to be rejected")
	}

	if err := hub.AddAndPersist(Descriptor{
		ID:       "aria2",
		Name:     "aria2c RPC",
		Kind:     KindAria2RPC,
		Endpoint: srv.URL,
		Secret:   "secret123",
	}); err != nil {
		t.Fatalf("AddAndPersist aria2: %v", err)
	}
	if err := hub.SetActive("aria2"); err != nil {
		t.Fatalf("SetActive aria2: %v", err)
	}

	tid, owner, err := hub.SubmitWithOwner(context.Background(), turbodl.TaskOptions{URL: "https://example.com/a.bin", Destination: "a.bin"})
	if err != nil || owner != "aria2" {
		t.Fatalf("Submit via aria2 failed: owner=%s err=%v", owner, err)
	}
	snap, err := hub.Query(tid)
	if err != nil || snap.State != turbodl.StateTransferring || snap.TotalBytes != 2048 || snap.ActiveRequests != 4 {
		t.Fatalf("unexpected aria2 snapshot: %+v err=%v", snap, err)
	}
	evs, _ := hub.Poll(10)
	if len(evs) == 0 || evs[0].Kind != turbodl.EventState {
		t.Fatalf("expected synthesized state event from aria2 Poll, got %+v", evs)
	}
	if err := hub.Control(tid, turbodl.CmdPause); err != nil {
		t.Fatalf("Pause aria2 failed: %v", err)
	}
	snap, _ = hub.Query(tid)
	if snap.State != turbodl.StatePaused {
		t.Fatalf("expected paused state after CmdPause, got %v", snap.State)
	}

	// Reopening Hub from dataDir must restore persisted aria2 engine and active selection
	hub2 := NewHub(NewBuiltinProvider(builtin, "0.8.3"), dataDir, turbodl.EngineOptions{})
	if hub2.ActiveID() != "aria2" {
		t.Fatalf("expected persisted active engine aria2, got %s", hub2.ActiveID())
	}

	// Simulate aria2 daemon going offline: Hub must transparently fail over to built-in TurboDL
	srv.Close()
	_, fallbackOwner, err := hub.SubmitWithOwner(context.Background(), turbodl.TaskOptions{URL: "https://example.com/b.bin", Destination: "b.bin"})
	if err != nil || fallbackOwner != "turbodl-builtin" {
		t.Fatalf("expected automatic failover to turbodl-builtin, got owner=%s err=%v", fallbackOwner, err)
	}
}

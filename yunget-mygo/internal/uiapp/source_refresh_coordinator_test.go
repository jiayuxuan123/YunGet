package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func TestQueuedPauseDropsPendingRefresh(t *testing.T) {
	a := &App{tasks: []store.DownloadRecord{{ID: "queue", State: turbodl.StateQueued}}}
	coord := a.ensureRefreshCoord()
	gen := coord.CurrentGeneration("queue")
	if !a.pauseDownloadAtLocked(0) || a.tasks[0].State != turbodl.StatePaused {
		t.Fatal("queued task without engine handle should pause locally")
	}
	if coord.CanApplyResult("queue", gen) || a.pauseDownloadAtLocked(0) {
		t.Fatal("late refresh or duplicate pause accepted")
	}
	a.tasks[0].State = turbodl.StateVerifying
	if a.pauseDownloadAtLocked(0) {
		t.Fatal("verification interrupted")
	}
}

type fakeRefreshPluginAccess struct {
	mu          sync.Mutex
	enabled     bool
	methods     map[string]bool
	calls       []string
	lastPayload map[string]any
	handler     func(ctx context.Context, providerID, method string, payload map[string]any) (json.RawMessage, error)
}

func (f *fakeRefreshPluginAccess) HasProvider(string) bool       { return true }
func (f *fakeRefreshPluginAccess) IsProviderEnabled(string) bool { return f.enabled }
func (f *fakeRefreshPluginAccess) HasMethod(_, method string) bool {
	return f.methods[method]
}
func (f *fakeRefreshPluginAccess) CallMethod(ctx context.Context, providerID, method string, payload map[string]any) (json.RawMessage, error) {
	f.mu.Lock()
	f.calls = append(f.calls, method)
	f.lastPayload = payload
	f.mu.Unlock()
	if f.handler != nil {
		return f.handler(ctx, providerID, method, payload)
	}
	return nil, ErrMethodNotImplemented
}

func TestSourceRefreshSingleflight(t *testing.T) {
	coord := NewSourceRefreshCoordinator()
	var calls int32
	var wg sync.WaitGroup
	results := make([]RefreshResult, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx] = coord.RefreshSingleflight(
				context.Background(),
				"task-1",
				"https://cdn-a.example.com/file?sig=1",
				map[string]string{"Authorization": "Bearer secret"},
				403,
				"expired",
				func(context.Context) RefreshResult {
					atomic.AddInt32(&calls, 1)
					time.Sleep(30 * time.Millisecond)
					return RefreshResult{
						Status:  RefreshOK,
						URL:     "https://cdn-a.example.com/file?sig=2",
						Headers: map[string]string{},
					}
				},
			)
		}(i)
	}
	wg.Wait()
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected 1 singleflight call, got %d", got)
	}
	for i, r := range results {
		if r.Status != RefreshOK || r.URL != "https://cdn-a.example.com/file?sig=2" {
			t.Fatalf("unexpected result[%d]: %+v", i, r)
		}
	}
}

func TestSourceRefreshUserPauseDiscardsLateResponse(t *testing.T) {
	coord := NewSourceRefreshCoordinator()
	gen := coord.CurrentGeneration("task-late")
	coord.MarkUserPaused("task-late")
	if coord.CanApplyResult("task-late", gen) {
		t.Fatalf("late refresh response must not apply after user pause")
	}
	gen2 := coord.MarkUserResumed("task-late")
	if !coord.CanApplyResult("task-late", gen2) {
		t.Fatalf("fresh generation after resume should apply")
	}
}

func TestSourceRefreshDuplicateURLAndCrossOriginStrip(t *testing.T) {
	coord := NewSourceRefreshCoordinator()
	stale := "https://cdn-a.example.com/stale.bin"
	res := coord.RefreshSingleflight(context.Background(), "task-dup", stale, nil, 403, "expired", func(context.Context) RefreshResult {
		return RefreshResult{Status: RefreshOK, URL: stale}
	})
	if res.Status != RefreshDuplicateURL {
		t.Fatalf("expected RefreshDuplicateURL, got %s", res.Status)
	}

	hdrs := SanitizeHeadersForOrigin(
		"https://origin-a.example.com/a",
		"https://origin-b.example.net/b",
		map[string]string{
			"Authorization":       "Bearer token",
			"Cookie":              "sid=1",
			"Proxy-Authorization": "Basic abc",
			"User-Agent":          "YunGet/Test",
		},
		map[string]string{},
	)
	for _, k := range []string{"Authorization", "Cookie", "Proxy-Authorization"} {
		if _, exists := hdrs[k]; exists {
			t.Fatalf("sensitive header %s leaked across origins", k)
		}
	}
	if hdrs["User-Agent"] != "YunGet/Test" {
		t.Fatalf("expected User-Agent preserved, got %q", hdrs["User-Agent"])
	}
}

func TestSourceRefreshPartialProtectionAcross10MiBAndRetryAfter(t *testing.T) {
	coord := NewSourceRefreshCoordinator()
	if !coord.CanDeletePartialForFallback("fresh", 0) {
		t.Fatalf("fresh 0-byte unreplaced task should allow fallback")
	}
	for _, sz := range []uint64{2 * 1024 * 1024, 10 * 1024 * 1024, 12 * 1024 * 1024} {
		if coord.CanDeletePartialForFallback("fresh", sz) {
			t.Fatalf("must not delete partial file at %d bytes", sz)
		}
	}
	coord.MarkSourceReplaced("replaced")
	if coord.CanDeletePartialForFallback("replaced", 0) {
		t.Fatalf("must not delete partial file after source replacement")
	}
	if got := ParseRetryAfterMs("Source rate limited (retry_after=60s); saved bytes retained"); got != 60000 {
		t.Fatalf("expected 60000ms, got %d", got)
	}
	if got := ParseRetryAfterMs("retry_after_s=45"); got != 45000 {
		t.Fatalf("expected 45000ms, got %d", got)
	}
}

func TestInvokePluginRefreshErrorNotSwallowed(t *testing.T) {
	access := &fakeRefreshPluginAccess{
		enabled: true,
		methods: map[string]bool{"onRefreshDownloadLink": true, "getDownloadLink": true},
		handler: func(_ context.Context, _, method string, _ map[string]any) (json.RawMessage, error) {
			if method == "onRefreshDownloadLink" {
				return nil, errors.New("PERMANENT_REJECT: file deleted")
			}
			t.Fatalf("must not fall back to %s when onRefreshDownloadLink is implemented", method)
			return nil, nil
		},
	}
	res := InvokePluginRefresh(context.Background(), access, "provider.quark", store.DownloadRecord{
		ID:       "t1",
		URL:      "https://cdn.example.com/old",
		Platform: "quark",
	}, 403, "expired")
	if res.Status != RefreshPermanentReject {
		t.Fatalf("expected RefreshPermanentReject, got %+v", res)
	}
}

func TestInvokePluginRefreshLegacyReconstructQuarkAndLanzou(t *testing.T) {
	// Quark legacy plugin without onRefreshDownloadLink: must call resolveShare then getDownloadLink with bound accountId.
	quarkAccess := &fakeRefreshPluginAccess{
		enabled: true,
		methods: map[string]bool{"resolveShare": true, "getDownloadLink": true},
		handler: func(_ context.Context, _, method string, payload map[string]any) (json.RawMessage, error) {
			switch method {
			case "resolveShare":
				return json.RawMessage(`{"stoken":"st-fresh","fidToken":"ft-fresh"}`), nil
			case "getDownloadLink":
				if payload["accountId"] != "acct-77" {
					t.Fatalf("expected bound accountId acct-77, got %v", payload["accountId"])
				}
				if payload["stoken"] != "st-fresh" {
					t.Fatalf("expected refreshed stoken st-fresh, got %v", payload["stoken"])
				}
				if _, leaked := payload["url"]; leaked {
					t.Fatalf("stale direct url must not be sent during reconstruction")
				}
				return json.RawMessage(`{"downloadUrl":"https://cdn.example.com/new.bin","size":1024}`), nil
			}
			return nil, ErrMethodNotImplemented
		},
	}
	res := InvokePluginRefresh(context.Background(), quarkAccess, "provider.quark", store.DownloadRecord{
		ID:         "q1",
		URL:        "https://cdn.example.com/old.bin",
		Platform:   "quark",
		AccountID:  "acct-77",
		TotalBytes: 1024,
		SourceMeta: map[string]string{"id": "fid1", "shareId": "s123"},
	}, 403, "expired")
	if res.Status != RefreshOK || res.URL != "https://cdn.example.com/new.bin" {
		t.Fatalf("unexpected quark legacy result: %+v", res)
	}

	// Lanzou legacy plugin without shareId: must stop with MissingContext without calling getDownloadLink.
	lanzouAccess := &fakeRefreshPluginAccess{
		enabled: true,
		methods: map[string]bool{"getDownloadLink": true},
	}
	lres := InvokePluginRefresh(context.Background(), lanzouAccess, "provider.lanzou", store.DownloadRecord{
		ID:         "l1",
		URL:        "https://cdn.lanzou.example.com/old.apk",
		Platform:   "lanzou",
		SourceMeta: map[string]string{"id": "f1"},
	}, 403, "expired")
	if lres.Status != RefreshMissingContext {
		t.Fatalf("expected RefreshMissingContext, got %+v", lres)
	}
	if len(lanzouAccess.calls) != 0 {
		t.Fatalf("must not invoke getDownloadLink for lanzou without shareId, got %v", lanzouAccess.calls)
	}

	// Disabled plugin: must stop safely preserving .tdj.
	disabledAccess := &fakeRefreshPluginAccess{enabled: false, methods: map[string]bool{"onRefreshDownloadLink": true}}
	dres := InvokePluginRefresh(context.Background(), disabledAccess, "provider.quark", store.DownloadRecord{ID: "d1"}, 403, "expired")
	if dres.Status != RefreshPluginDisabled {
		t.Fatalf("expected RefreshPluginDisabled, got %+v", dres)
	}
}

package analytics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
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

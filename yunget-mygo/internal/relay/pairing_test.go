package relay

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPairingDedupReceiptAndAuthorizedFetch(t *testing.T) {
	dir := t.TempDir()
	pm := OpenPairingManager(dir)

	ch := pm.GenerateChallenge("MyPC")
	if len(ch.Code) != 6 {
		t.Fatalf("expected 6-digit code, got %q", ch.Code)
	}
	if _, err := pm.CompletePair("000000", "phone1", "Pixel"); err == nil && ch.Code != "000000" {
		t.Fatalf("wrong pairing code must fail")
	}
	dev, err := pm.CompletePair(ch.Code, "phone1", "我的手机")
	if err != nil || dev.Token == "" {
		t.Fatalf("CompletePair failed: %v", err)
	}
	// Single-use challenge must not succeed twice
	if _, err := pm.CompletePair(ch.Code, "phone2", "Evil"); err == nil {
		t.Fatalf("challenge must be single-use")
	}

	// Idempotent delivery registration
	if dup := pm.RegisterDelivery("del-100", dev.ID, "课程包", "01.mp4"); dup {
		t.Fatalf("first delivery should not be duplicate")
	}
	if dup := pm.RegisterDelivery("del-100", dev.ID, "课程包", "01.mp4"); !dup {
		t.Fatalf("second delivery with same ID must be deduplicated")
	}

	// Complete file and fetch over LAN with authorized token
	doneFile := filepath.Join(dir, "01.mp4")
	payload := "hello-lan-fetch-verified"
	_ = os.WriteFile(doneFile, []byte(payload), 0o644)
	pm.UpdateReceipt("del-100", "completed", 100, int64(len(payload)), doneFile, "")

	// Unauthenticated request rejected
	rrUnauth := httptest.NewRecorder()
	pm.ServeFetch(rrUnauth, httptest.NewRequest(http.MethodGet, "/api/v1/fetch?deliveryId=del-100", nil))
	if rrUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated fetch, got %d", rrUnauth.Code)
	}

	// Authenticated request gets file + SHA256 header
	req := httptest.NewRequest(http.MethodGet, "/api/v1/fetch?deliveryId=del-100", nil)
	req.Header.Set("X-YunGet-Token", dev.Token)
	rr := httptest.NewRecorder()
	pm.ServeFetch(rr, req)
	if rr.Code != http.StatusOK || rr.Body.String() != payload || rr.Header().Get("X-YunGet-SHA256") == "" {
		t.Fatalf("unexpected fetch response: code=%d body=%q sha=%q", rr.Code, rr.Body.String(), rr.Header().Get("X-YunGet-SHA256"))
	}

	// Revoking device immediately invalidates fetch token
	if err := pm.RevokeDevice(dev.ID); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	rrRevoked := httptest.NewRecorder()
	pm.ServeFetch(rrRevoked, req)
	if rrRevoked.Code != http.StatusUnauthorized {
		t.Fatalf("revoked device must be rejected with 401, got %d", rrRevoked.Code)
	}
}

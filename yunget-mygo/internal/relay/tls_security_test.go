package relay

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPairingCipherPersistenceLockoutAndDeviceIsolation(t *testing.T) {
	dir := t.TempDir()
	enc := func(plain, aad string) (string, error) { return "ygm:v1:" + aad + ":" + plain, nil }
	dec := func(stored, aad string) (string, error) {
		prefix := "ygm:v1:" + aad + ":"
		if strings.HasPrefix(stored, prefix) {
			return strings.TrimPrefix(stored, prefix), nil
		}
		return stored, nil
	}

	pm := OpenPairingManagerWithCipher(dir, enc, dec)
	ch := pm.GenerateChallenge("Test-PC")

	// Wrong code 5 times invalidates the challenge so subsequent attempts fail even with the original code
	for i := 0; i < 5; i++ {
		_, err := pm.CompletePair("000000", "bad-peer", "BadPhone")
		if err == nil {
			t.Fatalf("attempt %d should fail", i+1)
		}
		if i == 4 && !strings.Contains(err.Error(), "invalidated") {
			t.Fatalf("5th wrong attempt should invalidate challenge, got %v", err)
		}
	}
	if _, err := pm.CompletePair(ch.Code, "real-peer", "RealPhone"); err == nil {
		t.Fatalf("expected invalidated challenge to reject even the real code")
	}

	// Fresh challenge succeeds & encrypts token on disk
	ch2 := pm.GenerateChallenge("Test-PC")
	devA, err := pm.CompletePair(ch2.Code, "peer-a", "Phone-A")
	if err != nil {
		t.Fatalf("pair A failed: %v", err)
	}
	rawDisk, err := os.ReadFile(filepath.Join(dir, "paired_devices.json"))
	if err != nil {
		t.Fatalf("read paired_devices.json: %v", err)
	}
	if strings.Contains(string(rawDisk), `"`+devA.Token+`"`) {
		t.Fatalf("plaintext device token leaked into paired_devices.json")
	}

	ch3 := pm.GenerateChallenge("Test-PC")
	devB, err := pm.CompletePair(ch3.Code, "peer-b", "Phone-B")
	if err != nil {
		t.Fatalf("pair B failed: %v", err)
	}

	// Receipt persistence across restart + strict device ownership isolation
	pm.RegisterDelivery("del-a-1", devA.ID, "A.iso", "A.iso")
	pm.RegisterDelivery("del-b-1", devB.ID, "B.iso", "B.iso")
	sampleFile := filepath.Join(dir, "secret.bin")
	_ = os.WriteFile(sampleFile, []byte("hello-lan-tls"), 0o600)
	pm.UpdateReceipt("del-a-1", "completed", 100, 13, sampleFile, "")

	pmReload := OpenPairingManagerWithCipher(dir, enc, dec)
	if _, ok := pmReload.Authenticate(devA.Token); !ok {
		t.Fatalf("encrypted device token failed to reload")
	}
	if got := pmReload.ListReceipts(devA.ID); len(got) != 1 || got[0].DeliveryID != "del-a-1" {
		t.Fatalf("receipt persistence/filtering failed: %+v", got)
	}

	// Fetch isolation: device B MUST NOT fetch device A's file, nor unauthenticated request
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/fetch?deliveryId=del-a-1", nil)
	recUnauth := httptest.NewRecorder()
	pmReload.ServeFetch(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated fetch must return 401, got %d", recUnauth.Code)
	}

	reqB := httptest.NewRequest(http.MethodGet, "/api/v1/fetch?deliveryId=del-a-1", nil)
	reqB.Header.Set("X-YunGet-Token", devB.Token)
	recB := httptest.NewRecorder()
	pmReload.ServeFetch(recB, reqB)
	if recB.Code != http.StatusForbidden {
		t.Fatalf("device B must receive 403 for device A's file, got %d", recB.Code)
	}

	reqA := httptest.NewRequest(http.MethodGet, "/api/v1/fetch?deliveryId=del-a-1", nil)
	reqA.Header.Set("X-YunGet-Token", devA.Token)
	recA := httptest.NewRecorder()
	pmReload.ServeFetch(recA, reqA)
	if recA.Code != http.StatusOK || !bytes.Equal(recA.Body.Bytes(), []byte("hello-lan-tls")) {
		t.Fatalf("device A fetch failed: status=%d body=%q", recA.Code, recA.Body.String())
	}

	// TLS cert generation & stable SHA-256 fingerprint across reloads
	tls1, err := LoadOrCreateTLSIdentity(dir)
	if err != nil || tls1 == nil || len(tls1.Fingerprint) != 64 {
		t.Fatalf("LoadOrCreateTLSIdentity failed: tls=%+v err=%v", tls1, err)
	}
	tls2, err := LoadOrCreateTLSIdentity(dir)
	if err != nil || tls1.Fingerprint != tls2.Fingerprint {
		t.Fatalf("TLS cert fingerprint must stay stable across restarts: %s vs %s (%v)", tls1.Fingerprint, tls2.Fingerprint, err)
	}
	if !json.Valid(rawDisk) {
		t.Fatalf("paired_devices.json is not valid JSON")
	}
}

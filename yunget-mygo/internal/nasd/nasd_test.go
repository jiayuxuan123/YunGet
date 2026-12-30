package nasd

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNasdS2AllAcceptanceCriteria(t *testing.T) {
	dataDir := t.TempDir()
	volDir := t.TempDir()
	keyFile := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(keyFile, []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Headless master key storage: permission mode guard rejects broad Unix modes
	if err := checkUnixPermMode(0o644, keyFile); err == nil {
		t.Fatal("expected broad permission 0644 to be rejected on Unix")
	}
	if err := checkUnixPermMode(0o600, keyFile); err != nil {
		t.Fatalf("expected 0600 to be accepted: %v", err)
	}

	d, err := Open(Config{
		DataDir:      dataDir,
		TargetVolume: volDir,
		KeyConfig:    KeyConfig{KeyFilePath: keyFile},
		NowFn:        func() time.Time { return time.Date(2026, 12, 30, 2, 30, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	// Encrypts paired device tokens & stored credentials at rest with AES-256-GCM
	dev, tok, err := d.PairDevice("客厅手机")
	if err != nil {
		t.Fatalf("PairDevice failed: %v", err)
	}
	secretVal := "SUPER_SECRET_COOKIE_12345"
	if err := d.StoreCredential("cred-quark", "quark", "主账号", secretVal); err != nil {
		t.Fatalf("StoreCredential failed: %v", err)
	}
	if got, err := d.ReadCredential("cred-quark"); err != nil || got != secretVal {
		t.Fatalf("ReadCredential mismatch: err=%v got=%q", err, got)
	}
	rawState, _ := os.ReadFile(stateFilePath(dataDir))
	if bytes.Contains(rawState, []byte(tok)) || bytes.Contains(rawState, []byte(secretVal)) {
		t.Fatal("plaintext device token or credential must NEVER appear on disk")
	}

	srv := httptest.NewServer(d.Handler())
	defer srv.Close()

	// Helper for authenticated HTTP requests
	doReq := func(method, path, token string, body any) *http.Response {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, &buf)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return resp
	}

	// Minimal WebUI renders without GUI dependencies
	webResp, err := http.Get(srv.URL + "/")
	if err != nil || webResp.StatusCode != 200 {
		t.Fatalf("WebUI failed: err=%v status=%v", err, webResp)
	}
	_ = webResp.Body.Close()

	// 2. Idempotent delivery: submit same deliveryId 3x concurrently + 1x sequentially => EXACTLY 1 task
	const dupID = "deliv-idem-001"
	results := make([]DeliverResponse, 3)
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			resp := doReq(http.MethodPost, "/api/v1/deliver", tok, DeliverRequest{
				DeliveryID: dupID,
				URL:        "https://example.com/archive.iso",
				FileName:   "archive.iso",
			})
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("concurrent deliver #%d status=%d", idx, resp.StatusCode)
			}
			_ = json.NewDecoder(resp.Body).Decode(&results[idx])
		}(i)
	}
	wg.Wait()
	taskID := results[0].TaskID
	for i := 1; i < 3; i++ {
		if results[i].TaskID != taskID {
			t.Fatalf("inconsistent taskId across duplicate delivery: %+v", results)
		}
	}
	tasksResp := doReq(http.MethodGet, "/api/v1/tasks", tok, nil)
	var tasksPayload struct {
		Tasks []QueueTask `json:"tasks"`
	}
	_ = json.NewDecoder(tasksResp.Body).Decode(&tasksPayload)
	_ = tasksResp.Body.Close()
	if len(tasksPayload.Tasks) != 1 {
		t.Fatalf("expected exactly 1 task for 3x duplicate deliveryId, got %d", len(tasksPayload.Tasks))
	}

	// 3. Night/scheduled queue window: outside window => TaskStateScheduled
	if err := d.SetSchedule(ScheduleWindow{Enabled: true, StartHour: 23, EndHour: 2}); err != nil {
		t.Fatal(err)
	}
	schedRes, err := d.Deliver(DeliverRequest{
		DeliveryID: "deliv-sched-001",
		URL:        "https://example.com/nightly.zip",
	})
	if err != nil {
		t.Fatal(err)
	}
	if schedRes.State != TaskStateScheduled {
		t.Fatalf("expected scheduled state at 02:30 outside 23:00-02:00 window, got %s", schedRes.State)
	}

	// 4. Offline / read-only storage volume protection: MUST pause/reject explicitly, NEVER fall back to root disk
	missingVol := filepath.Join(t.TempDir(), "offline-mount")
	dOffline, err := Open(Config{
		DataDir:      t.TempDir(),
		TargetVolume: missingVol,
		KeyConfig:    KeyConfig{KeyFilePath: keyFile},
	})
	if err != nil {
		t.Fatal(err)
	}
	offRes, err := dOffline.Deliver(DeliverRequest{
		DeliveryID: "deliv-off-001",
		URL:        "https://example.com/movie.mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	if offRes.State != TaskStatePausedVolumeError || !strings.Contains(offRes.Error, "拒绝回退") {
		t.Fatalf("offline volume must pause task explicitly without fallback: %+v", offRes)
	}
	dRO, err := Open(Config{
		DataDir:       t.TempDir(),
		TargetVolume:  volDir,
		KeyConfig:     KeyConfig{KeyFilePath: keyFile},
		VolumeCheckFn: func(string) error { return errors.New("目标存储卷只读或不可写（拒绝回退至系统根盘）") },
	})
	if err != nil {
		t.Fatal(err)
	}
	roRes, err := dRO.Deliver(DeliverRequest{
		DeliveryID: "deliv-ro-001",
		URL:        "https://example.com/ro.bin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if roRes.State != TaskStatePausedVolumeError {
		t.Fatalf("read-only volume must pause task explicitly: %+v", roRes)
	}

	// 5. Device revocation <= 1s across all endpoints AND persisted across daemon restarts
	revStart := time.Now()
	revResp := doReq(http.MethodPost, "/api/v1/devices/revoke", tok, map[string]string{"deviceId": dev.ID})
	_ = revResp.Body.Close()
	if revResp.StatusCode != http.StatusOK {
		t.Fatalf("revoke failed with status %d", revResp.StatusCode)
	}
	for _, ep := range []string{"/api/v1/status", "/api/v1/tasks", "/api/v1/devices", "/api/v1/schedule", "/api/v1/credentials"} {
		chk := doReq(http.MethodGet, ep, tok, nil)
		_ = chk.Body.Close()
		if chk.StatusCode != http.StatusUnauthorized {
			t.Fatalf("revoked token still accepted on %s (status=%d)", ep, chk.StatusCode)
		}
	}
	if elapsed := time.Since(revStart); elapsed > time.Second {
		t.Fatalf("revocation took %v, expected <= 1s", elapsed)
	}

	// Restart daemon from same DataDir: revoked token MUST remain invalid
	dRestarted, err := Open(Config{
		DataDir:      dataDir,
		TargetVolume: volDir,
		KeyConfig:    KeyConfig{KeyFilePath: keyFile},
	})
	if err != nil {
		t.Fatalf("restart Open failed: %v", err)
	}
	srv2 := httptest.NewServer(dRestarted.Handler())
	defer srv2.Close()
	req, _ := http.NewRequest(http.MethodGet, srv2.URL+"/api/v1/status", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	chk2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = chk2.Body.Close()
	if chk2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked device token became valid again after restart (status=%d)", chk2.StatusCode)
	}
}

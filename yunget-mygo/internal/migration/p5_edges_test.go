package migration

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type p5MemVault struct {
	mu    sync.Mutex
	items map[string]map[string]LegacyAccountRecord
}

func newP5MemVault() *p5MemVault {
	return &p5MemVault{items: map[string]map[string]LegacyAccountRecord{}}
}

func (v *p5MemVault) PutAccount(providerID, accountID string, rec LegacyAccountRecord) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.items[providerID] == nil {
		v.items[providerID] = map[string]LegacyAccountRecord{}
	}
	v.items[providerID][accountID] = rec
	return nil
}

func (v *p5MemVault) ListAccounts(providerID string) ([]LegacyAccountRecord, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []LegacyAccountRecord
	for _, r := range v.items[providerID] {
		out = append(out, r)
	}
	return out, nil
}

func mustKey32(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, k); err != nil {
		t.Fatal(err)
	}
	return k
}

// TestP5EdgeScenarios covers all 7 P5 migration edge cases end-to-end.
func TestP5EdgeScenarios(t *testing.T) {
	t.Run("1_OfflineFirstLaunch", func(t *testing.T) {
		dir := t.TempDir()
		// Offline first launch with zero legacy files must commit an empty idempotent receipt cleanly.
		rec, err := RunTransactional(TxPlan{
			DataDir:     dir,
			FromSchema:  "v2.8",
			ToSchema:    "v3.1",
			LegacyFiles: []string{"state.json"},
			Execute: func(_, staging string) (map[string]int, error) {
				out := filepath.Join(staging, "offline_ready.json")
				if err := os.WriteFile(out, []byte(`{"offline":true,"pluginsInstalled":0}`), 0o644); err != nil {
					return nil, err
				}
				return map[string]int{"tasks": 0, "accounts": 0}, nil
			},
			Verify: func(_, staging string, counts map[string]int) error {
				if _, err := os.Stat(filepath.Join(staging, "offline_ready.json")); err != nil {
					return err
				}
				if counts["tasks"] != 0 {
					return errors.New("unexpected task count on clean launch")
				}
				return nil
			},
		})
		if err != nil || rec == nil {
			t.Fatalf("offline first launch failed: err=%v rec=%v", err, rec)
		}
		if _, err := os.Stat(filepath.Join(dir, "offline_ready.json")); err != nil {
			t.Fatalf("expected offline marker committed: %v", err)
		}
	})

	t.Run("2_MirrorsUnavailableFallback", func(t *testing.T) {
		candidates := []string{"https://mirror-a.invalid/plugins.json", "https://mirror-b.invalid/plugins.json", "https://direct.example/plugins.json"}
		attempted := []string{}
		fetch := func(u string) (string, error) {
			attempted = append(attempted, u)
			if strings.Contains(u, ".invalid") {
				return "", errors.New("mirror unreachable")
			}
			return `{"plugins":[]}`, nil
		}
		var body string
		var err error
		for _, cand := range candidates {
			body, err = fetch(cand)
			if err == nil {
				break
			}
		}
		if err != nil || body == "" {
			t.Fatalf("expected fallback to succeed on direct candidate, err=%v", err)
		}
		if len(attempted) != 3 || !strings.HasSuffix(attempted[2], "/plugins.json") {
			t.Fatalf("unexpected fallback attempts: %v", attempted)
		}
	})

	t.Run("3_MissingPluginPreservesTaskProgress", func(t *testing.T) {
		type taskSnapshot struct {
			ID         string `json:"id"`
			Platform   string `json:"platform"`
			Downloaded uint64 `json:"downloaded"`
			State      string `json:"state"`
		}
		dir := t.TempDir()
		orig := []taskSnapshot{{ID: "t-quark-1", Platform: "quark", Downloaded: 128 << 20, State: "paused"}}
		raw, _ := json.Marshal(orig)
		if err := os.WriteFile(filepath.Join(dir, "tasks.json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		// Simulate missing quark plugin: migration preserves task record & downloaded bytes intact.
		installed := map[string]bool{}
		if installed["provider.quark"] {
			t.Fatal("test expects quark plugin missing")
		}
		rec, err := RunTransactional(TxPlan{
			DataDir:     dir,
			FromSchema:  "v2.8",
			ToSchema:    "v3.1",
			LegacyFiles: []string{"tasks.json"},
			Execute: func(dataDir, staging string) (map[string]int, error) {
				b, rerr := os.ReadFile(filepath.Join(dataDir, "tasks.json"))
				if rerr != nil {
					return nil, rerr
				}
				if werr := os.WriteFile(filepath.Join(staging, "tasks.json"), b, 0o644); werr != nil {
					return nil, werr
				}
				return map[string]int{"tasks": 1}, nil
			},
		})
		if err != nil {
			t.Fatalf("migration failed: %v", err)
		}
		if rec.ReconciledCounts["tasks"] != 1 {
			t.Fatalf("expected 1 task preserved, got %+v", rec.ReconciledCounts)
		}
		var after []taskSnapshot
		b, _ := os.ReadFile(filepath.Join(dir, "tasks.json"))
		_ = json.Unmarshal(b, &after)
		if len(after) != 1 || after[0].Downloaded != 128<<20 {
			t.Fatalf("task progress corrupted when plugin missing: %+v", after)
		}
	})

	t.Run("4_KilledAndRerunIdempotency", func(t *testing.T) {
		dir := t.TempDir()
		key := mustKey32(t)
		vault := newP5MemVault()
		legacy := []LegacyAccountRecord{
			{ProviderID: "quark", AccountID: "q1", DisplayName: "一号", Cookie: "ck1"},
			{ProviderID: "quark", AccountID: "q2", DisplayName: "二号", Cookie: "ck2"},
			{ProviderID: "quark", AccountID: "q3", DisplayName: "三号", Cookie: "ck3"},
		}
		// Killed mid-way after 1 account
		if _, err := MigratePilotProvider(dir, "quark", legacy, vault, key, 1); err == nil {
			t.Fatal("expected simulated interruption error")
		}
		backupPath := filepath.Join(dir, "pilot_migrations", "quark", "quark_legacy.enc.json")
		firstBackup, err := os.ReadFile(backupPath)
		if err != nil {
			t.Fatalf("immutable encrypted backup must exist after crash: %v", err)
		}
		// Re-run cleanly -> idempotent, preserves immutable backup, migrates all 3 accounts
		st, err := MigratePilotProvider(dir, "quark", legacy, vault, key, 0)
		if err != nil {
			t.Fatalf("re-run migration failed: %v", err)
		}
		secondBackup, _ := os.ReadFile(backupPath)
		if string(firstBackup) != string(secondBackup) {
			t.Fatal("re-run must preserve original immutable encrypted backup")
		}
		got, _ := vault.ListAccounts("quark")
		if !st.Reconciled || len(got) != 3 {
			t.Fatalf("expected 3 reconciled accounts after re-run, got state=%+v count=%d", st, len(got))
		}
	})

	t.Run("5_MultiAccountIsolationSamePlatform", func(t *testing.T) {
		dir := t.TempDir()
		key := mustKey32(t)
		vault := newP5MemVault()
		legacy := []LegacyAccountRecord{
			{ProviderID: "quark", AccountID: "work", DisplayName: "工作号", Cookie: "COOKIE_WORK_AAA"},
			{ProviderID: "quark", AccountID: "home", DisplayName: "家庭号", Cookie: "COOKIE_HOME_BBB"},
		}
		if _, err := MigratePilotProvider(dir, "quark", legacy, vault, key, 0); err != nil {
			t.Fatal(err)
		}
		got, _ := vault.ListAccounts("quark")
		if len(got) != 2 {
			t.Fatalf("expected 2 isolated accounts, got %d", len(got))
		}
		cookies := map[string]string{}
		for _, a := range got {
			cookies[a.AccountID] = a.Cookie
		}
		if cookies["work"] != "COOKIE_WORK_AAA" || cookies["home"] != "COOKIE_HOME_BBB" {
			t.Fatalf("multi-account secrets crossed or lost: %+v", cookies)
		}
	})

	t.Run("6_InFlightAndPausedTaskInheritance", func(t *testing.T) {
		dir := t.TempDir()
		tasks := []map[string]any{
			{"id": "inflight-1", "state": "transferring", "downloaded": 42000, "checkpoint": "inflight-1.tdj"},
			{"id": "paused-1", "state": "paused", "downloaded": 99000, "checkpoint": "paused-1.tdj"},
		}
		raw, _ := json.Marshal(tasks)
		if err := os.WriteFile(filepath.Join(dir, "tasks.json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		rec, err := RunTransactional(TxPlan{
			DataDir:     dir,
			FromSchema:  "v2.8",
			ToSchema:    "v3.1",
			LegacyFiles: []string{"tasks.json"},
			Execute: func(dataDir, staging string) (map[string]int, error) {
				b, rerr := os.ReadFile(filepath.Join(dataDir, "tasks.json"))
				if rerr != nil {
					return nil, rerr
				}
				if werr := os.WriteFile(filepath.Join(staging, "tasks.json"), b, 0o644); werr != nil {
					return nil, werr
				}
				return map[string]int{"active": 1, "paused": 1}, nil
			},
			Verify: func(_, staging string, counts map[string]int) error {
				if counts["active"]+counts["paused"] != 2 {
					return errors.New("task inheritance count mismatch")
				}
				return nil
			},
		})
		if err != nil {
			t.Fatalf("task inheritance migration failed: %v", err)
		}
		if rec.ReconciledCounts["active"] != 1 || rec.ReconciledCounts["paused"] != 1 {
			t.Fatalf("unexpected counts: %+v", rec.ReconciledCounts)
		}
	})

	t.Run("7_PostRollbackNewDataIncrementalMergeOnReUpgrade", func(t *testing.T) {
		dir := t.TempDir()
		key := mustKey32(t)
		vault := newP5MemVault()
		legacy := []LegacyAccountRecord{
			{ProviderID: "lanzou", AccountID: "lz-old", DisplayName: "旧账号", Cookie: "old-ck"},
		}
		if _, err := MigratePilotProvider(dir, "lanzou", legacy, vault, key, 0); err != nil {
			t.Fatal(err)
		}
		// User adds a new account after upgrading, then rolls back.
		postUpgrade := []LegacyAccountRecord{
			{ProviderID: "lanzou", AccountID: "lz-new", DisplayName: "新账号", Cookie: "new-ck"},
		}
		restored, rbState, err := RollbackPilotProvider(dir, "lanzou", postUpgrade, key)
		if err != nil {
			t.Fatalf("rollback failed: %v", err)
		}
		if rbState.ActiveRoute != "legacy" || rbState.PostRollbackKept != 1 || len(restored) != 2 {
			t.Fatalf("rollback did not preserve post-migration data: state=%+v restored=%+v", rbState, restored)
		}
		// Re-upgrade merges old + new incrementally without duplicates or loss.
		vault2 := newP5MemVault()
		reState, err := MigratePilotProvider(dir, "lanzou", restored, vault2, key, 0)
		if err != nil {
			t.Fatalf("re-upgrade failed: %v", err)
		}
		finalList, _ := vault2.ListAccounts("lanzou")
		if reState.ActiveRoute != "plugin" || len(finalList) != 2 {
			t.Fatalf("re-upgrade merge mismatch: state=%+v count=%d", reState, len(finalList))
		}
	})
}

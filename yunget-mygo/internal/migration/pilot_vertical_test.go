package migration

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type memVault struct {
	data map[string]map[string]LegacyAccountRecord
}

func newMemVault() *memVault {
	return &memVault{data: map[string]map[string]LegacyAccountRecord{}}
}

func (v *memVault) PutAccount(providerID, accountID string, rec LegacyAccountRecord) error {
	if v.data[providerID] == nil {
		v.data[providerID] = map[string]LegacyAccountRecord{}
	}
	v.data[providerID][accountID] = rec
	return nil
}

func (v *memVault) ListAccounts(providerID string) ([]LegacyAccountRecord, error) {
	m := v.data[providerID]
	out := make([]LegacyAccountRecord, 0, len(m))
	for _, r := range m {
		out = append(out, r)
	}
	return out, nil
}

func TestPilotVerticalQuarkAndLanzouEncryptedBackupIdempotentAndRollback(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("rand key: %v", err)
	}

	cases := []struct {
		provider string
		accounts []LegacyAccountRecord
		extra    LegacyAccountRecord
	}{
		{
			provider: "quark",
			accounts: []LegacyAccountRecord{
				{ProviderID: "quark", AccountID: "q-1", DisplayName: "Quark Main", Cookie: "SECRET_QUARK_COOKIE_1", Token: "TOK_Q1"},
				{ProviderID: "quark", AccountID: "q-2", DisplayName: "Quark Alt", Cookie: "SECRET_QUARK_COOKIE_2"},
			},
			extra: LegacyAccountRecord{ProviderID: "quark", AccountID: "q-new", DisplayName: "Post-Mig Quark", Cookie: "NEW_Q"},
		},
		{
			provider: "lanzou",
			accounts: []LegacyAccountRecord{
				{ProviderID: "lanzou", AccountID: "l-1", DisplayName: "Lanzou Main", Cookie: "SECRET_LANZOU_PHPDISK_1"},
				{ProviderID: "lanzou", AccountID: "l-2", DisplayName: "Lanzou Alt", Cookie: "SECRET_LANZOU_PHPDISK_2"},
			},
			extra: LegacyAccountRecord{ProviderID: "lanzou", AccountID: "l-new", DisplayName: "Post-Mig Lanzou", Cookie: "NEW_L"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			dataDir := t.TempDir()
			vault := newMemVault()

			// 1. Simulate interruption mid-migration (after 1st account).
			if _, err := MigratePilotProvider(dataDir, tc.provider, tc.accounts, vault, key, 1); err == nil {
				t.Fatal("expected simulated interruption error")
			}

			// 2. Re-run migration idempotently -> exact 2 accounts, zero duplicates.
			st, err := MigratePilotProvider(dataDir, tc.provider, tc.accounts, vault, key, 0)
			if err != nil {
				t.Fatalf("re-run MigratePilotProvider failed: %v", err)
			}
			if !st.Reconciled || st.ActiveRoute != "plugin" || st.LegacyCount != 2 {
				t.Fatalf("unexpected pilot state: %+v", st)
			}

			// 3. Raw encrypted backup file MUST NOT contain plaintext cookie or token.
			rawBackup, err := os.ReadFile(st.BackupPath)
			if err != nil {
				t.Fatalf("read backup: %v", err)
			}
			if bytes.Contains(rawBackup, []byte(tc.accounts[0].Cookie)) {
				t.Fatal("encrypted backup leaked plaintext cookie!")
			}
			if tc.accounts[0].Token != "" && bytes.Contains(rawBackup, []byte(tc.accounts[0].Token)) {
				t.Fatal("encrypted backup leaked plaintext token!")
			}

			// 4. Rollback restores encrypted legacy accounts AND preserves post-migration additions.
			restored, rbState, err := RollbackPilotProvider(dataDir, tc.provider, []LegacyAccountRecord{tc.extra}, key)
			if err != nil {
				t.Fatalf("RollbackPilotProvider failed: %v", err)
			}
			if rbState.ActiveRoute != "legacy" || rbState.PostRollbackKept != 1 || len(restored) != 3 {
				t.Fatalf("unexpected rollback result: state=%+v restored=%d", rbState, len(restored))
			}

			// 5. DestroyBackup refuses without explicit confirmation.
			if err := DestroyBackup(st.BackupPath, false); err == nil {
				t.Fatal("DestroyBackup must refuse without explicit confirmation")
			}
			if err := DestroyBackup(st.BackupPath, true); err != nil {
				t.Fatalf("DestroyBackup confirmed failed: %v", err)
			}
		})
	}
}

func TestEncryptedBackupWindowsDPAPIRoundTrip(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI test runs on Windows only")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "dpapi_legacy.enc.json")
	plaintext := []byte(`{"account":"q-dpapi","cookie":"DPAPI_SECRET_COOKIE_VALUE"}`)

	env, err := CreateEncryptedBackup(path, "pilot:dpapi", plaintext, nil)
	if err != nil {
		t.Fatalf("CreateEncryptedBackup DPAPI failed: %v", err)
	}
	if env.Format != BackupFormatDPAPI {
		t.Fatalf("expected format %q, got %q", BackupFormatDPAPI, env.Format)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read dpapi backup: %v", err)
	}
	if bytes.Contains(raw, []byte("DPAPI_SECRET_COOKIE_VALUE")) {
		t.Fatal("DPAPI backup leaked plaintext secret")
	}

	got, _, err := RestoreEncryptedBackup(path, nil)
	if err != nil {
		t.Fatalf("RestoreEncryptedBackup DPAPI failed: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("DPAPI roundtrip mismatch: got %q want %q", got, plaintext)
	}

	// Tampered ciphertext must fail restore.
	tamperedPath := filepath.Join(dir, "dpapi_tampered.enc.json")
	tampered := bytes.Replace(raw, []byte(env.CiphertextB64[:8]), []byte("AAAAAAAA"), 1)
	if err := os.WriteFile(tamperedPath, tampered, 0o600); err != nil {
		t.Fatalf("write tampered: %v", err)
	}
	if _, _, err := RestoreEncryptedBackup(tamperedPath, nil); err == nil {
		t.Fatal("expected tampered DPAPI backup to fail restore")
	}
}

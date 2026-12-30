package migration

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// LegacyAccountRecord represents a legacy multi-account credential entry prior to plugin vault migration.
type LegacyAccountRecord struct {
	ProviderID  string `json:"providerId"`
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
	Cookie      string `json:"cookie"`
	Token       string `json:"token,omitempty"`
}

// PilotMigrationState tracks idempotent migration, routing mode, and encrypted backup path per provider.
type PilotMigrationState struct {
	ProviderID       string   `json:"providerId"`
	ActiveRoute      string   `json:"activeRoute"` // "legacy" | "plugin"
	BackupPath       string   `json:"backupPath"`
	BackupSHA256     string   `json:"backupSha256"`
	LegacyCount      int      `json:"legacyCount"`
	MigratedIDs      []string `json:"migratedIds"`
	MigratedAt       string   `json:"migratedAt"`
	Reconciled       bool     `json:"reconciled"`
	PostRollbackKept int      `json:"postRollbackKept,omitempty"`
}

// VaultWriter abstracts the destination plugin-isolated credential store.
type VaultWriter interface {
	PutAccount(providerID, accountID string, rec LegacyAccountRecord) error
	ListAccounts(providerID string) ([]LegacyAccountRecord, error)
}

// MigratePilotProvider performs encrypted backup -> idempotent copy -> reconciliation
// for a single pilot provider (e.g. "quark" or "lanzou").
// Pass interruptAfter > 0 to simulate mid-migration interruption in tests.
func MigratePilotProvider(
	dataDir string,
	providerID string,
	legacyAccounts []LegacyAccountRecord,
	vault VaultWriter,
	backupKey32 []byte,
	interruptAfter int,
) (*PilotMigrationState, error) {
	prov := strings.ToLower(strings.TrimSpace(providerID))
	if prov == "" || vault == nil {
		return nil, errors.New("migration: providerID and vault are required")
	}

	pilotDir := filepath.Join(dataDir, "pilot_migrations", prov)
	if err := os.MkdirAll(pilotDir, 0o755); err != nil {
		return nil, err
	}
	backupPath := filepath.Join(pilotDir, prov+"_legacy.enc.json")
	rawLegacy, err := json.Marshal(legacyAccounts)
	if err != nil {
		return nil, err
	}
	var env *EncryptedBackupEnvelope
	if existingPT, existingEnv, rerr := RestoreEncryptedBackup(backupPath, backupKey32); rerr == nil && len(existingPT) > 0 {
		// Idempotent re-run after interruption: preserve the original immutable encrypted backup.
		env = existingEnv
	} else {
		env, err = CreateEncryptedBackup(backupPath, "pilot:"+prov, rawLegacy, backupKey32)
		if err != nil {
			return nil, err
		}
	}
	bRaw, _ := os.ReadFile(backupPath)
	bSum := sha256.Sum256(bRaw)

	// Idempotently write each unique accountId into plugin vault.
	seen := map[string]bool{}
	migratedIDs := make([]string, 0, len(legacyAccounts))
	for i, acct := range legacyAccounts {
		if interruptAfter > 0 && i == interruptAfter {
			return nil, fmt.Errorf("migration: simulated interruption after %d accounts", i)
		}
		id := strings.TrimSpace(acct.AccountID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if err := vault.PutAccount(prov, id, acct); err != nil {
			return nil, fmt.Errorf("migration: put account %s/%s: %w", prov, id, err)
		}
		migratedIDs = append(migratedIDs, id)
	}
	sort.Strings(migratedIDs)

	got, err := vault.ListAccounts(prov)
	if err != nil {
		return nil, err
	}
	if len(got) < len(migratedIDs) {
		return nil, fmt.Errorf("migration: reconciliation mismatch for %s (got %d < want %d)", prov, len(got), len(migratedIDs))
	}

	state := &PilotMigrationState{
		ProviderID:   prov,
		ActiveRoute:  "plugin",
		BackupPath:   backupPath,
		BackupSHA256: hex.EncodeToString(bSum[:]),
		LegacyCount:  len(migratedIDs),
		MigratedIDs:  migratedIDs,
		MigratedAt:   time.Now().UTC().Format(time.RFC3339),
		Reconciled:   true,
	}
	_ = env
	if err := savePilotState(filepath.Join(pilotDir, "state.json"), state); err != nil {
		return nil, err
	}
	return state, nil
}

// RollbackPilotProvider switches routing back to "legacy" and restores encrypted legacy accounts
// while preserving any extra accounts added after migration (returned in restored slice).
func RollbackPilotProvider(
	dataDir string,
	providerID string,
	postMigrationAccounts []LegacyAccountRecord,
	backupKey32 []byte,
) ([]LegacyAccountRecord, *PilotMigrationState, error) {
	prov := strings.ToLower(strings.TrimSpace(providerID))
	pilotDir := filepath.Join(dataDir, "pilot_migrations", prov)
	statePath := filepath.Join(pilotDir, "state.json")
	rawState, err := os.ReadFile(statePath)
	if err != nil {
		return nil, nil, err
	}
	var state PilotMigrationState
	if err := json.Unmarshal(rawState, &state); err != nil {
		return nil, nil, err
	}
	pt, _, err := RestoreEncryptedBackup(state.BackupPath, backupKey32)
	if err != nil {
		return nil, nil, err
	}
	var restored []LegacyAccountRecord
	if err := json.Unmarshal(pt, &restored); err != nil {
		return nil, nil, err
	}
	existing := map[string]bool{}
	for _, a := range restored {
		existing[a.AccountID] = true
	}
	kept := 0
	for _, extra := range postMigrationAccounts {
		if !existing[extra.AccountID] {
			restored = append(restored, extra)
			existing[extra.AccountID] = true
			kept++
		}
	}
	state.ActiveRoute = "legacy"
	state.PostRollbackKept = kept
	if err := savePilotState(statePath, &state); err != nil {
		return nil, nil, err
	}
	return restored, &state, nil
}

func savePilotState(path string, st *PilotMigrationState) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

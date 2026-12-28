package migration

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Receipt records the completed v2.8.x -> 3.0 transactional migration along with reconciliation
// counts and the read-only legacy backup path (Guardrail #5).
type Receipt struct {
	FromSchema       string            `json:"fromSchema"`
	ToSchema         string            `json:"toSchema"`
	MigratedAt       string            `json:"migratedAt"`
	LegacyBackupDir  string            `json:"legacyBackupDir"`
	FileChecksums    map[string]string `json:"fileChecksums"`
	ReconciledCounts map[string]int    `json:"reconciledCounts"`
}

// TxPlan describes a transactional migration step from legacy files in dataDir into v3 layout.
type TxPlan struct {
	DataDir      string
	FromSchema   string
	ToSchema     string
	LegacyFiles  []string // filenames relative to DataDir to retain read-only in legacy backup
	// Execute performs the migration into stagingDir and returns expected reconciled counts
	// (e.g. {"tasks": 42, "accounts": 5}).
	Execute func(dataDir, stagingDir string) (map[string]int, error)
	// Verify checks the migrated output in stagingDir against the legacy source and returns an
	// error if reconciliation fails (triggering automatic rollback).
	Verify func(dataDir, stagingDir string, counts map[string]int) error
}

// RunTransactional executes a v2.8.x -> 3.0 migration with:
//  1. Read-only archival backup of legacy files (NEVER deleted automatically),
//  2. Isolated staging directory execution,
//  3. Post-migration reconciliation verification,
//  4. Atomic commit or full rollback on any error/mismatch.
func RunTransactional(plan TxPlan) (*Receipt, error) {
	if plan.DataDir == "" || plan.Execute == nil {
		return nil, errors.New("migration: DataDir and Execute are required")
	}
	receiptPath := filepath.Join(plan.DataDir, "migration_v3_receipt.json")
	if raw, err := os.ReadFile(receiptPath); err == nil && len(raw) > 0 {
		var existing Receipt
		if json.Unmarshal(raw, &existing) == nil && existing.ToSchema == plan.ToSchema {
			return &existing, nil
		}
	}

	now := time.Now().UTC()
	ts := fmt.Sprintf("%s_%d", now.Format("20060102_150405"), now.UnixNano())
	backupDir := filepath.Join(plan.DataDir, "legacy_backup_"+plan.FromSchema+"_"+ts)
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return nil, fmt.Errorf("migration: create legacy backup dir: %w", err)
	}

	checksums := map[string]string{}
	for _, rel := range plan.LegacyFiles {
		src := filepath.Join(plan.DataDir, rel)
		raw, err := os.ReadFile(src)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("migration: read legacy file %q: %w", rel, err)
		}
		sum := sha256.Sum256(raw)
		checksums[rel] = hex.EncodeToString(sum[:])
		dst := filepath.Join(backupDir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dst, raw, 0o444); err != nil {
			return nil, fmt.Errorf("migration: write read-only backup %q: %w", rel, err)
		}
	}

	stagingDir := filepath.Join(plan.DataDir, ".migration_staging_"+ts)
	_ = os.RemoveAll(stagingDir)
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	counts, err := plan.Execute(plan.DataDir, stagingDir)
	if err != nil {
		return nil, fmt.Errorf("migration: execute failed (legacy preserved in %s): %w", backupDir, err)
	}
	if plan.Verify != nil {
		if err := plan.Verify(plan.DataDir, stagingDir, counts); err != nil {
			return nil, fmt.Errorf("migration: reconciliation failed (rolled back, legacy preserved in %s): %w", backupDir, err)
		}
	}

	// Commit staged files atomically; on any mid-commit write error, restore modified targets from backupDir.
	var committed []string
	err = filepath.Walk(stagingDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(stagingDir, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		target := filepath.Join(plan.DataDir, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		tmp := target + ".migtmp"
		if err := os.WriteFile(tmp, raw, 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmp, target); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		committed = append(committed, rel)
		return nil
	})
	if err != nil {
		// Rollback any already-committed files using legacy backup
		for _, rel := range committed {
			target := filepath.Join(plan.DataDir, rel)
			backup := filepath.Join(backupDir, rel)
			if raw, rerr := os.ReadFile(backup); rerr == nil {
				_ = os.WriteFile(target, raw, 0o644)
			} else {
				_ = os.Remove(target)
			}
		}
		return nil, fmt.Errorf("migration: commit failed and rolled back: %w", err)
	}

	receipt := &Receipt{
		FromSchema:       plan.FromSchema,
		ToSchema:         plan.ToSchema,
		MigratedAt:       time.Now().UTC().Format(time.RFC3339),
		LegacyBackupDir:  backupDir,
		FileChecksums:    checksums,
		ReconciledCounts: counts,
	}
	rawReceipt, _ := json.MarshalIndent(receipt, "", "  ")
	_ = os.WriteFile(receiptPath, rawReceipt, 0o644)
	return receipt, nil
}

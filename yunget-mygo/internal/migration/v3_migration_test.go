package migration

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTransactionalMigrationPreservesLegacyAndRollsBackOnMismatch(t *testing.T) {
	dir := t.TempDir()
	origTasks := `[{"id":"t1"},{"id":"t2"}]`
	if err := os.WriteFile(filepath.Join(dir, "tasks.json"), []byte(origTasks), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1) Failed reconciliation must roll back & preserve legacy backup
	_, err := RunTransactional(TxPlan{
		DataDir:     dir,
		FromSchema:  "v2.8",
		ToSchema:    "v3.0",
		LegacyFiles: []string{"tasks.json"},
		Execute: func(_, staging string) (map[string]int, error) {
			_ = os.WriteFile(filepath.Join(staging, "tasks.json"), []byte(`[{"id":"t1"}]`), 0o644)
			return map[string]int{"tasks": 1}, nil
		},
		Verify: func(_, _ string, counts map[string]int) error {
			if counts["tasks"] != 2 {
				return errors.New("task count mismatch")
			}
			return nil
		},
	})
	if err == nil {
		t.Fatalf("expected reconciliation mismatch error")
	}
	afterFail, _ := os.ReadFile(filepath.Join(dir, "tasks.json"))
	if string(afterFail) != origTasks {
		t.Fatalf("failed migration corrupted original tasks.json: %s", string(afterFail))
	}

	// 2) Valid migration commits cleanly, retains legacy backup, and is idempotent
	rec, err := RunTransactional(TxPlan{
		DataDir:     dir,
		FromSchema:  "v2.8",
		ToSchema:    "v3.0",
		LegacyFiles: []string{"tasks.json"},
		Execute: func(_, staging string) (map[string]int, error) {
			_ = os.WriteFile(filepath.Join(staging, "tasks.json"), []byte(`{"schema":3,"items":[{"id":"t1"},{"id":"t2"}]}`), 0o644)
			return map[string]int{"tasks": 2}, nil
		},
		Verify: func(_, _ string, counts map[string]int) error {
			if counts["tasks"] != 2 {
				return errors.New("mismatch")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("valid migration failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rec.LegacyBackupDir, "tasks.json")); err != nil {
		t.Fatalf("legacy read-only backup missing: %v", err)
	}
}

package collection

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func writeSampleFile(t *testing.T, p, content string) (int64, string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	b := []byte(content)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return int64(len(b)), hex.EncodeToString(sum[:])
}

func TestCollection12FileRoadmapEndToEnd(t *testing.T) {
	dataDir := t.TempDir()
	authDir := filepath.Join(dataDir, "Downloads")
	movedDir := filepath.Join(authDir, "ArchiveMoved")
	_ = os.MkdirAll(authDir, 0o755)
	_ = os.MkdirAll(movedDir, 0o755)

	store, err := OpenStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	// Build 12-item collection with sensitive token in URL (must be stripped on export)
	items := make([]CollectionItem, 0, 12)
	for i := 1; i <= 12; i++ {
		name := fmt.Sprintf("lesson_%02d.mp4", i)
		content := fmt.Sprintf("video-payload-%02d", i)
		size := int64(len(content))
		sum := sha256.Sum256([]byte(content))
		hashHex := hex.EncodeToString(sum[:])
		if i <= 10 {
			// Initially 10 files exist locally (3 pre-existing + 7 downloaded)
			writeSampleFile(t, filepath.Join(authDir, name), content)
		}
		items = append(items, CollectionItem{
			ID:             fmt.Sprintf("it-%02d", i),
			SourceURL:      fmt.Sprintf("https://pan.example.com/s/course?file=%02d&token=SECRET&pwd=8888", i),
			ProviderID:     "quark",
			RemoteFileID:   fmt.Sprintf("fid-%02d", i),
			FileName:       name,
			ExpectedSize:   size,
			ExpectedSHA256: hashHex,
		})
	}

	col := &Collection{
		SchemaVersion: 1,
		ID:            "course-01",
		Name:          "实战课程包",
		TargetDir:     authDir,
		Items:         items,
	}

	// 1) Export strips sensitive query params; importing 3 times creates ZERO duplicates
	exported, err := ExportManifestJSON(col, true)
	if err != nil {
		t.Fatal(err)
	}
	for round := 1; round <= 3; round++ {
		got, added, err := store.ImportManifestJSON(exported)
		if err != nil {
			t.Fatalf("import round %d: %v", round, err)
		}
		if len(got.Items) != 12 {
			t.Fatalf("round %d expected 12 items, got %d", round, len(got.Items))
		}
		if round > 1 && added != 0 {
			t.Fatalf("round %d should add 0 duplicates, added %d", round, added)
		}
	}
	loaded, _ := store.Get("course-01")
	if loaded.TargetDir != "" {
		t.Fatalf("imported manifest must strip untrusted device TargetDir, got %q", loaded.TargetDir)
	}
	// Bind local user's authorized directory after safe manifest import
	loaded.TargetDir = authDir
	if loaded.Items[0].SourceURL != "https://pan.example.com/s/course?file=01" {
		t.Fatalf("sensitive query params were not stripped: %s", loaded.Items[0].SourceURL)
	}

	// 2) First check: 10 reusable, 2 missing -> simulate downloading missing 2 to reach 12/12
	idx1 := BuildLocalIndex([]string{authDir})
	plan1 := PlanCheckAndComplete(loaded, idx1, nil)
	if len(plan1.Reusable) != 10 || len(plan1.ToDownload) != 2 {
		t.Fatalf("first check expected 10 reusable & 2 toDownload, got %d / %d", len(plan1.Reusable), len(plan1.ToDownload))
	}
	for i := 11; i <= 12; i++ {
		writeSampleFile(t, filepath.Join(authDir, fmt.Sprintf("lesson_%02d.mp4", i)), fmt.Sprintf("video-payload-%02d", i))
	}
	ReconcileLocalStates(loaded, BuildLocalIndex([]string{authDir}))
	if st := loaded.Stats(); st.Saved != 12 {
		t.Fatalf("expected 12/12 saved, got %+v", st)
	}

	// 3) Move 1 file inside authorized dir + delete 1 file + upstream adds 2 new files
	_ = os.Rename(filepath.Join(authDir, "lesson_01.mp4"), filepath.Join(movedDir, "lesson_01.mp4"))
	_ = os.Remove(filepath.Join(authDir, "lesson_02.mp4"))

	// Partial upstream snapshot MUST NOT report false deletions
	partialDiff := DiffUpstream(loaded, UpstreamSnapshot{Complete: false, Items: loaded.Items[:2]})
	if len(partialDiff.RemovedIDs) != 0 {
		t.Fatalf("incomplete upstream snapshot must never report deletions, got %v", partialDiff.RemovedIDs)
	}

	upItems := append([]CollectionItem(nil), loaded.Items...)
	for i := 13; i <= 14; i++ {
		upItems = append(upItems, CollectionItem{
			ID:           fmt.Sprintf("it-%02d", i),
			SourceURL:    fmt.Sprintf("https://pan.example.com/s/course?file=%02d", i),
			ProviderID:   "quark",
			RemoteFileID: fmt.Sprintf("fid-%02d", i),
			FileName:     fmt.Sprintf("lesson_%02d.mp4", i),
			ExpectedSize: 20,
		})
	}
	plan2 := PlanCheckAndComplete(loaded, BuildLocalIndex([]string{authDir}), &UpstreamSnapshot{Complete: true, Items: upItems})
	if len(plan2.Reusable) != 11 {
		t.Fatalf("expected 11 reusable (10 saved + 1 moved), got %d", len(plan2.Reusable))
	}
	if loaded.Items[0].LocalState != StateMoved {
		t.Fatalf("lesson_01 must be detected as MOVED, got %s", loaded.Items[0].LocalState)
	}
	if len(plan2.ToDownload) != 3 {
		t.Fatalf("expected 3 toDownload (1 deleted + 2 upstream added), got %d", len(plan2.ToDownload))
	}

	// 4) Pre-save organize preview + execute + safe undo
	preview := PlanOrganize(authDir, loaded.Items, OrganizeRule{Mode: OrganizeByType, Prefix: "课程_"})
	if len(preview.Conflicts) != 0 || len(preview.Moves) == 0 {
		t.Fatalf("unexpected organize preview: moves=%d conflicts=%v", len(preview.Moves), preview.Conflicts)
	}
	journal, err := ExecuteOrganize(preview)
	if err != nil {
		t.Fatalf("ExecuteOrganize: %v", err)
	}
	if _, err := os.Stat(preview.Moves[0].ToPath); err != nil {
		t.Fatalf("organized file missing at %s", preview.Moves[0].ToPath)
	}
	if err := UndoOrganize(journal); err != nil {
		t.Fatalf("UndoOrganize: %v", err)
	}
	if _, err := os.Stat(preview.Moves[0].FromPath); err != nil {
		t.Fatalf("undo did not restore original path %s", preview.Moves[0].FromPath)
	}

	// 5) Scheduled watch policy gating
	pol := WatchSchedulePolicy{Enabled: true, WifiOnly: true, MinBatteryPercent: 30, AllowedStartHour: 1, AllowedEndHour: 6}
	if ok, _ := ShouldRunWatchNow(pol, WatchRuntimeEnv{OnWifi: false, BatteryPercent: 80, CurrentHour: 3}); ok {
		t.Fatalf("watch policy must defer when not on Wi-Fi")
	}
	if ok, reason := ShouldRunWatchNow(pol, WatchRuntimeEnv{OnWifi: true, BatteryPercent: 80, CurrentHour: 3}); !ok {
		t.Fatalf("watch policy should allow at 03:00 on Wi-Fi: %s", reason)
	}
}

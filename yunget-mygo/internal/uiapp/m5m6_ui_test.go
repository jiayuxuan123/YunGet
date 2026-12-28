package uiapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/collection"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/search"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/tour"
)

func TestM5M6CollectionsSearchTourAndPairingWiring(t *testing.T) {
	a := newTestApp(t)
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.DownloadDir = t.TempDir()
	})
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	if a.collections == nil || a.pairingMgr == nil || a.tourCtrl == nil {
		t.Fatalf("expected collections, pairingMgr, and tourCtrl initialized on App")
	}

	// Never show cold-start blocking tour
	if _, _, _, _, ok := a.tourCtrl.Current(); ok {
		t.Fatalf("expected no active tour on cold start")
	}

	// --- M5: Collections create / check-and-complete / organize / undo / export ---
	targetDir := filepath.Join(t.TempDir(), "course-dir")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatalf("mkdir targetDir: %v", err)
	}
	savedFile := filepath.Join(targetDir, "lesson1.mp4")
	savedContent := []byte("lesson-1-video-bytes")
	if err := os.WriteFile(savedFile, savedContent, 0o644); err != nil {
		t.Fatalf("write savedFile: %v", err)
	}
	dupFile := filepath.Join(targetDir, "lesson1-copy.mp4")
	if err := os.WriteFile(dupFile, savedContent, 0o644); err != nil {
		t.Fatalf("write dupFile: %v", err)
	}

	a.mu.Lock()
	col, err := a.createCollectionFromTemplateLocked("course", "Go 课程", targetDir)
	if err != nil {
		a.mu.Unlock()
		t.Fatalf("createCollectionFromTemplateLocked: %v", err)
	}
	col.Items = []collection.CollectionItem{
		{
			ID:           "it1",
			FileName:     "lesson1.mp4",
			SourceURL:    "https://example.com/lesson1.mp4?token=secret123",
			ExpectedSize: int64(len(savedContent)),
			LocalPath:    savedFile,
			LocalState:   collection.StateUnknown,
		},
		{
			ID:           "it2",
			FileName:     "lesson2.pdf",
			SourceURL:    "https://example.com/lesson2.pdf?pwd=abcd",
			ExpectedSize: 512,
			LocalState:   collection.StateUnknown,
		},
	}
	if err := a.collections.Upsert(col); err != nil {
		a.mu.Unlock()
		t.Fatalf("collections.Upsert: %v", err)
	}

	plan, err := a.runCollectionCheckLocked(col.ID)
	if err != nil {
		a.mu.Unlock()
		t.Fatalf("runCollectionCheckLocked: %v", err)
	}
	if len(plan.Reusable) != 1 || len(plan.ToDownload) != 1 {
		a.mu.Unlock()
		t.Fatalf("expected 1 reusable & 1 toDownload, got reusable=%d toDownload=%d confirm=%d",
			len(plan.Reusable), len(plan.ToDownload), len(plan.NeedsConfirmation))
	}

	exported, err := a.exportCollectionManifestBytesLocked(col.ID)
	if err != nil {
		a.mu.Unlock()
		t.Fatalf("exportCollectionManifestBytesLocked: %v", err)
	}
	if strings.Contains(string(exported), "secret123") || strings.Contains(string(exported), "pwd=abcd") {
		a.mu.Unlock()
		t.Fatalf("expected exported manifest to strip sensitive params, got: %s", string(exported))
	}

	// Organize preview -> execute -> undo roundtrip
	a.colOrganizeMode = collection.OrganizeByType
	a.colOrganizePrefix = "01_"
	preview, err := a.previewCollectionOrganizeLocked(col.ID)
	if err != nil {
		a.mu.Unlock()
		t.Fatalf("previewCollectionOrganizeLocked: %v", err)
	}
	if len(preview.Moves) != 1 || len(preview.Conflicts) != 0 {
		a.mu.Unlock()
		t.Fatalf("expected 1 conflict-free move, got moves=%d conflicts=%d", len(preview.Moves), len(preview.Conflicts))
	}
	expectedDst := preview.Moves[0].ToPath
	if err := a.executeCollectionOrganizeLocked(col.ID); err != nil {
		a.mu.Unlock()
		t.Fatalf("executeCollectionOrganizeLocked: %v", err)
	}
	if _, err := os.Stat(expectedDst); err != nil {
		a.mu.Unlock()
		t.Fatalf("expected organized file at %s: %v", expectedDst, err)
	}
	if err := a.undoCollectionOrganizeLocked(col.ID); err != nil {
		a.mu.Unlock()
		t.Fatalf("undoCollectionOrganizeLocked: %v", err)
	}
	if _, err := os.Stat(savedFile); err != nil {
		a.mu.Unlock()
		t.Fatalf("expected undone file restored at %s: %v", savedFile, err)
	}

	dups := a.findCollectionDuplicatesLocked(col.ID)
	if len(dups) != 1 || len(dups[0]) != 2 {
		a.mu.Unlock()
		t.Fatalf("expected 1 duplicate group of 2 files, got %+v", dups)
	}
	a.mu.Unlock()

	// Render TabCollections on desktop width
	desktop := ui.NewTester(a.view, 1180, 780)
	a.mu.Lock()
	a.currentTab = TabCollections
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	// --- M6: Settings search jump + highlight ---
	hits := search.Search("引擎", nil)
	if len(hits) == 0 {
		t.Fatalf("expected settings search hits for 引擎")
	}
	a.mu.Lock()
	a.jumpToSearchHitLocked(hits[0])
	if a.currentTab != TabSettings || a.desktopSettingsFilter != "下载与引擎" {
		a.mu.Unlock()
		t.Fatalf("expected jump to TabSettings/下载与引擎, got tab=%d filter=%q", a.currentTab, a.desktopSettingsFilter)
	}
	if !a.isSettingHighlighted(hits[0].Entry.TargetKey) {
		a.mu.Unlock()
		t.Fatalf("expected target key %q to be highlighted", hits[0].Entry.TargetKey)
	}
	a.highlightUntil = time.Now().Add(-time.Second)
	if a.isSettingHighlighted(hits[0].Entry.TargetKey) {
		a.mu.Unlock()
		t.Fatalf("expected expired highlight to be false")
	}
	a.settingsSearchQuery = "配对"
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	// --- M6: Tour start / next / skip cross-route navigation ---
	a.mu.Lock()
	if !a.startTourLocked("tour_v3_collections") {
		a.mu.Unlock()
		t.Fatalf("expected tour_v3_collections to start")
	}
	if a.currentTab != TabResolve {
		a.mu.Unlock()
		t.Fatalf("expected step 1 to navigate to TabResolve, got %d", a.currentTab)
	}
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	if !a.advanceTourLocked() {
		a.mu.Unlock()
		t.Fatalf("expected step 2 to be active")
	}
	if a.currentTab != TabCollections {
		a.mu.Unlock()
		t.Fatalf("expected step 2 to navigate to TabCollections, got %d", a.currentTab)
	}
	a.skipTourLocked()
	if !a.tourCtrl.IsCompleted("tour_v3_collections") {
		a.mu.Unlock()
		t.Fatalf("expected tour_v3_collections marked completed after skip")
	}
	if _, _, _, _, ok := a.tourCtrl.Current(); ok {
		a.mu.Unlock()
		t.Fatalf("expected no active tour after skip")
	}
	if len(tour.BuiltinTours()) == 0 {
		a.mu.Unlock()
		t.Fatalf("expected built-in tours")
	}
	a.mu.Unlock()

	// --- M6: Device pairing challenge generation, receipts & revocation ---
	a.mu.Lock()
	ch := a.generatePairingChallengeLocked()
	if len(ch.Code) != 6 {
		a.mu.Unlock()
		t.Fatalf("expected 6-digit pairing code, got %q", ch.Code)
	}
	dev, err := a.pairingMgr.CompletePair(ch.Code, "phone-1", "测试手机")
	if err != nil {
		a.mu.Unlock()
		t.Fatalf("CompletePair: %v", err)
	}
	a.pairingMgr.RegisterDelivery("del-1", dev.ID, "测试推送文件.zip", "test.zip")
	a.pairingMgr.UpdateReceipt("del-1", "completed", 100, 1024, "", "")
	if len(a.pairingMgr.ListDevices()) != 1 {
		a.mu.Unlock()
		t.Fatalf("expected 1 paired device")
	}
	a.currentTab = TabSettings
	a.desktopSettingsFilter = "网络与扩展"
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	if err := a.revokePairedDeviceLocked(dev.ID); err != nil {
		a.mu.Unlock()
		t.Fatalf("revokePairedDeviceLocked: %v", err)
	}
	if len(a.pairingMgr.ListDevices()) != 0 {
		a.mu.Unlock()
		t.Fatalf("expected 0 paired devices after revoke")
	}
	a.desktopSettingsFilter = "关于云取"
	a.mu.Unlock()
	desktop.ClickAt(2, 2)
}

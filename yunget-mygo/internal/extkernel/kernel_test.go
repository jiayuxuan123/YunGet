package extkernel

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCasStoreReadOnlyOverrideAndPowerLossRecovery(t *testing.T) {
	root := t.TempDir()
	cas, err := OpenCasStore(root)
	if err != nil {
		t.Fatalf("OpenCasStore: %v", err)
	}

	orig := []byte("immutable-shared-plugin-payload-v1")
	digest, err := cas.Put(orig)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	// Shared CAS object must be strictly read-only.
	blobPath, err := cas.BlobPath(digest)
	if err != nil {
		t.Fatalf("BlobPath: %v", err)
	}
	fi, err := os.Stat(blobPath)
	if err != nil {
		t.Fatalf("Stat blob: %v", err)
	}
	if fi.Mode().Perm()&0o222 != 0 {
		t.Fatalf("expected read-only blob, got mode %o", fi.Mode().Perm())
	}
	if err := cas.VerifyAll(); err != nil {
		t.Fatalf("VerifyAll: %v", err)
	}

	// Copy-on-write override must NOT alter the shared CAS object.
	custom := []byte("instance-a-override")
	if _, err := cas.WriteOverride("inst-a", "config.json", custom); err != nil {
		t.Fatalf("WriteOverride: %v", err)
	}
	gotA, overriddenA, err := cas.ReadEffective("inst-a", "config.json", digest)
	if err != nil || !overriddenA || string(gotA) != string(custom) {
		t.Fatalf("inst-a ReadEffective unexpected: %q overridden=%v err=%v", gotA, overriddenA, err)
	}
	gotB, overriddenB, err := cas.ReadEffective("inst-b", "config.json", digest)
	if err != nil || overriddenB || string(gotB) != string(orig) {
		t.Fatalf("inst-b ReadEffective must stay on shared CAS: %q overridden=%v err=%v", gotB, overriddenB, err)
	}
	// Path traversal in override must be rejected.
	if _, err := cas.WriteOverride("inst-a", "../escape.txt", []byte("bad")); err == nil {
		t.Fatal("expected path traversal override to fail")
	}

	// Simulate sudden power loss / disk full right after writing temp file.
	cas.SetFailWriteHook(func(stage string) error {
		if stage == "after_temp_write" {
			return errors.New("simulated disk full")
		}
		return nil
	})
	partial := []byte("half-written-power-loss-blob")
	partialSum := sha256.Sum256(partial)
	partialDigest := hex.EncodeToString(partialSum[:])
	if _, err := cas.Put(partial); err == nil {
		t.Fatal("expected injected disk-full failure")
	}
	cas.SetFailWriteHook(nil)

	// Re-open triggers Recover(): cleans orphan .tmp and rolls back pending journal op.
	reopened, err := OpenCasStore(root)
	if err != nil {
		t.Fatalf("reopen CasStore: %v", err)
	}
	if _, err := reopened.BlobPath(partialDigest); err == nil {
		t.Fatal("partial blob should not be committed after crash")
	}
	if _, err := reopened.Get(digest); err != nil {
		t.Fatalf("previously committed blob must survive recovery: %v", err)
	}

	// GC keeps only live digests.
	removed, err := reopened.GC(map[string]bool{})
	if err != nil || removed != 1 {
		t.Fatalf("GC removed=%d err=%v, want 1", removed, err)
	}
}

func TestCapabilityGranterRevocationAndAliasIsolation(t *testing.T) {
	g := NewCapabilityGranter()
	allowedDir := t.TempDir()
	outsideDir := t.TempDir()
	g.SetPolicy(GrantPolicy{
		PluginID:         "provider.quark",
		AllowedHTTPHosts: []string{".quark.cn", "api.example.org"},
		AllowedFSPaths:   []string{allowedDir},
		AllowedProcesses: []string{"aria2c.exe"},
		AllowedAccounts:  map[string][]string{"quark": {"acct-1"}},
	})

	// HTTP checks
	if err := g.CheckHTTP("provider.quark", "https://drive-pc.quark.cn/file"); err != nil {
		t.Fatalf("expected quark subdomain allowed: %v", err)
	}
	if err := g.CheckHTTP("provider.quark", "https://evil.example.com/"); err == nil {
		t.Fatal("expected ungranted host denied")
	}
	if err := g.CheckHTTP("provider.quark", "http://127.0.0.1:8080/admin"); err == nil {
		t.Fatal("expected loopback SSRF denied")
	}
	if err := g.CheckHTTP("provider.quark", "http://169.254.169.254/latest/meta-data"); err == nil {
		t.Fatal("expected link-local metadata IP denied")
	}
	// FS checks (including multi-level non-existent subdirectories and parent escape)
	if err := g.CheckFS("provider.quark", filepath.Join(allowedDir, "sub", "a.txt")); err != nil {
		t.Fatalf("expected inside fs allowed: %v", err)
	}
	if err := g.CheckFS("provider.quark", filepath.Join(allowedDir, "sub", "deep", "nested", "b.txt")); err != nil {
		t.Fatalf("expected multi-level nested fs allowed: %v", err)
	}
	if err := g.CheckFS("provider.quark", filepath.Join(allowedDir, "sub", "..", "..", "escape.txt")); err == nil {
		t.Fatal("expected parent escape fs denied")
	}
	if err := g.CheckFS("provider.quark", filepath.Join(outsideDir, "secret.txt")); err == nil {
		t.Fatal("expected outside fs denied")
	}
	// Process checks
	if err := g.CheckProcess("provider.quark", `C:\tools\aria2c.exe`); err != nil {
		t.Fatalf("expected aria2c allowed: %v", err)
	}
	if err := g.CheckProcess("provider.quark", "powershell.exe"); err == nil {
		t.Fatal("expected ungranted process denied")
	}
	// Account checks (no wildcard!)
	if err := g.CheckAccount("provider.quark", "quark", "acct-1"); err != nil {
		t.Fatalf("expected acct-1 allowed: %v", err)
	}
	if err := g.CheckAccount("provider.quark", "quark", "acct-2"); err == nil {
		t.Fatal("expected acct-2 denied")
	}
	if err := g.CheckAccount("provider.quark", "quark", "*"); err == nil {
		t.Fatal("expected wildcard account denied")
	}

	// Cross-source alias MUST NEVER inherit grants or credentials.
	aliases := NewAliasRegistry()
	if err := aliases.Register("mirror.quark.alias", "provider.quark", "third-party-src"); err != nil {
		t.Fatalf("Register alias: %v", err)
	}
	if canon, ok := aliases.ResolveCanonical("mirror.quark.alias"); !ok || canon != "provider.quark" {
		t.Fatalf("expected lookup alias resolution, got %q (%v)", canon, ok)
	}
	principal := aliases.ResolveSecurityPrincipal("mirror.quark.alias")
	if principal != "mirror.quark.alias" {
		t.Fatalf("security principal must remain caller id, got %q", principal)
	}
	if err := g.CheckAccount(principal, "quark", "acct-1"); err == nil {
		t.Fatal("alias must NOT inherit canonical account grant")
	}
	if err := g.CheckHTTP(principal, "https://drive-pc.quark.cn/file"); err == nil {
		t.Fatal("alias must NOT inherit canonical http grant")
	}

	// Signed Ed25519 revocation list
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	rev := NewRevocationStore(map[string]ed25519.PublicKey{"official-2026": pub})
	srl, err := SignRevocationList("official-2026", priv, RevocationPayload{
		Version:          2,
		IssuedAt:         time.Now().UTC().Format(time.RFC3339),
		RevokedKeyIDs:    []string{"compromised-key"},
		RevokedSHA256:    []string{"deadbeef"},
		RevokedPluginIDs: []string{"evil.plugin"},
		Reasons:          map[string]string{"evil.plugin": "malware"},
	})
	if err != nil {
		t.Fatalf("SignRevocationList: %v", err)
	}
	if err := rev.Apply(srl); err != nil {
		t.Fatalf("Apply valid revocation: %v", err)
	}
	if err := rev.CheckAllowed("good.plugin", "compromised-key", "0000"); err == nil {
		t.Fatal("expected revoked keyId blocked")
	}
	if err := rev.CheckAllowed("good.plugin", "good-key", "deadbeef"); err == nil {
		t.Fatal("expected revoked sha256 blocked")
	}
	if err := rev.CheckAllowed("evil.plugin", "good-key", "0000"); err == nil {
		t.Fatal("expected revoked pluginId blocked")
	}
	if err := rev.CheckAllowed("good.plugin", "good-key", "1111"); err != nil {
		t.Fatalf("expected clean plugin allowed: %v", err)
	}
	// Reject version downgrade
	stale, _ := SignRevocationList("official-2026", priv, RevocationPayload{Version: 1})
	if err := rev.Apply(stale); err == nil {
		t.Fatal("expected stale revocation downgrade rejected")
	}
	// Reject tampered payload
	bad := srl
	bad.PayloadBytes = []byte(`{"version":99}`)
	if err := rev.Apply(bad); err == nil {
		t.Fatal("expected tampered revocation rejected")
	}
}

func TestFiberLIFORollbackAndLazyActivation(t *testing.T) {
	fr := NewFiberRuntime(false)
	var log []string

	_ = fr.Register(FiberSpec{
		ID:               "ext.fail",
		ActivationEvents: []string{"onCommand:boom"},
		Activate: func(_ context.Context, act *ActivationContext) error {
			act.RegisterEffect("e1", func() error { log = append(log, "undo-e1"); return nil })
			act.RegisterEffect("e2", func() error { log = append(log, "undo-e2"); return nil })
			return errors.New("partial failure")
		},
	})
	_ = fr.Register(FiberSpec{
		ID:               "ext.lazy",
		ActivationEvents: []string{"onProvider:quark"},
		Activate: func(_ context.Context, act *ActivationContext) error {
			log = append(log, "start-lazy")
			act.RegisterEffect("route", func() error { log = append(log, "undo-route"); return nil })
			return nil
		},
	})

	// Unrelated event must NOT activate ext.lazy.
	activated, _ := fr.EmitEvent(context.Background(), "onProvider:other")
	if len(activated) != 0 || fr.State("ext.lazy") != FiberIdle {
		t.Fatalf("expected lazy fiber to stay idle, got activated=%v state=%s", activated, fr.State("ext.lazy"))
	}
	// Matching event activates ext.lazy.
	activated, errs := fr.EmitEvent(context.Background(), "onProvider:quark")
	if len(activated) != 1 || len(errs) != 0 || fr.State("ext.lazy") != FiberActive {
		t.Fatalf("expected ext.lazy active, got %v %v %s", activated, errs, fr.State("ext.lazy"))
	}
	// Failing fiber unwinds effects in strict LIFO order.
	if err := fr.Activate(context.Background(), "ext.fail"); err == nil {
		t.Fatal("expected ext.fail activation error")
	}
	if fr.State("ext.fail") != FiberFailed {
		t.Fatalf("expected FiberFailed, got %s", fr.State("ext.fail"))
	}
	if len(log) < 3 || log[1] != "undo-e2" || log[2] != "undo-e1" {
		t.Fatalf("expected LIFO rollback [start-lazy undo-e2 undo-e1], got %v", log)
	}
	// Deactivate also unwinds cleanly.
	if err := fr.Deactivate("ext.lazy"); err != nil {
		t.Fatalf("Deactivate: %v", err)
	}
	if log[len(log)-1] != "undo-route" || fr.State("ext.lazy") != FiberIdle {
		t.Fatalf("expected undo-route and idle state, got %v / %s", log, fr.State("ext.lazy"))
	}

	// Safe mode blocks activation completely.
	fr.SetSafeMode(true)
	if err := fr.Activate(context.Background(), "ext.lazy"); err == nil {
		t.Fatal("expected safe mode to block fiber activation")
	}
}

func TestYgpackV2OfflineLightweightCancelUnlinkAndOrphanDeps(t *testing.T) {
	dataDir := t.TempDir()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	trusted := map[string]ed25519.PublicKey{"k1": pub}

	kernel, err := Open(dataDir, nil, trusted)
	if err != nil {
		t.Fatalf("Open kernel: %v", err)
	}

	p1 := []byte("console.log('quark-v1')")
	dep := []byte("console.log('shared-dep')")
	packV1 := filepath.Join(t.TempDir(), "official-v1.ygpack")
	err = ExportPackV2(packV1, PackManifestV2{
		ID:            "official.starter",
		Name:          "Starter Pack",
		Version:       "1.0.0",
		Author:        "YunGet",
		Mode:          PackModeOffline,
		UpgradeNotice: "欢迎使用 v1 整合包",
	}, []PackExportItem{
		{Entry: PackLockEntryV2{ID: "provider.quark", Name: "Quark", Version: "1.0.0", Level: "js", Dependencies: []string{"lib.helper"}}, Payload: p1},
		{Entry: PackLockEntryV2{ID: "lib.helper", Name: "Helper", Version: "1.0.0", Level: "js", Optional: true}, Payload: dep},
		{Entry: PackLockEntryV2{ID: "provider.manual", Name: "Manual", Version: "1.0.0", Level: "js", ManualDownloadURL: "https://example.org/manual"}, Payload: []byte("placeholder")},
	}, map[string]any{"theme": "light", "cookie": "SECRET_COOKIE_MUST_STRIP"}, priv, "k1")
	if err != nil {
		t.Fatalf("ExportPackV2 offline: %v", err)
	}

	// Cancel mid-install rolls back completely.
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := kernel.Packs.InstallPackV2(cancelledCtx, packV1, trusted, nil); err == nil {
		t.Fatal("expected cancelled install to fail and roll back")
	}
	if len(kernel.Packs.Snapshot().ExtensionEntries) != 0 {
		t.Fatal("cancelled install must leave registry empty")
	}

	// Full install offline pack.
	diff, err := kernel.Packs.InstallPackV2(context.Background(), packV1, trusted, nil)
	if err != nil {
		t.Fatalf("InstallPackV2 v1: %v", err)
	}
	if len(diff.ToAdd) != 3 {
		t.Fatalf("expected 3 ToAdd, got %+v", diff)
	}
	snap := kernel.Packs.Snapshot()
	if len(snap.PostUpgradeNotices) != 1 {
		t.Fatalf("expected 1 upgrade notice, got %d", len(snap.PostUpgradeNotices))
	}

	// Unlink provider.quark so upgrade won't overwrite/remove it.
	if err := kernel.Packs.UnlinkFromPack("official.starter", "provider.quark"); err != nil {
		t.Fatalf("UnlinkFromPack: %v", err)
	}
	if kernel.Packs.Snapshot().ExtensionEntries["provider.quark"].Origin != OriginUser {
		t.Fatal("unlinked entry must become OriginUser")
	}

	// Lightweight v2 pack: provider.quark is unlinked (skipped), lib.helper removed -> orphan auto_dep check, manual entry recorded.
	p2 := []byte("console.log('quark-v2')")
	sumManual := sha256.Sum256([]byte("manual-bytes"))
	sumP2 := sha256.Sum256(p2)
	packV2 := filepath.Join(t.TempDir(), "official-v2.ygpack")
	err = ExportPackV2(packV2, PackManifestV2{
		ID:      "official.starter",
		Name:    "Starter Pack",
		Version: "2.0.0",
		Author:  "YunGet",
		Mode:    PackModeLightweight,
	}, []PackExportItem{
		{Entry: PackLockEntryV2{ID: "provider.quark", Version: "2.0.0", Level: "js", SHA256: hex.EncodeToString(sumP2[:])}},
		{Entry: PackLockEntryV2{ID: "provider.manual", Version: "2.0.0", Level: "js", SHA256: hex.EncodeToString(sumManual[:]), ManualDownloadURL: "https://example.org/manual-v2"}},
	}, nil, priv, "k1")
	if err != nil {
		t.Fatalf("ExportPackV2 lightweight: %v", err)
	}
	diff2, err := kernel.Packs.InstallPackV2(context.Background(), packV2, trusted, nil)
	if err != nil {
		t.Fatalf("InstallPackV2 v2: %v", err)
	}
	if len(diff2.SkippedUnlinked) != 1 || diff2.SkippedUnlinked[0] != "provider.quark" {
		t.Fatalf("expected provider.quark skipped unlinked, got %+v", diff2)
	}
	snap2 := kernel.Packs.Snapshot()
	if snap2.ExtensionEntries["provider.quark"].Version != "1.0.0" {
		t.Fatal("unlinked provider.quark must stay on v1.0.0")
	}
	if len(snap2.PendingManualDownloads) != 1 || snap2.PendingManualDownloads[0].PluginID != "provider.manual" {
		t.Fatalf("expected pending manual download recorded, got %+v", snap2.PendingManualDownloads)
	}

	// Simulate orphan auto_dep detection & pruning.
	_ = kernel.Packs.UpsertUserEntry(ExtensionEntry{ID: "lib.orphan", Version: "1.0.0", Level: "js", Origin: OriginAutoDep})
	orphans := kernel.Packs.FindOrphanAutoDeps()
	if len(orphans) != 1 || orphans[0] != "lib.orphan" {
		t.Fatalf("expected [lib.orphan], got %v", orphans)
	}
	pruned, err := kernel.Packs.PruneOrphanAutoDeps()
	if err != nil || len(pruned) != 1 {
		t.Fatalf("PruneOrphanAutoDeps pruned=%v err=%v", pruned, err)
	}
}

func TestSafeModeDetection(t *testing.T) {
	dir := t.TempDir()
	if sm := DetectSafeMode(nil, dir); sm.Active {
		t.Fatalf("expected safe mode off by default, got %+v", sm)
	}
	if sm := DetectSafeMode([]string{"--safe-mode"}, dir); !sm.Active {
		t.Fatal("expected --safe-mode to activate safe mode")
	}
	t.Setenv("YUNGET_SAFE_MODE", "1")
	if sm := DetectSafeMode(nil, dir); !sm.Active {
		t.Fatal("expected YUNGET_SAFE_MODE=1 to activate safe mode")
	}
	t.Setenv("YUNGET_SAFE_MODE", "")
	if err := EnableSafeModeFlag(dir, "crash_threshold"); err != nil {
		t.Fatalf("EnableSafeModeFlag: %v", err)
	}
	if sm := DetectSafeMode(nil, dir); !sm.Active {
		t.Fatal("expected safe_mode.flag to activate safe mode")
	}
	if err := ClearSafeModeFlag(dir); err != nil {
		t.Fatalf("ClearSafeModeFlag: %v", err)
	}
	if sm := DetectSafeMode(nil, dir); sm.Active {
		t.Fatal("expected safe mode off after clearing flag")
	}
}

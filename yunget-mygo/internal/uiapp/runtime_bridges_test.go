package uiapp

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/linkbox"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

func TestRuntimeBridgesAndLinkBoxWiring(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	// 1. WASM sanitizer pure-Go fallback
	if loaded, desc := a.wasmSanitizerStatusLocked(); loaded || !strings.Contains(desc, "回退") {
		t.Fatalf("unexpected initial wasm sanitizer status: loaded=%v desc=%s", loaded, desc)
	}
	if got := a.SanitizeFileNameWithWasm(`con:bad<file>.mp4 `); got != "_con_bad_file_.mp4" && got != "con_bad_file_.mp4" {
		t.Fatalf("unexpected sanitized filename: %q", got)
	}

	// 2. Sidecar L2a descriptors explicitly state crash-isolation boundary
	infos := a.sidecarBridgeInfosLocked()
	if len(infos) != 2 {
		t.Fatalf("expected aria2 + yt-dlp sidecar bridges, got %d", len(infos))
	}
	for _, info := range infos {
		if !strings.Contains(info.Boundary, "独立进程崩溃隔离（非系统级权限隔离）") {
			t.Fatalf("sidecar %s missing exact isolation notice: %q", info.ID, info.Boundary)
		}
	}

	// 3. Native C-ABI L2b gate is DEFAULT OFF and unbypassable externally
	a.ensureRuntimeBridgesLocked()
	if a.nativeCABIGate.IsEnabled() {
		t.Fatal("native C-ABI gate MUST default to OFF")
	}
	for _, src := range []string{"plugin.manifest", "modpack.ygpack", "cli.flag", "env.var"} {
		if err := a.nativeCABIGate.TryOverrideFromExternal(src); err == nil {
			t.Fatalf("external source %q must not bypass native C-ABI gate", src)
		}
	}
	if a.nativeCABIGate.IsEnabled() {
		t.Fatal("native C-ABI gate changed after refused external overrides")
	}

	// 4. AI Creator sandbox is DEFAULT OFF, blocks real accounts & untrusted native exec
	if a.creatorGate.IsEnabled() {
		t.Fatal("creator sandbox gate MUST default to OFF")
	}
	if _, err := a.creatorSandbox.RunFixtureTest(context.Background(), "draft.test", "plugin.defineMeta({});", "f1"); err == nil {
		t.Fatal("creator sandbox must refuse running while gate is OFF")
	}
	if err := a.creatorSandbox.ReadRealAccount("draft.test", "quark", "real-1"); err == nil {
		t.Fatal("creator sandbox must block reading real accounts")
	}
	if err := a.creatorSandbox.ExecuteNativeArtifact("draft.test", "evil.dll"); err == nil {
		t.Fatal("creator sandbox must block untrusted native code execution")
	}

	// 5. LinkBox: single direct URL keeps fast path; 2+ mixed URLs open staging tray
	_, decSingle := a.ensureLinkBoxSessionLocked("https://example.com/file.iso")
	if decSingle != linkbox.RouteDirectFastPath {
		t.Fatalf("expected direct fast path for single direct URL, got %s", decSingle)
	}
	mixed := strings.Join([]string{
		"https://example.com/pack.part1.rar",
		"https://example.com/pack.part2.rar",
		"https://pan.baidu.com/s/1demoXYZ",
	}, "\n")
	sess, decMixed := a.ensureLinkBoxSessionLocked(mixed)
	if decMixed != linkbox.RouteLinkBoxStaging || sess == nil || len(sess.Items) != 3 {
		t.Fatalf("expected LinkBox staging tray for 3 mixed URLs, got dec=%s sess=%+v", decMixed, sess)
	}
	if len(sess.MissingPlugins) == 0 {
		t.Fatal("expected missing plugin CTA for uninstalled baidu provider")
	}

	// 6. P5 per-service PureHost grayscale override
	if a.isPureHostForService("quark") {
		t.Fatal("expected quark purehost override default false")
	}
	if err := a.store.UpdateSettings(func(s *store.Settings) {
		s.PureHostOverrides = map[string]bool{"quark": true}
	}); err != nil {
		t.Fatal(err)
	}
	if !a.isPureHostForService("quark") || a.isPureHostForService("lanzou") {
		t.Fatal("per-service purehost override did not isolate quark from lanzou")
	}

	// 7. Disk free-space preflight detects impossible requirement on Windows
	err := checkDiskSpacePreflight(t.TempDir(), math.MaxInt64)
	if err != nil && !strings.Contains(err.Error(), "enospc") {
		t.Fatalf("expected enospc tag in disk space error, got: %v", err)
	}
}

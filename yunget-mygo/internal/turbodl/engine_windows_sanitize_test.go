//go:build windows

package turbodl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeHeaderEntryBlocksForbiddenAndCRLF(t *testing.T) {
	forbidden := []string{"Range", "if-range", "Host", "Content-Length", "Accept-Encoding", "Bad Header", ""}
	for _, k := range forbidden {
		if _, _, ok := sanitizeHeaderEntry(k, "val"); ok {
			t.Fatalf("expected header %q to be rejected", k)
		}
	}
	k, v, ok := sanitizeHeaderEntry("  Cookie ", "a=1;\r\nb=2\n")
	if !ok || k != "Cookie" || v != "a=1;b=2" {
		t.Fatalf("unexpected sanitized header: ok=%v k=%q v=%q", ok, k, v)
	}
}

func TestBuildCSourceOptionsSanitizesURLAndHeaders(t *testing.T) {
	cSrc, keepAlive, cHdrs, err := buildCSourceOptions("  https://example.com/file\r\n?x=1\n ", map[string]string{
		"Range":         "bytes=0-1",
		"Bad Header":    "1",
		"Authorization": "Bearer abc\r\ndef",
	})
	if err != nil {
		t.Fatalf("buildCSourceOptions failed: %v", err)
	}
	if len(keepAlive) == 0 || cArrayToString(keepAlive[0]) != "https://example.com/file?x=1" {
		t.Fatalf("unexpected sanitized URL: %q", cArrayToString(keepAlive[0]))
	}
	if cSrc.HeaderCount != 1 || len(cHdrs) != 1 {
		t.Fatalf("expected 1 sanitized header, got count=%d len=%d", cSrc.HeaderCount, len(cHdrs))
	}
	if _, _, _, err := buildCSourceOptions(" \r\n ", nil); err == nil {
		t.Fatalf("expected empty URL to fail")
	}
}

func TestWindowsCapabilitiesSafeWhenClosed(t *testing.T) {
	var eng windowsNativeEngine
	if got := eng.Capabilities(); got != "{}" {
		t.Fatalf("Capabilities on zero engine = %q, want {}", got)
	}
	_ = eng.Close()
	if got := eng.Capabilities(); got != "{}" {
		t.Fatalf("Capabilities after Close = %q, want {}", got)
	}
}

func TestFindWindowsDLLDoesNotUseHardcodedDevPath(t *testing.T) {
	t.Setenv("TURBODL_ENGINE_DLL", "")
	tmp := t.TempDir()
	origWD, _ := os.Getwd()
	_ = os.Chdir(tmp)
	defer func() { _ = os.Chdir(origWD) }()

	p, err := findWindowsDLL()
	if err == nil && strings.Contains(strings.ToLower(p), "codexresearch") {
		t.Fatalf("findWindowsDLL returned hardcoded dev path: %q", p)
	}

	fakeDLL := filepath.Join(tmp, "turbodl_engine.dll")
	if err := os.WriteFile(fakeDLL, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := findWindowsDLL()
	if err != nil {
		t.Fatalf("expected findWindowsDLL to find local dll, got err=%v", err)
	}
	if got != fakeDLL {
		t.Fatalf("findWindowsDLL = %q, want %q", got, fakeDLL)
	}
}

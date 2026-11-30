//go:build windows

package turbodl

import "testing"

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

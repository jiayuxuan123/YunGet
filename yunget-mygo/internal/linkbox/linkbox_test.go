package linkbox

import (
	"testing"
)

func TestLinkBoxFastPathVsStagingDedupVolumesAndMissingPlugins(t *testing.T) {
	// 1. Single direct HTTP file URL uses fast path (bypasses staging tray).
	s1, dec1 := Ingest("https://cdn.example.org/files/app-installer.exe", nil)
	if dec1 != RouteDirectFastPath || len(s1.Items) != 1 {
		t.Fatalf("expected direct fast path, got decision=%s items=%d", dec1, len(s1.Items))
	}

	// 2. Mixed batch: dedup tracking URLs, sanitize filenames, group multi-volume archives, flag missing plugin.
	mixed := `
https://pan.quark.cn/s/abc123?utm_source=share&pwd=9999#top
https://pan.quark.cn/s/abc123?pwd=9999
https://pan.baidu.com/s/1xyz
https://cdn.example.org/movie.part01.rar
https://cdn.example.org/movie.part02.rar
https://cdn.example.org/CON.txt
https://cdn.example.org/archive.7z.001
https://cdn.example.org/archive.7z.002
`
	installed := map[string]bool{"provider.quark": true}
	s2, dec2 := Ingest(mixed, installed)
	if dec2 != RouteLinkBoxStaging {
		t.Fatalf("expected staging tray, got %s", dec2)
	}
	if s2.DuplicatesDrop != 1 {
		t.Fatalf("expected 1 duplicate dropped, got %d", s2.DuplicatesDrop)
	}
	if len(s2.Items) != 7 {
		t.Fatalf("expected 7 unique items, got %d", len(s2.Items))
	}
	if len(s2.MissingPlugins) != 1 || s2.MissingPlugins[0].ProviderID != "provider.baidu" {
		t.Fatalf("expected missing provider.baidu, got %+v", s2.MissingPlugins)
	}

	var foundSanitized, foundRarGroup bool
	rarCount := 0
	for _, it := range s2.Items {
		if it.SanitizedName == "_CON.txt" {
			foundSanitized = true
		}
		if it.GroupKey == "vol:movie" && it.IsMultiVolume {
			rarCount++
		}
	}
	foundRarGroup = rarCount == 2
	if !foundSanitized || !foundRarGroup {
		t.Fatalf("expected sanitized _CON.txt and rar volume group (count=%d)", rarCount)
	}

	s2.SelectGroup("vol:movie", false)
	committed := s2.CommitSelected()
	// 7 total - 1 missing baidu - 2 deselected movie parts = 4
	if len(committed) != 4 {
		t.Fatalf("expected 4 committed items, got %d", len(committed))
	}
}

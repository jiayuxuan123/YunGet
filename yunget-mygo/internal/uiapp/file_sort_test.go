package uiapp

import (
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
)

func TestSortResolvedItemsAllSixModes(t *testing.T) {
	items := []parser.ResolvedItem{
		{ID: "f1", Name: "beta.zip", Size: 500, IsDir: false, ModTime: "2026-01-02 10:00:00"},
		{ID: "d2", Name: "z_dir", Size: 0, IsDir: true, ModTime: "1700000000"},
		{ID: "f2", Name: "alpha.mp4", Size: 2000, IsDir: false, ModTime: "2026-03-01T12:00:00Z"},
		{ID: "d1", Name: "a_dir", Size: 0, IsDir: true, ModTime: "1710000000000"},
		{ID: "f3", Name: "gamma.txt", Size: 100, IsDir: false, ModTime: ""},
	}

	cases := []struct {
		opt  FileSortOption
		want []string
	}{
		{SortNameAsc, []string{"a_dir", "z_dir", "alpha.mp4", "beta.zip", "gamma.txt"}},
		{SortNameDesc, []string{"z_dir", "a_dir", "gamma.txt", "beta.zip", "alpha.mp4"}},
		{SortSizeAsc, []string{"a_dir", "z_dir", "gamma.txt", "beta.zip", "alpha.mp4"}},
		{SortSizeDesc, []string{"a_dir", "z_dir", "alpha.mp4", "beta.zip", "gamma.txt"}},
		{SortTimeAsc, []string{"z_dir", "a_dir", "gamma.txt", "beta.zip", "alpha.mp4"}},
		{SortTimeDesc, []string{"a_dir", "z_dir", "alpha.mp4", "beta.zip", "gamma.txt"}},
	}

	for _, tc := range cases {
		got := SortResolvedItems(items, tc.opt)
		if len(got) != len(tc.want) {
			t.Fatalf("opt=%d len=%d want=%d", tc.opt, len(got), len(tc.want))
		}
		for i, name := range tc.want {
			if got[i].Name != name {
				t.Fatalf("opt=%d idx=%d got=%q want=%q", tc.opt, i, got[i].Name, name)
			}
		}
	}
}

func TestSanitizeDownloadFileNameStripsInvisibleAndReserved(t *testing.T) {
	if got := sanitizeDownloadFileName("a\u200Bb\uFEFF:c.mp4. "); got != "ab_c.mp4" {
		t.Fatalf("unexpected sanitized name: %q", got)
	}
	if got := sanitizeDownloadFileName("..."); got != "" {
		t.Fatalf("expected pure dots rejected, got %q", got)
	}
}

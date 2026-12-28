package search

import "testing"

func TestSettingsSearchAliasesAndPinyin(t *testing.T) {
	cases := []struct {
		query  string
		wantID string
	}{
		{"token", "net_github_token"},
		{"aria2", "dl_engine"},
		{"整合包", "plugin_modpack"},
		{"ygpack", "plugin_modpack"},
		{"yunui", "ui_theme"},
		{"zhbdrydc", "plugin_modpack"},
		{"配对", "device_relay"},
	}
	for _, tc := range cases {
		hits := Search(tc.query, nil)
		if len(hits) == 0 || hits[0].Entry.ID != tc.wantID {
			got := "<none>"
			if len(hits) > 0 {
				got = hits[0].Entry.ID
			}
			t.Fatalf("query %q: expected top hit %s, got %s", tc.query, tc.wantID, got)
		}
	}
}

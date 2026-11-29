package community

import "testing"

func TestParseAnnouncementsSortingAndFallbackID(t *testing.T) {
	raw := `{"items":[
		{"id":"a1","title":"常规更新","body":"hello","date":"2026-11-24","pinned":false},
		{"title":"置顶公告","body":"important","date":"2026-11-25","pinned":true,"important":true}
	]}`
	list, err := ParseAnnouncementsJSON(raw)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 items, got %d", len(list))
	}
	if !list[0].Pinned || list[0].Title != "置顶公告" || list[0].ID == "" {
		t.Fatalf("unexpected first item: %+v", list[0])
	}
}

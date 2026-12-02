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

func TestParseRecentPostsFromBodyAndHashRoute(t *testing.T) {
	raw := `{"posts":[
		{"id":"p101","body":"第一行问题描述：夸克分享解析超时\n第二行补充说明","author_name":"测试用户","category":"feedback","reply_count":3,"created_at":"2026-12-01"},
		{"id":"p102","title":"显式标题","body":"正文内容","reply_count":1},
		{"id":"p103","body":"   \n   "}
	]}`
	posts := ParseRecentPostsJSON([]byte(raw))
	if len(posts) != 2 {
		t.Fatalf("expected 2 non-empty posts, got %d (%+v)", len(posts), posts)
	}
	if posts[0].Title != "第一行问题描述：夸克分享解析超时" || posts[0].URL != BaseURL+"/#post/p101" || posts[0].ReplyCount != 3 {
		t.Fatalf("unexpected first post: %+v", posts[0])
	}
	if posts[1].Title != "显式标题" || posts[1].URL != BaseURL+"/#post/p102" {
		t.Fatalf("unexpected second post: %+v", posts[1])
	}
}

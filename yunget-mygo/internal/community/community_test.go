package community

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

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

func TestCommunityRequestsIncludePlatformAndVersionHeaders(t *testing.T) {
	var annPlat, annVer, postPlat, postVer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/announcements":
			annPlat = r.Header.Get("X-YunGet-Platform")
			annVer = r.Header.Get("X-YunGet-Version")
			_, _ = w.Write([]byte(`{"items":[{"id":"1","title":"公告"}]}`))
		case "/api/posts":
			postPlat = r.Header.Get("X-YunGet-Platform")
			postVer = r.Header.Get("X-YunGet-Version")
			_, _ = w.Write([]byte(`{"posts":[{"id":"p1","title":"帖子"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	if _, _, err := fetchAnnouncementsWithClient(ctx, srv.Client(), "", "", srv.URL+"/api/announcements"); err != nil {
		t.Fatalf("fetchAnnouncementsWithClient failed: %v", err)
	}
	if _, err := fetchRecentPostsWithClient(ctx, srv.Client(), srv.URL+"/api/posts?limit=30"); err != nil {
		t.Fatalf("fetchRecentPostsWithClient failed: %v", err)
	}
	if annPlat != "windows" || annVer != version.Current {
		t.Fatalf("announcements headers = (%q, %q), want (windows, %q)", annPlat, annVer, version.Current)
	}
	if postPlat != "windows" || postVer != version.Current {
		t.Fatalf("posts headers = (%q, %q), want (windows, %q)", postPlat, postVer, version.Current)
	}
}

package community

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

const (
	BaseURL          = "https://community.yunget.yunl.us.ci"
	AnnouncementsURL = BaseURL + "/api/announcements"
	PostsURL         = BaseURL + "/api/posts"
	UnreadURL        = BaseURL + "/api/notifications/unread"
	DeveloperURL     = BaseURL + "/admin"
	RawFallbackURL   = "https://raw.githubusercontent.com/jiayuxuan123/YunGet/main/announcements.json"
	maxAnnounceBytes = 512 * 1024
)

// Announcement 对应原版 AnnouncementApi.Item。
type Announcement struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Date      string `json:"date"`
	Pinned    bool   `json:"pinned"`
	Important bool   `json:"important"`
}

// Post 对应云取社区最新反馈/讨论帖。
type Post struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Author     string `json:"author"`
	Category   string `json:"category"`
	ReplyCount int    `json:"replyCount"`
	CreatedAt  string `json:"createdAt"`
	URL        string `json:"url"`
}

func mirrorURL(raw, prefix string) string {
	p := strings.TrimSpace(prefix)
	if p == "" {
		return raw
	}
	if !strings.HasSuffix(p, "/") {
		p += "/"
	}
	return p + raw
}

// ParseAnnouncementsJSON 解析公告 JSON（兼容顶层数组与 {"items":[...]}）。
func ParseAnnouncementsJSON(raw string) ([]Announcement, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("empty announcements payload")
	}
	var items []Announcement
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil, err
		}
	} else {
		var wrap struct {
			Items []Announcement `json:"items"`
		}
		if err := json.Unmarshal([]byte(trimmed), &wrap); err != nil {
			return nil, err
		}
		items = wrap.Items
	}
	out := make([]Announcement, 0, len(items))
	for _, it := range items {
		it.Title = strings.TrimSpace(it.Title)
		if it.Title == "" {
			continue
		}
		it.ID = strings.TrimSpace(it.ID)
		if it.ID == "" {
			sum := sha1.Sum([]byte(it.Title + "|" + it.Date))
			it.ID = hex.EncodeToString(sum[:6])
		}
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		return false
	})
	return out, nil
}

func setCommunityHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "YunGet/3.0")
	req.Header.Set("X-YunGet-Platform", "windows")
	req.Header.Set("X-YunGet-Version", version.Current)
}

// FetchAnnouncements 1:1 复刻 AnnouncementApi.fetch 多通道拉取 + 本地离线缓存回退。
func FetchAnnouncements(ctx context.Context, mirrorPrefix, cachePath string) ([]Announcement, string, error) {
	return FetchAnnouncementsWithClient(ctx, nil, mirrorPrefix, cachePath)
}

// FetchAnnouncementsWithClient 使用外部传入的共享 HTTP Client 拉取官方公告。
func FetchAnnouncementsWithClient(ctx context.Context, cl *http.Client, mirrorPrefix, cachePath string) ([]Announcement, string, error) {
	if cl == nil {
		cl = &http.Client{Timeout: 12 * time.Second}
	}
	return fetchAnnouncementsWithClient(ctx, cl, mirrorPrefix, cachePath, AnnouncementsURL)
}

func fetchAnnouncementsWithClient(ctx context.Context, cl *http.Client, mirrorPrefix, cachePath, primaryURL string) ([]Announcement, string, error) {
	urls := []string{primaryURL}
	if strings.TrimSpace(mirrorPrefix) != "" {
		urls = append(urls, mirrorURL(RawFallbackURL, mirrorPrefix))
	}
	urls = append(urls, RawFallbackURL)

	for _, u := range urls {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		setCommunityHeaders(req)
		resp, err := cl.Do(req)
		if err != nil {
			continue
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, maxAnnounceBytes+1))
		resp.Body.Close()
		if rerr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 || len(body) > maxAnnounceBytes {
			continue
		}
		parsed, err := ParseAnnouncementsJSON(string(body))
		if err == nil {
			if cachePath != "" {
				_ = os.MkdirAll(filepath.Dir(cachePath), 0o755)
				_ = os.WriteFile(cachePath, body, 0o644)
			}
			return parsed, u, nil
		}
	}
	if cachePath != "" {
		if cached, err := os.ReadFile(cachePath); err == nil {
			if parsed, err := ParseAnnouncementsJSON(string(cached)); err == nil {
				return parsed, "local-cache", nil
			}
		}
	}
	return nil, "", fmt.Errorf("公告拉取失败，且暂无本机离线缓存")
}

// FetchRecentPosts 拉取云取社区最新帖子列表（用于应用内社区直览）。
func FetchRecentPosts(ctx context.Context) ([]Post, error) {
	return FetchRecentPostsWithClient(ctx, nil)
}

// FetchRecentPostsWithClient 使用外部传入的共享 HTTP Client 拉取云取社区最新帖子。
func FetchRecentPostsWithClient(ctx context.Context, cl *http.Client) ([]Post, error) {
	if cl == nil {
		cl = &http.Client{Timeout: 12 * time.Second}
	}
	return fetchRecentPostsWithClient(ctx, cl, PostsURL+"?limit=30")
}

func fetchRecentPostsWithClient(ctx context.Context, cl *http.Client, endpoint string) ([]Post, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	setCommunityHeaders(req)
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("社区接口返回 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	return ParseRecentPostsJSON(body), nil
}

// ParseRecentPostsJSON 解析社区 /api/posts 返回的 JSON（兼容后端返回 body 而非 title 的结构）。
func ParseRecentPostsJSON(body []byte) []Post {
	var rawList []map[string]any
	trimmed := strings.TrimSpace(string(body))
	if strings.HasPrefix(trimmed, "[") {
		_ = json.Unmarshal(body, &rawList)
	} else {
		var wrap map[string]json.RawMessage
		if json.Unmarshal(body, &wrap) == nil {
			for _, k := range []string{"posts", "items", "data"} {
				if v, ok := wrap[k]; ok && json.Unmarshal(v, &rawList) == nil {
					break
				}
			}
		}
	}
	posts := make([]Post, 0, len(rawList))
	for _, m := range rawList {
		id := strField(m, "id")
		title := strField(m, "title")
		if title == "" {
			title = extractPostSummaryTitle(strField(m, "body", "content"))
		}
		if title == "" {
			continue
		}
		author := strField(m, "author_name", "authorName", "author", "nickname")
		cat := strField(m, "category", "board", "type")
		created := strField(m, "created_at", "createdAt", "date")
		replies := intField(m, "reply_count", "replyCount", "comments_count", "commentCount")
		postURL := BaseURL
		if id != "" {
			postURL = BaseURL + "/#post/" + id
		}
		posts = append(posts, Post{
			ID:         id,
			Title:      title,
			Author:     author,
			Category:   cat,
			ReplyCount: replies,
			CreatedAt:  created,
			URL:        postURL,
		})
	}
	return posts
}

func extractPostSummaryTitle(body string) string {
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		s := strings.TrimSpace(line)
		if s == "" {
			continue
		}
		rs := []rune(s)
		if len(rs) > 60 {
			return string(rs[:60]) + "…"
		}
		return s
	}
	return ""
}

func strField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			s := strings.TrimSpace(fmt.Sprint(v))
			if s != "" && s != "<nil>" {
				return s
			}
		}
	}
	return ""
}

func intField(m map[string]any, keys ...string) int {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if f, ok := v.(float64); ok {
				return int(f)
			}
		}
	}
	return 0
}

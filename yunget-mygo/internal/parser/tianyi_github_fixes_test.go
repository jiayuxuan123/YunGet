package parser

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type tianyiRoundTripFunc func(*http.Request) (*http.Response, error)

func (f tianyiRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTianyiHeadersAndHTTP400Fallback(t *testing.T) {
	var seenHeaders []http.Header
	var seenURLs []string
	r := &Resolver{
		Client: &http.Client{
			Transport: tianyiRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				seenURLs = append(seenURLs, req.URL.String())
				seenHeaders = append(seenHeaders, req.Header.Clone())
				if strings.Contains(req.URL.String(), "getFileDownloadUrl.action") && req.URL.Host == "cloud.189.cn" {
					return &http.Response{
						StatusCode: http.StatusBadRequest,
						Body:       io.NopCloser(strings.NewReader(`{"res_code":400}`)),
						Header:     make(http.Header),
					}, nil
				}
				if strings.Contains(req.URL.String(), "getNewVlcVideoPlayUrl.action") {
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(`{"fileDownloadUrl":"https://download.cloud.189.cn/ok.mp4"}`)),
						Header:     make(http.Header),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(strings.NewReader(`{}`)),
					Header:     make(http.Header),
				}, nil
			}),
		},
	}

	dl, _, err := r.resolveExternalDriveDownload(context.Background(), "COOKIE_LOGIN_USER=abc123", ResolvedItem{ID: "file-99", Platform: "tianyi"})
	if err != nil {
		t.Fatalf("expected fallback to succeed, got err=%v", err)
	}
	if dl != "https://download.cloud.189.cn/ok.mp4" {
		t.Fatalf("unexpected download url: %s", dl)
	}
	if len(seenURLs) < 2 {
		t.Fatalf("expected multi-endpoint fallback after HTTP 400, got URLs=%v", seenURLs)
	}
	h := seenHeaders[0]
	for _, key := range []string{"Browser-Id", "Origin", "Sign-Type", "X-Requested-With"} {
		if strings.TrimSpace(h.Get(key)) == "" {
			t.Fatalf("missing required Tianyi header %q in %+v", key, h)
		}
	}
	if h.Get("Sign-Type") != "1" {
		t.Fatalf("expected Sign-Type=1, got %q", h.Get("Sign-Type"))
	}
	if !strings.Contains(seenURLs[0], "noCache=") {
		t.Fatalf("expected noCache query param, got %s", seenURLs[0])
	}
}

func TestGitHubMirrorFetchFallback(t *testing.T) {
	cands := GitHubMirrorFallbackURLs("https://github.com/octocat/Hello-World/archive/refs/heads/main.zip", "https://mirror.bad.example/")
	if len(cands) < 3 {
		t.Fatalf("expected mirror -> backup mirror -> direct candidates, got %v", cands)
	}
	var tried []string
	r := &Resolver{
		Client: &http.Client{
			Transport: tianyiRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				tried = append(tried, req.URL.String())
				if strings.Contains(req.URL.Host, "mirror.bad.example") || strings.Contains(req.URL.Host, "ghfast.top") {
					return &http.Response{
						StatusCode: http.StatusBadGateway,
						Body:       io.NopCloser(strings.NewReader("bad gateway")),
						Header:     make(http.Header),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
					Header:     make(http.Header),
				}, nil
			}),
		},
	}
	resp, used, err := r.FetchGitHubWithFallback(context.Background(), "https://github.com/octocat/Hello-World/archive/refs/heads/main.zip", "https://mirror.bad.example/", nil)
	if err != nil {
		t.Fatalf("expected fallback to direct URL to succeed, got %v", err)
	}
	_ = resp.Body.Close()
	if !strings.HasPrefix(used, "https://github.com/") || len(tried) != 3 {
		t.Fatalf("unexpected fallback execution: used=%s tried=%v", used, tried)
	}
}

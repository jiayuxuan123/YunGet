package relay

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

func TestHealthAndPingRoutes(t *testing.T) {
	srv := NewServer(17890, nil)
	h := srv.handler()

	for _, path := range []string{"/ping", "/health"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
		var body struct {
			OK      bool   `json:"ok"`
			App     string `json:"app"`
			Version string `json:"version"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("GET %s decode error: %v", path, err)
		}
		if !body.OK || body.App != "YunGet" || body.Version != version.Current {
			t.Fatalf("GET %s unexpected body: %+v", path, body)
		}
	}
}

func TestPushRoutesAndFieldPassthrough(t *testing.T) {
	for _, path := range []string{"/enqueue", "/api/push", "/relay"} {
		var got IncomingLink
		srv := NewServer(17890, func(link IncomingLink) {
			got = link
		})
		h := srv.handler()

		payload := map[string]any{
			"url":      "https://cdn.example.com/movie.mp4",
			"title":    "测试视频",
			"fileName": "movie.mp4",
			"passcode": "abcd",
			"mode":     "download",
			"source":   "extension",
			"headers": map[string]string{
				"Referer":       "https://player.example.com/",
				"Authorization": "Bearer abc",
				"User-Agent":    "TestAgent/1.0",
			},
		}
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.RemoteAddr = "127.0.0.1:54321"
		req.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("POST %s status = %d, body = %s", path, rec.Code, rec.Body.String())
		}
		if got.URL != "https://cdn.example.com/movie.mp4" ||
			got.Title != "测试视频" ||
			got.FileName != "movie.mp4" ||
			got.Passcode != "abcd" ||
			got.Mode != "download" ||
			got.Source != "extension" {
			t.Fatalf("POST %s passthrough mismatch: %+v", path, got)
		}
		if got.Headers["Referer"] != "https://player.example.com/" ||
			got.Headers["Authorization"] != "Bearer abc" ||
			got.Headers["User-Agent"] != "TestAgent/1.0" {
			t.Fatalf("POST %s headers mismatch: %+v", path, got.Headers)
		}
		if acao := rec.Header().Get("Access-Control-Allow-Origin"); acao != "chrome-extension://abcdefghijklmnop" {
			t.Fatalf("POST %s ACAO = %q, want extension origin", path, acao)
		}
	}
}

func TestTokenValidationVariants(t *testing.T) {
	const secret = "top-secret-token-123"
	var received int
	srv := NewServerWithLAN(17890, true, secret, func(IncomingLink) {
		received++
	})
	h := srv.handler()

	makeReq := func(body map[string]any, headers map[string]string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/push", bytes.NewReader(raw))
		req.RemoteAddr = "192.168.1.88:44321"
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. 缺少 Token -> 401
	if rec := makeReq(map[string]any{"url": "https://example.com/a.zip"}, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", rec.Code)
	}
	// 2. 错误 Token -> 401
	if rec := makeReq(map[string]any{"url": "https://example.com/a.zip"}, map[string]string{"X-YunGet-Token": "wrong"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want 401", rec.Code)
	}
	// 3. X-YunGet-Token 校验通过
	if rec := makeReq(map[string]any{"url": "https://example.com/a.zip"}, map[string]string{"X-YunGet-Token": secret}); rec.Code != http.StatusOK {
		t.Fatalf("X-YunGet-Token status = %d, want 200", rec.Code)
	}
	// 4. Authorization: Bearer 校验通过
	if rec := makeReq(map[string]any{"url": "https://example.com/a.zip"}, map[string]string{"Authorization": "Bearer " + secret}); rec.Code != http.StatusOK {
		t.Fatalf("Bearer token status = %d, want 200", rec.Code)
	}
	// 5. JSON body token 字段校验通过
	if rec := makeReq(map[string]any{"url": "https://example.com/a.zip", "token": secret}, nil); rec.Code != http.StatusOK {
		t.Fatalf("body token status = %d, want 200", rec.Code)
	}
	if received != 3 {
		t.Fatalf("received = %d, want 3", received)
	}

	// 6. 关闭局域网推送时非回环返回 403
	lanOff := NewServerWithLAN(17890, false, secret, nil)
	raw, _ := json.Marshal(map[string]any{"url": "https://example.com/a.zip", "token": secret})
	req := httptest.NewRequest(http.MethodPost, "/enqueue", bytes.NewReader(raw))
	req.RemoteAddr = "192.168.1.88:44321"
	rec := httptest.NewRecorder()
	lanOff.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("lan disabled status = %d, want 403", rec.Code)
	}
}

func TestOriginCSRFProtection(t *testing.T) {
	called := false
	srv := NewServer(17890, func(IncomingLink) {
		called = true
	})
	h := srv.handler()

	disallowedOrigins := []string{
		"https://evil.example.com",
		"http://evil.example.com",
		"http://localhost.evil.com",
		"http://127.0.0.1.evil.com",
		"null",
	}
	for _, origin := range disallowedOrigins {
		req := httptest.NewRequest(http.MethodPost, "/enqueue", strings.NewReader(`{"url":"https://example.com/a.zip"}`))
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("origin %q status = %d, want 403", origin, rec.Code)
		}
		if acao := rec.Header().Get("Access-Control-Allow-Origin"); acao != "" {
			t.Fatalf("origin %q leaked ACAO = %q", origin, acao)
		}
	}
	if called {
		t.Fatal("onLink must not be called for disallowed origins")
	}

	allowedOrigins := []string{
		"",
		"chrome-extension://abcdef",
		"moz-extension://abcdef",
		"edge-extension://abcdef",
		"safari-extension://abcdef",
		"http://127.0.0.1:5173",
		"http://localhost:3000",
	}
	for _, origin := range allowedOrigins {
		req := httptest.NewRequest(http.MethodPost, "/enqueue", strings.NewReader(`{"url":"https://example.com/a.zip"}`))
		req.RemoteAddr = "127.0.0.1:12345"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("allowed origin %q status = %d, want 200", origin, rec.Code)
		}
		if origin == "" && rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("empty origin must not receive Access-Control-Allow-Origin: *")
		}
	}
}

func TestURLValidationWhitelistAndSafety(t *testing.T) {
	srv := NewServer(17890, nil)
	h := srv.handler()

	badURLs := []string{
		"",
		"file:///C:/Windows/System32/calc.exe",
		"javascript:alert(1)",
		"cmd:/c calc.exe",
		"data:text/html,<script>alert(1)</script>",
		"https://example.com/a\r\nb",
		"https://example.com/a\x00b",
		"https://example.com/" + strings.Repeat("a", maxRelayURLLen+10),
	}
	for _, bad := range badURLs {
		raw, _ := json.Marshal(map[string]string{"url": bad})
		req := httptest.NewRequest(http.MethodPost, "/enqueue", bytes.NewReader(raw))
		req.RemoteAddr = "127.0.0.1:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad url %q status = %d, want 400", bad, rec.Code)
		}
	}

	goodURLs := []string{
		"http://example.com/file.zip",
		"https://example.com/file.zip?a=1",
		"magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567",
		"ed2k://|file|test.mkv|1024|0123456789ABCDEF0123456789ABCDEF|/",
		"ftp://ftp.example.com/pub/a.iso",
		"ftps://ftp.example.com/pub/a.iso",
		"sftp://sftp.example.com/pub/a.iso",
		"链接：https://pan.baidu.com/s/1abcDEF 提取码：1234",
		"复制这段内容打开夸克网盘\nhttps://pan.quark.cn/s/abcdef123\n提取码：8888",
	}
	for _, good := range goodURLs {
		raw, _ := json.Marshal(map[string]string{"url": good})
		req := httptest.NewRequest(http.MethodPost, "/enqueue", bytes.NewReader(raw))
		req.RemoteAddr = "127.0.0.1:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("good url %q status = %d, want 200 (%s)", good, rec.Code, rec.Body.String())
		}
	}
}

func TestStartPortConflictReturnsError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen temp port failed: %v", err)
	}
	defer ln.Close()

	port := ln.Addr().(*net.TCPAddr).Port
	srv := NewServer(port, nil)
	if err := srv.Start(); err == nil {
		srv.Stop()
		t.Fatal("Start() on occupied port succeeded, want error")
	}
	if srv.running {
		t.Fatal("srv.running = true after failed Start(), want false")
	}
}

package plugin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func findYunGetPluginsDir(t *testing.T) string {
	t.Helper()
	candidates := []string{
		filepath.Join("..", "..", "..", "..", "YunGet-Plugins", "plugins"),
		`C:\Users\38476\Desktop\yunluo\YunGet-Plugins\plugins`,
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return c
		}
	}
	t.Skip("YunGet-Plugins/plugins directory not found")
	return ""
}

func newP1ContractManager(t *testing.T, rt http.RoundTripper) *Manager {
	t.Helper()
	mgr := NewManagerMinimal()
	mgr.SetHostVersion("26.12.29")
	mgr.grants = map[string]bool{
		"http": true, "network": true, "crypto": true, "log": true, "time": true,
		"storage": true, "account": true, "cookie": true, "strategy": true, "ui": true, "webview": true,
	}
	mgr.client = &http.Client{Transport: rt}
	return mgr
}

func TestP1All22ProvidersLoadAndRegisterOnMoeJS(t *testing.T) {
	dir := findYunGetPluginsDir(t)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read plugins dir: %v", err)
	}
	var providerDirs []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "provider.") {
			providerDirs = append(providerDirs, e.Name())
		}
	}
	sort.Strings(providerDirs)
	if len(providerDirs) != 22 {
		t.Fatalf("expected 22 provider.* plugins, got %d: %v", len(providerDirs), providerDirs)
	}

	mgr := newP1ContractManager(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"code":0,"data":{}}`)),
		}, nil
	}))
	for _, name := range providerDirs {
		jsPath := filepath.Join(dir, name, name+".js")
		raw, rerr := os.ReadFile(jsPath)
		if rerr != nil {
			t.Fatalf("read %s: %v", jsPath, rerr)
		}
		if _, lerr := mgr.LoadScript(name, jsPath, string(raw)); lerr != nil {
			t.Fatalf("load %s on moejs failed: %v", name, lerr)
		}
	}
	specs := mgr.CloudProviders()
	if len(specs) != 22 {
		t.Fatalf("expected 22 registered CloudProviders on moejs, got %d", len(specs))
	}
	if !mgr.CloudProviderHasMethod("quark", "onRefreshDownloadLink") {
		t.Fatalf("provider.quark must register onRefreshDownloadLink on moejs")
	}
	if !mgr.CloudProviderHasMethod("lanzou", "onRefreshDownloadLink") {
		t.Fatalf("provider.lanzou must register onRefreshDownloadLink on moejs")
	}
}

func TestP1QuarkOnRefreshDownloadLinkFixtureMoeJS(t *testing.T) {
	dir := findYunGetPluginsDir(t)
	quarkJS, err := os.ReadFile(filepath.Join(dir, "provider.quark", "provider.quark.js"))
	if err != nil {
		t.Fatalf("read quark plugin: %v", err)
	}

	mode := "drive_ok"
	mgr := newP1ContractManager(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		bodyStr := ""
		switch {
		case strings.Contains(r.URL.Path, "/file/download") && mode == "drive_ok":
			bodyStr = `{"status":200,"code":0,"data":[{"fid":"fid-1","file_name":"demo.bin","size":4096,"download_url":"https://dl-pc-zb.drive.quark.cn/fresh-drive-link"}]}`
		case strings.Contains(r.URL.Path, "/file/download") && mode == "share_ok":
			bodyStr = `{"status":200,"code":0,"data":[{"fid":"fid-s1","file_name":"share.bin","size":2048,"download_url":"https://dl-pc-zb.drive.quark.cn/fresh-share-link"}]}`
		case strings.Contains(r.URL.Path, "/share/sharepage/token") && mode == "share_ok":
			bodyStr = `{"status":200,"code":0,"data":{"stoken":"stoken-refreshed","title":"share"}}`
		case strings.Contains(r.URL.Path, "/share/sharepage/detail") && mode == "share_ok":
			bodyStr = `{"status":200,"code":0,"data":{"list":[{"fid":"fid-s1","file_name":"share.bin","size":2048,"dir":false,"share_fid_token":"ft-refreshed"}]}}`
		case strings.Contains(r.URL.Path, "/share/sharepage/token") && mode == "perm_reject":
			bodyStr = `{"status":404,"code":41008,"message":"分享已失效"}`
		case strings.Contains(r.URL.Path, "/file/download") && mode == "perm_reject":
			bodyStr = `{"status":404,"code":41008,"message":"文件已删除"}`
		default:
			bodyStr = `{"status":200,"code":0,"data":{}}`
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(bodyStr)),
		}, nil
	}))
	if _, err := mgr.LoadScript("provider.quark", "quark.js", string(quarkJS)); err != nil {
		t.Fatalf("load quark: %v", err)
	}

	// 1. Drive refresh succeeds
	mode = "drive_ok"
	raw, err := mgr.CloudOnRefreshDownloadLink(context.Background(), "quark", map[string]any{
		"fid":        "fid-1",
		"url":        "https://dl-pc-zb.drive.quark.cn/expired",
		"cookie":     "__pus=fixture_a; __puus=fixture_b",
		"httpStatus": 403,
	})
	if err != nil {
		t.Fatalf("quark drive refresh failed: %v", err)
	}
	var driveOut map[string]any
	if err := json.Unmarshal(raw, &driveOut); err != nil {
		t.Fatalf("unmarshal driveOut: %v", err)
	}
	if driveOut["url"] != "https://dl-pc-zb.drive.quark.cn/fresh-drive-link" {
		t.Fatalf("unexpected refreshed drive url: %+v", driveOut)
	}

	// 2. Share refresh with expired stoken triggers resolveShare and returns fresh URL
	mode = "share_ok"
	rawShare, err := mgr.CloudOnRefreshDownloadLink(context.Background(), "quark", map[string]any{
		"fid":        "fid-s1",
		"shareId":    "abc123",
		"url":        "https://dl-pc-zb.drive.quark.cn/old-share",
		"noSaveDirect": true,
		"cookie":     "__pus=fixture_a; __puus=fixture_b",
		"httpStatus": 403,
	})
	if err != nil {
		t.Fatalf("quark share refresh failed: %v", err)
	}
	var shareOut map[string]any
	if err := json.Unmarshal(rawShare, &shareOut); err != nil {
		t.Fatalf("unmarshal shareOut: %v", err)
	}
	if shareOut["url"] != "https://dl-pc-zb.drive.quark.cn/fresh-share-link" {
		t.Fatalf("unexpected refreshed share url: %+v", shareOut)
	}
	if shareOut["stoken"] != "stoken-refreshed" {
		t.Fatalf("expected refreshed stoken, got %+v", shareOut)
	}

	// 3. Permanent rejection propagates PERMANENT_REJECT
	mode = "perm_reject"
	if _, err := mgr.CloudOnRefreshDownloadLink(context.Background(), "quark", map[string]any{
		"fid":        "fid-dead",
		"shareId":    "dead123",
		"httpStatus": 403,
	}); err == nil || !strings.Contains(err.Error(), "PERMANENT_REJECT") {
		t.Fatalf("expected PERMANENT_REJECT error, got %v", err)
	}

	// 4. Missing context rejects explicitly
	if _, err := mgr.CloudOnRefreshDownloadLink(context.Background(), "quark", map[string]any{
		"url": "https://dl-pc-zb.drive.quark.cn/stale-only",
	}); err == nil || !strings.Contains(err.Error(), "MISSING_REFRESH_CONTEXT") {
		t.Fatalf("expected MISSING_REFRESH_CONTEXT error, got %v", err)
	}
}

func TestP1LanzouOnRefreshDownloadLinkFixtureMoeJS(t *testing.T) {
	dir := findYunGetPluginsDir(t)
	lzJS, err := os.ReadFile(filepath.Join(dir, "provider.lanzou", "provider.lanzou.js"))
	if err != nil {
		t.Fatalf("read lanzou plugin: %v", err)
	}

	mgr := newP1ContractManager(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(r.URL.Host, "dl-real.lanrar.com"):
			return &http.Response{
				StatusCode: 200,
				Header: http.Header{
					"Content-Type":   []string{"application/octet-stream"},
					"Content-Length": []string{"1572864"},
				},
				Body: io.NopCloser(strings.NewReader("PK\x03\x04fixture-apk-bytes")),
			}, nil
		case strings.Contains(r.URL.Path, "/ajaxm.php"):
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"zt":1,"dom":"https://developer-oss.lanrar.com","url":"fresh-token-xyz.apk","inf":"demo.apk"}`)),
			}, nil
		case strings.Contains(r.URL.Path, "/file/fresh-token-xyz.apk"):
			return &http.Response{
				StatusCode: 302,
				Header:     http.Header{"Location": []string{"https://dl-real.lanrar.com/fresh-token-xyz.apk?st=ok"}},
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		case strings.Contains(r.URL.Path, "/fn"):
			html := `<script type="text/javascript">var wp_sign = 'fixture_sign_123'; var ajaxdata = 'fixture'; $.ajax({ type : 'post', url : 'https://www.lanzoux.com/ajaxm.php?file=999', data : { 'action':'downprocess','signs':wp_sign,'sign':wp_sign,'websign':'','websignkey':'fixture','ves':1 } });</script>`
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
				Body:       io.NopCloser(strings.NewReader(html)),
			}, nil
		default:
			html := `<html><title>demo.apk - 蓝奏云</title><body><div class="n_box_3fn">demo.apk</div><div>文件大小：1.5 M</div><iframe class="ifr2" name="1" src="/fn?abc123"></iframe></body></html>`
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
				Body:       io.NopCloser(strings.NewReader(html)),
			}, nil
		}
	}))
	if _, err := mgr.LoadScript("provider.lanzou", "lanzou.js", string(lzJS)); err != nil {
		t.Fatalf("load lanzou: %v", err)
	}

	// 1. Missing shareId/fileId with bare stale direct URL MUST throw MISSING_REFRESH_CONTEXT (never echo)
	if _, err := mgr.CloudOnRefreshDownloadLink(context.Background(), "lanzou", map[string]any{
		"url": "https://developer-oss.lanrar.com/file/stale-old.apk",
	}); err == nil || !strings.Contains(err.Error(), "MISSING_REFRESH_CONTEXT") {
		t.Fatalf("expected MISSING_REFRESH_CONTEXT anti-echo error, got %v", err)
	}

	// 2. Share mode refreshes via iframe -> ajaxm to fresh CDN URL
	raw, err := mgr.CloudOnRefreshDownloadLink(context.Background(), "lanzou", map[string]any{
		"shareId":  "iDemo123",
		"shareUrl": "https://www.lanzoux.com/iDemo123",
		"url":      "https://developer-oss.lanrar.com/file/stale-old.apk",
	})
	if err != nil {
		t.Fatalf("lanzou share refresh failed: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal lanzou out: %v", err)
	}
	if !strings.Contains(out["url"].(string), "fresh-token-xyz.apk") {
		t.Fatalf("unexpected lanzou refreshed url: %+v", out)
	}
}

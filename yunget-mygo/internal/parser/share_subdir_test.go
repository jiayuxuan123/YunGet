package parser

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestListShareDirQuarkAndBaidu(t *testing.T) {
	var seen []string
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				seen = append(seen, req.URL.String())
				body := `{"status":200,"data":{"list":[{"fid":"child1","file_name":"video.mp4","size":2048,"dir":false,"share_fid_token":"tok1"}]}}`
				if strings.Contains(req.URL.Host, "pan.baidu.com") {
					body = `{"errno":0,"list":[{"fs_id":99,"server_filename":"doc.pdf","size":1024,"isdir":0,"path":"/sub/doc.pdf"}]}`
				}
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader(body)),
					Header:     http.Header{"Content-Type": []string{"application/json"}},
				}, nil
			}),
		},
	}

	qItems, err := r.ListShareDir(context.Background(), ResolvedItem{
		ID: "dir123", Name: "合集", IsDir: true, Platform: "quark", ShareID: "pwd1", ShareToken: "st1",
	}, nil)
	if err != nil {
		t.Fatalf("quark ListShareDir failed: %v", err)
	}
	if len(qItems) != 1 || qItems[0].Name != "video.mp4" || qItems[0].ShareID != "pwd1" {
		t.Fatalf("unexpected quark items: %+v", qItems)
	}

	bItems, err := r.ListShareDir(context.Background(), ResolvedItem{
		ID: "dirB", Name: "sub", IsDir: true, Platform: "baidu", Path: "/sub", ShareID: "12345", ParentID: "short1", ShareToken: "sec1",
	}, nil)
	if err != nil {
		t.Fatalf("baidu ListShareDir failed: %v", err)
	}
	if len(bItems) != 1 || bItems[0].Name != "doc.pdf" || bItems[0].ParentID != "short1" {
		t.Fatalf("unexpected baidu items: %+v", bItems)
	}
	if len(seen) != 2 || !strings.Contains(seen[0], "pdir_fid=dir123") || !strings.Contains(seen[1], "shorturl=short1") {
		t.Fatalf("unexpected request URLs: %+v", seen)
	}
}

func TestAliyunDownloadUsesAlipanReferer(t *testing.T) {
	var seenReferer string
	var seenCanary string
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.Contains(req.URL.Path, "get_download_url") {
					seenReferer = req.Header.Get("Referer")
					seenCanary = req.Header.Get("X-Canary")
					return &http.Response{
						StatusCode: 200,
						Body:       io.NopCloser(strings.NewReader(`{"url":"https://dl1-v6.aliyundrive.cloud/file.bin"}`)),
						Header:     http.Header{"Content-Type": []string{"application/json"}},
					}, nil
				}
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader(`{"default_drive_id":"drv1"}`)),
					Header:     http.Header{"Content-Type": []string{"application/json"}},
				}, nil
			}),
		},
	}

	secret := `{"access_token":"tok","drive_id":"drv1"}`
	dl, hdrs, err := r.resolveExternalDriveDownload(context.Background(), secret, ResolvedItem{
		ID: "file1", Name: "a.bin", Platform: "aliyun",
	})
	if err != nil {
		t.Fatalf("aliyun download failed: %v", err)
	}
	if dl != "https://dl1-v6.aliyundrive.cloud/file.bin" {
		t.Fatalf("unexpected dl url: %s", dl)
	}
	if hdrs["Referer"] != "https://www.alipan.com/" {
		t.Fatalf("expected alipan referer, got %q", hdrs["Referer"])
	}
	if seenReferer != "https://www.alipan.com/" || !strings.Contains(seenCanary, "client=web") {
		t.Fatalf("unexpected api headers referer=%q canary=%q", seenReferer, seenCanary)
	}
}

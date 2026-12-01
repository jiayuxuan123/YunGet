package parser

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestMoveDriveItemsAcrossProviders(t *testing.T) {
	var seen []string
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				seen = append(seen, req.Method+" "+req.URL.Host+req.URL.Path)
				switch {
				case strings.Contains(req.URL.Host, "pan.baidu.com"):
					return jsonResp(200, `{"errno":0}`), nil
				case strings.Contains(req.URL.Host, "webapi.115.com"):
					return jsonResp(200, `{"state":true}`), nil
				case strings.Contains(req.URL.Host, "123pan."):
					return jsonResp(200, `{"code":0,"message":"ok"}`), nil
				case strings.Contains(req.URL.Path, "captcha/init"):
					return jsonResp(200, `{"captcha_token":"ctok"}`), nil
				default:
					return jsonResp(200, `{"code":0,"status":200}`), nil
				}
			}),
		},
	}

	items := []ResolvedItem{{ID: "1001", Name: "demo.zip", Path: "/demo.zip"}}
	ctx := context.Background()
	for _, plat := range []string{"quark", "uc", "baidu", "pan115", "c139", "pan123", "xunlei", "guangya", "ilanzou", "lanzou"} {
		if err := r.MoveDriveItems(ctx, plat, "test-cookie", items, "2002"); err != nil {
			t.Fatalf("MoveDriveItems(%s) failed: %v", plat, err)
		}
	}
	if len(seen) < 10 {
		t.Fatalf("expected >=10 upstream calls, got %d (%v)", len(seen), seen)
	}
}

func TestUploadLocalFileAllProviders(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(tmp, []byte("hello yunget upload parity"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case strings.Contains(req.URL.Path, "file/upload/pre"):
					return jsonResp(200, `{"data":{"task_id":"t1"}}`), nil
				case strings.Contains(req.URL.Path, "file/update/hash"):
					return jsonResp(200, `{"data":{"finish":true}}`), nil
				case strings.Contains(req.URL.Path, "sampleinitupload.php"):
					return jsonResp(200, `{"host":"https://mock.oss-cn.aliyuncs.com","object":"k1","policy":"p1","accessid":"a1","signature":"s1","callback":"c1"}`), nil
				case strings.Contains(req.URL.Host, "aliyuncs.com"):
					return jsonResp(200, `{"state":true}`), nil
				case strings.Contains(req.URL.Path, "/hcy/file/create"):
					return jsonResp(200, `{"data":{"fileId":"f1","rapidUpload":true}}`), nil
				case strings.Contains(req.URL.Path, "/b/api/file/upload_request"):
					return jsonResp(200, `{"code":0,"data":{"Reuse":true,"FileId":123}}`), nil
				case strings.Contains(req.URL.Path, "getUpToken"):
					return jsonResp(200, `{"code":200,"data":{"upToken":"-1"}}`), nil
				case strings.Contains(req.URL.Path, "get_res_center_token"):
					return jsonResp(200, `{"code":"156","data":{"taskId":"gy1"}}`), nil
				case strings.Contains(req.URL.Path, "get_info_by_task_id"):
					return jsonResp(200, `{"code":"0","data":{"fileId":"gyfile1"}}`), nil
				case strings.Contains(req.URL.Path, "html5up.php"):
					return jsonResp(200, `{"zt":1,"text":[{"id":"lz1"}]}`), nil
				default:
					return jsonResp(200, `{}`), nil
				}
			}),
		},
	}

	ctx := context.Background()
	for _, plat := range []string{"quark", "uc", "pan115", "c139", "pan123", "ilanzou", "guangya", "lanzou"} {
		if err := r.UploadLocalFile(ctx, plat, "test-token", "0", tmp); err != nil {
			t.Fatalf("UploadLocalFile(%s) failed: %v", plat, err)
		}
	}
}

func TestSmsLoginXunleiAndGuangYa(t *testing.T) {
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case strings.Contains(req.URL.Path, "/v3/sendsms"):
					return jsonResp(200, `{"creditkey":"ck1","token":"st1"}`), nil
				case strings.Contains(req.URL.Path, "/v3/smslogin"):
					return jsonResp(200, `{"sessionID":"sid1","nickName":"迅雷用户"}`), nil
				case strings.Contains(req.URL.Path, "/v1/auth/signin/token"):
					return jsonResp(200, `{"access_token":"xl_at_123","refresh_token":"xl_rt"}`), nil
				case strings.Contains(req.URL.Path, "captcha/init"):
					return jsonResp(200, `{"captcha_token":"cap1"}`), nil
				case strings.HasSuffix(req.URL.Path, "/v1/auth/verification"):
					return jsonResp(200, `{"verification_id":"vid1","is_user":true}`), nil
				case strings.HasSuffix(req.URL.Path, "/v1/auth/verification/verify"):
					return jsonResp(200, `{"verification_token":"vtok1"}`), nil
				case strings.HasSuffix(req.URL.Path, "/v1/auth/signin"):
					return jsonResp(200, `{"access_token":"gy_at_456"}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}

	ctx := context.Background()
	ch1, err := r.SendSmsCode(ctx, "xunlei", "13800138000")
	if err != nil {
		t.Fatalf("xunlei SendSmsCode failed: %v", err)
	}
	tok1, nick1, err := r.LoginWithSms(ctx, ch1, "123456")
	xc := parseXunleiCred(tok1)
	if err != nil || xc.AccessToken != "xl_at_123" || xc.RefreshToken != "xl_rt" || nick1 != "迅雷用户" {
		t.Fatalf("xunlei LoginWithSms got (%q,%q,%v)", tok1, nick1, err)
	}

	ch2, err := r.SendSmsCode(ctx, "guangya", "13800138000")
	if err != nil {
		t.Fatalf("guangya SendSmsCode failed: %v", err)
	}
	tok2, _, err := r.LoginWithSms(ctx, ch2, "654321")
	if err != nil || tok2 != "gy_at_456" {
		t.Fatalf("guangya LoginWithSms got (%q,%v)", tok2, err)
	}
}

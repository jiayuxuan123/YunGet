package parser

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHasPlausibleLoginCookiesRejectsGuestCookies(t *testing.T) {
	// 真实线上复现的夸克未登录游客 Cookie（含 b-user-id、isQuark、_UP_A4A_11_，但无 __pus/__puus）
	quarkGuest := `_UP_A4A_11_=wba331752a334f188907576359748475; _UP_D_=pc; b-user-id=7a8ffd63-ddd6-bbe0-0ff3-3e306d5e4871; ctoken=R4G0HcGZKBk9h2hBeXJtHp1q; isQuark=true`
	if HasPlausibleLoginCookies("quark", quarkGuest) {
		t.Fatal("quark guest cookie with b-user-id MUST be rejected")
	}
	if HasPlausibleLoginCookies("quark", "__pus=only_one_key_here") {
		t.Fatal("quark partial cookie without __puus MUST be rejected")
	}
	if !HasPlausibleLoginCookies("quark", "__pus=abcdefgh1234; __puus=ijklmnop5678") {
		t.Fatal("quark real cookie with __pus and __puus should be plausible")
	}

	// UC 游客 sn 必须拒绝
	if HasPlausibleLoginCookies("uc", "sn=guest123456; _UP_D_=pc") {
		t.Fatal("uc guest cookie MUST be rejected")
	}
	if !HasPlausibleLoginCookies("uc", "__pus=abcdefgh1234; __puus=ijklmnop5678") {
		t.Fatal("uc real cookie should be plausible")
	}

	// 115 缺少任意核心字段必须拒绝
	if HasPlausibleLoginCookies("pan115", "UID=12345; CID=abcdef1234") {
		t.Fatal("115 partial cookie without SEID MUST be rejected")
	}
	if !HasPlausibleLoginCookies("pan115", "UID=12345; CID=abcdef1234; SEID=9988776655") {
		t.Fatal("115 full cookie should be plausible")
	}

	// Pixiv 游客 PHPSESSID（无数字 UID 前缀）必须拒绝
	if HasPlausibleLoginCookies("pixiv", "PHPSESSID=abcdef1234567890abcdef") {
		t.Fatal("pixiv guest PHPSESSID without numeric uid prefix MUST be rejected")
	}
	if !HasPlausibleLoginCookies("pixiv", "PHPSESSID=12345678_aBcDeFgHiJkLmN") {
		t.Fatal("pixiv logged-in PHPSESSID should be plausible")
	}

	// 非纯 Cookie 登录平台（光鸭/迅雷/123/小飞机/蓝奏优享/GitHub）绝不能因任意游客 Cookie 自动放行
	for _, plat := range []string{"xunlei", "pan123", "guangya", "feijipan", "ilanzou", "github"} {
		if HasPlausibleLoginCookies(plat, "sessionid=abc; token=xyz; _ga=123456") {
			t.Fatalf("platform %s MUST NOT auto-pass on arbitrary cookies", plat)
		}
	}

	// 新接入 6 大原生网盘：游客态必须拦截，真实凭证必须通过初筛
	if HasPlausibleLoginCookies("weiyun", "pgv_pvid=123456; _ga=xyz") {
		t.Fatal("weiyun guest cookie MUST be rejected")
	}
	if !HasPlausibleLoginCookies("weiyun", "uin=o12345678; p_skey=abcdefghijklmno; wyctoken=tok123456") {
		t.Fatal("weiyun logged-in cookie should be plausible")
	}
	if HasPlausibleLoginCookies("wopan", "foo=bar") {
		t.Fatal("wopan empty/guest cookie MUST be rejected")
	}
	if !HasPlausibleLoginCookies("wopan", `{"accessToken":"wo_real_access_token_123456","cookie":"sid=abcdefghijkl"}`) {
		t.Fatal("wopan JSON accessToken should be plausible")
	}
	if !HasPlausibleLoginCookies("aliyun", `{"access_token":"eyJhbGciOiJIUzI1NiJ9.payload1234567890.sig"}`) {
		t.Fatal("aliyun localStorage token JSON should be plausible")
	}
	if !HasPlausibleLoginCookies("tianyi", "COOKIE_LOGIN_USER=abcdef1234567890") {
		t.Fatal("tianyi COOKIE_LOGIN_USER should be plausible")
	}
	if !HasPlausibleLoginCookies("pikpak", `{"access_token":"pikpak_access_token_abcdef1234567890"}`) {
		t.Fatal("pikpak localStorage credentials should be plausible")
	}
	if !HasPlausibleLoginCookies("ctfile", "pubcookie=ct_session_token_123456") {
		t.Fatal("ctfile pubcookie should be plausible")
	}
}

func TestVerifyLoginCookieRejectsGuestXHSAndAcceptsLoggedIn(t *testing.T) {
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.Contains(req.URL.Host, "xiaohongshu.com") {
					if strings.Contains(req.Header.Get("Cookie"), "web_session=guest_token_123456") {
						return jsonResp(200, `{"success":true,"data":{"guest":true,"user_id":""}}`), nil
					}
					return jsonResp(200, `{"success":true,"data":{"guest":false,"user_id":"u100","nickname":"小红书实测号"}}`), nil
				}
				if strings.Contains(req.URL.Host, "pan.quark.cn") {
					return jsonResp(200, `{"success":true,"data":{"nickname":"夸克真实用户"}}`), nil
				}
				return jsonResp(401, `{}`), nil
			}),
		},
	}

	ctx := context.Background()
	if _, ok := r.VerifyLoginCookie(ctx, "xhs", "web_session=guest_token_123456; a1=1234567890"); ok {
		t.Fatal("XHS guest session MUST be rejected by VerifyLoginCookie")
	}
	nick, ok := r.VerifyLoginCookie(ctx, "xhs", "web_session=real_logged_session_99; a1=1234567890")
	if !ok || nick != "小红书实测号" {
		t.Fatalf("expected XHS logged-in user, got (%q, %v)", nick, ok)
	}
	qNick, ok := r.VerifyLoginCookie(ctx, "quark", "__pus=real_pus_1234; __puus=real_puus_5678")
	if !ok || qNick != "夸克真实用户" {
		t.Fatalf("expected Quark logged-in user, got (%q, %v)", qNick, ok)
	}
}

func TestVerifyLoginCookieWeiyunDiskUserInfoGet(t *testing.T) {
	var capturedReqHeader map[string]any
	var capturedReqBody map[string]any
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host == "www.weiyun.com" && strings.Contains(req.URL.Path, "/weiyunQdiskClient/DiskUserInfoGet") {
					raw, _ := io.ReadAll(req.Body)
					var payload map[string]string
					if err := json.Unmarshal(raw, &payload); err != nil {
						t.Fatalf("expected JSON object payload, got %s", string(raw))
					}
					_ = json.Unmarshal([]byte(payload["req_header"]), &capturedReqHeader)
					_ = json.Unmarshal([]byte(payload["req_body"]), &capturedReqBody)

					ck := req.Header.Get("Cookie")
					if strings.Contains(ck, "p_skey=expired_pskey_12345") {
						return jsonResp(200, `{"data":{"rsp_header":{"retcode":1001,"retmsg":"login expired"},"rsp_body":{}}}`), nil
					}
					if strings.Contains(ck, "p_skey=empty_user_pskey_12") {
						return jsonResp(200, `{"data":{"rsp_header":{"retcode":0},"rsp_body":{"RspMsg_body":{".weiyun.DiskUserInfoGetMsgRsp_body":{"main_dir_key":"","user_name":""}}}}}`), nil
					}
					return jsonResp(200, `{"data":{"rsp_header":{"retcode":0,"retmsg":"ok"},"rsp_body":{"RspMsg_body":{".weiyun.DiskUserInfoGetMsgRsp_body":{"main_dir_key":"root_dir_abc","user_name":"qq_user_001","nick_name":"微云QQ实测号"}}}}}`), nil
				}
				return jsonResp(404, `{}`), nil
			}),
		},
	}

	ctx := context.Background()
	nick, ok := r.VerifyLoginCookie(ctx, "weiyun", "uin=o12345678; p_skey=valid_qq_pskey_12345")
	if !ok || nick != "微云QQ实测号" {
		t.Fatalf("expected weiyun QQ login success, got (%q, %v)", nick, ok)
	}
	if capturedReqHeader["appid"] != float64(30013) {
		t.Fatalf("expected appid 30013, got %v", capturedReqHeader["appid"])
	}
	if v, ok := capturedReqHeader["wx_openid"].(string); !ok || v != "" {
		t.Fatalf("expected wx_openid to be empty string not null, got %#v", capturedReqHeader["wx_openid"])
	}
	if v, ok := capturedReqHeader["qq_openid"].(string); !ok || v != "" {
		t.Fatalf("expected qq_openid to be empty string not null, got %#v", capturedReqHeader["qq_openid"])
	}
	reqMsg, _ := capturedReqBody["ReqMsg_body"].(map[string]any)
	extHead, _ := reqMsg["ext_req_head"].(map[string]any)
	if _, hasTok := extHead["token_info"]; !hasTok {
		t.Fatalf("expected ext_req_head.token_info in weiyun request, got %#v", reqMsg)
	}

	if _, ok := r.VerifyLoginCookie(ctx, "weiyun", "uin=o12345678; p_skey=expired_pskey_12345"); ok {
		t.Fatal("expired weiyun cookie MUST fail VerifyLoginCookie")
	}
	if _, ok := r.VerifyLoginCookie(ctx, "weiyun", "uin=o12345678; p_skey=empty_user_pskey_12"); ok {
		t.Fatal("weiyun response with empty main_dir_key and user_name MUST fail VerifyLoginCookie")
	}
}

func TestVerifyLoginCookieRejectsGuestTokensForFivePlatforms(t *testing.T) {
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Host {
				case "apis.ilanzou.com":
					if strings.Contains(req.URL.RawQuery, "appToken=guest_ilanzou_token_12345") {
						return jsonResp(200, `{"code":401,"msg":"unauthorized"}`), nil
					}
					return jsonResp(200, `{"code":200,"map":{"userId":889900,"nickName":"蓝奏优享用户"}}`), nil
				case "api.feijipan.com":
					if strings.Contains(req.URL.RawQuery, "appToken=guest_feijipan_token_1234") {
						return jsonResp(200, `{"code":-2,"msg":"login expired"}`), nil
					}
					return jsonResp(200, `{"code":200,"map":{"userId":"778899","nickName":"小飞机用户"}}`), nil
				case "personal-kd-njs.yun.139.com":
					if strings.Contains(req.Header.Get("Authorization"), "guest_auth") {
						return jsonResp(200, `{"success":false,"message":"invalid token"}`), nil
					}
					return jsonResp(200, `{"success":true,"data":{"items":[]}}`), nil
				case "pc.woozooo.com":
					if strings.Contains(req.Header.Get("Cookie"), "phpdisk_info=guest_phpdisk_info_12345") {
						return jsonResp(200, `<html><title>登录</title></html>`), nil
					}
					return jsonResp(200, `<html><script>url:'/doupload.php?uid=4133097', data:{'vei':'B1UHVFBWVQg='}</script></html>`), nil
				case "www.pixiv.net":
					if strings.Contains(req.Header.Get("Cookie"), "PHPSESSID=12345678_guest_session") {
						resp := jsonResp(302, ``)
						resp.Header.Set("Location", "http://www.pixiv.net/?return_to=%2Fdashboard%2Fworks")
						return resp, nil
					}
					return jsonResp(200, `<html><body>dashboard works</body></html>`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}

	ctx := context.Background()
	if _, ok := r.VerifyLoginCookie(ctx, "ilanzou", "guest_ilanzou_token_12345"); ok {
		t.Fatal("ilanzou guest token MUST be rejected")
	}
	if nick, ok := r.VerifyLoginCookie(ctx, "ilanzou", `{"appToken":"real_ilanzou_token_12345","uuid":"abcd1234efgh5678"}`); !ok || nick != "蓝奏优享用户" {
		t.Fatalf("expected ilanzou success, got (%q, %v)", nick, ok)
	}

	if _, ok := r.VerifyLoginCookie(ctx, "feijipan", "guest_feijipan_token_1234"); ok {
		t.Fatal("feijipan guest token MUST be rejected")
	}
	if nick, ok := r.VerifyLoginCookie(ctx, "feijipan", `{"token":"real_feijipan_token_1234","uuid":"fp-uuid-001"}`); !ok || nick != "小飞机用户" {
		t.Fatalf("expected feijipan success, got (%q, %v)", nick, ok)
	}

	if _, ok := r.VerifyLoginCookie(ctx, "c139", "authorization=Basic guest_auth_12345"); ok {
		t.Fatal("c139 guest auth MUST be rejected")
	}
	if _, ok := r.VerifyLoginCookie(ctx, "c139", "authorization=Basic real_auth_token_12345"); !ok {
		t.Fatal("expected c139 success")
	}

	if _, ok := r.VerifyLoginCookie(ctx, "lanzou", "phpdisk_info=guest_phpdisk_info_12345"); ok {
		t.Fatal("lanzou guest cookie MUST be rejected")
	}
	if _, ok := r.VerifyLoginCookie(ctx, "lanzou", "phpdisk_info=real_phpdisk_info_12345678"); !ok {
		t.Fatal("expected lanzou success")
	}

	if _, ok := r.VerifyLoginCookie(ctx, "pixiv", "PHPSESSID=12345678_guest_session"); ok {
		t.Fatal("pixiv guest session redirected to return_to MUST be rejected")
	}
	if _, ok := r.VerifyLoginCookie(ctx, "pixiv", "PHPSESSID=12345678_real_logged_in"); !ok {
		t.Fatal("expected pixiv success")
	}
}

func TestLoginVerifyJSONPrecedenceAndQuarkUCEmptyNickname(t *testing.T) {
	// 1. 迅雷 / 123 合法 JSON 凭证（含分号/等号）必须通过格式预检
	xlJSON := `{"access_token":"xl_access_token_1234567890123456","refresh_token":"rt=abc;def=123"}`
	if !HasPlausibleLoginCookies("xunlei", xlJSON) {
		t.Fatal("expected xunlei JSON with ; and = in value to pass HasPlausibleLoginCookies")
	}
	xlRefreshOnly := `{"refresh_token":"xl_refresh_token_1234567890123456;extra=1"}`
	if !HasPlausibleLoginCookies("xunlei", xlRefreshOnly) {
		t.Fatal("expected xunlei JSON with refresh_token to pass HasPlausibleLoginCookies")
	}
	p123JSON := `{"token":"p123_jwt_token_12345678901234567890;k=v"}`
	if !HasPlausibleLoginCookies("pan123", p123JSON) {
		t.Fatal("expected pan123 JSON token with ; and = to pass HasPlausibleLoginCookies")
	}
	if HasPlausibleLoginCookies("xunlei", "sessionid=abc; token=xyz") {
		t.Fatal("expected non-JSON cookie string to still be rejected for xunlei")
	}

	// 2. 夸克 / UC 返回成功码且含 uid/容量时，空昵称不应误判失效；空数据时仍拦截
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Host {
				case "pan.quark.cn":
					if strings.Contains(req.Header.Get("Cookie"), "empty_both") {
						return jsonResp(200, `{"success":true,"data":{}}`), nil
					}
					return jsonResp(200, `{"success":true,"data":{"nickname":"","uid":"qk_uid_101","total_capacity":10737418240}}`), nil
				case "drive.uc.cn":
					return jsonResp(200, `{"success":true,"code":"OK","data":{"nickname":"","totalCapacity":5368709120}}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}
	ctx := context.Background()
	if nick, ok := r.VerifyLoginCookie(ctx, "quark", "__pus=real_pus_1234; __puus=real_puus_5678"); !ok || nick == "" {
		t.Fatalf("expected quark empty-nickname with uid/capacity to succeed, got (%q, %v)", nick, ok)
	}
	if _, ok := r.VerifyLoginCookie(ctx, "quark", "__pus=empty_both_1234; __puus=real_puus_5678"); ok {
		t.Fatal("expected quark empty-nickname without uid/capacity to fail")
	}
	if nick, ok := r.VerifyLoginCookie(ctx, "uc", "__pus=real_pus_1234; __puus=real_puus_5678"); !ok || nick == "" {
		t.Fatalf("expected uc empty-nickname with capacity to succeed, got (%q, %v)", nick, ok)
	}
}

package parser

import (
	"context"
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

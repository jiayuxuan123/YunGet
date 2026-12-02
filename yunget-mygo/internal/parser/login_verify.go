package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	rePixivLoggedInSession = regexp.MustCompile(`^\d{2,}_.{8,}$`)
	reLanzouVerifyUID      = regexp.MustCompile(`uid['"]?\s*[=:]\s*['"]?(\d{1,20})`)
	reLanzouVerifyVEI      = regexp.MustCompile(`vei['"]?\s*[=:]\s*['"]?([A-Za-z0-9_\-+/=]{1,256})`)
)

type quarkUCAccountInfoResp struct {
	Success bool   `json:"success"`
	Code    string `json:"code"`
	Data    struct {
		Nickname      string `json:"nickname"`
		UID           any    `json:"uid"`
		UserID        any    `json:"user_id"`
		UserIDCamel   any    `json:"userId"`
		OpenID        string `json:"openid"`
		Mobile        string `json:"mobile"`
		TotalCapacity int64  `json:"total_capacity"`
		UseCapacity   int64  `json:"use_capacity"`
		TotalCapCamel int64  `json:"totalCapacity"`
		UseCapCamel   int64  `json:"useCapacity"`
	} `json:"data"`
}

func nonEmptyAnyID(v any) bool {
	if v == nil {
		return false
	}
	s := strings.TrimSpace(fmt.Sprint(v))
	return s != "" && s != "<nil>" && s != "0"
}

func verifyQuarkUCAccountInfo(out quarkUCAccountInfoResp, fallbackNick string) (string, bool) {
	okCode := out.Success || strings.EqualFold(strings.TrimSpace(out.Code), "OK")
	if !okCode {
		return "", false
	}
	nick := strings.TrimSpace(out.Data.Nickname)
	if nick != "" {
		return nick, true
	}
	hasID := nonEmptyAnyID(out.Data.UID) ||
		nonEmptyAnyID(out.Data.UserID) ||
		nonEmptyAnyID(out.Data.UserIDCamel) ||
		strings.TrimSpace(out.Data.OpenID) != "" ||
		strings.TrimSpace(out.Data.Mobile) != ""
	hasCap := out.Data.TotalCapacity > 0 || out.Data.UseCapacity > 0 || out.Data.TotalCapCamel > 0 || out.Data.UseCapCamel > 0
	if !hasID && !hasCap {
		return "", false
	}
	return fallbackNick, true
}

func extractCredJSONToken(trimmed string) string {
	var m map[string]any
	if json.Unmarshal([]byte(trimmed), &m) != nil || m == nil {
		return ""
	}
	for _, k := range []string{"access_token", "accessToken", "token", "refresh_token", "refreshToken"} {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func parseILanzouVerifyCred(cookie string) (appToken, uuid string) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookie), "Bearer "))
	var obj struct {
		AppToken    string `json:"appToken"`
		Token       string `json:"token"`
		AccessToken string `json:"accessToken"`
		UUID        string `json:"uuid"`
	}
	if json.Unmarshal([]byte(trimmed), &obj) == nil {
		tok := strings.TrimSpace(obj.AppToken)
		if tok == "" {
			tok = strings.TrimSpace(obj.Token)
		}
		if tok == "" {
			tok = strings.TrimSpace(obj.AccessToken)
		}
		if tok != "" {
			uid := strings.TrimSpace(obj.UUID)
			if uid == "" {
				uid = md5Hex(tok)[:16]
			}
			return tok, uid
		}
	}
	return parseILanzouCred(trimmed)
}

func parseFeijipanVerifyCred(cookie string) (token, uuid string) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookie), "Bearer "))
	var obj struct {
		Token       string `json:"token"`
		AppToken    string `json:"appToken"`
		AccessToken string `json:"accessToken"`
		UUID        string `json:"uuid"`
	}
	if json.Unmarshal([]byte(trimmed), &obj) == nil {
		tok := strings.TrimSpace(obj.Token)
		if tok == "" {
			tok = strings.TrimSpace(obj.AppToken)
		}
		if tok == "" {
			tok = strings.TrimSpace(obj.AccessToken)
		}
		if tok != "" {
			uid := strings.TrimSpace(obj.UUID)
			if uid == "" {
				uid = md5Hex(tok)[:16]
			}
			return tok, uid
		}
	}
	return trimmed, md5Hex(trimmed)[:16]
}

func parseDiskAccountMapResp(body io.Reader, defaultNick string) (string, bool) {
	var raw struct {
		Code int            `json:"code"`
		Map  map[string]any `json:"map"`
		Data map[string]any `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&raw) != nil || raw.Code != 200 {
		return "", false
	}
	m := raw.Map
	if len(m) == 0 {
		m = raw.Data
	}
	if len(m) == 0 {
		return "", false
	}
	var uid string
	switch v := m["userId"].(type) {
	case string:
		uid = strings.TrimSpace(v)
	case float64:
		if v > 0 {
			uid = strconv.FormatInt(int64(v), 10)
		}
	}
	if uid == "" || uid == "0" {
		return "", false
	}
	for _, k := range []string{"nickName", "nickname", "userName", "account"} {
		if s, _ := m[k].(string); strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s), true
		}
	}
	return defaultNick, true
}

// ParseCookieMap 将 "k1=v1; k2=v2" 拆为大小写敏感与小写双索引映射（忽略空值）。
func ParseCookieMap(header string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(header, ";") {
		kv := strings.TrimSpace(part)
		if kv == "" {
			continue
		}
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(kv[:eq])
		v := strings.TrimSpace(kv[eq+1:])
		if k != "" && v != "" {
			out[strings.ToLower(k)] = v
		}
	}
	return out
}

// HasPlausibleLoginCookies 严格判断 Cookie 是否满足该平台的「真实已登录态」最低字段要求（彻底拦截游客/匿名访客 Cookie，如夸克 b-user-id、UC sn、Pixiv 无 UID 的 PHPSESSID 等）。
func HasPlausibleLoginCookies(platformKey, cookieHeader string) bool {
	m := ParseCookieMap(cookieHeader)
	has := func(name string, minLen int) bool {
		v := strings.TrimSpace(m[strings.ToLower(name)])
		return len(v) >= minLen
	}
	switch platformKey {
	case "quark":
		// 1:1 对齐原版 QuarkConstants.isValidCookie：必须同时具备 __pus 与 __puus，绝不认游客 b-user-id / isQuark
		return has("__pus", 8) && has("__puus", 8)
	case "uc":
		// 1:1 对齐原版 UCConstants.isValidCookie：必须同时具备 __pus 与 __puus，绝不认游客 sn
		return has("__pus", 8) && has("__puus", 8)
	case "baidu":
		// 1:1 对齐原版 BaiduConstants.isValidCookie：必须具备真实 BDUSS
		return has("BDUSS", 16)
	case "pan115":
		// 1:1 对齐原版 Pan115Constants.isValidCookie：必须同时具备 UID、CID、SEID
		return has("UID", 4) && has("CID", 8) && has("SEID", 8)
	case "c139":
		return has("authorization", 12) || (has("Os_SSo_Sid", 8) && has("RMKEY", 4)) ||
			(has("auth_token", 8) && (has("ORCHES-I-ACCOUNT-ENCRYPT", 6) || has("Login_UserNumber", 6)))
	case "lanzou":
		// 蓝奏云登录态要求 phpdisk_info 非空（登录后的密文较长）
		return has("phpdisk_info", 16)
	case "bilibili":
		// B 站要求同时有 SESSDATA 与 DedeUserID（排除游客状态）
		return has("SESSDATA", 12) && has("DedeUserID", 1)
	case "xhs":
		// 小红书游客也会下发 web_session，此处做初筛，最终必须经 VerifyLoginCookie 调 user/me 确认 guest==false
		return has("web_session", 16) && has("a1", 8)
	case "pixiv":
		// Pixiv 游客也会下发无数字前缀的 PHPSESSID；真实登录态格式恒为 "<数字UID>_<token>"
		return rePixivLoggedInSession.MatchString(m["phpsessid"])
	case "aliyun":
		at, rt, _ := parseAliyunSession(cookieHeader)
		return len(at) >= 24 || len(rt) >= 24
	case "pikpak":
		at, rt, _ := parseAliyunSession(cookieHeader)
		return len(at) >= 20 || len(rt) >= 20
	case "tianyi":
		return has("COOKIE_LOGIN_USER", 10) || has("LOGIN_USER", 10) || has("SESSIONID", 10) || has("SKEY", 8) || has("SSON", 10)
	case "weiyun":
		return has("wyctoken", 6) ||
			has("weiyun_qq_openid", 6) || has("weiyun_wx_openid", 6) ||
			(has("openid", 6) && has("access_token", 8)) ||
			(has("p_skey", 8) && (has("uin", 4) || has("p_uin", 4))) ||
			(has("skey", 6) && (has("uin", 4) || has("p_uin", 4)))
	case "wopan":
		woToken, woRefresh, _, woCookie := parseWopanSession(cookieHeader)
		if len(woToken) >= 12 || len(woRefresh) >= 12 {
			return true
		}
		if woCookie != "" {
			wm := ParseCookieMap(woCookie)
			for _, k := range []string{"accesstoken", "pstoken", "wo_token", "token", "sid", "userid", "jsessionid"} {
				if len(strings.TrimSpace(wm[k])) >= 12 {
					return true
				}
			}
		}
		return false
	case "ctfile":
		return has("ctfile_session", 12) || has("pubcookie", 12) || has("phpdisk_info", 12) || has("ct_session", 12)
	case "pan123":
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookieHeader), "Bearer "))
		if (strings.Contains(trimmed, ";") || strings.Contains(trimmed, "=")) && !strings.HasPrefix(trimmed, "{") {
			return false
		}
		if strings.HasPrefix(trimmed, "{") {
			if tok := extractCredJSONToken(trimmed); len(tok) > 20 {
				return true
			}
			return false
		}
		return strings.Count(trimmed, ".") == 2 && len(trimmed) > 40
	case "xunlei":
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookieHeader), "Bearer "))
		if (strings.Contains(trimmed, ";") || strings.Contains(trimmed, "=")) && !strings.HasPrefix(trimmed, "{") {
			return false
		}
		if strings.Count(trimmed, ".") == 2 && len(trimmed) > 40 {
			return true
		}
		if strings.HasPrefix(trimmed, "{") {
			if tok := extractCredJSONToken(trimmed); len(tok) >= 24 {
				return true
			}
		}
		at, rt, _ := parseAliyunSession(trimmed)
		return len(at) >= 24 || len(rt) >= 24
	case "guangya", "ilanzou", "feijipan":
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookieHeader), "Bearer "))
		if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") && len(trimmed) >= 20 {
			return true
		}
		return len(trimmed) >= 20 && !strings.Contains(trimmed, ";") && !strings.Contains(trimmed, " ") && !strings.Contains(trimmed, "=")
	default:
		// GitHub 等非网页直接放行平台绝不靠任意游客 Cookie 自动放行
		return false
	}
}

// VerifyLoginCookie 先通过 HasPlausibleLoginCookies 过滤游客态，再调用对应平台官方接口做真实登录态验活并返回真实昵称。
// 返回 (nickname, true) 才代表该账号确实已登录成功。
func (r *Resolver) VerifyLoginCookie(ctx context.Context, platformKey, cookieHeader string) (string, bool) {
	if !HasPlausibleLoginCookies(platformKey, cookieHeader) {
		return "", false
	}
	cl := r.Client
	if cl == nil {
		cl = http.DefaultClient
	}

	switch platformKey {
	case "quark":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://pan.quark.cn/account/info?fr=pc&platform=pc", nil)
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("Referer", "https://pan.quark.cn/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		var out quarkUCAccountInfoResp
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil {
			return "", false
		}
		return verifyQuarkUCAccountInfo(out, "夸克网盘账号")

	case "uc":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://drive.uc.cn/account/info?fr=pc&platform=pc", nil)
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("Referer", "https://drive.uc.cn/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		var out quarkUCAccountInfoResp
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil {
			return "", false
		}
		return verifyQuarkUCAccountInfo(out, "UC 网盘账号")

	case "baidu":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://pan.baidu.com/api/quota?checkfree=1&checkexpire=1", nil)
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("Referer", "https://pan.baidu.com/disk/main")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		var out struct {
			Errno int   `json:"errno"`
			Total int64 `json:"total"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || out.Errno != 0 || out.Total <= 0 {
			return "", false
		}
		return "百度网盘账号", true

	case "pan115":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://my.115.com/?ct=ajax&ac=nav", nil)
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("Referer", "https://115.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		var out struct {
			State bool `json:"state"`
			Data  struct {
				UserID   any    `json:"user_id"`
				UserName string `json:"user_name"`
			} `json:"data"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || !out.State || out.Data.UserID == nil {
			return "", false
		}
		nick := strings.TrimSpace(out.Data.UserName)
		if nick == "" {
			nick = "115 网盘账号"
		}
		return nick, true

	case "bilibili":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.bilibili.com/x/web-interface/nav", nil)
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("Referer", "https://www.bilibili.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		var out struct {
			Code int `json:"code"`
			Data struct {
				IsLogin bool   `json:"isLogin"`
				Uname   string `json:"uname"`
			} `json:"data"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || out.Code != 0 || !out.Data.IsLogin {
			return "", false
		}
		return strings.TrimSpace(out.Data.Uname), true

	case "xhs":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://edith.xiaohongshu.com/api/sns/web/v2/user/me", nil)
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("Origin", "https://www.xiaohongshu.com")
		req.Header.Set("Referer", "https://www.xiaohongshu.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		var out struct {
			Success bool `json:"success"`
			Data    struct {
				Guest    bool   `json:"guest"`
				UserID   string `json:"user_id"`
				Nickname string `json:"nickname"`
			} `json:"data"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || !out.Success || out.Data.Guest || strings.TrimSpace(out.Data.UserID) == "" {
			return "", false
		}
		nick := strings.TrimSpace(out.Data.Nickname)
		if nick == "" {
			nick = "小红书账号"
		}
		return nick, true

	case "aliyun":
		at, _, err := r.ensureAliyunAccess(ctx, cookieHeader)
		if err != nil || at == "" {
			return "", false
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://user.alipan.com/v2/user/get", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+at)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return "", false
		}
		var out struct {
			NickName string `json:"nick_name"`
			UserName string `json:"user_name"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
		nick := strings.TrimSpace(out.NickName)
		if nick == "" {
			nick = strings.TrimSpace(out.UserName)
		}
		if nick == "" {
			nick = "阿里云盘账号"
		}
		return nick, true

	case "tianyi":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://cloud.189.cn/api/open/user/getUserInfoForPortal.action", nil)
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("Accept", "application/json;charset=UTF-8")
		req.Header.Set("Referer", "https://cloud.189.cn/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		var out struct {
			ResCode   int    `json:"res_code"`
			LoginName string `json:"loginName"`
			NickName  string `json:"nickName"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || out.ResCode != 0 {
			return "", false
		}
		nick := strings.TrimSpace(out.NickName)
		if nick == "" {
			nick = strings.TrimSpace(out.LoginName)
		}
		if nick == "" {
			nick = "天翼云盘账号"
		}
		return nick, true

	case "pikpak":
		at, _, _ := parseAliyunSession(cookieHeader)
		if at == "" {
			return "", false
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api-drive.mypikpak.com/drive/v1/about", nil)
		req.Header.Set("Authorization", "Bearer "+at)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", false
		}
		return "PikPak 账号", true

	case "weiyun":
		info, err := r.weiyunCall(ctx, "weiyunQdiskClient", "DiskUserInfoGet", 2201, map[string]any{
			"is_get_weiyun_flag": false,
			"is_get_photo_flag":  false,
		}, cookieHeader)
		if err != nil {
			return "", false
		}
		mainDirKey, _ := info["main_dir_key"].(string)
		userName, _ := info["user_name"].(string)
		nickName, _ := info["nick_name"].(string)
		nickname, _ := info["nickname"].(string)
		mainDirKey = strings.TrimSpace(mainDirKey)
		userName = strings.TrimSpace(userName)
		nickName = strings.TrimSpace(nickName)
		nickname = strings.TrimSpace(nickname)
		if mainDirKey == "" && userName == "" {
			return "", false
		}
		nick := nickName
		if nick == "" {
			nick = nickname
		}
		if nick == "" {
			nick = userName
		}
		if nick == "" {
			nick = "腾讯微云账号"
		}
		return nick, true

	case "wopan":
		decoded, err := r.wopanCall(ctx, "api-user", "AppQueryUser", map[string]any{}, cookieHeader)
		if err != nil {
			return "", false
		}
		nick := "联通沃盘账号"
		if m, ok := decoded.(map[string]any); ok {
			if u, _ := m["userName"].(string); strings.TrimSpace(u) != "" {
				nick = strings.TrimSpace(u)
			}
		}
		return nick, true

	case "ctfile":
		if isCtfileWebV4(cookieHeader) {
			prof, err := r.ctfileV4Post(ctx, cookieHeader, "user/profile/info", map[string]any{})
			if err != nil {
				return "", false
			}
			nick := "城通网盘账号"
			for _, k := range []string{"nick_name", "display_name", "username"} {
				if v, _ := prof[k].(string); strings.TrimSpace(v) != "" {
					nick = strings.TrimSpace(v)
					break
				}
			}
			return nick, true
		}
		session := strings.TrimSpace(cookieHeader)
		if v := ParseCookieMap(cookieHeader)["pubcookie"]; v != "" {
			session = v
		}
		payload, _ := json.Marshal(map[string]any{"session": session, "folder_id": "d0", "reload": false})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://rest.ctfile.com/v1/public/file/list", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("Referer", "https://www.ctfile.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		var cr struct {
			Code int `json:"code"`
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&cr) != nil || (cr.Code != 200 && cr.Code != 0) {
			return "", false
		}
		return "城通网盘账号", true

	case "pan123":
		tok := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookieHeader), "Bearer "))
		if strings.HasPrefix(tok, "{") {
			if extracted := extractCredJSONToken(tok); extracted != "" {
				tok = extracted
			}
		}
		ak, av := Pan123MakeSign("/b/api/user/info", time.Now().Unix())
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://yun.123pan.cn/b/api/user/info", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Platform", "web")
		req.Header.Set("App-Version", "3")
		req.Header.Set("auth-key", ak)
		req.Header.Set("auth-value", av)
		req.Header.Set("Origin", "https://yun.123pan.cn")
		req.Header.Set("Referer", "https://yun.123pan.cn/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		var out struct {
			Code int `json:"code"`
			Data struct {
				Nickname string `json:"Nickname"`
			} `json:"data"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || out.Code != 0 {
			return "", false
		}
		nick := strings.TrimSpace(out.Data.Nickname)
		if nick == "" {
			nick = "123 云盘账号"
		}
		return nick, true

	case "xunlei":
		xc := parseXunleiCred(cookieHeader)
		if xc.AccessToken == "" {
			return "", false
		}
		capTok := xc.CaptchaToken
		if capTok == "" {
			capTok = r.initXunleiCaptchaForCred(ctx, xc, "GET:/drive/v1/files")
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api-pan.xunlei.com/drive/v1/files?limit=1", nil)
		applyXunleiHeaders(req, xc, capTok)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", false
		}
		return "迅雷云盘账号", true

	case "guangya":
		tok := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookieHeader), "Bearer "))
		body, _ := json.Marshal(map[string]any{"parentId": "", "page": 0, "pageSize": 1, "orderBy": 0, "sortType": 0})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.guangyapan.com/userres/v1/file/get_file_list", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Origin", "https://www.guangyapan.com")
		req.Header.Set("Referer", "https://www.guangyapan.com/")
		req.Header.Set("dt", "4")
		req.Header.Set("did", md5Hex("yunget-guangya:"+tok))
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", false
		}
		return "光鸭网盘账号", true

	case "ilanzou":
		appToken, uuid := parseILanzouVerifyCred(cookieHeader)
		if appToken == "" {
			return "", false
		}
		ts, _ := ILanzouEncrypt(strconv.FormatInt(time.Now().UnixMilli(), 10))
		encToken := strings.ReplaceAll(url.QueryEscape(appToken), "%3A", ":")
		u := fmt.Sprintf("https://apis.ilanzou.com/proved/user/account/map?uuid=%s&devType=6&devCode=%s&devModel=chrome&devVersion=125&appVersion=&timestamp=%s&appToken=%s&extra=2",
			url.QueryEscape(uuid), url.QueryEscape(uuid), url.QueryEscape(ts), encToken)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Origin", "https://www.ilanzou.com")
		req.Header.Set("Referer", "https://www.ilanzou.com/")
		req.Header.Set("Accept", "application/json, text/plain, */*")
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", false
		}
		return parseDiskAccountMapResp(resp.Body, "蓝奏优享账号")

	case "feijipan":
		token, uuid := parseFeijipanVerifyCred(cookieHeader)
		if token == "" {
			return "", false
		}
		u := r.feijipanURL("/app/user/account/map", uuid, nil, token, time.Now().UnixMilli())
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Origin", "https://www.feijipan.com")
		req.Header.Set("Referer", "https://www.feijipan.com/")
		req.Header.Set("Accept", "application/json, text/plain, */*")
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", false
		}
		return parseDiskAccountMapResp(resp.Body, "小飞机网盘账号")

	case "c139":
		bodyBytes, _ := json.Marshal(map[string]any{
			"parentFileId":   "/",
			"pageInfo":       map[string]any{"pageSize": 1, "pageCursor": nil},
			"orderBy":        "updated_at",
			"orderDirection": "DESC",
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://personal-kd-njs.yun.139.com/hcy/file/list", bytes.NewReader(bodyBytes))
		applyC139CloudHeaders(req, string(bodyBytes), cookieHeader)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", false
		}
		var cr struct {
			Success bool `json:"success"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&cr) != nil || !cr.Success {
			return "", false
		}
		return "中国移动云盘账号", true

	case "lanzou":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://pc.woozooo.com/mydisk.php?item=files&action=index", nil)
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://pc.woozooo.com/mydisk.php")
		req.Header.Set("Origin", "https://pc.woozooo.com")
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", false
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		html := string(raw)
		if !reLanzouVerifyUID.MatchString(html) || !reLanzouVerifyVEI.MatchString(html) {
			return "", false
		}
		return "蓝奏云账号", true

	case "pixiv":
		noRedir := &http.Client{
			Transport: cl.Transport,
			Timeout:   cl.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.pixiv.net/dashboard/works", nil)
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("Referer", "https://www.pixiv.net/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json")
		resp, err := noRedir.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode <= 399 {
			loc := strings.ToLower(resp.Header.Get("Location"))
			if loc == "" || strings.Contains(loc, "return_to=") || strings.Contains(loc, "/login") || strings.Contains(loc, "accounts.pixiv.net") {
				return "", false
			}
			return "Pixiv 账号", true
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", false
		}
		return "Pixiv 账号", true

	default:
		return "", false
	}
}

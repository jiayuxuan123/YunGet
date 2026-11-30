package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var rePixivLoggedInSession = regexp.MustCompile(`^\d{2,}_.{8,}$`)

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
		// 1:1 对齐原版 C139Constants.isValidCookie：authorization 或 (Os_SSo_Sid + RMKEY)
		return has("authorization", 12) || (has("Os_SSo_Sid", 8) && has("RMKEY", 4))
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
		at, _, _ := parseAliyunSession(cookieHeader)
		return len(at) >= 24
	case "tianyi":
		return has("COOKIE_LOGIN_USER", 10) || has("SESSIONID", 10) || has("SKEY", 8) || has("SSON", 10)
	case "weiyun":
		return has("wyctoken", 6) ||
			(has("p_skey", 8) && (has("uin", 4) || has("p_uin", 4))) ||
			(has("skey", 6) && (has("uin", 4) || has("p_uin", 4)))
	case "wopan":
		woToken, woCookie := extractWopanCred(cookieHeader)
		if len(woToken) >= 12 {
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
		return has("pubcookie", 12) || has("phpdisk_info", 12) || has("ct_session", 12)
	case "pan123":
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookieHeader), "Bearer "))
		return strings.Count(trimmed, ".") == 2 && len(trimmed) > 40
	case "xunlei":
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookieHeader), "Bearer "))
		if strings.Contains(trimmed, ";") || strings.Contains(trimmed, "=") && !strings.HasPrefix(trimmed, "{") {
			return false
		}
		if strings.Count(trimmed, ".") == 2 && len(trimmed) > 40 {
			return true
		}
		at, _, _ := parseAliyunSession(trimmed)
		return len(at) >= 24
	case "guangya", "ilanzou", "feijipan":
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookieHeader), "Bearer "))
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
		var out struct {
			Success bool `json:"success"`
			Data    struct {
				Nickname string `json:"nickname"`
			} `json:"data"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil {
			return "", false
		}
		if !out.Success || strings.TrimSpace(out.Data.Nickname) == "" {
			return "", false
		}
		return strings.TrimSpace(out.Data.Nickname), true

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
		var out struct {
			Success bool `json:"success"`
			Data    struct {
				Nickname string `json:"nickname"`
			} `json:"data"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil {
			return "", false
		}
		if !out.Success || strings.TrimSpace(out.Data.Nickname) == "" {
			return "", false
		}
		return strings.TrimSpace(out.Data.Nickname), true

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
		gtk := weiyunGtk(cookieHeader)
		envBody := map[string]any{
			"req_header": map[string]any{"cmd": "DiskUserInfoGet", "main_v": 11, "sub_v": 1, "encrypt": 0, "msg_seq": time.Now().Unix() & 0x7fffffff, "source": 30111},
			"req_body":   map[string]any{"ReqMsg_body": map[string]any{"ext_req_head": map[string]any{}, ".weiyun.DiskUserInfoGetMsgReq_body": map[string]any{}}},
		}
		rawEnv, _ := json.Marshal(envBody)
		outer, _ := json.Marshal(map[string]string{"data": string(rawEnv)})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://www.weiyun.com/webapp/json/weiyunQdiskClient/DiskUserInfoGet?g_tk="+url.QueryEscape(gtk), bytes.NewReader(outer))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookieHeader)
		req.Header.Set("Origin", "https://www.weiyun.com")
		req.Header.Set("Referer", "https://www.weiyun.com/disk")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		rawInfo, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		s := string(rawInfo)
		if resp.StatusCode != 200 || (!strings.Contains(s, `"main_dir_key"`) && !strings.Contains(s, `"retcode":0`)) {
			return "", false
		}
		nick := "腾讯微云账号"
		if idx := strings.Index(s, `"user_name":"`); idx > 0 {
			rest := s[idx+13:]
			if end := strings.Index(rest, `"`); end > 0 {
				if v := strings.TrimSpace(rest[:end]); v != "" {
					nick = v
				}
			}
		}
		return nick, true

	case "wopan":
		woToken, woCookie := extractWopanCred(cookieHeader)
		if woToken == "" && woCookie == "" {
			return "", false
		}
		payload, _ := json.Marshal(map[string]any{
			"header": map[string]any{"key": "QueryAllFiles", "resTime": time.Now().UnixMilli(), "reqSeq": time.Now().Unix() & 0x7fffffff, "channel": "wohome", "clientId": "1001000035", "version": "1.0.0", "token": woToken},
			"body":   map[string]any{"parentDirectoryId": "0", "pageNum": 0, "pageSize": 1, "sortRule": 0},
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://panservice.mail.wo.cn/wohome/dispatcher", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if woToken != "" {
			req.Header.Set("accessToken", woToken)
		}
		if woCookie != "" {
			req.Header.Set("Cookie", woCookie)
		}
		req.Header.Set("Origin", "https://pan.wo.cn")
		req.Header.Set("Referer", "https://pan.wo.cn/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		var wr struct {
			STATUS string `json:"STATUS"`
			RSP    struct {
				RSPCode string `json:"RSP_CODE"`
			} `json:"RSP"`
		}
		if resp.StatusCode != 200 || json.Unmarshal(rawResp, &wr) != nil {
			return "", false
		}
		if wr.STATUS != "200" && wr.RSP.RSPCode != "0000" && !strings.Contains(string(rawResp), `"files"`) {
			return "", false
		}
		return "联通沃盘账号", true

	case "ctfile":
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
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", false
		}
		return "城通网盘账号", true

	case "pan123":
		tok := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookieHeader), "Bearer "))
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://yun.123pan.cn/b/api/user/info", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Platform", "web")
		req.Header.Set("App-Version", "3")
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
		tok := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cookieHeader), "Bearer "))
		if at, _, _ := parseAliyunSession(tok); at != "" {
			tok = at
		}
		devID := "78a70629a2b17d0b4302317ffa94807a"
		capTok := r.initXunleiCaptcha(ctx, devID, "GET:/drive/v1/files")
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api-pan.xunlei.com/drive/v1/files?limit=1", nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("X-Client-Id", "Xp6vsxz_7IYVw2BB")
		req.Header.Set("X-Device-Id", devID)
		if capTok != "" {
			req.Header.Set("X-Captcha-Token", capTok)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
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
		body, _ := json.Marshal(map[string]any{"parentId": "", "pageSize": 1, "orderBy": 0, "sortType": 0})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.guangyapan.com/userres/v1/file/get_file_list", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := cl.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", false
		}
		return "光鸭网盘账号", true

	case "ilanzou", "feijipan":
		// 已通过严格非游客 20+ 位 Token 初筛
		return "", true

	case "c139", "lanzou", "pixiv":
		// 已通过严格非游客字段校验（c139 authorization / lanzou phpdisk_info / pixiv <uid>_<token>）
		return "", true

	default:
		return "", false
	}
}

package parser

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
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
	default:
		// 迅雷 / 123 / 光鸭 / 小飞机 / 蓝奏优享 / GitHub 等非纯 Cookie 登录平台绝不自动靠任意 Cookie 放行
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

	case "c139", "lanzou", "pixiv":
		// 已通过严格非游客字段校验（c139 authorization / lanzou phpdisk_info / pixiv <uid>_<token>）
		return "", true

	default:
		return "", false
	}
}

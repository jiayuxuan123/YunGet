package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

const (
	c139ShareCodeInfoURL    = "https://share-kd-njs.yun.139.com/yun-share/richlifeApp/devapp/IOutLink"
	c139ShareCodeGeneralURL = "https://share-kd-njs.yun.139.com/yun-share/richlifeApp/devapp/saes_CYOutLink.IOutLink"
	c139ShareCodeChannel    = "10000023"
	c139ShareCodeMMSource   = "021"
	c139ShareCodeAppDevInfo = "||3|13.2.4|||||android 14|1080X2400|zh-cn|||"
	c139ShareCodeAppUA      = "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"

	xunleiJumpAPI     = "https://api-shoulei-ssl.xunlei.com/xlppc.searcher.api/jump"
	xunleiJumpOrigin  = "https://sl-m-ssl.xunlei.com"
	xunleiJumpReferer = "https://sl-m-ssl.xunlei.com/"
	xunleiJumpUA      = "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/108.0.5359.215 Safari/537.36 TBC/1.3.3.999 Thunder/12.4.4.3740"
	xunleiMaxCmdRunes = 64
	xunleiDecorations = "「」『』【】《》〈〉“”‘’\"'`()（）[]{}<>.,，。;；:：!！?？、|#￥$"

	starSeaResolveURL  = "https://starsea-api.qwq.pics/api/resolve"
	starSeaAPIKey      = "8bfbe163c670ae500aca5f3b2f060ecc8463e1eb1691ba8d"
	starSeaMaxCmdRunes = 120
)

var (
	c139ShareCodeAESKey = []byte("2olBaQGYnEKoStYomsd1n7ax")

	reC139KoulingWrapped = regexp.MustCompile(`/\*([\p{L}\p{N}_-]{1,64}):/`)
	reC139KoulingBare9   = regexp.MustCompile(`^[\p{Han}]{9}$`)
	reKoulingExplicitPwd = regexp.MustCompile(`(?i)(?:提取码|访问码|密码)\s*[：:]\s*([A-Za-z0-9]{4,8})`)
	reXunleiJumpShareID  = regexp.MustCompile(`(?i)pan\.xunlei\.com/s/([A-Za-z0-9_-]+)`)
	reXunleiJumpPwd      = regexp.MustCompile(`[?&]pwd=([A-Za-z0-9]+)`)
	reUCToken            = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])uc(?:[^a-z0-9]|$)`)
	reQuarkMachCode      = regexp.MustCompile(`(?:/~|\~/)?[A-Za-z0-9_-]{6,}(?:~/|/~)?`)
	reQuarkDelimCode     = regexp.MustCompile(`/~[A-Za-z0-9_-]{4,}~/`)
)

func hasUCToken(s string) bool {
	return reUCToken.MatchString(s)
}

func hasAnySubstr(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func hasXunleiKoulingSignal(raw string) bool {
	if hasAnySubstr(raw, "「", "」", "『", "』", "【", "】", "#", "￥", "$", "迅雷", "口令", "复制这段", "复制此段", "复制本段", "提取码", "访问码") {
		return true
	}
	return false
}

func hasStarSeaKoulingSignal(raw string) bool {
	if hasUCToken(raw) {
		return true
	}
	return hasAnySubstr(raw,
		"夸克", "口令", "叩苓", "扣令", "口怜", "复制这段", "复制此段", "复制本段", "咐置", "提取码", "访问码",
		"/~", "~/", "#", "￥", "$", "「", "」", "『", "』", "【", "】",
	)
}

// C139Kouling 表示已识别的 139 云盘口令（CodeType: 1=普通, 2=纯中文）。
type C139Kouling struct {
	Code     string
	CodeType int
	Password string
}

func isHanRune(r rune) bool {
	return r >= 0x4E00 && r <= 0x9FFF
}

func hasHanRune(s string) bool {
	for _, r := range s {
		if isHanRune(r) {
			return true
		}
	}
	return false
}

func isAllHanRunes(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !isHanRune(r) {
			return false
		}
	}
	return true
}

// ParseC139Kouling 识别 139 云盘口令（/*...:/ 或排除他盘关键词后的纯 9 位中文口令）。
func ParseC139Kouling(text string) *C139Kouling {
	pwd := ""
	if m := reKoulingExplicitPwd.FindStringSubmatch(text); len(m) > 1 {
		pwd = m[1]
	}
	if m := reC139KoulingWrapped.FindStringSubmatch(text); len(m) > 1 {
		code := strings.TrimSpace(m[1])
		if code != "" {
			ct := 1
			if isAllHanRunes(code) {
				ct = 2
			}
			return &C139Kouling{Code: code, CodeType: ct, Password: pwd}
		}
	}
	trimmed := strings.TrimSpace(text)
	if !strings.Contains(trimmed, "夸克") && !strings.Contains(trimmed, "迅雷") && !hasUCToken(trimmed) && reC139KoulingBare9.MatchString(trimmed) {
		return &C139Kouling{Code: trimmed, CodeType: 2, Password: pwd}
	}
	return nil
}

// NormalizeXunleiKouling 去掉迅雷口令两侧空白、装饰符号与口令引导前缀。
func NormalizeXunleiKouling(text string) string {
	t := strings.TrimSpace(text)
	t = strings.Trim(t, xunleiDecorations)
	t = strings.TrimSpace(t)
	for _, pref := range []string{"迅雷口令", "口令"} {
		if strings.HasPrefix(t, pref) {
			rest := strings.TrimSpace(strings.TrimPrefix(t, pref))
			if strings.HasPrefix(rest, ":") || strings.HasPrefix(rest, "：") {
				t = strings.TrimSpace(strings.Trim(rest, xunleiDecorations))
				break
			}
		}
	}
	return strings.TrimSpace(t)
}

// LooksLikeXunleiKouling 判断文本是否符合迅雷中文口令形态（需含真实口令标识、短文本、仅字母数字汉字、至少含 1 个汉字）。
func LooksLikeXunleiKouling(text string) bool {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return false
	}
	low := strings.ToLower(raw)
	if strings.Contains(low, "http://") || strings.Contains(low, "https://") {
		return false
	}
	if strings.Contains(raw, "夸克") || hasUCToken(raw) {
		return false
	}
	if !hasXunleiKoulingSignal(raw) {
		return false
	}
	t := NormalizeXunleiKouling(raw)
	if t == "" {
		return false
	}
	runes := []rune(t)
	if len(runes) > xunleiMaxCmdRunes {
		return false
	}
	hasHan := false
	for _, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
		if isHanRune(r) {
			hasHan = true
		}
	}
	return hasHan
}

// BuildXunleiJumpURL 构造迅雷口令跳转查询 URL。
func BuildXunleiJumpURL(keyword string) string {
	return fmt.Sprintf("%s?noredirect=1&t=20&wd=%s&tn=15007414_5_dg&src=lm&ls=sm3016480&lm_extend=%s",
		xunleiJumpAPI, url.QueryEscape(keyword), url.QueryEscape("ctype:31"))
}

// XunleiShareURLFromLocation 从跳转响应的 location 中提取干净的迅雷分享链接。
func XunleiShareURLFromLocation(location string) string {
	if strings.TrimSpace(location) == "" {
		return ""
	}
	m := reXunleiJumpShareID.FindStringSubmatch(location)
	if len(m) < 2 {
		return ""
	}
	sid := m[1]
	if pm := reXunleiJumpPwd.FindStringSubmatch(location); len(pm) > 1 {
		return fmt.Sprintf("https://pan.xunlei.com/s/%s?pwd=%s", sid, pm[1])
	}
	return "https://pan.xunlei.com/s/" + sid
}

// LooksLikeStarSeaCommand 判断是否可按夸克/UC 中文口令请求星海换链接口。
func LooksLikeStarSeaCommand(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	if len([]rune(t)) > starSeaMaxCmdRunes {
		return false
	}
	low := strings.ToLower(t)
	if strings.Contains(low, "http://") || strings.Contains(low, "https://") {
		return false
	}
	if !hasStarSeaKoulingSignal(t) {
		return false
	}
	return hasHanRune(t) || reQuarkDelimCode.MatchString(t)
}

// StarSeaShareLinkFor 根据平台标识与 pwd_id 拼出标准夸克/UC 分享链接。
func StarSeaShareLinkFor(platform, pwdID string) string {
	if strings.EqualFold(strings.TrimSpace(platform), "uc") {
		return "https://drive.uc.cn/s/" + pwdID
	}
	return "https://pan.quark.cn/s/" + pwdID
}

// DetectKouling 在纯文本未包含 URL 时识别 139 / 迅雷 / 夸克 / UC 中文口令。
func DetectKouling(trimmed string) *ParsedLink {
	if c := ParseC139Kouling(trimmed); c != nil {
		return &ParsedLink{
			Kind:     KindCommand,
			Platform: "c139",
			ShareID:  c.Code,
			Password: c.Password,
			RawURL:   trimmed,
		}
	}
	pwd := ""
	if m := reKoulingExplicitPwd.FindStringSubmatch(trimmed); len(m) > 1 {
		pwd = m[1]
	}
	if LooksLikeXunleiKouling(trimmed) {
		return &ParsedLink{
			Kind:     KindCommand,
			Platform: "xunlei",
			ShareID:  NormalizeXunleiKouling(trimmed),
			Password: pwd,
			RawURL:   trimmed,
		}
	}
	if LooksLikeStarSeaCommand(trimmed) {
		plat := "quark"
		if hasUCToken(trimmed) {
			plat = "uc"
		}
		return &ParsedLink{
			Kind:     KindCommand,
			Platform: plat,
			ShareID:  trimmed,
			Password: pwd,
			RawURL:   trimmed,
		}
	}
	return nil
}

func escapeXMLText(s string) string {
	repl := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return repl.Replace(s)
}

func escapeXMLCdata(s string) string {
	return "<![CDATA[" + strings.ReplaceAll(s, "]]>", "]]]]><![CDATA[>") + "]]>"
}

func buildC139KoulingInfoXML(cmd *C139Kouling, account, password string) string {
	isPwd := 0
	if strings.TrimSpace(password) != "" {
		isPwd = 1
	}
	return fmt.Sprintf(`<getOutLinkInfoV6><getOutLinkInfoReq><account>%s</account><bNum>1</bNum><caSrt>0</caSrt><coSrt>0</coSrt><eNum>100</eNum><isPasswd>%d</isPasswd><passwd>%s</passwd><linkCode>%s</linkCode><linkCodeType>%d</linkCodeType><pCaID>%s</pCaID><srtDr>1</srtDr></getOutLinkInfoReq></getOutLinkInfoV6>`,
		escapeXMLText(account), isPwd, escapeXMLCdata(password), escapeXMLCdata(cmd.Code), cmd.CodeType, escapeXMLCdata("root"))
}

func buildC139KoulingGeneralXML(cmd *C139Kouling, account, password string) string {
	return fmt.Sprintf(`<getOutLinkGeneralV4><getOutLinkGeneralReq><account>%s</account><linkID></linkID><passwd>%s</passwd><pCaID>%s</pCaID><caSrt>0</caSrt><coSrt>0</coSrt><srtDr>1</srtDr><bNum>1</bNum><eNum>100</eNum><isLinkCode>0</isLinkCode><linkCode>%s</linkCode><linkCodeType>%d</linkCodeType></getOutLinkGeneralReq></getOutLinkGeneralV4>`,
		escapeXMLText(account), escapeXMLCdata(password), escapeXMLCdata("root"), escapeXMLCdata(cmd.Code), cmd.CodeType)
}

type c139KoulingInfoXMLResp struct {
	ResultCode string `xml:"resultCode,attr"`
	Desc       string `xml:"desc,attr"`
	Res        struct {
		LkName   string `xml:"lkName"`
		Password string `xml:"password"`
	} `xml:"getOutLinkInfoRes"`
}

type c139KoulingGeneralXMLResp struct {
	ResultCode string `xml:"resultCode,attr"`
	Desc       string `xml:"desc,attr"`
	OutLink    struct {
		URL    string `xml:"url"`
		LinkID string `xml:"linkID"`
		LkName string `xml:"lkName"`
	} `xml:"outLink"`
}

func (r *Resolver) postC139ShareCodeXML(ctx context.Context, endpoint, bodyXML, authorization string) (string, error) {
	enc, err := C139EncryptBody(bodyXML, c139ShareCodeAESKey)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(enc))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "text/xml; charset=UTF-8")
	req.Header.Set("hcy-cool-flag", "1")
	req.Header.Set("type-factory", "0")
	req.Header.Set("Accept-Charset", "UTF-8")
	req.Header.Set("Accept-Language", "zh-CN")
	req.Header.Set("x-DeviceInfo", c139ShareCodeAppDevInfo)
	req.Header.Set("x-yun-client-info", c139ShareCodeAppDevInfo)
	req.Header.Set("x-yun-app-channel", c139ShareCodeChannel)
	req.Header.Set("x-huawei-channelSrc", c139ShareCodeChannel)
	req.Header.Set("x-MM-Source", c139ShareCodeMMSource)
	req.Header.Set("x-SvcType", "1")
	req.Header.Set("x-NetType", "1")
	req.Header.Set("x-yun-user-agent", c139ShareCodeAppUA)
	req.Header.Set("User-Agent", uaMobileAndroid)
	req.Header.Set("Origin", "https://yun.139.com")
	req.Header.Set("Referer", "https://yun.139.com/")
	if strings.TrimSpace(authorization) != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("139 云盘口令解析失败（HTTP %d）", resp.StatusCode)
	}
	text := string(raw)
	if strings.HasPrefix(strings.TrimSpace(text), "<") {
		return text, nil
	}
	dec, err := C139DecryptBody(text, c139ShareCodeAESKey)
	if err != nil {
		return "", fmt.Errorf("139 云盘口令解析失败：响应解密失败（%w）", err)
	}
	return dec, nil
}

func (r *Resolver) resolveC139Kouling(ctx context.Context, cmd *C139Kouling, cookie string) (string, string, error) {
	auth := ""
	if strings.TrimSpace(cookie) != "" {
		a := extractC139Authorization(cookie)
		if strings.HasPrefix(a, "Basic ") {
			auth = a
		}
	}
	account := extractC139Account(cookie, auth)

	infoXML, err := r.postC139ShareCodeXML(ctx, c139ShareCodeInfoURL, buildC139KoulingInfoXML(cmd, account, cmd.Password), auth)
	if err != nil {
		return "", "", err
	}
	var info c139KoulingInfoXMLResp
	if err := xml.Unmarshal([]byte(infoXML), &info); err != nil {
		return "", "", fmt.Errorf("139 云盘口令解析失败：响应 XML 格式异常")
	}
	if info.ResultCode != "" && info.ResultCode != "0" {
		desc := strings.TrimSpace(info.Desc)
		if desc != "" {
			return "", "", fmt.Errorf("139 云盘口令解析失败：%s（%s）", desc, info.ResultCode)
		}
		return "", "", fmt.Errorf("139 云盘口令解析失败（%s）", info.ResultCode)
	}
	pwd := cmd.Password
	if pwd == "" {
		pwd = strings.TrimSpace(info.Res.Password)
	}

	genXML, err := r.postC139ShareCodeXML(ctx, c139ShareCodeGeneralURL, buildC139KoulingGeneralXML(cmd, account, pwd), auth)
	if err != nil {
		return "", "", err
	}
	var gen c139KoulingGeneralXMLResp
	if err := xml.Unmarshal([]byte(genXML), &gen); err != nil {
		return "", "", fmt.Errorf("139 云盘口令解析失败：分享链接 XML 格式异常")
	}
	if gen.ResultCode != "" && gen.ResultCode != "0" {
		desc := strings.TrimSpace(gen.Desc)
		if desc != "" {
			return "", "", fmt.Errorf("139 云盘口令解析失败：%s（%s）", desc, gen.ResultCode)
		}
		return "", "", fmt.Errorf("139 云盘口令解析失败（%s）", gen.ResultCode)
	}
	shareURL := strings.TrimSpace(gen.OutLink.URL)
	if shareURL == "" {
		return "", "", fmt.Errorf("139 云盘口令解析失败：未返回分享链接")
	}
	return shareURL, pwd, nil
}

func (r *Resolver) resolveXunleiKouling(ctx context.Context, keyword string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BuildXunleiJumpURL(keyword), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", xunleiJumpUA)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Origin", xunleiJumpOrigin)
	req.Header.Set("Referer", xunleiJumpReferer)
	req.Header.Set("Accept-Language", "zh-CN")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("迅雷口令解析失败（HTTP %d）", resp.StatusCode)
	}
	var out struct {
		Location string `json:"location"`
		Ext      struct {
			KoulingType string `json:"kouling_type"`
		} `json:"ext"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("迅雷口令解析失败：响应格式异常")
	}
	if out.Ext.KoulingType != "share_page" {
		return "", fmt.Errorf("口令「%s」没有对应的网盘分享", keyword)
	}
	shareURL := XunleiShareURLFromLocation(out.Location)
	if shareURL == "" {
		return "", fmt.Errorf("口令「%s」没有对应的网盘分享", keyword)
	}
	return shareURL, nil
}

func (r *Resolver) resolveStarSeaKouling(ctx context.Context, command, passcode string) (string, error) {
	payload := map[string]any{
		"clipboard": command,
		"platform":  "auto",
		"step":      "parse",
	}
	if strings.TrimSpace(passcode) != "" {
		payload["passcode"] = strings.TrimSpace(passcode)
	}
	rawBody, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, starSeaResolveURL, bytes.NewReader(rawBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("X-API-Key", starSeaAPIKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		Success bool   `json:"success"`
		Msg     string `json:"msg"`
		Data    struct {
			Platform string `json:"platform"`
			PwdID    string `json:"pwdId"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || !out.Success {
		if strings.TrimSpace(out.Msg) != "" {
			return "", fmt.Errorf("%s", strings.TrimSpace(out.Msg))
		}
		switch resp.StatusCode {
		case 400:
			return "", fmt.Errorf("口令为空或格式不对")
		case 401:
			return "", fmt.Errorf("口令解析服务鉴权失败")
		case 413:
			return "", fmt.Errorf("口令过长")
		case 429:
			return "", fmt.Errorf("口令解析服务限流，请稍后再试")
		default:
			return "", fmt.Errorf("口令解析失败（HTTP %d）", resp.StatusCode)
		}
	}
	if strings.TrimSpace(out.Data.PwdID) == "" {
		return "", fmt.Errorf("口令解析失败：未取到分享 ID")
	}
	return StarSeaShareLinkFor(out.Data.Platform, strings.TrimSpace(out.Data.PwdID)), nil
}

func (r *Resolver) resolveKouling(ctx context.Context, parsed *ParsedLink, manualPwd string, cookies map[string]string) ([]ResolvedItem, string, error) {
	var shareURL, pwd string
	var err error

	switch parsed.Platform {
	case "c139":
		cmd := ParseC139Kouling(parsed.RawURL)
		if cmd == nil {
			cmd = &C139Kouling{Code: parsed.ShareID, CodeType: 1, Password: parsed.Password}
			if isAllHanRunes(cmd.Code) {
				cmd.CodeType = 2
			}
		}
		if manualPwd != "" {
			cmd.Password = manualPwd
		}
		shareURL, pwd, err = r.resolveC139Kouling(ctx, cmd, cookies["c139"])
		if err != nil {
			return nil, "", err
		}

	case "xunlei":
		shareURL, err = r.resolveXunleiKouling(ctx, parsed.ShareID)
		if err != nil && LooksLikeStarSeaCommand(parsed.RawURL) {
			if ssURL, ssErr := r.resolveStarSeaKouling(ctx, parsed.RawURL, manualPwd); ssErr == nil {
				shareURL = ssURL
				err = nil
			}
		}
		if err != nil {
			return nil, "", err
		}

	default:
		shareURL, err = r.resolveStarSeaKouling(ctx, parsed.RawURL, manualPwd)
		if err != nil {
			return nil, "", err
		}
	}

	next := Detect(shareURL)
	if next == nil || next.Kind != KindShare {
		return nil, "", fmt.Errorf("口令换取的分享链接无效：%s", shareURL)
	}
	if manualPwd != "" {
		next.Password = manualPwd
	} else if next.Password == "" && pwd != "" {
		next.Password = pwd
	} else if next.Password == "" && parsed.Password != "" {
		next.Password = parsed.Password
	}
	*parsed = *next

	switch parsed.Platform {
	case "c139":
		return r.resolveC139Share(ctx, parsed)
	case "xunlei":
		return r.resolveXunleiShare(ctx, parsed, cookies["xunlei"])
	case "quark":
		return r.resolveQuarkShare(ctx, parsed, cookies["quark"])
	case "uc":
		return r.resolveUCShare(ctx, parsed, cookies["uc"])
	default:
		return nil, "", fmt.Errorf("暂不支持口令平台 %s", parsed.Platform)
	}
}

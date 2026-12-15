package parser

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rc4"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	baiduAppVersion = "13.15.4"
	baiduAppUA      = "netdisk;13.15.4;piano;android-android;16;JSbridge4.4.0;jointBridge;1.1.0;"
	baiduSapiUA     = "tpl:netdisk;android_sapi_v9.0.0.0.3"
	baiduSapiKey    = "0c2d71b9d3aee3947c59a7480df05e85"

	xunleiWebClientID = "Xqp0kJBXWhwaTpB6"
	xunleiAppClientID = "Xp6vsxz_7IYVw2BB"
	xunleiAppUA       = "ANDROID-com.xunlei.downloadprovider/8.31.0.9726 netWorkType/5G appid/40 deviceName/Xiaomi_M2004j7ac deviceModel/M2004J7AC OSVersion/12 protocolVersion/301 platformVersion/10 sdkVersion/512000 Oauth2Client/0.9 (Linux 4_14_186-perf-gddfs8vbb238b) (JAVA 0)"
)

var (
	xunleiWebSalts19310 = []string{
		"DVM8BRQfJWDsIE0JbH5GCUM0z0jU1yGymBTj4Eyloazv1F+w0G7ig",
		"T",
		"a1fUxfjOO1/dW++DpGupRgw9P93L",
		"aktKbp+/lQc3MvlMHIupt65LjAgJOL6ttMFvTKK+7+WKubSf9rT",
		"SB/ne9FQUnQmWz4Wuv9KqKfGOBOCUubpHpECxOHfD4hNoMclYA2Yq",
		"sOZFBQ8IMFy3OFjAIf/eA65iqFvS9TIKzLyrhiT6",
		"ZhJdLgL7MGh2GanboB0yk",
		"Osf",
		"v",
	}
	xunleiWebSalts1939 = []string{
		"nSRZ+dnDOmo6D1T2nSKYP2qJ",
		"IYXEGQcnn9EPsfbBGN7mOTeo",
		"KsNB42qr58JR7sZw/ZJpH+cy2",
		"GxVMxHYFNwWCjtPE",
		"+QoEaqp",
		"hsCZLjlslE/6v6uziIzGCnw7mL",
		"1X5EmnTRduq9YHHJrna",
		"vtWp5chbRbIiVvNn+l",
		"Zfk0F",
		"l",
		"Wj+LeMfybKPoZep3m6T3k",
		"lybzZGLYzhgBwM3CDO",
		"7oNGgod8jui69+Z",
		"pGW",
		"+gjRQKugSO3PXtWKa31cYZKI+z",
	}
)

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func baiduSortedForm(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		ek := strings.NewReplacer("+", "%20", "%7E", "~").Replace(url.QueryEscape(k))
		ev := strings.NewReplacer("+", "%20", "%7E", "~").Replace(url.QueryEscape(m[k]))
		parts = append(parts, ek+"="+ev)
	}
	return strings.Join(parts, "&")
}

func isAllowedBaiduDownloadURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Fragment != "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "baidu.com" || strings.HasSuffix(h, ".baidu.com") ||
		h == "baidupcs.com" || strings.HasSuffix(h, ".baidupcs.com") ||
		h == "baidubce.com" || strings.HasSuffix(h, ".baidubce.com")
}

var baiduTempCleanupDelay = 15 * time.Second

func (r *Resolver) getBaiduBdstoken(ctx context.Context, cookie string) (string, error) {
	u := "https://pan.baidu.com/api/gettemplatevariable?clienttype=0&app_id=250528&web=1&fields=" + url.QueryEscape(`["bdstoken"]`)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", uaChromeDesktop)
	resp, err := r.Client.Do(req)
	if err == nil {
		defer resp.Body.Close()
		var tr struct {
			Errno  int `json:"errno"`
			Result struct {
				Bdstoken string `json:"bdstoken"`
			} `json:"result"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tr) == nil && tr.Errno == 0 && strings.TrimSpace(tr.Result.Bdstoken) != "" {
			return strings.TrimSpace(tr.Result.Bdstoken), nil
		}
	}
	if tok := strings.TrimSpace(ParseCookieMap(cookie)["bdstoken"]); tok != "" {
		return tok, nil
	}
	return "", fmt.Errorf("获取百度 bdstoken 失败，请重新登录")
}

func (r *Resolver) ensureBaiduTempDir(ctx context.Context, cookie, bdstoken string) string {
	const tempDir = "/YunGet_Temp"
	listURL := "https://pan.baidu.com/api/list?channel=chunlei&clienttype=0&app_id=250528&order=time&desc=1&showempty=0&web=1&page=1&num=100&dir=%2F"
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Referer", "https://pan.baidu.com/disk/main")
	if resp, err := r.Client.Do(req); err == nil {
		var lr struct {
			Errno int `json:"errno"`
			List  []struct {
				Path  string      `json:"path"`
				IsDir json.Number `json:"isdir"`
			} `json:"list"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&lr)
		resp.Body.Close()
		for _, it := range lr.List {
			if it.IsDir.String() == "1" && it.Path == tempDir {
				return tempDir
			}
		}
	}
	createURL := "https://pan.baidu.com/api/create?a=commit&channel=chunlei&web=1&app_id=250528&clienttype=0&bdstoken=" + url.QueryEscape(bdstoken)
	body := "path=" + url.QueryEscape(tempDir) + "&isdir=1&size&block_list=%5B%5D&method=post&dataType=json"
	creq, _ := http.NewRequestWithContext(ctx, http.MethodPost, createURL, strings.NewReader(body))
	creq.Header.Set("Cookie", cookie)
	creq.Header.Set("User-Agent", baiduAppUA)
	creq.Header.Set("Referer", "https://yun.baidu.com/disk/main")
	creq.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	if cresp, err := r.Client.Do(creq); err == nil {
		var cr struct {
			Errno int `json:"errno"`
		}
		_ = json.NewDecoder(io.LimitReader(cresp.Body, 1<<20)).Decode(&cr)
		cresp.Body.Close()
		if cr.Errno == 0 {
			return tempDir
		}
	}
	return "/"
}

func (r *Resolver) transferBaiduShare(ctx context.Context, cookie, bdstoken, shareID, uk, sekey, fsID, toDir string) (string, string, error) {
	u := fmt.Sprintf("https://pan.baidu.com/share/transfer?shareid=%s&from=%s&channel=chunlei&ondup=newcopy&web=1&app_id=250528&bdstoken=%s&clienttype=0",
		url.QueryEscape(shareID), url.QueryEscape(uk), url.QueryEscape(bdstoken))
	if sekey != "" {
		u += "&sekey=" + sekey
	}
	body := "fsidlist=" + url.QueryEscape(fmt.Sprintf(`["%s"]`, fsID)) + "&path=" + url.QueryEscape(toDir)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(body))
	req.Header.Set("Cookie", replaceCookieKey(cookie, "BDCLND", sekey))
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Origin", "https://pan.baidu.com")
	req.Header.Set("Referer", "https://pan.baidu.com/s/")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var tr struct {
		Errno int `json:"errno"`
		Extra struct {
			List []struct {
				ToFsID json.Number `json:"to_fs_id"`
				To     string      `json:"to"`
			} `json:"list"`
		} `json:"extra"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&tr); err != nil {
		return "", "", err
	}
	if tr.Errno != 0 {
		return "", "", fmt.Errorf("百度分享转存失败（errno=%d %s）", tr.Errno, BaiduErrnoHint(tr.Errno))
	}
	if len(tr.Extra.List) == 0 || tr.Extra.List[0].ToFsID.String() == "" {
		return "", "", fmt.Errorf("百度分享转存失败：未返回新文件")
	}
	newFsID := tr.Extra.List[0].ToFsID.String()
	newPath := strings.TrimSpace(tr.Extra.List[0].To)
	if newPath == "" {
		newPath = strings.TrimRight(toDir, "/") + "/"
	}
	return newFsID, newPath, nil
}

func (r *Resolver) deleteBaiduPath(ctx context.Context, cookie, bdstoken, targetPath string) {
	if strings.TrimSpace(targetPath) == "" || strings.TrimSpace(bdstoken) == "" {
		return
	}
	u := "https://pan.baidu.com/api/filemanager?async=2&onnest=fail&opera=delete&bdstoken=" +
		url.QueryEscape(bdstoken) + "&newVerify=1&clienttype=0&app_id=250528&web=1"
	fl, _ := json.Marshal([]string{targetPath})
	body := "filelist=" + url.QueryEscape(string(fl))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", baiduAppUA)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	if resp, err := r.Client.Do(req); err == nil {
		resp.Body.Close()
	}
}

// resolveBaiduDynamicDownload 对齐文析助手 3 级动态百度取链（SAPI getuinfo + report/user RC4 + SHA1 locatedownload → 普通 locatedownload → filemetas）。
// 遇到百度分享项（ShareID 非空）时自动先静默转存到 /YunGet_Temp → 调 locatedownload → 延迟清理临时转存文件。
func (r *Resolver) resolveBaiduDynamicDownload(ctx context.Context, cookie string, item ResolvedItem) (string, map[string]string, error) {
	bduss := strings.TrimSpace(ParseCookieMap(cookie)["bduss"])
	if bduss == "" {
		return "", nil, fmt.Errorf("请先登录百度网盘")
	}
	var cleanupPath, cleanupBdstoken string
	if strings.TrimSpace(item.ShareID) != "" {
		bdstoken, err := r.getBaiduBdstoken(ctx, cookie)
		if err != nil {
			return "", nil, err
		}
		fsID := strings.TrimSpace(item.FIDToken)
		if fsID == "" {
			fsID = strings.TrimSpace(item.ID)
		}
		if fsID == "" || strings.TrimSpace(item.UserID) == "" {
			return "", nil, fmt.Errorf("百度分享项缺少转存所需的 share_id / uk / fs_id")
		}
		tempDir := r.ensureBaiduTempDir(ctx, cookie, bdstoken)
		newFsID, newPath, err := r.transferBaiduShare(ctx, cookie, bdstoken, item.ShareID, item.UserID, item.ShareToken, fsID, tempDir)
		if err != nil {
			return "", nil, err
		}
		item.ID = newFsID
		item.Path = newPath
		cleanupPath = newPath
		cleanupBdstoken = bdstoken
	}
	devID := strings.ToUpper(md5Hex("yunx|"+bduss)) + "|0"
	bdstoken := md5Hex(bduss)
	baseParams := map[string]string{
		"devuid":     devID,
		"cuid":       devID,
		"freeisp":    "0",
		"queryfree":  "2",
		"apn_id":     "0_0",
		"app_id":     "250528",
		"clienttype": "1",
		"version":    baiduAppVersion,
		"channel":    "",
		"bdstoken":   bdstoken,
	}
	doAppGet := func(endpoint string, q map[string]string, allowMissing bool) (map[string]any, error) {
		full := endpoint + "?" + baiduSortedForm(q)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", baiduAppUA)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if resp.StatusCode == 401 {
			return nil, fmt.Errorf("百度登录已失效，请重新登录")
		}
		var out map[string]any
		if json.Unmarshal(raw, &out) != nil {
			return nil, fmt.Errorf("百度接口响应解析失败（HTTP %d）", resp.StatusCode)
		}
		if ec, ok := out["errno"].(float64); ok && int(ec) != 0 {
			return nil, fmt.Errorf("百度取链失败（errno=%d %s）", int(ec), BaiduErrnoHint(int(ec)))
		}
		if ec, ok := out["error_code"].(float64); ok && int(ec) != 0 {
			return nil, fmt.Errorf("百度取链失败（errno=%d %s）", int(ec), BaiduErrnoHint(int(ec)))
		}
		if !allowMissing && out["errno"] == nil && out["error_code"] == nil {
			return nil, fmt.Errorf("百度接口响应缺少状态码")
		}
		return out, nil
	}

	vipType := ""
	uinfoQ := map[string]string{}
	for k, v := range baseParams {
		uinfoQ[k] = v
	}
	uinfoQ["method"] = "uinfo"
	if member, err := doAppGet("https://pan.baidu.com/rest/2.0/xpan/nas", uinfoQ, false); err == nil {
		vt := fmt.Sprint(member["vip_type"])
		if vt == "0" || vt == "1" || vt == "2" {
			vipType = vt
		}
	}

	locateOnce := func(extra map[string]string) (string, error) {
		q := map[string]string{}
		for k, v := range baseParams {
			q[k] = v
		}
		q["method"] = "locatedownload"
		q["ver"] = "2.0"
		q["check_blue"] = "1"
		q["esl"] = "1"
		q["dtype"] = "0"
		q["ehps"] = "1"
		q["path"] = item.Path
		for k, v := range extra {
			q[k] = v
		}
		res, err := doAppGet("https://d.pcs.baidu.com/rest/2.0/pcs/file", q, true)
		if err != nil {
			return "", err
		}
		arr, _ := res["urls"].([]any)
		fallback := ""
		for _, it := range arr {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			if enc, has := m["encrypt"]; has && fmt.Sprint(enc) != "0" {
				continue
			}
			u, _ := m["url"].(string)
			if !isAllowedBaiduDownloadURL(u) {
				continue
			}
			if strings.HasPrefix(u, "https://") {
				return u, nil
			}
			if fallback == "" {
				fallback = u
			}
		}
		if fallback != "" {
			return fallback, nil
		}
		return "", fmt.Errorf("百度未返回可用下载链接")
	}

	dlHeaders := map[string]string{
		"User-Agent":      baiduAppUA,
		"Referer":         "https://pan.baidu.com/",
		"Accept-Encoding": "identity",
		"Cookie":          cookie,
	}

	scheduleCleanup := func() {
		if cleanupPath == "" {
			return
		}
		p := cleanupPath
		tok := cleanupBdstoken
		ck := cookie
		delay := baiduTempCleanupDelay
		go func() {
			if delay > 0 {
				t := time.NewTimer(delay)
				<-t.C
			}
			cleanCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			r.deleteBaiduPath(cleanCtx, ck, tok, p)
			// 若临时转存目录 /YunGet_Temp 已空，顺手删掉空目录避免堆积
			if strings.HasPrefix(p, "/YunGet_Temp/") {
				chkURL := "https://pan.baidu.com/api/list?channel=chunlei&clienttype=0&app_id=250528&order=time&desc=1&showempty=0&web=1&page=1&num=10&dir=%2FYunGet_Temp"
				if chkReq, err := http.NewRequestWithContext(cleanCtx, http.MethodGet, chkURL, nil); err == nil {
					chkReq.Header.Set("Cookie", ck)
					chkReq.Header.Set("User-Agent", uaChromeDesktop)
					chkReq.Header.Set("Referer", "https://pan.baidu.com/disk/main")
					if chkResp, err := r.Client.Do(chkReq); err == nil {
						var lr struct {
							Errno int               `json:"errno"`
							List  []json.RawMessage `json:"list"`
						}
						decErr := json.NewDecoder(io.LimitReader(chkResp.Body, 512<<10)).Decode(&lr)
						chkResp.Body.Close()
						if decErr == nil && lr.Errno == 0 && len(lr.List) == 0 {
							r.deleteBaiduPath(cleanCtx, ck, tok, "/YunGet_Temp")
						}
					}
				}
			}
		}()
	}

	var lastErr error
	if strings.HasPrefix(item.Path, "/") {
		// Tier 1: SAPI getuinfo + report/user RC4 + SHA1
		if extra, err := r.buildBaiduPreviewParams(ctx, bduss, devID, baseParams, vipType, cookie, doAppGet); err == nil {
			if u, lerr := locateOnce(extra); lerr == nil {
				scheduleCleanup()
				return u, dlHeaders, nil
			} else {
				lastErr = lerr
			}
		} else {
			lastErr = err
		}
		// Tier 2: 普通 locatedownload
		plainExtra := map[string]string{}
		if vipType != "" {
			plainExtra["vip"] = vipType
		}
		if u, lerr := locateOnce(plainExtra); lerr == nil {
			scheduleCleanup()
			return u, dlHeaders, nil
		} else {
			lastErr = lerr
		}
	}

	// Tier 3: filemetas?dlink=1
	if item.ID != "" {
		fmQ := map[string]string{}
		for k, v := range baseParams {
			fmQ[k] = v
		}
		fmQ["dlink"] = "1"
		fmQ["fsids"] = fmt.Sprintf(`["%s"]`, item.ID)
		if res, err := doAppGet("https://pan.baidu.com/api/filemetas", fmQ, false); err == nil {
			if arr, ok := res["info"].([]any); ok && len(arr) > 0 {
				if m, ok := arr[0].(map[string]any); ok {
					if u, _ := m["dlink"].(string); isAllowedBaiduDownloadURL(u) {
						scheduleCleanup()
						return u, dlHeaders, nil
					}
				}
			}
		} else {
			lastErr = err
		}
	}
	if lastErr != nil {
		return "", nil, lastErr
	}
	return "", nil, fmt.Errorf("百度文件缺少路径，请先转存到个人网盘后再下载")
}

func (r *Resolver) buildBaiduPreviewParams(
	ctx context.Context,
	bduss, devID string,
	baseParams map[string]string,
	vipType, cookie string,
	doAppGet func(string, map[string]string, bool) (map[string]any, error),
) (map[string]string, error) {
	form := map[string]string{
		"bduss":       bduss,
		"client":      "android",
		"tpl":         "netdisk",
		"appid":       "1",
		"app_version": baiduAppVersion,
		"sdk_version": "9.0.0.0.3",
		"sdkversion":  "9.0.0.0.3",
		"clientid":    devID,
		"cuid":        devID,
	}
	form["sig"] = md5Hex(baiduSortedForm(form) + "&sign_key=" + baiduSapiKey)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://passport.baidu.com/v2/sapi/center/getuinfo", strings.NewReader(baiduSortedForm(form)))
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", baiduSapiUA)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	var idMap map[string]any
	if json.Unmarshal(raw, &idMap) != nil {
		return nil, fmt.Errorf("SAPI getuinfo 解析失败")
	}
	uid := fmt.Sprint(idMap["uid"])
	if uid == "" || uid == "<nil>" {
		uid = fmt.Sprint(idMap["userid"])
	}
	if uid == "" || uid == "<nil>" {
		return nil, fmt.Errorf("SAPI 未返回 uid")
	}
	ch := "android_16_piano_bd-netdisk_1"
	repQ := map[string]string{}
	for k, v := range baseParams {
		repQ[k] = v
	}
	repQ["channel"] = ch
	repQ["action"] = "ANDROID_ACTIVE_FRONTDESK"
	repQ["timestamp"] = strconv.FormatInt(time.Now().UnixMilli(), 10)
	if vipType != "" {
		repQ["vip"] = vipType
	}
	act, err := doAppGet("https://pan.baidu.com/api/report/user", repQ, false)
	if err != nil {
		return nil, err
	}
	encUinfo, _ := act["uinfo"].(string)
	if encUinfo == "" {
		return nil, fmt.Errorf("report/user 未返回 uinfo")
	}
	rawBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encUinfo))
	if err != nil {
		return nil, err
	}
	c, err := rc4.NewCipher([]byte(uid))
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(rawBytes))
	c.XORKeyStream(plain, rawBytes)
	secret := string(plain)
	if secret == "" {
		return nil, fmt.Errorf("uinfo 解密为空")
	}
	stamp := strconv.FormatInt(time.Now().Unix(), 10)
	randStr := sha1Hex(sha1Hex(bduss) + uid + secret + stamp + devID)
	out := map[string]string{
		"channel": ch,
		"time":    stamp,
		"rand":    randStr,
		"use":     "1",
	}
	if vipType != "" {
		out["vip"] = vipType
	}
	return out, nil
}

// =========================================================================
// 迅雷完整凭据 + 双盐链 Web/App 验证码 + 正确 devicesign
// =========================================================================
type xunleiCred struct {
	AccessToken  string
	RefreshToken string
	ClientID     string
	DeviceID     string
	CaptchaToken string
	UserID       string
	IsWeb        bool
}

func XunleiDeviceSign(devID string) string {
	return "div101." + devID + md5Hex(sha1Hex(devID+"com.xunlei.downloadprovider4034a062aaa22f906fca4fefe9fb3a3021"))
}

func parseXunleiCred(raw string) xunleiCred {
	trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "Bearer "))
	c := xunleiCred{}
	var m map[string]any
	if json.Unmarshal([]byte(trimmed), &m) == nil && m != nil {
		getS := func(keys ...string) string {
			for _, k := range keys {
				if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			}
			return ""
		}
		c.AccessToken = getS("access_token", "accessToken")
		c.RefreshToken = getS("refresh_token", "refreshToken")
		c.ClientID = getS("client_id", "clientId")
		c.DeviceID = getS("device_id", "deviceId")
		c.CaptchaToken = getS("captcha_token", "captchaToken")
		c.UserID = getS("sub", "user_id")
	} else {
		c.AccessToken = trimmed
	}
	if c.UserID == "" && c.AccessToken != "" {
		c.UserID = extractJWTClaim(c.AccessToken, "sub")
	}
	if c.ClientID == "" && c.AccessToken != "" {
		cid := extractJWTClaim(c.AccessToken, "cid")
		if cid == "" {
			cid = extractJWTClaim(c.AccessToken, "client_id")
		}
		c.ClientID = cid
	}
	if c.ClientID == "" {
		c.ClientID = xunleiWebClientID
	}
	c.IsWeb = c.ClientID == xunleiWebClientID
	if c.DeviceID == "" {
		seed := c.UserID
		if seed == "" {
			seed = c.AccessToken
		}
		if seed == "" {
			seed = "yunget-xunlei-default"
		}
		c.DeviceID = md5Hex("yunget-xl:" + seed)
	}
	return c
}

func applyXunleiHeaders(req *http.Request, xc xunleiCred, captchaToken string) {
	if xc.IsWeb {
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("X-Client-Id", xunleiWebClientID)
		req.Header.Set("X-Client-Version", "1.93.10")
	} else {
		req.Header.Set("User-Agent", xunleiAppUA)
		req.Header.Set("X-Client-Id", xunleiAppClientID)
		req.Header.Set("X-Client-Version", "8.31.0.9726")
	}
	req.Header.Set("X-Device-Id", xc.DeviceID)
	req.Header.Set("Origin", "https://pan.xunlei.com")
	req.Header.Set("Referer", "https://pan.xunlei.com/")
	if captchaToken != "" {
		req.Header.Set("X-Captcha-Token", captchaToken)
	}
	if xc.AccessToken != "" {
		req.Header.Set("Authorization", "Bearer "+xc.AccessToken)
	}
}

func computeXunleiWebCaptchaSign(devID, tsMs, version string, salts []string) string {
	h := xunleiWebClientID + version + "pan.xunlei.com" + devID + tsMs
	for _, s := range salts {
		h = md5Hex(h + s)
	}
	return "1." + h
}

func (r *Resolver) initXunleiCaptchaForCred(ctx context.Context, xc xunleiCred, action string) string {
	if !xc.IsWeb {
		return r.initXunleiCaptcha(ctx, xc.DeviceID, action)
	}
	profiles := []struct {
		ver   string
		salts []string
	}{
		{"1.93.10", xunleiWebSalts19310},
		{"1.93.9", xunleiWebSalts1939},
	}
	for _, p := range profiles {
		ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
		payload, _ := json.Marshal(map[string]any{
			"client_id": xunleiWebClientID,
			"action":    action,
			"device_id": xc.DeviceID,
			"meta": map[string]any{
				"username":       "",
				"phone_number":   "",
				"email":          "",
				"package_name":   "pan.xunlei.com",
				"client_version": p.ver,
				"captcha_sign":   computeXunleiWebCaptchaSign(xc.DeviceID, ts, p.ver, p.salts),
				"timestamp":      ts,
				"user_id":        xc.UserID,
			},
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://xluser-ssl.xunlei.com/v1/shield/captcha/init", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
		req.Header.Set("Origin", "https://pan.xunlei.com")
		req.Header.Set("Referer", "https://pan.xunlei.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			continue
		}
		var out struct {
			CaptchaToken string `json:"captcha_token"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 && out.CaptchaToken != "" {
			return out.CaptchaToken
		}
	}
	return r.initXunleiCaptcha(ctx, xc.DeviceID, action)
}

// =========================================================================
// 139 移动云盘 Authorization 自动提取 + APISIX 全套请求头
// =========================================================================
func extractC139Authorization(cookie string) string {
	trimmed := strings.TrimSpace(cookie)
	if strings.HasPrefix(trimmed, "Basic ") {
		return trimmed
	}
	cm := ParseCookieMap(cookie)
	if auth := strings.TrimSpace(cm["authorization"]); auth != "" {
		if dec, err := url.QueryUnescape(auth); err == nil {
			return dec
		}
		return auth
	}
	if at := strings.TrimSpace(cm["auth_token"]); at != "" {
		acct := ""
		if enc := strings.TrimSpace(cm["orches-i-account-encrypt"]); enc != "" {
			if raw, err := base64.StdEncoding.DecodeString(enc); err == nil {
				acct = strings.TrimSpace(string(raw))
			}
		}
		if acct == "" {
			acct = strings.TrimSpace(cm["login_usernumber"])
		}
		if acct != "" {
			return "Basic " + base64.StdEncoding.EncodeToString([]byte("pc:"+acct+":"+at))
		}
	}
	return trimmed
}

func extractC139Account(cookie, auth string) string {
	cm := ParseCookieMap(cookie)
	if enc := strings.TrimSpace(cm["orches-i-account-encrypt"]); enc != "" {
		if raw, err := base64.StdEncoding.DecodeString(enc); err == nil {
			if acct := strings.TrimSpace(string(raw)); acct != "" {
				return acct
			}
		}
	}
	if strings.HasPrefix(auth, "Basic ") {
		if raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(auth, "Basic "))); err == nil {
			parts := strings.Split(string(raw), ":")
			if len(parts) >= 2 && strings.TrimSpace(parts[1]) != "" {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	if acct := strings.TrimSpace(cm["login_usernumber"]); acct != "" {
		return acct
	}
	return ""
}

func applyC139CloudHeaders(req *http.Request, bodyStr, cookie string) {
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	req.Header.Set("Authorization", extractC139Authorization(cookie))
	req.Header.Set("mcloud-sign", c139SignHeader(bodyStr))
	req.Header.Set("mcloud-version", "7.17.9")
	req.Header.Set("mcloud-client", "10701")
	req.Header.Set("mcloud-channel", "1000101")
	req.Header.Set("mcloud-route", "001")
	req.Header.Set("x-yun-module-type", "100")
	req.Header.Set("x-yun-channel-source", "10000034")
	req.Header.Set("x-yun-app-channel", "10000034")
	req.Header.Set("x-huawei-channelSrc", "10000034")
	req.Header.Set("x-yun-api-version", "v1")
	req.Header.Set("x-yun-svc-type", "1")
	req.Header.Set("x-SvcType", "1")
	req.Header.Set("caller", "web")
	req.Header.Set("x-inner-ntwk", "2")
	req.Header.Set("CMS-DEVICE", "default")
	req.Header.Set("x-m4c-src", "10002")
	req.Header.Set("x-m4c-caller", "PC")
	req.Header.Set("X-Deviceinfo", "||9|7.17.9|chrome|116.0.0.0|2cdaf7ada9e353c70eba99092e177991||windows 10||zh-CN|||")
	req.Header.Set("x-yun-client-info", "||9|7.17.9|chrome|116.0.0.0|2cdaf7ada9e353c70eba99092e177991||windows 10||zh-CN|||dW5kZWZpbmVk||")
	req.Header.Set("INNER-HCY-ROUTER-HTTPS", "1")
	req.Header.Set("X-Requested-With", "mark.via")
	req.Header.Set("User-Agent", uaChromeDesktop)
}

// =========================================================================
// 115 分享加密直链（proapi.115.com/app/share/downurl）+ 123 个人/分享直链
// =========================================================================
func (r *Resolver) getPan115ShareDownloadURL(ctx context.Context, shareCode, receiveCode, fileID, cookie string) (string, string, error) {
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	payload, _ := json.Marshal(map[string]string{
		"share_code":   shareCode,
		"receive_code": receiveCode,
		"file_id":      fileID,
	})
	encData, err := Pan115Encode(string(payload), key)
	if err != nil {
		return "", "", err
	}
	form := url.Values{}
	form.Set("data", encData)
	u := fmt.Sprintf("https://proapi.115.com/app/share/downurl?t=%d", time.Now().Unix())
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Referer", "https://115cdn.com/s/"+shareCode)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 115Browser/36.0.1")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var cdnCookies []string
	for _, sc := range resp.Header.Values("Set-Cookie") {
		if pair := strings.TrimSpace(strings.Split(sc, ";")[0]); pair != "" && strings.HasPrefix(strings.ToLower(pair), "acw_tc") {
			cdnCookies = append(cdnCookies, pair)
		}
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var res struct {
		State bool   `json:"state"`
		Msg   string `json:"msg"`
		Data  string `json:"data"`
	}
	if err := json.Unmarshal(body, &res); err != nil || !res.State || res.Data == "" {
		return "", "", fmt.Errorf("115 分享取链失败：%s", res.Msg)
	}
	plain, err := Pan115Decode(res.Data, key)
	if err != nil {
		return "", "", err
	}
	var info struct {
		URL struct {
			URL string `json:"url"`
		} `json:"url"`
		FileURL302 string `json:"file_url_302"`
		FileURL    string `json:"file_url"`
	}
	if err := json.Unmarshal([]byte(plain), &info); err != nil {
		return "", "", err
	}
	dl := info.URL.URL
	if dl == "" {
		dl = info.FileURL302
	}
	if dl == "" {
		dl = info.FileURL
	}
	if dl == "" {
		return "", "", fmt.Errorf("115 分享未返回下载地址")
	}
	return dl, strings.Join(cdnCookies, "; "), nil
}

func decodePan123DownloadURL(raw string) (string, error) {
	if !strings.Contains(strings.ToLower(raw), "download-v2") {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("123 云盘下载地址解析失败")
	}
	p := u.Query().Get("params")
	if p == "" {
		return "", fmt.Errorf("123 云盘 download-v2 缺少 params")
	}
	b, err := base64.StdEncoding.DecodeString(p)
	if err != nil {
		b, err = base64.RawStdEncoding.DecodeString(p)
		if err != nil {
			return "", fmt.Errorf("123 云盘 download-v2 解码失败")
		}
	}
	decoded := strings.TrimSpace(string(b))
	if !strings.HasPrefix(decoded, "http://") && !strings.HasPrefix(decoded, "https://") {
		return "", fmt.Errorf("123 云盘解码地址无效")
	}
	return decoded, nil
}

func (r *Resolver) resolvePan123Download(ctx context.Context, token string, item ResolvedItem) (string, map[string]string, error) {
	parts := strings.SplitN(item.FIDToken, "|", 2)
	s3KeyFlag := ""
	etag := ""
	if len(parts) > 0 {
		s3KeyFlag = parts[0]
	}
	if len(parts) > 1 {
		etag = parts[1]
	}
	fidNum, _ := strconv.ParseInt(item.ID, 10, 64)
	apiPath := "/api/file/download_info"
	endpoint := "https://yun.123pan.cn/api/file/download_info"
	bodyMap := map[string]any{
		"driveId":   0,
		"etag":      etag,
		"fileId":    fidNum,
		"s3keyFlag": s3KeyFlag,
		"type":      0,
		"fileName":  item.Name,
		"size":      item.Size,
	}
	if item.ShareID != "" {
		apiPath = "/b/api/share/download/info"
		endpoint = "https://yun.123pan.cn/b/api/share/download/info"
		bodyMap = map[string]any{
			"ShareKey":  item.ShareID,
			"FileID":    fidNum,
			"S3keyFlag": s3KeyFlag,
			"Size":      item.Size,
			"Etag":      etag,
		}
	}
	bodyBytes, _ := json.Marshal(bodyMap)
	ak, av := Pan123MakeSign(apiPath, time.Now().Unix())
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	if tok := strings.TrimSpace(token); tok != "" {
		if !strings.HasPrefix(strings.ToLower(tok), "bearer ") {
			tok = "Bearer " + tok
		}
		req.Header.Set("Authorization", tok)
	}
	req.Header.Set("platform", "web")
	req.Header.Set("app-version", "3")
	req.Header.Set("auth-key", ak)
	req.Header.Set("auth-value", av)
	req.Header.Set("Origin", "https://yun.123pan.cn")
	req.Header.Set("Referer", "https://yun.123pan.cn/")
	req.Header.Set("User-Agent", uaChromeDesktop)
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	var res struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			DownloadUrl string `json:"DownloadUrl"`
			DownloadURL string `json:"DownloadURL"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&res); err != nil {
		return "", nil, err
	}
	if res.Code != 0 {
		return "", nil, fmt.Errorf("123 云盘取链失败：%s (code=%d)", res.Message, res.Code)
	}
	rawURL := res.Data.DownloadUrl
	if rawURL == "" {
		rawURL = res.Data.DownloadURL
	}
	if rawURL == "" {
		return "", nil, fmt.Errorf("123 云盘未返回下载地址")
	}
	finalURL, err := decodePan123DownloadURL(rawURL)
	if err != nil {
		return "", nil, err
	}
	// 跟随可能存在的 auto_redirect=0 JSON redirect_url
	for hop := 0; hop < 3; hop++ {
		if !strings.Contains(finalURL, "auto_redirect=0") {
			break
		}
		pReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, finalURL, nil)
		pReq.Header.Set("Referer", "https://www.123pan.com/")
		pReq.Header.Set("User-Agent", "Dart/3.12 (dart:io)")
		pResp, perr := r.Client.Do(pReq)
		if perr != nil {
			break
		}
		buf := make([]byte, 8192)
		n, _ := io.ReadFull(pResp.Body, buf)
		pResp.Body.Close()
		var jr struct {
			Data struct {
				RedirectURL string `json:"redirect_url"`
			} `json:"data"`
		}
		if json.Unmarshal(buf[:n], &jr) == nil && strings.HasPrefix(jr.Data.RedirectURL, "http") {
			finalURL = jr.Data.RedirectURL
		} else {
			break
		}
	}
	return finalURL, map[string]string{"Referer": "https://www.123pan.com/", "User-Agent": "Dart/3.12 (dart:io)"}, nil
}

func normalizeGuangYaPhone(phone string) string {
	p := strings.TrimSpace(phone)
	if strings.HasPrefix(p, "+") {
		return p
	}
	digits := strings.TrimPrefix(p, "86")
	if len(digits) == 11 {
		return "+86 " + digits
	}
	return p
}

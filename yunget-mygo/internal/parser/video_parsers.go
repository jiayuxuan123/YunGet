package parser

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	uaChromeDesktop = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	uaIPhoneMobile  = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.6 Mobile/15E148 Safari/604.1"
)

// BrowserPageHTMLFunc 是可选的浏览器页面抓取钩子（桌面端可挂载 CDP 无头/可见浏览器过抖音 acrawler 挑战）。
type BrowserPageHTMLFunc func(ctx context.Context, targetURL string) (html string, finalURL string, cookie string, err error)

// extractInlineJSON 从 HTML 中提取以 marker 开头的平衡 JSON 对象（完整复刻 VideoHttp.extractInlineJson）。
func extractInlineJSON(html, marker string) (string, bool) {
	idx := strings.Index(html, marker)
	if idx < 0 {
		return "", false
	}
	start := strings.IndexByte(html[idx:], '{')
	if start < 0 {
		return "", false
	}
	start += idx
	depth := 0
	inStr := false
	escaped := false
	for i := start; i < len(html); i++ {
		ch := html[i]
		if inStr {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return html[start : i+1], true
			}
		}
	}
	return "", false
}

func (r *Resolver) expandRedirect(ctx context.Context, rawURL string, headers map[string]string) string {
	noRedir := &http.Client{
		Timeout: r.Client.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	cur := rawURL
	for i := 0; i < 5; i++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cur, nil)
		if err != nil {
			return cur
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := noRedir.Do(req)
		if err != nil {
			return cur
		}
		loc := resp.Header.Get("Location")
		resp.Body.Close()
		if resp.StatusCode < 300 || resp.StatusCode >= 400 || loc == "" {
			return cur
		}
		base, err := url.Parse(cur)
		if err != nil {
			return loc
		}
		rel, err := url.Parse(loc)
		if err != nil {
			return loc
		}
		cur = base.ResolveReference(rel).String()
	}
	return cur
}

func (r *Resolver) httpGetText(ctx context.Context, rawURL string, headers map[string]string, followRedirects bool) (string, int, string, http.Header, error) {
	cl := r.Client
	if !followRedirects {
		cl = &http.Client{
			Timeout: r.Client.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", 0, "", nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := cl.Do(req)
	if err != nil {
		return "", 0, "", nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	finalURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return string(body), resp.StatusCode, finalURL, resp.Header, err
}

func truncateFileBase(title, fallback string) string {
	clean := sanitizeName(title)
	runes := []rune(clean)
	if len(runes) > 80 {
		clean = string(runes[:80])
	}
	if strings.TrimSpace(clean) == "" {
		return fallback
	}
	return clean
}

// ---------- 1. AcFun 解析器（1:1 复刻 AcFunParser.kt） ----------

var reAcFunID = regexp.MustCompile(`(?i)acfun\.cn/(?:v/ac|spn\?id=)(\d+)`)

func (r *Resolver) resolveAcFun(ctx context.Context, rawURL, cookie string) ([]ResolvedItem, string, error) {
	m := reAcFunID.FindStringSubmatch(rawURL)
	if len(m) < 2 {
		return nil, "", fmt.Errorf("未识别到 AcFun 视频编号（ac 开头）")
	}
	id := m[1]
	target := fmt.Sprintf("https://www.acfun.cn/v/ac%s?quickViewId=videoInfo_new&ajaxpipe=1", id)
	hdrs := videoHeaders("acfun", "https://www.acfun.cn/", cookie)
	html, status, _, _, err := r.httpGetText(ctx, target, hdrs, true)
	if err != nil {
		return nil, "", err
	}
	if status != 200 {
		return nil, "", fmt.Errorf("AcFun 页面请求失败（HTTP %d）", status)
	}
	raw, ok := extractInlineJSON(html, "window.videoInfo")
	if !ok {
		return nil, "", fmt.Errorf("AcFun 页面未包含 videoInfo（作品可能已删除）")
	}
	unesc := strings.ReplaceAll(raw, `\\"`, `\"`)
	unesc = strings.ReplaceAll(unesc, `\"`, `"`)
	var info struct {
		Title            string `json:"title"`
		CurrentVideoInfo struct {
			KsPlayJSON any `json:"ksPlayJson"`
		} `json:"currentVideoInfo"`
	}
	if err := json.Unmarshal([]byte(unesc), &info); err != nil {
		return nil, "", fmt.Errorf("AcFun 视频信息解析失败: %w", err)
	}
	var ksPlay struct {
		AdaptationSet []struct {
			Representation []struct {
				URL          string `json:"url"`
				QualityLabel string `json:"qualityLabel"`
			} `json:"representation"`
		} `json:"adaptationSet"`
	}
	switch v := info.CurrentVideoInfo.KsPlayJSON.(type) {
	case string:
		_ = json.Unmarshal([]byte(v), &ksPlay)
	case map[string]any:
		if b, err := json.Marshal(v); err == nil {
			_ = json.Unmarshal(b, &ksPlay)
		}
	}
	if len(ksPlay.AdaptationSet) == 0 || len(ksPlay.AdaptationSet[0].Representation) == 0 {
		return nil, "", fmt.Errorf("AcFun 未返回可用的 HLS 视频流")
	}
	reps := ksPlay.AdaptationSet[0].Representation
	pick := reps[0]
	if len(reps) > 3 && reps[3].URL != "" {
		pick = reps[3]
	}
	quality := pick.QualityLabel
	if quality == "" {
		quality = "720P"
	}
	base := truncateFileBase(info.Title, "AcFun_"+id)
	return []ResolvedItem{{
		ID:       "ac" + id,
		Name:     base + ".mp4",
		URL:      pick.URL,
		Platform: "acfun",
		IsHLS:    true,
		Quality:  quality,
		Headers:  hdrs,
	}}, fmt.Sprintf("AcFun 视频解析成功：%s（HLS %s）", info.Title, quality), nil
}

// ---------- 2. 快手解析器（1:1 复刻 KuaishouParser.kt） ----------

func (r *Resolver) resolveKuaishou(ctx context.Context, rawURL, cookie string) ([]ResolvedItem, string, error) {
	hdrs := map[string]string{
		"User-Agent": uaIPhoneMobile,
		"Referer":    "https://v.kuaishou.com/",
	}
	if cookie != "" {
		hdrs["Cookie"] = cookie
	}
	pageURL := r.expandRedirect(ctx, rawURL, hdrs)
	pageURL = strings.ReplaceAll(pageURL, "/fw/long-video/", "/fw/photo/")
	html, status, _, _, err := r.httpGetText(ctx, pageURL, hdrs, true)
	if err != nil {
		return nil, "", err
	}
	if status != 200 {
		return nil, "", fmt.Errorf("快手作品页请求失败（HTTP %d）", status)
	}
	raw, ok := extractInlineJSON(html, "window.INIT_STATE")
	if !ok {
		return nil, "", fmt.Errorf("快手页面里没有 window.INIT_STATE（作品可能已删除或触发验证）")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &root); err != nil {
		return nil, "", fmt.Errorf("快手 INIT_STATE 解析失败: %w", err)
	}
	type ksPhoto struct {
		PhotoID    string `json:"photoId"`
		Caption    string `json:"caption"`
		MainMvUrls []struct {
			URL string `json:"url"`
		} `json:"mainMvUrls"`
		ExtParams struct {
			Atlas struct {
				CDNList []struct {
					CDN string `json:"cdn"`
				} `json:"cdnList"`
				List []string `json:"list"`
			} `json:"atlas"`
		} `json:"ext_params"`
	}
	var photo *ksPhoto
	for _, v := range root {
		var wrap struct {
			Photo *ksPhoto `json:"photo"`
		}
		if json.Unmarshal(v, &wrap) == nil && wrap.Photo != nil {
			photo = wrap.Photo
			break
		}
	}
	if photo == nil {
		return nil, "", fmt.Errorf("快手 INIT_STATE 中未找到作品数据")
	}
	id := photo.PhotoID
	if id == "" {
		id = strconv.FormatInt(time.Now().Unix(), 36)
	}
	base := truncateFileBase(photo.Caption, "kuaishou_"+id)
	var items []ResolvedItem
	for _, mv := range photo.MainMvUrls {
		if mv.URL != "" {
			items = append(items, ResolvedItem{
				ID:       id + "_video",
				Name:     base + ".mp4",
				URL:      mv.URL,
				Platform: "kuaishou",
				Headers:  hdrs,
			})
			break
		}
	}
	if len(photo.ExtParams.Atlas.CDNList) > 0 && len(photo.ExtParams.Atlas.List) > 0 {
		cdn := photo.ExtParams.Atlas.CDNList[0].CDN
		for idx, route := range photo.ExtParams.Atlas.List {
			if route == "" || cdn == "" {
				continue
			}
			items = append(items, ResolvedItem{
				ID:       fmt.Sprintf("%s_img_%d", id, idx+1),
				Name:     fmt.Sprintf("%s_%d.jpg", base, idx+1),
				URL:      "https://" + cdn + "/" + strings.TrimPrefix(route, "/"),
				Platform: "kuaishou",
				Quality:  "原图",
				Headers:  hdrs,
			})
		}
	}
	if len(items) == 0 {
		return nil, "", fmt.Errorf("快手未解析到可下载的视频或图集")
	}
	return items, fmt.Sprintf("快手解析成功：%s（共 %d 项）", base, len(items)), nil
}

// ---------- 3. Pixiv 解析器（1:1 复刻 PixivParser.kt） ----------

var rePixivID = regexp.MustCompile(`(?i)(?:artworks/|illust_id=)(\d+)`)

func (r *Resolver) resolvePixiv(ctx context.Context, rawURL, cookie string) ([]ResolvedItem, string, error) {
	m := rePixivID.FindStringSubmatch(rawURL)
	if len(m) < 2 {
		return nil, "", fmt.Errorf("未识别到 Pixiv 作品 ID")
	}
	id := m[1]
	apiHdrs := map[string]string{
		"User-Agent": uaChromeDesktop,
		"Referer":    "https://www.pixiv.net/",
		"Accept":     "application/json",
	}
	if cookie != "" {
		apiHdrs["Cookie"] = cookie
	}
	mediaHdrs := map[string]string{
		"User-Agent": uaChromeDesktop,
		"Referer":    "https://www.pixiv.net/",
	}
	if cookie != "" {
		mediaHdrs["Cookie"] = cookie
	}
	infoText, status, _, _, err := r.httpGetText(ctx, "https://www.pixiv.net/ajax/illust/"+id, apiHdrs, true)
	if err != nil {
		return nil, "", err
	}
	if status != 200 {
		return nil, "", fmt.Errorf("Pixiv 接口请求失败（HTTP %d）", status)
	}
	var info struct {
		Error   bool   `json:"error"`
		Message string `json:"message"`
		Body    struct {
			Title      string `json:"title"`
			UserName   string `json:"userName"`
			IllustType int    `json:"illustType"`
			URLs       struct {
				Original string `json:"original"`
			} `json:"urls"`
		} `json:"body"`
	}
	if err := json.Unmarshal([]byte(infoText), &info); err != nil {
		return nil, "", err
	}
	if info.Error {
		low := strings.ToLower(info.Message)
		if strings.Contains(low, "login") || strings.Contains(low, "session") {
			return nil, "", fmt.Errorf("Pixiv 登录态已失效，请重新配置 Cookie")
		}
		if cookie == "" {
			return nil, "", fmt.Errorf("该 Pixiv 作品需要登录后解析（可能为 R18/受限作品），请在设置或网盘账号中填入 Cookie")
		}
		return nil, "", fmt.Errorf("Pixiv 返回错误：%s", info.Message)
	}
	if info.Body.IllustType == 2 {
		return nil, "", fmt.Errorf("Pixiv 动图（ugoira）暂不支持自动合成 GIF")
	}
	pagesText, _, _, _, _ := r.httpGetText(ctx, "https://www.pixiv.net/ajax/illust/"+id+"/pages", apiHdrs, true)
	var pages struct {
		Body []struct {
			URLs struct {
				Original string `json:"original"`
			} `json:"urls"`
		} `json:"body"`
	}
	_ = json.Unmarshal([]byte(pagesText), &pages)
	base := truncateFileBase(info.Body.Title, "pixiv_"+id)
	extOf := func(u string) string {
		clean := strings.Split(u, "?")[0]
		if dot := strings.LastIndex(clean, "."); dot >= 0 && len(clean)-dot-1 <= 4 {
			return strings.ToLower(clean[dot+1:])
		}
		return "jpg"
	}
	var items []ResolvedItem
	for i, pg := range pages.Body {
		if pg.URLs.Original == "" {
			continue
		}
		items = append(items, ResolvedItem{
			ID:       fmt.Sprintf("pixiv_%s_%d", id, i+1),
			Name:     fmt.Sprintf("%s_%d.%s", base, i+1, extOf(pg.URLs.Original)),
			URL:      pg.URLs.Original,
			Platform: "pixiv",
			Quality:  "原图",
			Headers:  mediaHdrs,
		})
	}
	if len(items) == 0 && info.Body.URLs.Original != "" {
		items = append(items, ResolvedItem{
			ID:       "pixiv_" + id,
			Name:     fmt.Sprintf("%s.%s", base, extOf(info.Body.URLs.Original)),
			URL:      info.Body.URLs.Original,
			Platform: "pixiv",
			Quality:  "原图",
			Headers:  mediaHdrs,
		})
	}
	if len(items) == 0 {
		return nil, "", fmt.Errorf("Pixiv 未返回可下载的原图")
	}
	return items, fmt.Sprintf("Pixiv 插画解析成功：%s（共 %d 张原图）", info.Body.Title, len(items)), nil
}

// ---------- 4. 微博解析器（1:1 复刻 WeiboParser.kt） ----------

var (
	reWeiboFid    = regexp.MustCompile(`(?i)(?:fid=|show/)(\d{4}:\d+)`)
	reWeiboTvMid  = regexp.MustCompile(`(?i)weibo\.com/tv/show/(\d+:\d+)`)
	reWeiboStatus = regexp.MustCompile(`(?i)(?:weibo\.com/\d+/|m\.weibo\.cn/(?:detail|status)/)([A-Za-z0-9]+)`)
)

const weiboAlphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

func weiboBase62Decode(s string) int64 {
	var n int64
	for i := 0; i < len(s); i++ {
		idx := strings.IndexByte(weiboAlphabet, s[i])
		if idx < 0 {
			continue
		}
		n = n*62 + int64(idx)
	}
	return n
}

// WeiboMidToID 把微博 62 进制短码转换为数字 mid（完整复刻 WeiboParser.kt）。
func WeiboMidToID(wid string) string {
	if wid == "" {
		return ""
	}
	allDigits := true
	for _, ch := range wid {
		if ch < '0' || ch > '9' {
			allDigits = false
			break
		}
	}
	if allDigits {
		return wid
	}
	var parts []string
	for i := len(wid); i > 0; i -= 4 {
		start := i - 4
		if start < 0 {
			start = 0
		}
		seg := strconv.FormatInt(weiboBase62Decode(wid[start:i]), 10)
		if start > 0 {
			for len(seg) < 7 {
				seg = "0" + seg
			}
		}
		parts = append([]string{seg}, parts...)
	}
	return strings.Join(parts, "")
}

func (r *Resolver) resolveWeibo(ctx context.Context, rawURL, cookie string) ([]ResolvedItem, string, error) {
	if m := reWeiboFid.FindStringSubmatch(rawURL); len(m) > 1 {
		return r.resolveWeiboFid(ctx, m[1], cookie)
	}
	if m := reWeiboTvMid.FindStringSubmatch(rawURL); len(m) > 1 {
		return r.resolveWeiboFid(ctx, m[1], cookie)
	}
	m := reWeiboStatus.FindStringSubmatch(rawURL)
	if len(m) < 2 {
		return nil, "", fmt.Errorf("未识别到微博作品 ID 或视频 fid")
	}
	wid := m[1]
	hdrs := map[string]string{
		"accept":           "application/json, text/plain, */*",
		"referer":          "https://m.weibo.cn/detail/" + wid,
		"origin":           "https://m.weibo.cn",
		"x-requested-with": "XMLHttpRequest",
		"mweibo-pwa":       "1",
		"User-Agent":       uaChromeDesktop,
	}
	if cookie != "" {
		hdrs["Cookie"] = cookie
	}
	apiURL := fmt.Sprintf("https://m.weibo.cn/statuses/show?id=%s&_=%d", wid, time.Now().UnixMilli())
	body, status, _, respHdr, err := r.httpGetText(ctx, apiURL, hdrs, false)
	if err != nil {
		return nil, "", err
	}
	if status == 403 || status == 418 || status == 429 {
		return nil, "", fmt.Errorf("微博接口触发风控（HTTP %d），请稍后重试或配置微博 Cookie", status)
	}
	if status != 200 || !strings.Contains(strings.ToLower(respHdr.Get("Content-Type")), "application/json") {
		return nil, "", fmt.Errorf("微博状态接口未返回 JSON（HTTP %d），可能被登录墙/风控拦截", status)
	}
	var root struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &root); err != nil || len(root.Data) == 0 {
		return nil, "", fmt.Errorf("微博内容不存在或已删除")
	}
	items, title := parseWeiboStatusData(root.Data, wid, cookie, true)
	if len(items) == 0 {
		return nil, "", fmt.Errorf("该条微博未包含可下载的视频或原图")
	}
	return items, fmt.Sprintf("微博解析成功：%s（共 %d 项）", title, len(items)), nil
}

func parseWeiboStatusData(raw json.RawMessage, wid, cookie string, allowRetweet bool) ([]ResolvedItem, string) {
	var data struct {
		PageInfo *struct {
			Title       string            `json:"title"`
			MediaInfo   map[string]any    `json:"media_info"`
			URLs        map[string]string `json:"urls"`
		} `json:"page_info"`
		Pics []struct {
			Large struct {
				URL string `json:"url"`
			} `json:"large"`
			VideoSrc string `json:"videoSrc"`
		} `json:"pics"`
		RetweetedStatus json.RawMessage `json:"retweeted_status"`
	}
	if json.Unmarshal(raw, &data) != nil {
		return nil, ""
	}
	title := ""
	if data.PageInfo != nil {
		title = data.PageInfo.Title
	}
	base := truncateFileBase(title, "weibo_"+wid)
	mediaHdrs := videoHeaders("weibo", "https://weibo.com/", cookie)
	var items []ResolvedItem
	if data.PageInfo != nil {
		var vurl string
		for _, k := range []string{"mp4_720p_mp4", "mp4_hd_mp4", "stream_url_hd", "stream_url", "mp4_ld_mp4"} {
			if data.PageInfo.MediaInfo != nil {
				if s, ok := data.PageInfo.MediaInfo[k].(string); ok && s != "" {
					vurl = ensureHTTPS(s)
					break
				}
			}
		}
		if vurl == "" {
			for _, u := range data.PageInfo.URLs {
				if u != "" {
					vurl = ensureHTTPS(u)
					break
				}
			}
		}
		if vurl != "" {
			items = append(items, ResolvedItem{
				ID:       "wb_vid_" + wid,
				Name:     base + ".mp4",
				URL:      vurl,
				Platform: "weibo",
				Headers:  mediaHdrs,
			})
		}
	}
	for i, pic := range data.Pics {
		if pic.Large.URL == "" {
			continue
		}
		q := "原图"
		if pic.VideoSrc != "" {
			q = "动图"
		}
		items = append(items, ResolvedItem{
			ID:       fmt.Sprintf("wb_img_%s_%d", wid, i+1),
			Name:     fmt.Sprintf("%s_%d.jpg", base, i+1),
			URL:      ensureHTTPS(pic.Large.URL),
			Platform: "weibo",
			Quality:  q,
			Headers:  mediaHdrs,
		})
	}
	if len(items) == 0 && allowRetweet && len(data.RetweetedStatus) > 0 {
		return parseWeiboStatusData(data.RetweetedStatus, wid, cookie, false)
	}
	return items, base
}

func (r *Resolver) resolveWeiboFid(ctx context.Context, fid, cookie string) ([]ResolvedItem, string, error) {
	reqURL := "https://h5.video.weibo.com/api/component?page=/show/" + url.QueryEscape(fid)
	form := url.Values{}
	form.Set("data", fmt.Sprintf(`{"Component_Play_Playinfo":{"oid":"%s"}}`, fid))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", "https://h5.video.weibo.com/show/"+fid)
	req.Header.Set("User-Agent", uaChromeDesktop)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var res struct {
		Data struct {
			Playinfo struct {
				Title     string            `json:"title"`
				StreamURL string            `json:"stream_url"`
				URLs      map[string]string `json:"urls"`
			} `json:"Component_Play_Playinfo"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, "", err
	}
	vurl := ""
	for _, u := range res.Data.Playinfo.URLs {
		if u != "" {
			vurl = ensureHTTPS(u)
			break
		}
	}
	if vurl == "" {
		vurl = ensureHTTPS(res.Data.Playinfo.StreamURL)
	}
	if vurl == "" {
		return nil, "", fmt.Errorf("微博视频组件未返回直链")
	}
	base := truncateFileBase(res.Data.Playinfo.Title, "weibo_"+strings.ReplaceAll(fid, ":", "_"))
	return []ResolvedItem{{
		ID:       fid,
		Name:     base + ".mp4",
		URL:      vurl,
		Platform: "weibo",
		Headers:  videoHeaders("weibo", "https://weibo.com/", cookie),
	}}, fmt.Sprintf("微博视频解析成功：%s", base), nil
}

func ensureHTTPS(u string) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	if strings.HasPrefix(u, "http://") {
		return "https://" + strings.TrimPrefix(u, "http://")
	}
	return u
}

// ---------- 5. 小红书解析器（1:1 复刻 XhsParser.kt，含无水印原图换算+并行探测） ----------

var reXhsNoteID = regexp.MustCompile(`(?i)(?:explore|discovery/item|notes)/([0-9a-f]{24})`)

// XhsWatermarkFreeURL 将小红书带水印处理规格图换算为去水印原图 CDN 地址。
func XhsWatermarkFreeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	idx := strings.Index(raw, "://")
	if idx < 0 {
		return raw
	}
	rest := raw[idx+3:]
	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		return raw
	}
	segs := strings.Split(rest[slash+1:], "/")
	if len(segs) <= 2 {
		return raw
	}
	id := strings.Split(strings.Join(segs[2:], "/"), "!")[0]
	if id == "" {
		return raw
	}
	return "https://sns-img-bd.xhscdn.com/" + id
}

func (r *Resolver) resolveXhs(ctx context.Context, rawURL, cookie string) ([]ResolvedItem, string, error) {
	expanded := rawURL
	if strings.Contains(strings.ToLower(rawURL), "xhslink.com") {
		expanded = r.expandRedirect(ctx, rawURL, map[string]string{"User-Agent": uaChromeDesktop})
	}
	m := reXhsNoteID.FindStringSubmatch(expanded)
	if len(m) < 2 {
		return nil, "", fmt.Errorf("未识别到小红书笔记 ID（请粘贴完整 explore/discovery 或 xhslink 分享链）")
	}
	noteID := m[1]
	query := ""
	if qIdx := strings.IndexByte(expanded, '?'); qIdx >= 0 {
		query = expanded[qIdx:]
	}
	exploreHdrs := map[string]string{
		"User-Agent": uaChromeDesktop,
		"Referer":    "https://www.xiaohongshu.com/",
		"Accept":     "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
	}
	if cookie != "" {
		exploreHdrs["Cookie"] = cookie
	}
	// 路径 1：explore
	items, note, err := r.parseXhsPage(ctx, "https://www.xiaohongshu.com/explore/"+noteID+query, noteID, exploreHdrs, cookie, true)
	if err == nil && len(items) > 0 {
		return items, note, nil
	}
	if err != nil && strings.Contains(err.Error(), "登录") {
		return nil, "", err
	}
	// 路径 2：discovery/item (iOS UA)
	discHdrs := map[string]string{
		"User-Agent":       uaIPhoneMobile,
		"Referer":          "https://www.xiaohongshu.com/",
		"Origin":           "https://www.xiaohongshu.com",
		"x-requested-with": "XMLHttpRequest",
	}
	if cookie != "" {
		discHdrs["Cookie"] = cookie
	}
	items2, note2, err2 := r.parseXhsPage(ctx, "https://www.xiaohongshu.com/discovery/item/"+noteID+query, noteID, discHdrs, cookie, false)
	if err2 == nil && len(items2) > 0 {
		return items2, note2, nil
	}
	if err2 != nil {
		return nil, "", err2
	}
	return nil, "", err
}

func (r *Resolver) parseXhsPage(ctx context.Context, pageURL, noteID string, hdrs map[string]string, cookie string, isExplore bool) ([]ResolvedItem, string, error) {
	html, status, finalURL, _, err := r.httpGetText(ctx, pageURL, hdrs, true)
	if err != nil {
		return nil, "", err
	}
	if strings.Contains(finalURL, "/login") || strings.Contains(finalURL, "/website-login/captcha") {
		return nil, "", fmt.Errorf("小红书要求登录后查看笔记，请在「网盘/设置」中填入小红书 Cookie")
	}
	if status != 200 {
		return nil, "", fmt.Errorf("小红书笔记页请求失败（HTTP %d）", status)
	}
	raw, ok := extractInlineJSON(html, "window.__INITIAL_STATE__")
	if !ok {
		return nil, "", fmt.Errorf("小红书页面未包含笔记数据（可能触发风控或需要登录）")
	}
	cleanJSON := strings.ReplaceAll(raw, ":undefined", ":null")
	cleanJSON = strings.ReplaceAll(cleanJSON, ",undefined", ",null")
	cleanJSON = strings.ReplaceAll(cleanJSON, "[undefined", "[null")
	var state map[string]any
	if err := json.Unmarshal([]byte(cleanJSON), &state); err != nil {
		return nil, "", fmt.Errorf("小红书初始状态 JSON 解析失败: %w", err)
	}
	var noteObj map[string]any
	if isExplore {
		if n, ok := state["note"].(map[string]any); ok {
			if dm, ok := n["noteDetailMap"].(map[string]any); ok {
				if entry, ok := dm[noteID].(map[string]any); ok {
					noteObj, _ = entry["note"].(map[string]any)
				}
			}
		}
	} else {
		if nd, ok := state["noteData"].(map[string]any); ok {
			if d, ok := nd["data"].(map[string]any); ok {
				noteObj, _ = d["noteData"].(map[string]any)
			}
		}
	}
	if noteObj == nil {
		return nil, "", fmt.Errorf("小红书页面里没有该笔记数据")
	}
	title, _ := noteObj["title"].(string)
	base := truncateFileBase(title, "xhs_"+noteID)
	mediaHdrs := videoHeaders("xhs", "https://www.xiaohongshu.com/", cookie)

	// 检查是否为视频笔记
	if vid, ok := noteObj["video"].(map[string]any); ok && vid != nil {
		if media, ok := vid["media"].(map[string]any); ok {
			if stream, ok := media["stream"].(map[string]any); ok {
				for _, codec := range []struct{ key, label string }{
					{"h265", "H265"}, {"h264", "H264"}, {"av1", "AV1"}, {"h266", "H266"},
				} {
					arr, ok := stream[codec.key].([]any)
					if !ok || len(arr) == 0 {
						continue
					}
					first, ok := arr[0].(map[string]any)
					if !ok {
						continue
					}
					u, _ := first["masterUrl"].(string)
					if u == "" {
						u, _ = first["master_url"].(string)
					}
					if u != "" {
						return []ResolvedItem{{
							ID:       "xhs_vid_" + noteID,
							Name:     base + ".mp4",
							URL:      u,
							Platform: "xhs",
							Quality:  codec.label,
							Headers:  mediaHdrs,
						}}, fmt.Sprintf("小红书视频解析成功：%s（%s）", base, codec.label), nil
					}
				}
			}
		}
		return nil, "", fmt.Errorf("小红书视频笔记未取到可用视频直链")
	}

	// 图集笔记：提取原始图并并行探测去水印原图
	var rawImgs []string
	if imgList, ok := noteObj["imageList"].([]any); ok {
		for _, it := range imgList {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			u, _ := m["urlDefault"].(string)
			if u == "" {
				u, _ = m["url"].(string)
			}
			if u != "" {
				rawImgs = append(rawImgs, u)
			}
		}
	}
	if len(rawImgs) == 0 {
		return nil, "", fmt.Errorf("小红书笔记未找到图片或视频")
	}
	finalURLs := make([]string, len(rawImgs))
	var fallbackCount int
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i, rawU := range rawImgs {
		wg.Add(1)
		go func(idx int, orig string) {
			defer wg.Done()
			clean := XhsWatermarkFreeURL(orig)
			if clean == orig {
				finalURLs[idx] = orig
				return
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodHead, clean, nil)
			if err == nil {
				for k, v := range mediaHdrs {
					req.Header.Set(k, v)
				}
				if resp, err := r.Client.Do(req); err == nil {
					resp.Body.Close()
					if resp.StatusCode == 404 || resp.StatusCode == 410 {
						finalURLs[idx] = orig
						mu.Lock()
						fallbackCount++
						mu.Unlock()
						return
					}
				}
			}
			finalURLs[idx] = clean
		}(i, rawU)
	}
	wg.Wait()
	items := make([]ResolvedItem, 0, len(finalURLs))
	for i, u := range finalURLs {
		items = append(items, ResolvedItem{
			ID:       fmt.Sprintf("xhs_img_%s_%d", noteID, i+1),
			Name:     fmt.Sprintf("%s_%d.jpg", base, i+1),
			URL:      u,
			Platform: "xhs",
			Quality:  "原图",
			Headers:  mediaHdrs,
		})
	}
	notice := fmt.Sprintf("小红书图集解析成功：%s（共 %d 张去水印原图）", base, len(items))
	if fallbackCount > 0 {
		notice = fmt.Sprintf("小红书图集解析成功（共 %d 张，其中 %d 张无去水印原图已回退原址）", len(items), fallbackCount)
	}
	return items, notice, nil
}

// ---------- 6. 抖音解析器（1:1 复刻 DouyinParser.kt，支持 CDP 浏览器提取 + SSR 回退） ----------

var reDouyinID = regexp.MustCompile(`(?i)/(?:share/)?(?:video|note|slides)/(\d+)`)

func (r *Resolver) resolveDouyin(ctx context.Context, rawURL, cookie string) ([]ResolvedItem, string, error) {
	expanded := r.expandRedirect(ctx, rawURL, map[string]string{"User-Agent": uaIPhoneMobile})
	id := ""
	if m := reDouyinID.FindStringSubmatch(expanded); len(m) > 1 {
		id = m[1]
	}
	// 优先走挂载的浏览器提取器（如桌面端 Edge/Chrome CDP，可完整通过 byted_acrawler 挑战）
	if r.BrowserExtractor != nil {
		target := expanded
		if id != "" {
			target = "https://www.douyin.com/video/" + id
		}
		if html, _, ck, err := r.BrowserExtractor(ctx, target); err == nil && html != "" {
			if items, note, ok := extractDouyinFromHTML(html, id, ck); ok {
				return items, note, nil
			}
		}
	}
	// HTTP SSR 回退路线：请求 iesdouyin 分享页
	shareURL := expanded
	if id != "" && !strings.Contains(shareURL, "iesdouyin.com") {
		shareURL = "https://www.iesdouyin.com/share/video/" + id + "/"
	}
	hdrs := map[string]string{
		"User-Agent": uaIPhoneMobile,
		"Referer":    "https://www.iesdouyin.com/",
	}
	if cookie != "" {
		hdrs["Cookie"] = cookie
	}
	html, _, _, _, err := r.httpGetText(ctx, shareURL, hdrs, true)
	if err != nil {
		return nil, "", err
	}
	if items, note, ok := extractDouyinFromHTML(html, id, cookie); ok {
		return items, note, nil
	}
	return nil, "", fmt.Errorf("抖音触发了反爬挑战（byted_acrawler），请在设置中开启本机浏览器辅助解析或填入抖音 Cookie 后重试")
}

func extractDouyinFromHTML(html, id, cookie string) ([]ResolvedItem, string, bool) {
	raw, ok := extractInlineJSON(html, "window._ROUTER_DATA")
	if !ok {
		return nil, "", false
	}
	var root map[string]any
	if json.Unmarshal([]byte(raw), &root) != nil {
		return nil, "", false
	}
	loader, _ := root["loaderData"].(map[string]any)
	var itemObj map[string]any
	for _, v := range loader {
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		vir, ok := m["videoInfoRes"].(map[string]any)
		if !ok {
			continue
		}
		arr, ok := vir["item_list"].([]any)
		if ok && len(arr) > 0 {
			itemObj, _ = arr[0].(map[string]any)
			break
		}
	}
	if itemObj == nil {
		return nil, "", false
	}
	desc, _ := itemObj["desc"].(string)
	if id == "" {
		id, _ = itemObj["aweme_id"].(string)
	}
	base := truncateFileBase(desc, "douyin_"+id)
	mediaHdrs := videoHeaders("douyin", "https://www.iesdouyin.com/", cookie)
	var items []ResolvedItem
	if imgs, ok := itemObj["images"].([]any); ok && len(imgs) > 0 {
		for i, it := range imgs {
			im, ok := it.(map[string]any)
			if !ok {
				continue
			}
			ul, _ := im["url_list"].([]any)
			if len(ul) == 0 {
				continue
			}
			if u, ok := ul[0].(string); ok && u != "" {
				items = append(items, ResolvedItem{
					ID:       fmt.Sprintf("dy_img_%s_%d", id, i+1),
					Name:     fmt.Sprintf("%s_%d.jpg", base, i+1),
					URL:      u,
					Platform: "douyin",
					Quality:  "原图",
					Headers:  mediaHdrs,
				})
			}
		}
		if len(items) > 0 {
			return items, fmt.Sprintf("抖音图文解析成功：%s（共 %d 张）", base, len(items)), true
		}
	}
	if vid, ok := itemObj["video"].(map[string]any); ok {
		if pa, ok := vid["play_addr"].(map[string]any); ok {
			if ul, ok := pa["url_list"].([]any); ok && len(ul) > 0 {
				if u, ok := ul[0].(string); ok && u != "" {
					// 替换 playwm -> play 获取无水印地址
					u = strings.ReplaceAll(u, "/playwm/", "/play/")
					return []ResolvedItem{{
						ID:       "dy_vid_" + id,
						Name:     base + ".mp4",
						URL:      u,
						Platform: "douyin",
						Quality:  "无水印",
						Headers:  mediaHdrs,
					}}, fmt.Sprintf("抖音无水印视频解析成功：%s", base), true
				}
			}
		}
	}
	return nil, "", false
}

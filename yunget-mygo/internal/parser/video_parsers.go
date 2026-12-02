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
		Transport: r.Client.Transport,
		Timeout:   r.Client.Timeout,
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
			Transport: r.Client.Transport,
			Timeout:   r.Client.Timeout,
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

var reAcFunID = regexp.MustCompile(`(?i)acfun\.cn/[^\s]*(?:ac=|/ac)(\d+)`)

func unescapeAcFunJSON(raw string) string {
	if json.Valid([]byte(raw)) {
		return raw
	}
	const placeholder = "\x00YUNGET_ACFUN_Q\x00"
	s := strings.NewReplacer(
		`\\\"`, placeholder,
		`\\"`, placeholder,
		`\"`, `"`,
		`\\/`, `/`,
	).Replace(raw)
	return strings.ReplaceAll(s, placeholder, `\"`)
}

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
	unesc := unescapeAcFunJSON(raw)
	var info struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		CoverURL    string `json:"coverUrl"`
		User        struct {
			Name string `json:"name"`
		} `json:"user"`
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
		CoverURL: ensureHTTPS(info.CoverURL),
		Author:   strings.TrimSpace(info.User.Name),
		Summary:  strings.TrimSpace(info.Description),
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
		PhotoID   string `json:"photoId"`
		Caption   string `json:"caption"`
		UserName  string `json:"userName"`
		CoverURLs []struct {
			URL string `json:"url"`
		} `json:"coverUrls"`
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
	coverURL := ""
	if len(photo.CoverURLs) > 0 {
		coverURL = ensureHTTPS(photo.CoverURLs[0].URL)
	}
	var items []ResolvedItem
	for _, mv := range photo.MainMvUrls {
		if mv.URL != "" {
			items = append(items, ResolvedItem{
				ID:       id + "_video",
				Name:     base + ".mp4",
				URL:      mv.URL,
				CoverURL: coverURL,
				Author:   strings.TrimSpace(photo.UserName),
				Summary:  strings.TrimSpace(photo.Caption),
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
			u := "https://" + cdn + "/" + strings.TrimPrefix(route, "/")
			if coverURL == "" {
				coverURL = u
			}
			items = append(items, ResolvedItem{
				ID:       fmt.Sprintf("%s_img_%d", id, idx+1),
				Name:     fmt.Sprintf("%s_%d.jpg", base, idx+1),
				URL:      u,
				CoverURL: coverURL,
				Author:   strings.TrimSpace(photo.UserName),
				Summary:  strings.TrimSpace(photo.Caption),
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
			Title       string `json:"title"`
			Description string `json:"description"`
			UserName    string `json:"userName"`
			IllustType  int    `json:"illustType"`
			URLs        struct {
				Original string `json:"original"`
				Regular  string `json:"regular"`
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
	coverURL := info.Body.URLs.Regular
	if coverURL == "" {
		coverURL = info.Body.URLs.Original
	}
	for i, pg := range pages.Body {
		if pg.URLs.Original == "" {
			continue
		}
		if coverURL == "" {
			coverURL = pg.URLs.Original
		}
		items = append(items, ResolvedItem{
			ID:       fmt.Sprintf("pixiv_%s_%d", id, i+1),
			Name:     fmt.Sprintf("%s_%d.%s", base, i+1, extOf(pg.URLs.Original)),
			URL:      pg.URLs.Original,
			CoverURL: coverURL,
			Author:   strings.TrimSpace(info.Body.UserName),
			Summary:  strings.TrimSpace(info.Body.Description),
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
			CoverURL: coverURL,
			Author:   strings.TrimSpace(info.Body.UserName),
			Summary:  strings.TrimSpace(info.Body.Description),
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
	reWeiboTvMid  = regexp.MustCompile(`(?i)weibo\.com/tv/show/\d{4}:\d+\?[^\s]*\bmid=(\d+)`)
	reWeiboFid    = regexp.MustCompile(`(?i)(?:video\.weibo\.com/show\?[^\s]*\bfid=|weibo\.com/tv/show/)(\d+:\d+)`)
	reWeiboStatus = regexp.MustCompile(`(?i)(?:weibo\.com/\d+/([0-9A-Za-z]{6,})|(?:m\.)?weibo\.cn/(?:status|statuses|detail)/([0-9A-Za-z]+))`)
)

const weiboAlphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

func weiboBase62Encode(n int64) string {
	if n <= 0 {
		return "0"
	}
	var buf []byte
	for n > 0 {
		buf = append([]byte{weiboAlphabet[n%62]}, buf...)
		n /= 62
	}
	return string(buf)
}

// WeiboMidToID 把微博数字 mid 转换为 62 进制短码 wid（1:1 对齐 WeiboParser.kt 逆序 7 位分段编码；若入参已是非纯数字 wid 则原样返回）。
func WeiboMidToID(mid string) string {
	if mid == "" {
		return ""
	}
	for _, ch := range mid {
		if ch < '0' || ch > '9' {
			return mid
		}
	}
	// 先整体反转，每 7 位切一段、段内再反转后按 base62 编码，非尾段不足 4 位左侧补零
	runes := []rune(mid)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	rev := string(runes)
	size := (len(rev) + 6) / 7
	chunks := make([]string, 0, size)
	for i := 0; i < size; i++ {
		end := (i + 1) * 7
		if end > len(rev) {
			end = len(rev)
		}
		segRunes := []rune(rev[i*7 : end])
		for a, b := 0, len(segRunes)-1; a < b; a, b = a+1, b-1 {
			segRunes[a], segRunes[b] = segRunes[b], segRunes[a]
		}
		val, err := strconv.ParseInt(string(segRunes), 10, 64)
		if err != nil {
			return mid
		}
		enc := weiboBase62Encode(val)
		if i < size-1 {
			for len(enc) < 4 {
				enc = "0" + enc
			}
		}
		chunks = append(chunks, enc)
	}
	for i, j := 0, len(chunks)-1; i < j; i, j = i+1, j-1 {
		chunks[i], chunks[j] = chunks[j], chunks[i]
	}
	return strings.Join(chunks, "")
}

func (r *Resolver) resolveWeibo(ctx context.Context, rawURL, cookie string) ([]ResolvedItem, string, error) {
	if reWeiboProfile.MatchString(rawURL) {
		return nil, "", fmt.Errorf("这是微博用户主页链接，请粘贴具体的微博正文或视频链接")
	}
	if m := reWeiboTvMid.FindStringSubmatch(rawURL); len(m) > 1 {
		return r.resolveWeiboStatus(ctx, WeiboMidToID(m[1]), cookie)
	}
	if m := reWeiboFid.FindStringSubmatch(rawURL); len(m) > 1 {
		return r.resolveWeiboFid(ctx, m[1], cookie)
	}
	m := reWeiboStatus.FindStringSubmatch(rawURL)
	wid := ""
	if len(m) > 1 && m[1] != "" {
		wid = m[1]
	} else if len(m) > 2 && m[2] != "" {
		wid = m[2]
	}
	if wid == "" {
		return nil, "", fmt.Errorf("未识别到微博作品 ID 或视频 fid")
	}
	return r.resolveWeiboStatus(ctx, wid, cookie)
}

func (r *Resolver) resolveWeiboStatus(ctx context.Context, wid, cookie string) ([]ResolvedItem, string, error) {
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
		Text string `json:"text"`
		User *struct {
			ScreenName string `json:"screen_name"`
		} `json:"user"`
		PageInfo *struct {
			Title     string            `json:"title"`
			MediaInfo map[string]any    `json:"media_info"`
			URLs      map[string]string `json:"urls"`
			PagePic   *struct {
				URL string `json:"url"`
			} `json:"page_pic"`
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
	coverURL := ""
	if data.PageInfo != nil {
		title = data.PageInfo.Title
		if data.PageInfo.PagePic != nil {
			coverURL = ensureHTTPS(data.PageInfo.PagePic.URL)
		}
	}
	author := ""
	if data.User != nil {
		author = strings.TrimSpace(data.User.ScreenName)
	}
	summary := strings.TrimSpace(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(strings.ReplaceAll(data.Text, "<br />", "\n"), ""))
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
			for _, k := range []string{"mp4_720p_mp4", "mp4_hd_mp4", "mp4_ld_mp4"} {
				if u := data.PageInfo.URLs[k]; u != "" {
					vurl = ensureHTTPS(u)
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
				CoverURL: coverURL,
				Author:   author,
				Summary:  summary,
				Platform: "weibo",
				Headers:  mediaHdrs,
			})
		}
	}
	for i, pic := range data.Pics {
		if pic.Large.URL == "" {
			continue
		}
		imgU := ensureHTTPS(pic.Large.URL)
		if coverURL == "" {
			coverURL = imgU
		}
		q := "原图"
		if pic.VideoSrc != "" {
			q = "动图"
		}
		items = append(items, ResolvedItem{
			ID:       fmt.Sprintf("wb_img_%s_%d", wid, i+1),
			Name:     fmt.Sprintf("%s_%d.jpg", base, i+1),
			URL:      imgU,
			CoverURL: coverURL,
			Author:   author,
			Summary:  summary,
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
				Title      string            `json:"title"`
				Text       string            `json:"text"`
				CoverImage string            `json:"cover_image"`
				StreamURL  string            `json:"stream_url"`
				URLs       map[string]string `json:"urls"`
				Reward     struct {
					User struct {
						Name string `json:"name"`
					} `json:"user"`
				} `json:"reward"`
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
		CoverURL: ensureHTTPS(res.Data.Playinfo.CoverImage),
		Author:   strings.TrimSpace(res.Data.Playinfo.Reward.User.Name),
		Summary:  strings.TrimSpace(res.Data.Playinfo.Text),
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

var reXhsNoteID = regexp.MustCompile(`(?i)(?:explore|discovery/item|discovery|notes)/([0-9a-zA-Z]{10,})`)

func cleanXhsStateJSON(raw string) string {
	var out strings.Builder
	out.Grow(len(raw))
	inStr := false
	escaped := false
	for i := 0; i < len(raw); {
		ch := raw[i]
		if inStr {
			out.WriteByte(ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inStr = false
			}
			i++
			continue
		}
		if ch == '"' {
			inStr = true
			out.WriteByte(ch)
			i++
			continue
		}
		if strings.HasPrefix(raw[i:], "undefined") {
			prevOK := i == 0 || (!((raw[i-1] >= 'a' && raw[i-1] <= 'z') || (raw[i-1] >= 'A' && raw[i-1] <= 'Z') || (raw[i-1] >= '0' && raw[i-1] <= '9') || raw[i-1] == '_'))
			afterIdx := i + len("undefined")
			nextOK := afterIdx == len(raw) || (!((raw[afterIdx] >= 'a' && raw[afterIdx] <= 'z') || (raw[afterIdx] >= 'A' && raw[afterIdx] <= 'Z') || (raw[afterIdx] >= '0' && raw[afterIdx] <= '9') || raw[afterIdx] == '_'))
			if prevOK && nextOK {
				out.WriteString("null")
				i = afterIdx
				continue
			}
		}
		out.WriteByte(ch)
		i++
	}
	return out.String()
}

func inferImageExt(finalURL, origURL, contentType string) string {
	ct := strings.ToLower(contentType)
	switch {
	case strings.Contains(ct, "image/png"):
		return "png"
	case strings.Contains(ct, "image/webp"):
		return "webp"
	case strings.Contains(ct, "image/gif"):
		return "gif"
	case strings.Contains(ct, "image/avif"):
		return "avif"
	case strings.Contains(ct, "image/jpeg"), strings.Contains(ct, "image/jpg"):
		return "jpg"
	}
	for _, candidate := range []string{finalURL, origURL} {
		low := strings.ToLower(strings.Split(candidate, "?")[0])
		switch {
		case strings.Contains(low, ".png") || strings.Contains(low, "_png"):
			return "png"
		case strings.Contains(low, ".webp") || strings.Contains(low, "_webp"):
			return "webp"
		case strings.Contains(low, ".gif") || strings.Contains(low, "_gif"):
			return "gif"
		case strings.Contains(low, ".avif") || strings.Contains(low, "_avif"):
			return "avif"
		case strings.Contains(low, ".jpeg") || strings.Contains(low, ".jpg"):
			return "jpg"
		}
	}
	return "jpg"
}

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
	low := strings.ToLower(rawURL)
	if strings.Contains(low, "xhslink.com") || strings.Contains(low, "xhslink.cn") {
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
	cleanJSON := cleanXhsStateJSON(raw)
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
	desc, _ := noteObj["desc"].(string)
	author := ""
	if usr, ok := noteObj["user"].(map[string]any); ok {
		if nn, _ := usr["nickname"].(string); nn != "" {
			author = strings.TrimSpace(nn)
		} else if nn, _ := usr["nickName"].(string); nn != "" {
			author = strings.TrimSpace(nn)
		}
	}
	base := truncateFileBase(title, "xhs_"+noteID)
	mediaHdrs := videoHeaders("xhs", "https://www.xiaohongshu.com/", cookie)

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
				rawImgs = append(rawImgs, ensureHTTPS(u))
			}
		}
	}
	coverURL := ""
	if len(rawImgs) > 0 {
		coverURL = XhsWatermarkFreeURL(rawImgs[0])
	}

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
							URL:      ensureHTTPS(u),
							CoverURL: coverURL,
							Author:   author,
							Summary:  strings.TrimSpace(desc),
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
	if len(rawImgs) == 0 {
		return nil, "", fmt.Errorf("小红书笔记未找到图片或视频")
	}
	finalURLs := make([]string, len(rawImgs))
	finalExts := make([]string, len(rawImgs))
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
				finalExts[idx] = inferImageExt(orig, orig, "")
				return
			}
			ct := ""
			req, err := http.NewRequestWithContext(ctx, http.MethodHead, clean, nil)
			if err == nil {
				for k, v := range mediaHdrs {
					req.Header.Set(k, v)
				}
				if resp, err := r.Client.Do(req); err == nil {
					ct = resp.Header.Get("Content-Type")
					resp.Body.Close()
					if resp.StatusCode == 404 || resp.StatusCode == 410 {
						finalURLs[idx] = orig
						finalExts[idx] = inferImageExt(orig, orig, "")
						mu.Lock()
						fallbackCount++
						mu.Unlock()
						return
					}
				}
			}
			finalURLs[idx] = clean
			finalExts[idx] = inferImageExt(clean, orig, ct)
		}(i, rawU)
	}
	wg.Wait()
	if len(finalURLs) > 0 {
		coverURL = finalURLs[0]
	}
	items := make([]ResolvedItem, 0, len(finalURLs))
	for i, u := range finalURLs {
		ext := finalExts[i]
		if ext == "" {
			ext = "jpg"
		}
		items = append(items, ResolvedItem{
			ID:       fmt.Sprintf("xhs_img_%s_%d", noteID, i+1),
			Name:     fmt.Sprintf("%s_%d.%s", base, i+1, ext),
			URL:      u,
			CoverURL: coverURL,
			Author:   author,
			Summary:  strings.TrimSpace(desc),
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

// ---------- 6. 抖音解析器（1:1 复刻 DouyinParser.kt，支持 CDP 浏览器提取 + SSR 回退 + ttwid 兜底） ----------

var (
	reDouyinID         = regexp.MustCompile(`(?i)(?:/(?:share/)?(?:video|note|slides)/(\d+)|[?&]modal_id=(\d{10,}))`)
	reDouyinRenderData = regexp.MustCompile(`(?is)<script[^>]*id=["']RENDER_DATA["'][^>]*>(.*?)</script>`)

	douyinTtwidMu     sync.Mutex
	cachedDouyinTtwid string
)

func (r *Resolver) registerDouyinTtwid(ctx context.Context) string {
	const body = `{"region":"cn","aid":1768,"needFid":false,"service":"www.iesdouyin.com","union":true,"fid":""}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://ttwid.bytedance.com/ttwid/union/register/", strings.NewReader(body))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", uaIPhoneMobile)
	req.Header.Set("Referer", "https://www.iesdouyin.com/")
	resp, err := r.Client.Do(req)
	if err != nil {
		return ""
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ""
	}
	extractTtwid := func(setCookies []string) string {
		for _, sc := range setCookies {
			first := strings.TrimSpace(strings.Split(sc, ";")[0])
			if strings.HasPrefix(first, "ttwid=") && len(first) > len("ttwid=") {
				return first
			}
		}
		return ""
	}
	ttwid := extractTtwid(resp.Header.Values("Set-Cookie"))
	var reg struct {
		RedirectURL string `json:"redirect_url"`
	}
	if json.Unmarshal(raw, &reg) == nil && strings.TrimSpace(reg.RedirectURL) != "" {
		cl := &http.Client{
			Transport: r.Client.Transport,
			Timeout:   r.Client.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		if creq, err := http.NewRequestWithContext(ctx, http.MethodGet, reg.RedirectURL, nil); err == nil {
			creq.Header.Set("User-Agent", uaIPhoneMobile)
			creq.Header.Set("Referer", "https://www.iesdouyin.com/")
			if cresp, err := cl.Do(creq); err == nil {
				if cb := extractTtwid(cresp.Header.Values("Set-Cookie")); cb != "" {
					ttwid = cb
				}
				cresp.Body.Close()
			}
		}
	}
	return ttwid
}

func (r *Resolver) ensureDouyinTtwid(ctx context.Context, forceRenew bool) string {
	douyinTtwidMu.Lock()
	cached := cachedDouyinTtwid
	douyinTtwidMu.Unlock()
	if !forceRenew && cached != "" {
		return cached
	}
	fresh := r.registerDouyinTtwid(ctx)
	if fresh != "" {
		douyinTtwidMu.Lock()
		cachedDouyinTtwid = fresh
		douyinTtwidMu.Unlock()
	}
	return fresh
}

func (r *Resolver) resolveDouyin(ctx context.Context, rawURL, cookie string) ([]ResolvedItem, string, error) {
	expanded := r.expandRedirect(ctx, rawURL, map[string]string{"User-Agent": uaIPhoneMobile})
	id := ""
	if m := reDouyinID.FindStringSubmatch(expanded); len(m) > 1 {
		if m[1] != "" {
			id = m[1]
		} else if len(m) > 2 && m[2] != "" {
			id = m[2]
		}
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
	// HTTP SSR 回退路线：请求 iesdouyin 分享页（自动附带匿名 ttwid 兜底，失败重注册一次）
	shareURL := expanded
	if id != "" && !strings.Contains(strings.ToLower(shareURL), "iesdouyin.com") {
		shareURL = "https://www.iesdouyin.com/share/video/" + id + "/"
	}
	hasTtwid := strings.Contains(cookie, "ttwid=")
	for attempt := 0; attempt < 2; attempt++ {
		effectiveCookie := cookie
		usedAnonTtwid := false
		if !hasTtwid {
			if ttwid := r.ensureDouyinTtwid(ctx, attempt > 0); ttwid != "" {
				usedAnonTtwid = true
				if strings.TrimSpace(effectiveCookie) == "" {
					effectiveCookie = ttwid
				} else {
					effectiveCookie = ttwid + "; " + effectiveCookie
				}
			}
		}
		hdrs := map[string]string{
			"User-Agent": uaIPhoneMobile,
			"Referer":    "https://www.iesdouyin.com/",
		}
		if effectiveCookie != "" {
			hdrs["Cookie"] = effectiveCookie
		}
		html, _, _, _, err := r.httpGetText(ctx, shareURL, hdrs, true)
		if err != nil {
			return nil, "", err
		}
		if items, note, ok := extractDouyinFromHTML(html, id, effectiveCookie); ok {
			return items, note, nil
		}
		if hasTtwid || !usedAnonTtwid {
			break
		}
	}
	return nil, "", fmt.Errorf("抖音触发了反爬挑战（byted_acrawler），请在设置中开启本机浏览器辅助解析或填入抖音 Cookie 后重试")
}

func douyinFirstURL(node any) string {
	switch v := node.(type) {
	case map[string]any:
		for _, k := range []string{"url_list", "urlList"} {
			if arr, ok := v[k].([]any); ok {
				for _, el := range arr {
					if s, ok := el.(string); ok && strings.TrimSpace(s) != "" {
						return strings.TrimSpace(s)
					}
				}
			}
		}
	case []any:
		for _, el := range v {
			if m, ok := el.(map[string]any); ok {
				if s, ok := m["src"].(string); ok && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s)
				}
				if s, ok := m["url"].(string); ok && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s)
				}
			}
		}
	}
	return ""
}

func findDouyinItemObj(html string) map[string]any {
	// 1. window._ROUTER_DATA
	if raw, ok := extractInlineJSON(html, "window._ROUTER_DATA"); ok {
		var root map[string]any
		if json.Unmarshal([]byte(raw), &root) == nil {
			if loader, ok := root["loaderData"].(map[string]any); ok {
				for _, v := range loader {
					m, ok := v.(map[string]any)
					if !ok {
						continue
					}
					vir, ok := m["videoInfoRes"].(map[string]any)
					if !ok {
						vir, ok = m["video_info_res"].(map[string]any)
					}
					if !ok {
						continue
					}
					arr, ok := vir["item_list"].([]any)
					if !ok {
						arr, ok = vir["itemList"].([]any)
					}
					if ok && len(arr) > 0 {
						if itemObj, ok := arr[0].(map[string]any); ok {
							return itemObj
						}
					}
				}
			}
		}
	}
	extractVideoDetail := func(root map[string]any) map[string]any {
		if app, ok := root["app"].(map[string]any); ok {
			if vd, ok := app["videoDetail"].(map[string]any); ok && vd != nil {
				return vd
			}
		}
		if vd, ok := root["videoDetail"].(map[string]any); ok && vd != nil {
			return vd
		}
		return nil
	}
	// 2. <script id="RENDER_DATA">...</script>（URL 编码 JSON）
	if m := reDouyinRenderData.FindStringSubmatch(html); len(m) > 1 {
		encoded := strings.TrimSpace(m[1])
		if encoded != "" {
			decoded, err := url.PathUnescape(encoded)
			if err != nil {
				decoded = encoded
			}
			var root map[string]any
			if json.Unmarshal([]byte(decoded), &root) == nil {
				if vd := extractVideoDetail(root); vd != nil {
					return vd
				}
			}
		}
	}
	// 3. window.SSR_RENDER_DATA
	if raw, ok := extractInlineJSON(html, "window.SSR_RENDER_DATA"); ok {
		var root map[string]any
		if json.Unmarshal([]byte(raw), &root) == nil {
			if vd := extractVideoDetail(root); vd != nil {
				return vd
			}
		}
	}
	return nil
}

func extractDouyinFromHTML(html, id, cookie string) ([]ResolvedItem, string, bool) {
	itemObj := findDouyinItemObj(html)
	if itemObj == nil {
		return nil, "", false
	}
	desc, _ := itemObj["desc"].(string)
	if id == "" {
		id, _ = itemObj["aweme_id"].(string)
		if id == "" {
			id, _ = itemObj["awemeId"].(string)
		}
	}
	author := ""
	if au, ok := itemObj["author"].(map[string]any); ok {
		if nn, _ := au["nickname"].(string); nn != "" {
			author = strings.TrimSpace(nn)
		}
	} else if au, ok := itemObj["authorInfo"].(map[string]any); ok {
		if nn, _ := au["nickname"].(string); nn != "" {
			author = strings.TrimSpace(nn)
		} else if nn, _ := au["nickName"].(string); nn != "" {
			author = strings.TrimSpace(nn)
		}
	}
	base := truncateFileBase(desc, "douyin_"+id)
	mediaHdrs := videoHeaders("douyin", "https://www.iesdouyin.com/", cookie)
	coverURL := ""
	if vid, ok := itemObj["video"].(map[string]any); ok {
		if c := douyinFirstURL(vid["cover"]); c != "" {
			coverURL = ensureHTTPS(c)
		} else if c := douyinFirstURL(vid["origin_cover"]); c != "" {
			coverURL = ensureHTTPS(c)
		}
	}

	var items []ResolvedItem
	if imgs, ok := itemObj["images"].([]any); ok && len(imgs) > 0 {
		for i, it := range imgs {
			im, ok := it.(map[string]any)
			if !ok {
				continue
			}
			u := douyinFirstURL(im)
			if u == "" {
				continue
			}
			u = ensureHTTPS(u)
			if coverURL == "" {
				coverURL = u
			}
			ext := inferImageExt(u, u, "")
			items = append(items, ResolvedItem{
				ID:       fmt.Sprintf("dy_img_%s_%d", id, i+1),
				Name:     fmt.Sprintf("%s_%d.%s", base, i+1, ext),
				URL:      u,
				CoverURL: coverURL,
				Author:   author,
				Summary:  strings.TrimSpace(desc),
				Platform: "douyin",
				Quality:  "原图",
				Headers:  mediaHdrs,
			})
		}
		if len(items) > 0 {
			return items, fmt.Sprintf("抖音图文解析成功：%s（共 %d 张）", base, len(items)), true
		}
	}
	if vid, ok := itemObj["video"].(map[string]any); ok {
		vurl := ""
		for _, k := range []string{"play_addr", "playAddr", "play_addr_h264"} {
			if u := douyinFirstURL(vid[k]); u != "" {
				vurl = u
				break
			}
		}
		if vurl == "" {
			for _, bk := range []string{"bit_rate", "bitRate"} {
				if br, ok := vid[bk].([]any); ok {
					for _, b := range br {
						if bm, ok := b.(map[string]any); ok {
							if u := douyinFirstURL(bm["play_addr"]); u != "" {
								vurl = u
								break
							}
							if u := douyinFirstURL(bm["playAddr"]); u != "" {
								vurl = u
								break
							}
						}
					}
				}
				if vurl != "" {
					break
				}
			}
		}
		if vurl != "" {
			// 替换 playwm -> play 获取无水印地址
			vurl = ensureHTTPS(strings.ReplaceAll(vurl, "/playwm/", "/play/"))
			return []ResolvedItem{{
				ID:       "dy_vid_" + id,
				Name:     base + ".mp4",
				URL:      vurl,
				CoverURL: coverURL,
				Author:   author,
				Summary:  strings.TrimSpace(desc),
				Platform: "douyin",
				Quality:  "无水印",
				Headers:  mediaHdrs,
			}}, fmt.Sprintf("抖音无水印视频解析成功：%s", base), true
		}
	}
	return nil, "", false
}

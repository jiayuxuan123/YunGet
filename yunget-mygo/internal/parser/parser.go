package parser

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type LinkKind string

const (
	KindShare   LinkKind = "share"
	KindVideo   LinkKind = "video"
	KindGitHub  LinkKind = "github"
	KindDirect  LinkKind = "direct"
	KindMagnet  LinkKind = "magnet"
	KindCommand LinkKind = "command"
)

type ParsedLink struct {
	Kind       LinkKind
	Platform   string
	ShareID    string
	Password   string
	RawURL     string
	InitialDir string
}

type ResolvedItem struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Size       int64             `json:"size"`
	IsDir      bool              `json:"isDir"`
	URL        string            `json:"url"`
	Platform   string            `json:"platform"`
	Path       string            `json:"path,omitempty"`
	ModTime    string            `json:"modTime,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	IsHLS      bool              `json:"isHls,omitempty"`
	Quality    string            `json:"quality,omitempty"`
	FIDToken   string            `json:"fidToken,omitempty"`
	ShareID    string            `json:"shareId,omitempty"`
	ShareToken string            `json:"shareToken,omitempty"`
	UserID     string            `json:"userId,omitempty"`
	ParentID   string            `json:"parentId,omitempty"`
	CoverURL   string            `json:"coverUrl,omitempty"`
	Author     string            `json:"author,omitempty"`
	Summary    string            `json:"summary,omitempty"`
	AudioURL   string            `json:"audioUrl,omitempty"`
}

var (
	reURL          = regexp.MustCompile(`https?://[^\s\x{4e00}-\x{9fff}<>"]+`)
	reBareURL      = regexp.MustCompile(`(?i)(?:pan\.quark\.cn|drive\.uc\.cn|pan\.xunlei\.com|pan\.baidu\.com|(?:yun|caiyun|mcloud)\.139\.com|(?:[a-z0-9-]+\.)*123(?:pan|\d+)\.(?:com|cn)|115(?:cdn|rc)?\.com|www\.guangyapan\.com|guangyapan\.com|(?:[a-z0-9-]+\.)*ilanzou\.(?:com|net|org|cn)|(?:[a-z0-9-]+\.)*(?:lanzou[a-z0-9-]*|lan[zs]o[ux]|lanzn)\.(?:com|net|org|cn)|(?:[a-z0-9-]+\.)*feiji(?:pan|x)\.com|(?:[a-z0-9-]+\.)*(?:ctfile\.(?:com|net|cc|cn)|545c\.com|400gb\.com|pipipan\.com))/[^\s\x{4e00}-\x{9fff}<>"]+`)
	reQuark        = regexp.MustCompile(`(?i)pan\.quark\.cn/s/([A-Za-z0-9]+)`)
	reUC           = regexp.MustCompile(`(?i)drive\.uc\.cn/s/([A-Za-z0-9]+)`)
	reXunlei       = regexp.MustCompile(`(?i)pan\.xunlei\.com/s/([A-Za-z0-9_-]+)`)
	reBaidu        = regexp.MustCompile(`(?i)pan\.baidu\.com/s/([A-Za-z0-9_-]+)`)
	reBaiduSurl    = regexp.MustCompile(`(?i)pan\.baidu\.com/[^?\s]*[?&]surl=([A-Za-z0-9_-]+)`)
	reC139         = regexp.MustCompile(`(?i)(?:yun|caiyun|mcloud)\.139\.com/(?:(?:shareweb|sharewap|link)/(?:.*?/)?[wm]/i(?:/|\?)|[wm]/i(?:/|\?)|w/)([A-Za-z0-9_-]+)`)
	reC139LinkID   = regexp.MustCompile(`(?i)(?:yun|caiyun|mcloud)\.139\.com/[^?\s]*[?&]linkID=([A-Za-z0-9_-]+)`)
	rePan123       = regexp.MustCompile(`(?i)(?:^|[/.])123(?:pan|\d+)\.(?:com|cn)/s/([A-Za-z0-9_-]+)`)
	rePan123Sub    = regexp.MustCompile(`(?i)123(?:pan|\d+)\.(?:com|cn)/123pan/([A-Za-z0-9_-]+)`)
	rePan123Srr    = regexp.MustCompile(`(?i)123(?:pan|\d+)\.(?:com|cn)/[^?\s]*[?&]sk=([A-Za-z0-9_-]+)`)
	rePan115       = regexp.MustCompile(`(?i)115(?:cdn|rc)?\.com/s/([A-Za-z0-9]+)`)
	rePan115Cmd    = regexp.MustCompile(`(?i)115(?:cdn|rc)?\.com/(sw[A-Za-z0-9]{8,})-([A-Za-z0-9]{4,8})`)
	reGuangYa      = regexp.MustCompile(`(?i)guangyapan\.com/s/([A-Za-z0-9_-]+)`)
	reILanzou      = regexp.MustCompile(`(?i)(?:^|[/.])ilanzou\.(?:com|net|org|cn)/s/([A-Za-z0-9_-]+)`)
	reLanzou       = regexp.MustCompile(`(?i)(?:^|[/.])(?:lanzou[a-z0-9-]*|lan[zs]o[ux]|lanzn)\.(?:com|net|org|cn)/([A-Za-z0-9_-]+)`)
	reFeijipan     = regexp.MustCompile(`(?i)(?:^|[/.])feiji(?:pan|x)\.com/(?:#/)?s/([A-Za-z0-9]{4,64})`)
	reCTFile       = regexp.MustCompile(`(?i)(?:^|[/.])(?:ctfile\.(?:com|net|cc|cn)|545c\.com|400gb\.com|pipipan\.com)/(?:f|file)/([A-Za-z0-9]+(?:[-_][A-Za-z0-9]+)*)`)
	rePwdURL       = regexp.MustCompile(`(?i)[?&#](?:pwd|password|pass|passcode|code|p)=([A-Za-z0-9]{4,8})`)
	rePwdFragment  = regexp.MustCompile(`#([A-Za-z0-9]{4,6})$`)
	rePwdText      = regexp.MustCompile(`(?:提取码|访问码|密码)[：:\s]*([A-Za-z0-9]{4,8})`)
	reGHRepo       = regexp.MustCompile(`(?i)^https?://github\.com/([^/]+)/([^/?#]+)(?:/releases(?:/tag/([^/?#]+))?)?/?$`)
	reDouyin       = regexp.MustCompile(`(?i)(?:(?:v|jx|www|m|jingxuan)\.)?douyin\.com|iesdouyin\.com`)
	reBilibili     = regexp.MustCompile(`(?i)(?:bilibili\.com/video/|b23\.tv/|bili2233\.cn/)`)
	reXHS          = regexp.MustCompile(`(?i)(?:xiaohongshu\.com|xhslink\.(?:com|cn))`)
	reKuaishou     = regexp.MustCompile(`(?i)(?:kuaishou\.com|v\.kuaishou\.com)`)
	reWeibo        = regexp.MustCompile(`(?i)(?:weibo\.com/tv/show/\d{4}:\d+|video\.weibo\.com/show\?[^\s]*fid=\d+:\d+|(?:m\.)?weibo\.cn/(?:status|statuses|detail)/[0-9A-Za-z]+|weibo\.com/\d+/[0-9A-Za-z]{6,})`)
	reWeiboProfile = regexp.MustCompile(`(?i)weibo\.com/\d+/(?:profile|follow|fans|photos|videos)(?:[/?#]|$)`)
	reAcFun        = regexp.MustCompile(`(?i)acfun\.cn/[^\s]*(?:ac=|/ac)\d+`)
	rePixiv        = regexp.MustCompile(`(?i)pixiv\.net`)
)

func sanitizeShareInput(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, `https\://`, "https://")
	s = strings.ReplaceAll(s, `http\://`, "http://")
	// 去除防和谐插在 ASCII URL 中的孤立“删”字
	reDel := regexp.MustCompile(`(?i)([A-Za-z0-9:/._?#&=%-])(?:删|%e5%88%a0)([A-Za-z0-9:/._?#&=%-])`)
	for i := 0; i < 4; i++ {
		next := reDel.ReplaceAllString(s, "$1$2")
		if next == s {
			break
		}
		s = next
	}
	return s
}

func Detect(text string) *ParsedLink {
	trimmed := sanitizeShareInput(text)
	if strings.HasPrefix(strings.ToLower(trimmed), "magnet:?") {
		return &ParsedLink{Kind: KindMagnet, Platform: "magnet", RawURL: trimmed}
	}
	raw := reURL.FindString(trimmed)
	if raw == "" {
		if bare := reBareURL.FindString(trimmed); bare != "" {
			raw = "https://" + bare
		}
	}
	if raw == "" {
		return DetectKouling(trimmed)
	}
	if idx := strings.Index(raw, "]("); idx > 0 {
		raw = raw[:idx]
	}
	raw = strings.TrimRight(raw, "。，,;；)]}\"'`")
	pwd := ""
	if m := rePwdURL.FindStringSubmatch(raw); len(m) > 1 {
		pwd = m[1]
	} else if m := rePwdText.FindStringSubmatch(trimmed); len(m) > 1 {
		pwd = m[1]
	}

	// 115 口令形态 https://115.com/swxxxx-pwd/
	if m := rePan115Cmd.FindStringSubmatch(raw); len(m) > 2 {
		return &ParsedLink{Kind: KindShare, Platform: "pan115", ShareID: m[1], Password: m[2], RawURL: raw}
	}

	checks := []struct {
		re       *regexp.Regexp
		platform string
		trim1    bool
	}{
		{reQuark, "quark", false},
		{reUC, "uc", false},
		{reXunlei, "xunlei", false},
		{reBaidu, "baidu", true},
		{reBaiduSurl, "baidu", false},
		{reC139, "c139", false},
		{reC139LinkID, "c139", false},
		{rePan123, "pan123", false},
		{rePan123Sub, "pan123", false},
		{rePan123Srr, "pan123", false},
		{rePan115, "pan115", false},
		{reGuangYa, "guangya", false},
		{reFeijipan, "feijipan", false},
		{reCTFile, "ctfile", false},
		{reILanzou, "ilanzou", false},
		{reLanzou, "lanzou", false},
	}
	for _, c := range checks {
		if m := c.re.FindStringSubmatch(raw); len(m) > 1 {
			sid := m[1]
			if c.trim1 && len(sid) > 1 && strings.HasPrefix(sid, "1") {
				sid = sid[1:]
			}
			p := pwd
			if p == "" && (c.platform == "feijipan" || c.platform == "ctfile") {
				if fm := rePwdFragment.FindStringSubmatch(raw); len(fm) > 1 {
					p = fm[1]
				}
			}
			initDir := ""
			if c.platform == "baidu" {
				initDir = extractBaiduShareInitialDir(raw)
			}
			return &ParsedLink{Kind: KindShare, Platform: c.platform, ShareID: sid, Password: p, RawURL: raw, InitialDir: initDir}
		}
	}

	videoChecks := []struct {
		re       *regexp.Regexp
		platform string
	}{
		{reDouyin, "douyin"},
		{reBilibili, "bilibili"},
		{reXHS, "xhs"},
		{reKuaishou, "kuaishou"},
		{reWeibo, "weibo"},
		{reAcFun, "acfun"},
		{rePixiv, "pixiv"},
	}
	for _, vc := range videoChecks {
		if vc.platform == "weibo" && reWeiboProfile.MatchString(raw) {
			continue
		}
		if vc.re.MatchString(raw) {
			return &ParsedLink{Kind: KindVideo, Platform: vc.platform, RawURL: raw}
		}
	}

	if isGitHubURL(raw) {
		return &ParsedLink{Kind: KindGitHub, Platform: "github", RawURL: raw}
	}
	return &ParsedLink{Kind: KindDirect, Platform: "direct", RawURL: raw}
}

var reMagnet = regexp.MustCompile(`(?i)magnet:\?[^\s<>"]+`)

// DetectAll 从混合长文本（多行、单行多链、带各自提取码的群聊消息）中提取全部去重后的有效链接，
// 并按“本链接起至下一条链接前”的局部上下文就近配对提取码，避免跨链接串码。
func DetectAll(text string) []ParsedLink {
	cleaned := sanitizeShareInput(text)
	if strings.TrimSpace(cleaned) == "" {
		return nil
	}
	type hit struct {
		start int
		end   int
		raw   string
	}
	var hits []hit
	for _, loc := range reMagnet.FindAllStringIndex(cleaned, -1) {
		u := strings.TrimRight(cleaned[loc[0]:loc[1]], "。，,;；)]}\"'`")
		if u != "" {
			hits = append(hits, hit{loc[0], loc[1], u})
		}
	}
	for _, loc := range reURL.FindAllStringIndex(cleaned, -1) {
		u := cleaned[loc[0]:loc[1]]
		if idx := strings.Index(u, "]("); idx > 0 {
			u = u[:idx]
		}
		u = strings.TrimRight(u, "。，,;；)]}\"'`")
		if u != "" {
			hits = append(hits, hit{loc[0], loc[1], u})
		}
	}
	for _, loc := range reBareURL.FindAllStringIndex(cleaned, -1) {
		overlaps := false
		for _, h := range hits {
			if loc[0] >= h.start && loc[0] < h.end {
				overlaps = true
				break
			}
		}
		if overlaps {
			continue
		}
		u := "https://" + strings.TrimRight(cleaned[loc[0]:loc[1]], "。，,;；)]}\"'`")
		hits = append(hits, hit{loc[0], loc[1], u})
	}
	if len(hits) == 0 {
		if single := Detect(cleaned); single != nil {
			return []ParsedLink{*single}
		}
		return nil
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].start < hits[j].start })
	seen := make(map[string]struct{}, len(hits))
	out := make([]ParsedLink, 0, len(hits))
	for i, h := range hits {
		key := strings.ToLower(h.raw)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		segEnd := len(cleaned)
		if i+1 < len(hits) {
			segEnd = hits[i+1].start
		}
		segment := cleaned[h.start:segEnd]
		if parsed := Detect(segment); parsed != nil {
			out = append(out, *parsed)
		}
	}
	return out
}

func BaiduErrnoHint(errno int) string {
	switch errno {
	case -6:
		return "登录已失效，请重新登录百度网盘"
	case -12:
		return "提取码错误"
	case 12:
		return "批量转存受限或目标位置已存在同名文件"
	case 8888:
		return "百度接口触发校验限制，请稍后重试或重新登录"
	case 9013:
		return "账号可能触发百度风控限制（建议保持百度并发 ≤ 4，并前往官方客户端验证或更换账号）"
	case 31023:
		return "参数校验失败（请更新到最新版）"
	case 31066:
		return "文件不存在或分享已失效"
	default:
		return ""
	}
}

type Resolver struct {
	Client             *http.Client
	BrowserExtractor   BrowserPageHTMLFunc
	GitHubMirrorPrefix string
}

func NewResolver() *Resolver {
	return &Resolver{
		Client: &http.Client{Timeout: 18 * time.Second},
	}
}

func (r *Resolver) Resolve(ctx context.Context, text, manualPwd string, cookies map[string]string) (*ParsedLink, []ResolvedItem, string, error) {
	parsed := Detect(text)
	if parsed == nil {
		return nil, nil, "", fmt.Errorf("未识别到有效链接，请粘贴网盘分享、视频链接、GitHub 或直链")
	}
	if manualPwd != "" {
		parsed.Password = strings.TrimSpace(manualPwd)
	}
	switch parsed.Kind {
	case KindCommand:
		items, note, err := r.resolveKouling(ctx, parsed, manualPwd, cookies)
		return parsed, items, note, err
	case KindGitHub:
		items, note, err := r.resolveGitHubFull(ctx, parsed.RawURL, cookies["github"], r.GitHubMirrorPrefix)
		return parsed, items, note, err
	case KindDirect:
		item := r.probeDirect(ctx, parsed.RawURL)
		return parsed, []ResolvedItem{item}, "已探测直链，可直接交由 TurboDL 多线程下载", nil
	case KindShare:
		switch parsed.Platform {
		case "baidu":
			items, note, err := r.resolveBaiduShare(ctx, parsed, cookies["baidu"])
			return parsed, items, note, err
		case "quark":
			items, note, err := r.resolveQuarkShare(ctx, parsed, cookies["quark"])
			return parsed, items, note, err
		case "uc":
			items, note, err := r.resolveUCShare(ctx, parsed, cookies["uc"])
			return parsed, items, note, err
		case "pan123":
			items, note, err := r.resolvePan123Share(ctx, parsed)
			return parsed, items, note, err
		case "ctfile":
			items, note, err := r.resolveCtfileShare(ctx, parsed, cookies["ctfile"])
			return parsed, items, note, err
		case "pan115":
			items, note, err := r.resolvePan115Share(ctx, parsed, cookies["pan115"])
			return parsed, items, note, err
		case "c139":
			items, note, err := r.resolveC139Share(ctx, parsed)
			return parsed, items, note, err
		case "xunlei":
			items, note, err := r.resolveXunleiShare(ctx, parsed, cookies["xunlei"])
			return parsed, items, note, err
		case "guangya":
			items, note, err := r.resolveGuangYaShare(ctx, parsed)
			return parsed, items, note, err
		case "feijipan":
			items, note, err := r.resolveFeijipanShare(ctx, parsed)
			return parsed, items, note, err
		case "ilanzou":
			items, note, err := r.resolveILanzouShare(ctx, parsed)
			return parsed, items, note, err
		case "lanzou":
			items, note, err := r.resolveLanzouShare(ctx, parsed)
			return parsed, items, note, err
		default:
			return parsed, nil, fmt.Sprintf("已识别 %s 分享（ID=%s），可通过 moejs 插件扩展解析", parsed.Platform, parsed.ShareID), nil
		}
	case KindVideo:
		ck := cookies[parsed.Platform]
		switch parsed.Platform {
		case "bilibili":
			items, bnote, err := r.resolveBilibiliMeta(ctx, parsed.RawURL, ck)
			return parsed, items, bnote, err
		case "acfun":
			items, note, err := r.resolveAcFun(ctx, parsed.RawURL, ck)
			return parsed, items, note, err
		case "kuaishou":
			items, note, err := r.resolveKuaishou(ctx, parsed.RawURL, ck)
			return parsed, items, note, err
		case "pixiv":
			items, note, err := r.resolvePixiv(ctx, parsed.RawURL, ck)
			return parsed, items, note, err
		case "weibo":
			items, note, err := r.resolveWeibo(ctx, parsed.RawURL, ck)
			return parsed, items, note, err
		case "xhs":
			items, note, err := r.resolveXhs(ctx, parsed.RawURL, ck)
			return parsed, items, note, err
		case "douyin":
			items, note, err := r.resolveDouyin(ctx, parsed.RawURL, ck)
			return parsed, items, note, err
		}
		note := fmt.Sprintf("已识别 %s 视频链接（Cookie 已注入=%v）", parsed.Platform, ck != "")
		return parsed, []ResolvedItem{{
			ID:       parsed.RawURL,
			Name:     fmt.Sprintf("%s_video.mp4", parsed.Platform),
			URL:      parsed.RawURL,
			Platform: parsed.Platform,
			Headers:  videoHeaders(parsed.Platform, parsed.RawURL, ck),
		}}, note, nil
	case KindMagnet:
		return parsed, []ResolvedItem{{
			ID:       parsed.RawURL,
			Name:     "磁力任务",
			URL:      parsed.RawURL,
			Platform: "magnet",
		}}, "已识别磁力链接", nil
	default:
		return parsed, nil, "", fmt.Errorf("暂不支持的链接类型")
	}
}

func (r *Resolver) probeDirect(ctx context.Context, rawURL string) ResolvedItem {
	name := GuessFileName(rawURL)
	var size int64
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err == nil {
		req.Header.Set("User-Agent", "YunGet/3.0.0")
		if resp, err := r.Client.Do(req); err == nil {
			defer resp.Body.Close()
			if resp.ContentLength > 0 {
				size = resp.ContentLength
			}
			if cd := resp.Header.Get("Content-Disposition"); cd != "" {
				if idx := strings.Index(strings.ToLower(cd), "filename="); idx >= 0 {
					fn := strings.Trim(strings.TrimSpace(cd[idx+9:]), "\"'")
					if fn != "" {
						name = fn
					}
				}
			}
		}
	}
	return ResolvedItem{
		ID:       rawURL,
		Name:     name,
		Size:     size,
		URL:      rawURL,
		Platform: "direct",
		Headers:  map[string]string{"User-Agent": "YunGet/3.0.0"},
	}
}

func (r *Resolver) resolveGitHub(ctx context.Context, rawURL string) ([]ResolvedItem, string, error) {
	m := reGHRepo.FindStringSubmatch(rawURL)
	if len(m) < 3 {
		return []ResolvedItem{r.probeDirect(ctx, rawURL)}, "GitHub 直链", nil
	}
	owner, repo, tag := m[1], strings.TrimSuffix(m[2], ".git"), m[3]
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", owner, repo)
	if tag != "" {
		apiURL = fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/tags/%s", owner, repo, url.PathEscape(tag))
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	req.Header.Set("User-Agent", "YunGet/3.0.0")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("GitHub API 返回 HTTP %d", resp.StatusCode)
	}
	var rel struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
			UpdatedAt          string `json:"updated_at"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, "", err
	}
	items := make([]ResolvedItem, 0, len(rel.Assets))
	for _, a := range rel.Assets {
		items = append(items, ResolvedItem{
			ID:       a.BrowserDownloadURL,
			Name:     a.Name,
			Size:     a.Size,
			URL:      a.BrowserDownloadURL,
			Platform: "github",
			ModTime:  a.UpdatedAt,
		})
	}
	return items, fmt.Sprintf("GitHub %s/%s (%s) 共 %d 个发布附件", owner, repo, rel.TagName, len(items)), nil
}

func replaceCookieKey(cookie, key, value string) string {
	parts := make([]string, 0, 8)
	for _, p := range strings.Split(cookie, ";") {
		kv := strings.TrimSpace(p)
		if kv == "" {
			continue
		}
		eq := strings.IndexByte(kv, '=')
		if eq > 0 && strings.EqualFold(strings.TrimSpace(kv[:eq]), key) {
			continue
		}
		parts = append(parts, kv)
	}
	if strings.TrimSpace(value) != "" {
		parts = append(parts, key+"="+strings.TrimSpace(value))
	}
	return strings.Join(parts, "; ")
}

var reBaiduFragmentPath = regexp.MustCompile(`(?i)(?:^|[#?&/])path=([^&#]+)`)

func extractBaiduShareInitialDir(rawURL string) string {
	idx := strings.IndexByte(rawURL, '#')
	if idx < 0 {
		return ""
	}
	m := reBaiduFragmentPath.FindStringSubmatch(rawURL[idx+1:])
	if len(m) < 2 {
		return ""
	}
	decoded, err := url.QueryUnescape(m[1])
	if err != nil {
		decoded = m[1]
	}
	decoded = strings.TrimSpace(decoded)
	if decoded == "" || decoded == "/" {
		return ""
	}
	if !strings.HasPrefix(decoded, "/") {
		decoded = "/" + decoded
	}
	return strings.TrimRight(decoded, "/")
}

func (r *Resolver) resolveBaiduShare(ctx context.Context, parsed *ParsedLink, cookie string) ([]ResolvedItem, string, error) {
	sekey := ""
	if parsed.Password != "" {
		form := url.Values{"pwd": {parsed.Password}, "vcode_str": {""}, "vcode": {""}}.Encode()
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://pan.baidu.com/share/verify?surl="+url.QueryEscape(parsed.ShareID), strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/134.0.0.0 Safari/537.36")
		req.Header.Set("Referer", "https://pan.baidu.com/s/1"+parsed.ShareID)
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, "", err
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		var vr struct {
			Errno  int    `json:"errno"`
			Randsk string `json:"randsk"`
		}
		_ = json.Unmarshal(body, &vr)
		if vr.Errno != 0 {
			hint := BaiduErrnoHint(vr.Errno)
			if hint != "" {
				return nil, "", fmt.Errorf("百度校验提取码失败（errno=%d，%s）", vr.Errno, hint)
			}
			return nil, "", fmt.Errorf("百度校验提取码失败（errno=%d）", vr.Errno)
		}
		sekey = vr.Randsk
	}

	jsonRawStr := func(raw json.RawMessage) string {
		s := strings.TrimSpace(string(raw))
		if s == "" || s == "null" {
			return ""
		}
		var str string
		if json.Unmarshal(raw, &str) == nil {
			return strings.TrimSpace(str)
		}
		return strings.Trim(s, `"`)
	}

	targetDir := strings.TrimSpace(parsed.InitialDir)
	rootFlag := "1"
	if targetDir == "" || targetDir == "/" {
		targetDir = "/"
	} else {
		rootFlag = "0"
	}

	var items []ResolvedItem
	for page := 1; page <= 20; page++ {
		listURL := fmt.Sprintf("https://pan.baidu.com/rest/2.0/xpan/share?method=list&shorturl=%s&page=%d&num=100&root=%s&dir=%s",
			url.QueryEscape(parsed.ShareID), page, rootFlag, url.QueryEscape(targetDir))
		if sekey != "" {
			listURL += "&sekey=" + sekey
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/134.0.0.0 Safari/537.36")
		req.Header.Set("Referer", "https://pan.baidu.com/s/1"+parsed.ShareID)
		authCookie := replaceCookieKey(cookie, "BDCLND", sekey)
		if authCookie != "" {
			req.Header.Set("Cookie", authCookie)
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, "", err
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		var lr struct {
			Errno   int             `json:"errno"`
			ShareID json.RawMessage `json:"share_id"`
			Uk      json.RawMessage `json:"uk"`
			List    []struct {
				FsID           json.Number `json:"fs_id"`
				ServerFilename string      `json:"server_filename"`
				Size           json.Number `json:"size"`
				IsDir          json.Number `json:"isdir"`
				Path           string      `json:"path"`
			} `json:"list"`
		}
		if err := json.Unmarshal(body, &lr); err != nil {
			return nil, "", err
		}
		if lr.Errno != 0 {
			hint := BaiduErrnoHint(lr.Errno)
			if hint != "" {
				return nil, "", fmt.Errorf("百度分享列表失败（errno=%d，%s）", lr.Errno, hint)
			}
			return nil, "", fmt.Errorf("百度分享列表失败（errno=%d）", lr.Errno)
		}
		shareIDStr := jsonRawStr(lr.ShareID)
		if shareIDStr == "" {
			shareIDStr = parsed.ShareID
		}
		ukStr := jsonRawStr(lr.Uk)
		for _, f := range lr.List {
			sz, _ := f.Size.Int64()
			fsID := f.FsID.String()
			items = append(items, ResolvedItem{
				ID:         fsID,
				Name:       f.ServerFilename,
				Size:       sz,
				IsDir:      f.IsDir.String() == "1",
				Path:       f.Path,
				Platform:   "baidu",
				FIDToken:   fsID,
				ShareID:    shareIDStr,
				ShareToken: sekey,
				UserID:     ukStr,
				ParentID:   parsed.ShareID,
			})
		}
		if len(lr.List) < 100 {
			break
		}
	}
	return items, fmt.Sprintf("百度网盘分享解析成功，共 %d 项（已默认套用百度安全并发上限 4）", len(items)), nil
}

func (r *Resolver) resolveQuarkShare(ctx context.Context, parsed *ParsedLink, cookie string) ([]ResolvedItem, string, error) {
	payload, _ := json.Marshal(map[string]string{
		"pwd_id":   parsed.ShareID,
		"passcode": parsed.Password,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://drive-h.quark.cn/1/clouddrive/share/sharepage/token?pr=ucpro&fr=pc", strings.NewReader(string(payload)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/134.0.0.0 Safari/537.36")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tr struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
		Data    struct {
			Stoken string `json:"stoken"`
			Title  string `json:"title"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &tr)
	if tr.Data.Stoken == "" {
		return nil, "", fmt.Errorf("夸克提取分享令牌失败：%s", tr.Message)
	}
	detailURL := fmt.Sprintf("https://drive-h.quark.cn/1/clouddrive/share/sharepage/detail?pr=ucpro&fr=pc&pwd_id=%s&stoken=%s&pdir_fid=0&force=0&_page=1&_size=100",
		url.QueryEscape(parsed.ShareID), url.QueryEscape(tr.Data.Stoken))
	req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, detailURL, nil)
	req2.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/134.0.0.0 Safari/537.36")
	if cookie != "" {
		req2.Header.Set("Cookie", cookie)
	}
	resp2, err := r.Client.Do(req2)
	if err != nil {
		return nil, "", err
	}
	defer resp2.Body.Close()
	body2, _ := io.ReadAll(io.LimitReader(resp2.Body, 2<<20))
	var dr struct {
		Data struct {
			List []struct {
				Fid           string `json:"fid"`
				FileName      string `json:"file_name"`
				Size          int64  `json:"size"`
				Dir           bool   `json:"dir"`
				ShareFidToken string `json:"share_fid_token"`
			} `json:"list"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body2, &dr)
	items := make([]ResolvedItem, 0, len(dr.Data.List))
	for _, f := range dr.Data.List {
		items = append(items, ResolvedItem{
			ID:         f.Fid,
			Name:       f.FileName,
			Size:       f.Size,
			IsDir:      f.Dir,
			Platform:   "quark",
			FIDToken:   f.ShareFidToken,
			ShareID:    parsed.ShareID,
			ShareToken: tr.Data.Stoken,
		})
	}
	return items, fmt.Sprintf("夸克网盘「%s」解析成功，共 %d 项", tr.Data.Title, len(items)), nil
}

// SearchDriveFiles 响应社区需求：支持跨网盘个人文件搜索（全部原生网盘统一走 ListDriveDir）。
func (r *Resolver) SearchDriveFiles(ctx context.Context, platform, cookie, keyword string) ([]ResolvedItem, error) {
	return r.ListDriveDir(ctx, platform, cookie, "", keyword)
}

func bilibiliQualityLabel(qn int) string {
	switch qn {
	case 6, 7:
		return "240P"
	case 16:
		return "360P"
	case 32:
		return "480P"
	case 64:
		return "720P"
	case 74:
		return "720P60"
	case 80:
		return "1080P"
	case 112:
		return "1080P+"
	case 116:
		return "1080P60"
	case 120:
		return "4K"
	case 125:
		return "HDR"
	case 126:
		return "杜比视界"
	case 127:
		return "8K"
	default:
		if qn > 0 {
			return fmt.Sprintf("画质 %d", qn)
		}
		return "直链 MP4"
	}
}

func (r *Resolver) resolveBilibiliMeta(ctx context.Context, rawURL, cookie string) ([]ResolvedItem, string, error) {
	targetURL := rawURL
	low := strings.ToLower(rawURL)
	if strings.Contains(low, "b23.tv") || strings.Contains(low, "bili2233.cn") {
		targetURL = r.expandRedirect(ctx, rawURL, map[string]string{"User-Agent": uaChromeDesktop})
	}
	reBV := regexp.MustCompile(`BV[0-9A-Za-z]{10}`)
	reAV := regexp.MustCompile(`(?i)\bav(\d+)`)
	bv := reBV.FindString(targetURL)
	av := ""
	if bv == "" {
		if am := reAV.FindStringSubmatch(targetURL); len(am) > 1 {
			av = am[1]
		}
	}
	if bv == "" && av == "" {
		return nil, "", fmt.Errorf("未识别到 B 站视频 BV/AV 号")
	}
	viewURL := "https://api.bilibili.com/x/web-interface/view?bvid=" + bv
	if bv == "" {
		viewURL = "https://api.bilibili.com/x/web-interface/view?aid=" + av
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, viewURL, nil)
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Referer", "https://www.bilibili.com")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var vr struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Bvid  string `json:"bvid"`
			Aid   int64  `json:"aid"`
			Title string `json:"title"`
			Desc  string `json:"desc"`
			Pic   string `json:"pic"`
			Cid   int64  `json:"cid"`
			Owner struct {
				Name string `json:"name"`
			} `json:"owner"`
			Pages []struct {
				Page int    `json:"page"`
				Cid  int64  `json:"cid"`
				Part string `json:"part"`
			} `json:"pages"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &vr); err != nil {
		return nil, "", fmt.Errorf("B 站视频信息解析失败: %w", err)
	}
	if vr.Code != 0 || vr.Data.Cid == 0 {
		return nil, "", fmt.Errorf("B 站视频信息获取失败（code=%d %s）", vr.Code, vr.Message)
	}
	if vr.Data.Bvid != "" {
		bv = vr.Data.Bvid
	} else if bv == "" {
		bv = "av" + strconv.FormatInt(vr.Data.Aid, 10)
	}
	coverURL := ensureHTTPS(vr.Data.Pic)
	author := strings.TrimSpace(vr.Data.Owner.Name)
	summary := strings.TrimSpace(vr.Data.Desc)

	type ep struct {
		cid  int64
		name string
	}
	var eps []ep
	if len(vr.Data.Pages) > 1 {
		limit := len(vr.Data.Pages)
		if limit > 12 {
			limit = 12
		}
		for _, pg := range vr.Data.Pages[:limit] {
			part := strings.TrimSpace(pg.Part)
			if part == "" {
				part = fmt.Sprintf("P%d", pg.Page)
			}
			eps = append(eps, ep{cid: pg.Cid, name: fmt.Sprintf("%s_P%d_%s", sanitizeName(vr.Data.Title), pg.Page, sanitizeName(part))})
		}
	} else {
		eps = append(eps, ep{cid: vr.Data.Cid, name: sanitizeName(vr.Data.Title)})
	}
	hdrs := videoHeaders("bilibili", "https://www.bilibili.com/video/"+bv, cookie)

	fetchPlay := func(cid int64, fnval int, extra string) (struct {
		Quality int `json:"quality"`
		Durl    []struct {
			URL  string `json:"url"`
			Size int64  `json:"size"`
		} `json:"durl"`
		Dash *struct {
			Video []struct {
				BaseURL      string `json:"baseUrl"`
				BaseURLSnake string `json:"base_url"`
				ID           int    `json:"id"`
				Bandwidth    int64  `json:"bandwidth"`
			} `json:"video"`
			Audio []struct {
				BaseURL      string `json:"baseUrl"`
				BaseURLSnake string `json:"base_url"`
				ID           int    `json:"id"`
				Bandwidth    int64  `json:"bandwidth"`
			} `json:"audio"`
		} `json:"dash"`
	}, error) {
		var out struct {
			Code int `json:"code"`
			Data struct {
				Quality int `json:"quality"`
				Durl    []struct {
					URL  string `json:"url"`
					Size int64  `json:"size"`
				} `json:"durl"`
				Dash *struct {
					Video []struct {
						BaseURL      string `json:"baseUrl"`
						BaseURLSnake string `json:"base_url"`
						ID           int    `json:"id"`
						Bandwidth    int64  `json:"bandwidth"`
					} `json:"video"`
					Audio []struct {
						BaseURL      string `json:"baseUrl"`
						BaseURLSnake string `json:"base_url"`
						ID           int    `json:"id"`
						Bandwidth    int64  `json:"bandwidth"`
					} `json:"audio"`
				} `json:"dash"`
			} `json:"data"`
		}
		playURL := fmt.Sprintf("https://api.bilibili.com/x/player/playurl?bvid=%s&cid=%d&qn=120&fnval=%d&fnver=0&fourk=1%s", bv, cid, fnval, extra)
		req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, playURL, nil)
		req2.Header.Set("User-Agent", uaChromeDesktop)
		req2.Header.Set("Referer", "https://www.bilibili.com/video/"+bv)
		if cookie != "" {
			req2.Header.Set("Cookie", cookie)
		}
		resp2, err := r.Client.Do(req2)
		if err != nil {
			return out.Data, err
		}
		defer resp2.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp2.Body, 2<<20))
		if err := json.Unmarshal(b, &out); err != nil {
			return out.Data, err
		}
		return out.Data, nil
	}

	var items []ResolvedItem
	for idx, e := range eps {
		// 优先请求高码率 DASH（qn=120, fnval=4048），失败或无流再回退 fnval=1 单文件 durl
		pdata, err := fetchPlay(e.cid, 4048, "")
		if err == nil && pdata.Dash != nil && len(pdata.Dash.Video) > 0 {
			bestV := pdata.Dash.Video[0]
			bestVURL := ensureHTTPS(bestV.BaseURL)
			if bestVURL == "" {
				bestVURL = ensureHTTPS(bestV.BaseURLSnake)
			}
			for _, v := range pdata.Dash.Video {
				u := ensureHTTPS(v.BaseURL)
				if u == "" {
					u = ensureHTTPS(v.BaseURLSnake)
				}
				if u == "" {
					continue
				}
				if bestVURL == "" || v.ID > bestV.ID || (v.ID == bestV.ID && v.Bandwidth > bestV.Bandwidth) {
					bestV = v
					bestVURL = u
				}
			}
			bestAURL := ""
			bestAID := -1
			var bestABW int64 = -1
			for _, a := range pdata.Dash.Audio {
				u := ensureHTTPS(a.BaseURL)
				if u == "" {
					u = ensureHTTPS(a.BaseURLSnake)
				}
				if u == "" {
					continue
				}
				if bestAURL == "" || a.ID > bestAID || (a.ID == bestAID && a.Bandwidth > bestABW) {
					bestAID = a.ID
					bestABW = a.Bandwidth
					bestAURL = u
				}
			}
			if bestVURL != "" {
				items = append(items, ResolvedItem{
					ID:       fmt.Sprintf("%s_p%d_v", bv, idx+1),
					Name:     e.name + "_video.m4s",
					URL:      bestVURL,
					AudioURL: bestAURL,
					CoverURL: coverURL,
					Author:   author,
					Summary:  summary,
					Platform: "bilibili",
					Quality:  bilibiliQualityLabel(bestV.ID),
					Headers:  hdrs,
				})
				if bestAURL != "" {
					items = append(items, ResolvedItem{
						ID:       fmt.Sprintf("%s_p%d_a", bv, idx+1),
						Name:     e.name + "_audio.m4s",
						URL:      bestAURL,
						CoverURL: coverURL,
						Author:   author,
						Summary:  summary,
						Platform: "bilibili",
						Quality:  "DASH 音频",
						Headers:  hdrs,
					})
				}
				continue
			}
		}

		// 回退 fnval=1 单文件 durl
		if err != nil || len(pdata.Durl) == 0 {
			if p2, err2 := fetchPlay(e.cid, 1, "&platform=html5&high_quality=1"); err2 == nil {
				pdata = p2
			}
		}
		if len(pdata.Durl) > 0 && pdata.Durl[0].URL != "" {
			items = append(items, ResolvedItem{
				ID:       fmt.Sprintf("%s_p%d", bv, idx+1),
				Name:     e.name + ".mp4",
				Size:     pdata.Durl[0].Size,
				URL:      ensureHTTPS(pdata.Durl[0].URL),
				CoverURL: coverURL,
				Author:   author,
				Summary:  summary,
				Platform: "bilibili",
				Quality:  bilibiliQualityLabel(pdata.Quality),
				Headers:  hdrs,
			})
		}
	}
	if len(items) == 0 {
		return nil, "", fmt.Errorf("未取到 B 站可用视频流")
	}
	return items, fmt.Sprintf("B 站视频解析成功：%s（共 %d 条流）", vr.Data.Title, len(items)), nil
}

func videoHeaders(platform, referer, cookie string) map[string]string {
	h := map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36",
		"Referer":    referer,
	}
	if cookie != "" {
		h["Cookie"] = cookie
	}
	return h
}

func GuessFileName(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "download.bin"
	}
	base := path.Base(u.Path)
	if dec, err := url.QueryUnescape(base); err == nil && dec != "" {
		base = dec
	}
	base = sanitizeName(base)
	if base == "" || base == "." || base == "/" {
		return fmt.Sprintf("download_%d.bin", time.Now().Unix())
	}
	return base
}

func sanitizeName(s string) string {
	repl := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	return strings.TrimSpace(repl.Replace(s))
}

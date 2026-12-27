package updater

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	PrimaryReleasesURL  = "https://yunget.yunl.us.ci/assets/releases.json"
	GitHubReleasesAtom  = "https://github.com/jiayuxuan123/YunGet/releases.atom"
	GitHubReleasesURL   = "https://api.github.com/repos/jiayuxuan123/YunGet/releases?per_page=20"
	OfficialDownloadCDN = "https://dl.yunl.us.ci/yunget/releases/download"

	InstallModeInstaller = "installer"
	InstallModePortable  = "portable"
)

type ReleaseAsset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256,omitempty"`
}

type ReleaseInfo struct {
	Tag        string         `json:"tag"`
	Version    string         `json:"version"`
	Name       string         `json:"name"`
	Published  string         `json:"published"`
	Prerelease bool           `json:"prerelease"`
	PageURL    string         `json:"url"`
	Summary    string         `json:"summary"`
	Assets     []ReleaseAsset `json:"assets"`
	Source     string         `json:"source"`
}

type CheckOptions struct {
	CurrentVersion     string
	IncludePrerelease  bool
	ProxyURL           string
	GitHubMirrorPrefix string
	GitHubToken        string
	TransportWrapper   func(http.RoundTripper) http.RoundTripper
}

type CheckResult struct {
	HasUpdate      bool          `json:"hasUpdate"`
	Latest         *ReleaseInfo  `json:"latest,omitempty"`
	CurrentVersion string        `json:"currentVersion"`
	InstallMode    string        `json:"installMode"`
	SelectedAsset  *ReleaseAsset `json:"selectedAsset,omitempty"`
	DownloadURLs   []string      `json:"downloadUrls,omitempty"`
	DeltaAsset     *ReleaseAsset `json:"deltaAsset,omitempty"`
	DeltaURLs      []string      `json:"deltaUrls,omitempty"`
	Error          string        `json:"error,omitempty"`
}

type DownloadProgress struct {
	Downloaded int64   `json:"downloaded"`
	Total      int64   `json:"total"`
	SpeedBps   float64 `json:"speedBps"`
	Stage      string  `json:"stage"`
}

type checkEndpoints struct {
	primaryURL      string
	atomURL         string
	fallbackURL     string
	downloadBaseURL string
	exeDir          string
}

// Check 检查官方镜像源与零配额 GitHub Atom 订阅（仅在镜像滞后或失效时按需调 GitHub REST API），返回最高可用版本与下载候选链。
func Check(ctx context.Context, opts CheckOptions) CheckResult {
	return checkReleases(ctx, opts, checkEndpoints{
		primaryURL:      PrimaryReleasesURL,
		atomURL:         GitHubReleasesAtom,
		fallbackURL:     GitHubReleasesURL,
		downloadBaseURL: OfficialDownloadCDN,
	})
}

func checkReleases(ctx context.Context, opts CheckOptions, ep checkEndpoints) CheckResult {
	mode := DetectInstallMode()
	if strings.TrimSpace(ep.exeDir) != "" {
		mode = DetectInstallModeInDir(ep.exeDir)
	}
	res := CheckResult{
		CurrentVersion: normalizeVersionString(opts.CurrentVersion),
		InstallMode:    mode,
	}
	cl, err := newHTTPClient(opts.ProxyURL, 15*time.Second)
	if err != nil {
		res.Error = fmt.Sprintf("代理配置无效: %v", err)
		return res
	}
	if opts.TransportWrapper != nil {
		cl.Transport = opts.TransportWrapper(cl.Transport)
	}

	var releases []ReleaseInfo
	var atomLatestTag string
	var primaryErr, fallbackErr error
	var wg sync.WaitGroup
	if ep.atomURL != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			probe, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			atomLatestTag, _ = fetchGitHubAtomLatestTag(probe, cl, ep.atomURL, opts.IncludePrerelease)
		}()
	}
	if ep.primaryURL != "" {
		releases, primaryErr = fetchPrimaryReleases(ctx, cl, ep.primaryURL)
	}
	wg.Wait()

	bestPrimaryVer := ""
	for i := range releases {
		cand := releases[i]
		if !opts.IncludePrerelease && cand.Prerelease {
			continue
		}
		v := cand.Version
		if v == "" {
			v = normalizeVersionString(cand.Tag)
		}
		if v != "" && (bestPrimaryVer == "" || CompareVersion(v, bestPrimaryVer) > 0) {
			bestPrimaryVer = v
		}
	}

	// 仅在两种情况下请求 api.github.com：
	// 1) 官网 CF 镜像失败或无可用版本；
	// 2) 零配额 releases.atom 明确发现仓库已有比 CF 镜像更新的版本（秒级对齐仓库，常态零 API 配额消耗）。
	needGitHubAPI := len(releases) == 0 ||
		(atomLatestTag != "" && (bestPrimaryVer == "" || CompareVersion(atomLatestTag, bestPrimaryVer) > 0))
	if needGitHubAPI && ep.fallbackURL != "" {
		probe, cancel := context.WithTimeout(ctx, 8*time.Second)
		ghList, ghErr := fetchGitHubReleases(probe, cl, ep.fallbackURL, opts.GitHubToken)
		cancel()
		fallbackErr = ghErr
		releases = append(releases, ghList...)
	}
	if len(releases) == 0 {
		switch {
		case primaryErr != nil && fallbackErr != nil:
			res.Error = fmt.Sprintf("检查更新失败: 官方源(%v); GitHub(%v)", primaryErr, fallbackErr)
		case primaryErr != nil:
			res.Error = fmt.Sprintf("检查更新失败: %v", primaryErr)
		case fallbackErr != nil:
			res.Error = fmt.Sprintf("检查更新失败: %v", fallbackErr)
		default:
			res.Error = "未获取到任何可用发布版本"
		}
		return res
	}

	var best *ReleaseInfo
	for i := range releases {
		cand := releases[i]
		if !opts.IncludePrerelease && cand.Prerelease {
			continue
		}
		if cand.Version == "" {
			cand.Version = normalizeVersionString(cand.Tag)
		}
		if cand.Version == "" {
			continue
		}
		if best == nil || CompareVersion(cand.Version, best.Version) > 0 {
			copyCand := cand
			best = &copyCand
		}
	}
	if best == nil {
		return res
	}

	res.Latest = best
	res.HasUpdate = CompareVersion(best.Version, opts.CurrentVersion) > 0
	var fullAssetSize int64
	if asset := SelectAsset(*best, mode); asset != nil {
		res.SelectedAsset = asset
		fullAssetSize = asset.Size
		res.DownloadURLs = buildDownloadURLsWithBase(ep.downloadBaseURL, best.Tag, *asset, opts.GitHubMirrorPrefix)
	}
	if delta := SelectWindowsDeltaAsset(*best, opts.CurrentVersion, fullAssetSize); delta != nil {
		res.DeltaAsset = delta
		res.DeltaURLs = buildDownloadURLsWithBase(ep.downloadBaseURL, best.Tag, *delta, opts.GitHubMirrorPrefix)
	}
	return res
}

func fetchPrimaryReleases(ctx context.Context, cl *http.Client, endpoint string) ([]ReleaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "YunGet-Updater")
	req.Header.Set("Accept", "application/json")
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Latest   json.RawMessage `json:"latest"`
		Releases []ReleaseInfo   `json:"releases"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	var latestObj ReleaseInfo
	hasLatestObj := false
	rawLatest := strings.TrimSpace(string(payload.Latest))
	if strings.HasPrefix(rawLatest, "{") {
		if err := json.Unmarshal(payload.Latest, &latestObj); err != nil {
			return nil, err
		}
		hasLatestObj = strings.TrimSpace(latestObj.Tag) != "" || strings.TrimSpace(latestObj.Version) != ""
	}
	if len(payload.Releases) == 0 && !hasLatestObj {
		return nil, errors.New("releases 为空")
	}
	normalizeOfficial := func(r ReleaseInfo) ReleaseInfo {
		if r.Version == "" {
			r.Version = normalizeVersionString(r.Tag)
		} else {
			r.Version = normalizeVersionString(r.Version)
		}
		r.Source = "official"
		return r
	}
	out := make([]ReleaseInfo, 0, len(payload.Releases)+1)
	seenTags := make(map[string]bool, len(payload.Releases)+1)
	for _, r := range payload.Releases {
		nr := normalizeOfficial(r)
		if key := strings.ToLower(strings.TrimSpace(nr.Tag)); key != "" {
			seenTags[key] = true
		}
		out = append(out, nr)
	}
	if hasLatestObj {
		nr := normalizeOfficial(latestObj)
		key := strings.ToLower(strings.TrimSpace(nr.Tag))
		if key == "" || !seenTags[key] {
			out = append([]ReleaseInfo{nr}, out...)
		}
	}
	return out, nil
}

type ghReleasesCacheEntry struct {
	etag      string
	releases  []ReleaseInfo
	fetchedAt time.Time
}

var (
	ghCacheMu              sync.Mutex
	ghReleasesCache        = map[string]ghReleasesCacheEntry{}
	ghRateLimitedUntil     time.Time
	ghReleasesCacheTTL     = 15 * time.Minute
)

var reAtomReleaseTag = regexp.MustCompile(`/releases/tag/([^"'<>\s/?#]+)`)

func isPrereleaseTag(tag string) bool {
	v := strings.TrimSpace(tag)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	return strings.Contains(v, "-")
}

func parseAtomLatestTag(xmlBody string, includePrerelease bool) string {
	matches := reAtomReleaseTag.FindAllStringSubmatch(xmlBody, -1)
	best := ""
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		raw := strings.TrimSpace(m[1])
		if decoded, err := url.PathUnescape(raw); err == nil {
			raw = strings.TrimSpace(decoded)
		}
		if raw == "" {
			continue
		}
		if !includePrerelease && isPrereleaseTag(raw) {
			continue
		}
		if best == "" || CompareVersion(raw, best) > 0 {
			best = raw
		}
	}
	return best
}

func fetchGitHubAtomLatestTag(ctx context.Context, cl *http.Client, endpoint string, includePrerelease bool) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "YunGet-Updater")
	req.Header.Set("Accept", "application/atom+xml, application/xml, text/xml")
	resp, err := cl.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	return parseAtomLatestTag(string(body), includePrerelease), nil
}

func fetchGitHubReleases(ctx context.Context, cl *http.Client, endpoint, token string) ([]ReleaseInfo, error) {
	now := time.Now()
	cleanToken := strings.TrimSpace(token)
	ghCacheMu.Lock()
	cached, hasCached := ghReleasesCache[endpoint]
	rateLimited := cleanToken == "" && now.Before(ghRateLimitedUntil)
	ghCacheMu.Unlock()

	if hasCached && now.Sub(cached.fetchedAt) < ghReleasesCacheTTL {
		return cached.releases, nil
	}
	if rateLimited && (!hasCached || cached.etag == "") {
		if hasCached {
			return cached.releases, nil
		}
		return nil, errors.New("GitHub API 匿名限额冷却中")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "YunGet-Updater")
	req.Header.Set("Accept", "application/vnd.github+json")
	if hasCached && cached.etag != "" {
		req.Header.Set("If-None-Match", cached.etag)
	}
	if cleanToken != "" {
		req.Header.Set("Authorization", "Bearer "+cleanToken)
	}
	resp, err := cl.Do(req)
	if err != nil {
		if hasCached {
			return cached.releases, nil
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && hasCached {
		ghCacheMu.Lock()
		cached.fetchedAt = now
		ghReleasesCache[endpoint] = cached
		ghCacheMu.Unlock()
		return cached.releases, nil
	}
	if (resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0") || resp.StatusCode == http.StatusTooManyRequests {
		until := now.Add(5 * time.Minute)
		if resetStr := strings.TrimSpace(resp.Header.Get("X-RateLimit-Reset")); resetStr != "" {
			if sec, err := strconv.ParseInt(resetStr, 10, 64); err == nil {
				t := time.Unix(sec, 0)
				if t.After(now) {
					if maxUntil := now.Add(10 * time.Minute); t.After(maxUntil) {
						t = maxUntil
					}
					until = t
				}
			}
		}
		ghCacheMu.Lock()
		ghRateLimitedUntil = until
		ghCacheMu.Unlock()
		if hasCached {
			return cached.releases, nil
		}
		return nil, fmt.Errorf("HTTP %d (rate limited)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if hasCached {
			return cached.releases, nil
		}
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var ghList []struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		PublishedAt string `json:"published_at"`
		Prerelease  bool   `json:"prerelease"`
		Draft       bool   `json:"draft"`
		HTMLURL     string `json:"html_url"`
		Body        string `json:"body"`
		Assets      []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Digest             string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&ghList); err != nil {
		return nil, err
	}
	out := make([]ReleaseInfo, 0, len(ghList))
	for _, g := range ghList {
		if g.Draft {
			continue
		}
		assets := make([]ReleaseAsset, 0, len(g.Assets))
		for _, a := range g.Assets {
			sha := strings.TrimPrefix(strings.TrimSpace(a.Digest), "sha256:")
			assets = append(assets, ReleaseAsset{
				Name:   a.Name,
				Size:   a.Size,
				URL:    a.BrowserDownloadURL,
				SHA256: sha,
			})
		}
		out = append(out, ReleaseInfo{
			Tag:        g.TagName,
			Version:    normalizeVersionString(g.TagName),
			Name:       g.Name,
			Published:  g.PublishedAt,
			Prerelease: g.Prerelease,
			PageURL:    g.HTMLURL,
			Summary:    g.Body,
			Assets:     assets,
			Source:     "github",
		})
	}
	if len(out) == 0 {
		return nil, errors.New("GitHub 无可用发布")
	}
	etag := strings.TrimSpace(resp.Header.Get("ETag"))
	if etag == "" && hasCached {
		etag = cached.etag
	}
	ghCacheMu.Lock()
	ghRateLimitedUntil = time.Time{}
	ghReleasesCache[endpoint] = ghReleasesCacheEntry{
		etag:      etag,
		releases:  out,
		fetchedAt: now,
	}
	ghCacheMu.Unlock()
	return out, nil
}

func newHTTPClient(proxyURL string, timeout time.Duration) (*http.Client, error) {
	baseTr, ok := http.DefaultTransport.(*http.Transport)
	var tr *http.Transport
	if ok {
		tr = baseTr.Clone()
	} else {
		tr = &http.Transport{}
	}
	tr.ResponseHeaderTimeout = 20 * time.Second
	rawProxy := strings.TrimSpace(proxyURL)
	if rawProxy != "" {
		if !strings.Contains(rawProxy, "://") {
			rawProxy = "http://" + rawProxy
		}
		u, err := url.Parse(rawProxy)
		if err != nil || u.Host == "" {
			return nil, fmt.Errorf("无法解析代理地址 %q", proxyURL)
		}
		tr.Proxy = http.ProxyURL(u)
	} else {
		tr.Proxy = http.ProxyFromEnvironment
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
}

// DetectInstallMode 根据当前可执行文件目录是否存在 uninstall.exe 识别安装版或便携版。
func DetectInstallMode() string {
	exe, err := os.Executable()
	if err != nil {
		return InstallModePortable
	}
	return DetectInstallModeInDir(filepath.Dir(exe))
}

// DetectInstallModeInDir 在指定目录识别安装模式（供单测注入 exeDir 使用）。
func DetectInstallModeInDir(exeDir string) string {
	dir := strings.TrimSpace(exeDir)
	if dir == "" {
		return InstallModePortable
	}
	info, err := os.Stat(filepath.Join(dir, "uninstall.exe"))
	if err == nil && !info.IsDir() {
		return InstallModeInstaller
	}
	return InstallModePortable
}

// SelectAsset 按安装模式从发布资产中筛选最匹配的安装包或便携压缩包。
func SelectAsset(rel ReleaseInfo, mode string) *ReleaseAsset {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case InstallModeInstaller:
		for _, a := range rel.Assets {
			if strings.HasSuffix(strings.ToLower(a.Name), "x64-setup.exe") {
				c := a
				return &c
			}
		}
		for _, a := range rel.Assets {
			ln := strings.ToLower(a.Name)
			if strings.Contains(ln, "setup") && strings.HasSuffix(ln, ".exe") {
				c := a
				return &c
			}
		}
	default:
		for _, a := range rel.Assets {
			if strings.HasSuffix(strings.ToLower(a.Name), "windows-x64-portable.zip") {
				c := a
				return &c
			}
		}
		for _, a := range rel.Assets {
			ln := strings.ToLower(a.Name)
			if strings.Contains(ln, "portable") && strings.HasSuffix(ln, ".zip") {
				c := a
				return &c
			}
		}
	}
	return nil
}

// BuildDownloadURLs 按优先级构造下载候选列表：dl.yunl.us.ci CDN -> GitHub 镜像前缀 -> 原链。
func BuildDownloadURLs(tag string, asset ReleaseAsset, githubMirrorPrefix string) []string {
	return buildDownloadURLsWithBase(OfficialDownloadCDN, tag, asset, githubMirrorPrefix)
}

func buildDownloadURLsWithBase(cdnBase, tag string, asset ReleaseAsset, githubMirrorPrefix string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		out = append(out, u)
	}
	if cdnBase != "" && strings.TrimSpace(tag) != "" && strings.TrimSpace(asset.Name) != "" {
		add(strings.TrimRight(cdnBase, "/") + "/" + url.PathEscape(strings.TrimSpace(tag)) + "/" + url.PathEscape(strings.TrimSpace(asset.Name)))
	}
	if prefix := strings.TrimSpace(githubMirrorPrefix); prefix != "" && strings.TrimSpace(asset.URL) != "" {
		add(strings.TrimRight(prefix, "/") + "/" + strings.TrimSpace(asset.URL))
	}
	add(asset.URL)
	return out
}

// CompareVersion 执行严格 SemVer 比较（支持 v 前缀、多段数字及自然数字预发布比较，返回 -1/0/1）。
func CompareVersion(a, b string) int {
	pa := parseSemVer(a)
	pb := parseSemVer(b)
	maxCore := len(pa.core)
	if len(pb.core) > maxCore {
		maxCore = len(pb.core)
	}
	for i := 0; i < maxCore; i++ {
		var va, vb int
		if i < len(pa.core) {
			va = pa.core[i]
		}
		if i < len(pb.core) {
			vb = pb.core[i]
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	if len(pa.pre) == 0 && len(pb.pre) == 0 {
		return 0
	}
	if len(pa.pre) == 0 {
		return 1
	}
	if len(pb.pre) == 0 {
		return -1
	}
	minPre := len(pa.pre)
	if len(pb.pre) < minPre {
		minPre = len(pb.pre)
	}
	for i := 0; i < minPre; i++ {
		if cmp := comparePreIdentifier(pa.pre[i], pb.pre[i]); cmp != 0 {
			return cmp
		}
	}
	if len(pa.pre) < len(pb.pre) {
		return -1
	}
	if len(pa.pre) > len(pb.pre) {
		return 1
	}
	return 0
}

type parsedSemVer struct {
	core []int
	pre  []string
}

func normalizeVersionString(v string) string {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

func parseSemVer(v string) parsedSemVer {
	norm := normalizeVersionString(v)
	if norm == "" {
		return parsedSemVer{}
	}
	coreStr := norm
	preStr := ""
	if idx := strings.IndexByte(norm, '-'); idx >= 0 {
		coreStr = norm[:idx]
		preStr = norm[idx+1:]
	}
	coreParts := strings.Split(coreStr, ".")
	core := make([]int, 0, len(coreParts))
	for _, part := range coreParts {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			n = 0
		}
		core = append(core, n)
	}
	var pre []string
	if preStr != "" {
		for _, id := range strings.Split(preStr, ".") {
			if id != "" {
				pre = append(pre, id)
			}
		}
	}
	return parsedSemVer{core: core, pre: pre}
}

type naturalChunk struct {
	isNum bool
	num   uint64
	text  string
}

func tokenizeNatural(s string) []naturalChunk {
	var out []naturalChunk
	for i := 0; i < len(s); {
		isDigit := s[i] >= '0' && s[i] <= '9'
		j := i + 1
		for j < len(s) && ((s[j] >= '0' && s[j] <= '9') == isDigit) {
			j++
		}
		part := s[i:j]
		if isDigit {
			n, _ := strconv.ParseUint(part, 10, 64)
			out = append(out, naturalChunk{isNum: true, num: n})
		} else {
			out = append(out, naturalChunk{text: strings.ToLower(part)})
		}
		i = j
	}
	return out
}

func comparePreIdentifier(a, b string) int {
	ca := tokenizeNatural(a)
	cb := tokenizeNatural(b)
	minLen := len(ca)
	if len(cb) < minLen {
		minLen = len(cb)
	}
	for i := 0; i < minLen; i++ {
		xa, xb := ca[i], cb[i]
		switch {
		case xa.isNum && xb.isNum:
			if xa.num < xb.num {
				return -1
			}
			if xa.num > xb.num {
				return 1
			}
		case xa.isNum && !xb.isNum:
			return -1
		case !xa.isNum && xb.isNum:
			return 1
		default:
			if xa.text < xb.text {
				return -1
			}
			if xa.text > xb.text {
				return 1
			}
		}
	}
	if len(ca) < len(cb) {
		return -1
	}
	if len(ca) > len(cb) {
		return 1
	}
	return 0
}

// DownloadAndVerify 顺序尝试候选下载 URL，流式写入临时 .part 文件并校验 SHA-256。
func DownloadAndVerify(
	ctx context.Context,
	version string,
	asset ReleaseAsset,
	urls []string,
	proxyURL string,
	onProgress func(DownloadProgress),
) (string, error) {
	return DownloadAndVerifyWithTransport(ctx, version, asset, urls, proxyURL, nil, onProgress)
}

// DownloadAndVerifyWithTransport 支持注入自定义 Transport 包装器（如黑匣子拦截器）。
func DownloadAndVerifyWithTransport(
	ctx context.Context,
	version string,
	asset ReleaseAsset,
	urls []string,
	proxyURL string,
	wrapTransport func(http.RoundTripper) http.RoundTripper,
	onProgress func(DownloadProgress),
) (string, error) {
	candidates := make([]string, 0, len(urls)+1)
	for _, u := range urls {
		if strings.TrimSpace(u) != "" {
			candidates = append(candidates, strings.TrimSpace(u))
		}
	}
	if len(candidates) == 0 && strings.TrimSpace(asset.URL) != "" {
		candidates = append(candidates, strings.TrimSpace(asset.URL))
	}
	if len(candidates) == 0 {
		return "", errors.New("没有可用的下载地址")
	}

	safeName := sanitizePathSegment(filepath.Base(asset.Name))
	if safeName == "" || safeName == "." || safeName == ".." {
		return "", fmt.Errorf("非法更新文件名: %q", asset.Name)
	}
	safeVer := sanitizePathSegment(normalizeVersionString(version))
	if safeVer == "" {
		safeVer = "latest"
	}

	updateDir := filepath.Join(os.TempDir(), "yunget-updates", safeVer)
	if err := os.MkdirAll(updateDir, 0o755); err != nil {
		return "", fmt.Errorf("创建更新临时目录失败: %w", err)
	}
	partPath := filepath.Join(updateDir, safeName+".part")
	finalPath := filepath.Join(updateDir, safeName)

	cl, err := newHTTPClient(proxyURL, 0)
	if err != nil {
		return "", err
	}
	if wrapTransport != nil {
		cl.Transport = wrapTransport(cl.Transport)
	}

	expectedSHA := strings.ToLower(strings.TrimSpace(asset.SHA256))
	var lastErr error
	for _, dlURL := range candidates {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		actualSHA, downloaded, total, dlErr := downloadSingleCandidate(ctx, cl, dlURL, partPath, asset.Size, onProgress)
		if dlErr != nil {
			_ = os.Remove(partPath)
			lastErr = dlErr
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			continue
		}
		if onProgress != nil {
			onProgress(DownloadProgress{
				Downloaded: downloaded,
				Total:      total,
				Stage:      "verifying",
			})
		}
		if expectedSHA != "" && actualSHA != expectedSHA {
			_ = os.Remove(partPath)
			lastErr = fmt.Errorf("SHA-256 校验失败: 期望 %s, 实际 %s", expectedSHA, actualSHA)
			continue
		}
		_ = os.Remove(finalPath)
		if err := os.Rename(partPath, finalPath); err != nil {
			_ = os.Remove(partPath)
			return "", fmt.Errorf("重命名更新文件失败: %w", err)
		}
		if onProgress != nil {
			onProgress(DownloadProgress{
				Downloaded: downloaded,
				Total:      total,
				Stage:      "completed",
			})
		}
		return finalPath, nil
	}
	if lastErr == nil {
		lastErr = errors.New("所有下载地址均失败")
	}
	return "", lastErr
}

func downloadSingleCandidate(
	ctx context.Context,
	cl *http.Client,
	dlURL string,
	partPath string,
	hintSize int64,
	onProgress func(DownloadProgress),
) (shaHex string, downloaded int64, total int64, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return "", 0, 0, err
	}
	req.Header.Set("User-Agent", "YunGet-Updater")
	resp, err := cl.Do(req)
	if err != nil {
		return "", 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", 0, 0, fmt.Errorf("下载失败 HTTP %d (%s)", resp.StatusCode, dlURL)
	}

	total = resp.ContentLength
	if total <= 0 && hintSize > 0 {
		total = hintSize
	}

	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", 0, 0, err
	}
	defer f.Close()

	hasher := sha256.New()
	buf := make([]byte, 32*1024)
	start := time.Now()
	lastEmit := time.Time{}

	emit := func(force bool) {
		if onProgress == nil {
			return
		}
		now := time.Now()
		if !force && !lastEmit.IsZero() && now.Sub(lastEmit) < 100*time.Millisecond {
			return
		}
		lastEmit = now
		elapsed := now.Sub(start).Seconds()
		var bps float64
		if elapsed > 0 {
			bps = float64(downloaded) / elapsed
		}
		onProgress(DownloadProgress{
			Downloaded: downloaded,
			Total:      total,
			SpeedBps:   bps,
			Stage:      "downloading",
		})
	}
	emit(true)

	for {
		if ctx.Err() != nil {
			return "", downloaded, total, ctx.Err()
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return "", downloaded, total, werr
			}
			_, _ = hasher.Write(buf[:n])
			downloaded += int64(n)
			emit(false)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", downloaded, total, rerr
		}
	}
	if err := f.Sync(); err != nil {
		return "", downloaded, total, err
	}
	emit(true)
	return hex.EncodeToString(hasher.Sum(nil)), downloaded, total, nil
}

func sanitizePathSegment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteByte('_')
		default:
			if r >= 32 {
				b.WriteRune(r)
			}
		}
	}
	res := strings.Trim(b.String(), ". ")
	if res == "" || res == "." || res == ".." {
		return ""
	}
	return res
}

// ExtractZipSafe 安全解压 ZIP 文件，严格拦截 ZipSlip 路径穿越与符号链接逃逸。
func ExtractZipSafe(zipPath, destDir string) error {
	destAbs, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(destAbs, 0o755); err != nil {
		return err
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	prefix := destAbs + string(filepath.Separator)
	for _, entry := range zr.File {
		if err := extractZipEntry(entry, destAbs, prefix); err != nil {
			return err
		}
	}
	return nil
}

func extractZipEntry(entry *zip.File, destAbs, prefix string) error {
	rawName := strings.ReplaceAll(entry.Name, "\\", "/")
	if rawName == "" || strings.HasPrefix(rawName, "/") || filepath.VolumeName(entry.Name) != "" {
		return fmt.Errorf("ZipSlip 拦截非法路径: %q", entry.Name)
	}
	for _, seg := range strings.Split(rawName, "/") {
		if seg == ".." {
			return fmt.Errorf("ZipSlip 拦截路径穿越: %q", entry.Name)
		}
	}
	rel := filepath.Clean(filepath.FromSlash(rawName))
	if rel == "." {
		return nil
	}
	targetPath := filepath.Join(destAbs, rel)
	relCheck, err := filepath.Rel(destAbs, targetPath)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) ||
		!strings.HasPrefix(targetPath, prefix) {
		return fmt.Errorf("ZipSlip 拦截越界路径: %q", entry.Name)
	}
	if entry.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("拒绝解压符号链接: %q", entry.Name)
	}

	if entry.FileInfo().IsDir() {
		return os.MkdirAll(targetPath, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}
	rc, err := entry.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	mode := entry.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, io.LimitReader(rc, 2<<30)); err != nil {
		return err
	}
	return nil
}

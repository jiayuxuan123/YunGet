package updater

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	maxRemoteConfigPayloadBytes = 256 * 1024
	defaultRemoteConfigTTL      = 1800
)

var hex64Pattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type RemoteFestiveSkin struct {
	Mode      string `json:"mode"`
	StartYmd  int    `json:"startYmd,omitempty"`
	EndYmd    int    `json:"endYmd,omitempty"`
	BadgeText string `json:"badgeText,omitempty"`
}

type RemoteBanner struct {
	ID          string `json:"id"`
	Tone        string `json:"tone"`
	Title       string `json:"title"`
	Message     string `json:"message"`
	ActionLabel string `json:"actionLabel,omitempty"`
	ActionURL   string `json:"actionUrl,omitempty"`
	Dismissible bool   `json:"dismissible"`
}

type RemoteHotfix struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Notes         string `json:"notes,omitempty"`
	SilentCheck   bool   `json:"silentCheck"`
	Platform      string `json:"platform"`
	BaseVersion   string `json:"baseVersion"`
	TargetVersion string `json:"targetVersion"`
	DeltaURL      string `json:"deltaUrl,omitempty"`
	DeltaSHA256   string `json:"deltaSha256,omitempty"`
	DeltaSize     int64  `json:"deltaSize,omitempty"`
	TargetSHA256  string `json:"targetSha256,omitempty"`
	TargetSize    int64  `json:"targetSize,omitempty"`
	FullURL       string `json:"fullUrl,omitempty"`
}

type RemoteMirrors struct {
	GitHubPrefixes    []string `json:"githubPrefixes,omitempty"`
	PluginIndexMirror string   `json:"pluginIndexMirror,omitempty"`
}

type RemoteProviderTuning struct {
	DefaultThreads    int      `json:"defaultThreads,omitempty"`
	RetryMax          int      `json:"retryMax,omitempty"`
	DisabledProviders []string `json:"disabledProviders,omitempty"`
}

type RemoteCloudTheme struct {
	Enabled   bool   `json:"enabled"`
	LightJSON string `json:"lightJson,omitempty"`
	DarkJSON  string `json:"darkJson,omitempty"`
}

// RemoteConfig 是云端下发的精简安全配置（Fail-Open，仅内存态持有）。
type RemoteConfig struct {
	Revision       int                  `json:"revision"`
	UpdatedAt      int64                `json:"updatedAt"`
	KillSwitch     bool                 `json:"killSwitch"`
	TTLSeconds     int                  `json:"ttlSeconds"`
	FestiveSkin    RemoteFestiveSkin    `json:"festiveSkin"`
	Banner         *RemoteBanner        `json:"banner,omitempty"`
	ActiveHotfix   *RemoteHotfix        `json:"activeHotfix,omitempty"`
	Mirrors        RemoteMirrors        `json:"mirrors"`
	ProviderTuning RemoteProviderTuning `json:"providerTuning"`
	CloudTheme     *RemoteCloudTheme    `json:"cloudTheme,omitempty"`
}

func DefaultRemoteConfig() RemoteConfig {
	return RemoteConfig{
		TTLSeconds:  defaultRemoteConfigTTL,
		FestiveSkin: RemoteFestiveSkin{Mode: "auto"},
	}
}

// ValidatePublicHTTPSURL 仅允许公网 HTTPS 地址，严格拒绝回环、私有、链路本地与保留地址。
func ValidatePublicHTTPSURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.User != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return false
	}
	if host == "localhost" ||
		strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") ||
		host == "metadata.google.internal" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
			ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			return false
		}
		if ip4 := ip.To4(); ip4 != nil {
			// RFC 6598 CGNAT 100.64.0.0/10
			if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
				return false
			}
			// 0.0.0.0/8
			if ip4[0] == 0 {
				return false
			}
		}
		return true
	}
	return strings.Contains(host, ".")
}

func sanitizeRemoteConfig(rc RemoteConfig) RemoteConfig {
	if rc.TTLSeconds < 60 || rc.TTLSeconds > 86400 {
		rc.TTLSeconds = defaultRemoteConfigTTL
	}
	mode := strings.ToLower(strings.TrimSpace(rc.FestiveSkin.Mode))
	switch mode {
	case "auto", "force_off", "force_newyear_day", "force_newyear":
		rc.FestiveSkin.Mode = mode
	default:
		rc.FestiveSkin.Mode = "auto"
	}
	rc.FestiveSkin.BadgeText = strings.TrimSpace(rc.FestiveSkin.BadgeText)

	if rc.KillSwitch {
		return RemoteConfig{
			Revision:    rc.Revision,
			UpdatedAt:   rc.UpdatedAt,
			KillSwitch:  true,
			TTLSeconds:  300,
			FestiveSkin: RemoteFestiveSkin{Mode: "auto"},
		}
	}

	if rc.Banner != nil {
		b := *rc.Banner
		b.ID = strings.TrimSpace(b.ID)
		b.Title = strings.TrimSpace(b.Title)
		b.Message = strings.TrimSpace(b.Message)
		b.ActionLabel = strings.TrimSpace(b.ActionLabel)
		b.ActionURL = strings.TrimSpace(b.ActionURL)
		if b.ActionURL != "" && !ValidatePublicHTTPSURL(b.ActionURL) {
			b.ActionURL = ""
			b.ActionLabel = ""
		}
		if b.Title == "" && b.Message == "" {
			rc.Banner = nil
		} else {
			rc.Banner = &b
		}
	}

	if rc.ActiveHotfix != nil {
		hf := *rc.ActiveHotfix
		hf.DeltaURL = strings.TrimSpace(hf.DeltaURL)
		hf.DeltaSHA256 = strings.ToLower(strings.TrimSpace(hf.DeltaSHA256))
		hf.TargetSHA256 = strings.ToLower(strings.TrimSpace(hf.TargetSHA256))
		hf.FullURL = strings.TrimSpace(hf.FullURL)
		if hf.DeltaURL != "" && (!ValidatePublicHTTPSURL(hf.DeltaURL) || !hex64Pattern.MatchString(hf.DeltaSHA256) || hf.DeltaSize <= 0) {
			hf.DeltaURL = ""
			hf.DeltaSHA256 = ""
			hf.DeltaSize = 0
		}
		if hf.FullURL != "" && !ValidatePublicHTTPSURL(hf.FullURL) {
			hf.FullURL = ""
		}
		if hf.TargetVersion == "" || (hf.DeltaURL == "" && hf.FullURL == "") {
			rc.ActiveHotfix = nil
		} else {
			rc.ActiveHotfix = &hf
		}
	}

	var safePrefixes []string
	for _, p := range rc.Mirrors.GitHubPrefixes {
		if ValidatePublicHTTPSURL(p) {
			s := strings.TrimSpace(p)
			if !strings.HasSuffix(s, "/") {
				s += "/"
			}
			safePrefixes = append(safePrefixes, s)
		}
	}
	rc.Mirrors.GitHubPrefixes = safePrefixes
	if !ValidatePublicHTTPSURL(rc.Mirrors.PluginIndexMirror) {
		rc.Mirrors.PluginIndexMirror = ""
	}

	return rc
}

// FetchRemoteConfig 拉取云端精简配置（Fail-Open：任何网络/格式错误均回退默认空配置）。
func FetchRemoteConfig(ctx context.Context, client *http.Client, baseURL, currentVersion, seed string) RemoteConfig {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
	}
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultVersionPolicyBaseURL
	}
	u, err := url.Parse(base + "/api/remote-config")
	if err != nil {
		return DefaultRemoteConfig()
	}
	q := u.Query()
	q.Set("platform", "windows")
	q.Set("version", strings.TrimSpace(currentVersion))
	if s := strings.TrimSpace(seed); s != "" {
		q.Set("seed", s)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return DefaultRemoteConfig()
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "YunGet/"+strings.TrimSpace(currentVersion))
	req.Header.Set("X-YunGet-Platform", "windows")
	req.Header.Set("X-YunGet-Version", strings.TrimSpace(currentVersion))

	resp, err := client.Do(req)
	if err != nil {
		return DefaultRemoteConfig()
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return DefaultRemoteConfig()
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRemoteConfigPayloadBytes+1))
	if err != nil || len(body) == 0 || len(body) > maxRemoteConfigPayloadBytes {
		return DefaultRemoteConfig()
	}
	var parsed RemoteConfig
	if err := json.Unmarshal(body, &parsed); err != nil {
		return DefaultRemoteConfig()
	}
	rc := sanitizeRemoteConfig(parsed)
	rc.ActiveHotfix = compatibleHotfix(currentVersion, rc.ActiveHotfix)
	return rc
}

func compatibleHotfix(current string, hf *RemoteHotfix) *RemoteHotfix {
	if hf == nil {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(hf.Platform)) {
	case "", "windows", "win", "win32", "win64", "all", "*":
	default:
		return nil
	}
	h := *hf
	h.TargetVersion = strings.TrimSpace(h.TargetVersion)
	if h.TargetVersion == "" || CompareVersion(h.TargetVersion, current) <= 0 {
		return nil
	}
	if strings.TrimSpace(h.BaseVersion) != "" && CompareVersion(h.BaseVersion, current) != 0 {
		return nil
	}
	return &h
}

// BuildHotfixCheckResult 将云控 activeHotfix 转换为现有 CheckResult 结构，
// 直接复用 DownloadAndMergeDelta -> InstallModeSingleExe 原子热替换链路。
func BuildHotfixCheckResult(currentVersion string, hf *RemoteHotfix) *CheckResult {
	hf = compatibleHotfix(currentVersion, hf)
	if hf == nil {
		return nil
	}
	hasDelta := hf.DeltaURL != "" && ValidatePublicHTTPSURL(hf.DeltaURL) && hex64Pattern.MatchString(strings.ToLower(hf.DeltaSHA256)) && hf.DeltaSize > 0
	hasFull := hf.FullURL != "" && ValidatePublicHTTPSURL(hf.FullURL)
	if !hasDelta && !hasFull {
		return nil
	}
	res := &CheckResult{
		HasUpdate:      true,
		CurrentVersion: currentVersion,
		InstallMode:    InstallModeSingleExe,
		Latest: &ReleaseInfo{
			Tag:     "v" + hf.TargetVersion,
			Version: hf.TargetVersion,
			Name:    hf.Title,
			Summary: hf.Notes,
			Source:  "remote-hotfix",
		},
	}
	if hasDelta {
		delta := ReleaseAsset{
			Name:   "YunGet-hotfix-" + hf.BaseVersion + "-to-" + hf.TargetVersion + ".ygdp",
			Size:   hf.DeltaSize,
			URL:    hf.DeltaURL,
			SHA256: strings.ToLower(hf.DeltaSHA256),
		}
		res.DeltaAsset = &delta
		res.DeltaURLs = []string{hf.DeltaURL}
		// 若无独立全量包，以 delta 占位确保 startInAppUpdateLocked 进入优先差分合并分支。
		if !hasFull {
			res.SelectedAsset = &delta
			res.DownloadURLs = []string{hf.DeltaURL}
		}
	}
	if hasFull {
		full := ReleaseAsset{
			Name:   "YunGet-" + hf.TargetVersion + "-windows-x64.exe",
			Size:   hf.TargetSize,
			URL:    hf.FullURL,
			SHA256: strings.ToLower(hf.TargetSHA256),
		}
		res.SelectedAsset = &full
		res.DownloadURLs = []string{hf.FullURL}
	}
	return res
}

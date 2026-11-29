package policy

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	// FollowGlobal 表示该网盘跟随全局线程数，不套用默认安全上限。
	FollowGlobal = 0
	// MaxDownloadThreads 全局最高并发（直链 / GitHub）。
	MaxDownloadThreads = 512
	// ConcurrencyNoticeVersion 分网盘安全并发说明弹窗版本。
	ConcurrencyNoticeVersion = 1
)

type ProviderProfile struct {
	Key            string `json:"key"`
	DisplayName    string `json:"displayName"`
	DefaultSafeCap int    `json:"defaultSafeCap"`
	StrictThrottle bool   `json:"strictThrottle"`
}

// ManagedProviders 与现有云取保持一致，百度下调至更稳妥的 4 线程默认上限以降低账号风控概率。
var ManagedProviders = []ProviderProfile{
	{Key: "xunlei", DisplayName: "迅雷网盘", DefaultSafeCap: 8, StrictThrottle: true},
	{Key: "baidu", DisplayName: "百度网盘", DefaultSafeCap: 4, StrictThrottle: true},
	{Key: "uc", DisplayName: "UC 网盘", DefaultSafeCap: 16, StrictThrottle: true},
	{Key: "pan115", DisplayName: "115 网盘", DefaultSafeCap: 16, StrictThrottle: true},
	{Key: "quark", DisplayName: "夸克网盘", DefaultSafeCap: 64},
	{Key: "pan123", DisplayName: "123 云盘", DefaultSafeCap: 32},
	{Key: "c139", DisplayName: "139 移动云盘", DefaultSafeCap: 32},
	{Key: "guangya", DisplayName: "光鸭云盘", DefaultSafeCap: 32},
	{Key: "ilanzou", DisplayName: "蓝奏优享", DefaultSafeCap: 32},
	{Key: "lanzou", DisplayName: "蓝奏云", DefaultSafeCap: 32},
	{Key: "feijipan", DisplayName: "小飞机网盘", DefaultSafeCap: 32},
	{Key: "ctfile", DisplayName: "城通网盘", DefaultSafeCap: 32},
}

var profileByKey = func() map[string]ProviderProfile {
	m := make(map[string]ProviderProfile, len(ManagedProviders))
	for _, p := range ManagedProviders {
		m[p.Key] = p
	}
	return m
}()

var retryDelays = []time.Duration{
	30 * time.Second,
	2 * time.Minute,
	5 * time.Minute,
	10 * time.Minute,
}

func SafeConnectionCap(sourceKey string) (int, bool) {
	p, ok := profileByKey[strings.ToLower(strings.TrimSpace(sourceKey))]
	if !ok {
		return 0, false
	}
	return p.DefaultSafeCap, true
}

func EffectiveConnections(
	platform string,
	rawURL string,
	configured int,
	failures int,
	enforceSafeCap bool,
	overrides map[string]int,
	maxAllowed int,
) int {
	if maxAllowed < 1 {
		maxAllowed = MaxDownloadThreads
	}
	base := clamp(configured, 1, maxAllowed)
	source := SourceKey(platform, rawURL, "")

	resolved := base
	if source != "" && overrides != nil {
		if ov, ok := overrides[source]; ok {
			if ov == FollowGlobal {
				resolved = base
			} else if ov > 0 {
				resolved = clamp(ov, 1, maxAllowed)
			}
		} else if enforceSafeCap {
			if capVal, ok := SafeConnectionCap(source); ok && capVal < resolved {
				resolved = capVal
			}
		}
	} else if source != "" && enforceSafeCap {
		if capVal, ok := SafeConnectionCap(source); ok && capVal < resolved {
			resolved = capVal
		}
	}

	if p, ok := profileByKey[source]; ok && p.StrictThrottle && failures > 0 {
		shift := clamp(failures, 0, 3)
		resolved = resolved >> shift
		if resolved < 1 {
			resolved = 1
		}
	}
	return resolved
}

func SourceKey(platform, rawURL, sourceLabel string) string {
	norm := strings.ToLower(strings.TrimSpace(platform))
	if _, ok := profileByKey[norm]; ok {
		return norm
	}
	label := strings.TrimSpace(sourceLabel)
	if label != "" {
		switch {
		case strings.HasPrefix(label, "迅雷"):
			return "xunlei"
		case strings.HasPrefix(label, "百度"):
			return "baidu"
		case strings.HasPrefix(label, "夸克"):
			return "quark"
		case strings.HasPrefix(strings.ToUpper(label), "UC"):
			return "uc"
		case strings.HasPrefix(label, "115"):
			return "pan115"
		case strings.HasPrefix(label, "123"):
			return "pan123"
		case strings.HasPrefix(label, "139") || strings.HasPrefix(label, "移动"):
			return "c139"
		case strings.HasPrefix(label, "光鸭"):
			return "guangya"
		case strings.HasPrefix(label, "蓝奏优享"):
			return "ilanzou"
		case strings.HasPrefix(label, "蓝奏"):
			return "lanzou"
		case strings.HasPrefix(label, "小飞机"):
			return "feijipan"
		case strings.HasPrefix(label, "城通"):
			return "ctfile"
		}
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	under := func(d string) bool { return host == d || strings.HasSuffix(host, "."+d) }
	switch {
	case under("quark.cn"):
		return "quark"
	case under("uc.cn") || under("ucweb.com"):
		return "uc"
	case under("xunlei.com") || under("sandai.net"):
		return "xunlei"
	case under("baidu.com") || under("baidupcs.com"):
		return "baidu"
	case under("115.com") || under("115cdn.com"):
		return "pan115"
	case under("123pan.com") || under("123pan.cn") || under("123684.com") || under("123865.com"):
		return "pan123"
	case under("139.com") || under("mcloud.139.com") || under("yun.139.com"):
		return "c139"
	default:
		return ""
	}
}

func IsExpiredSourceFailure(httpStatus int, reason string) bool {
	if httpStatus == 401 || httpStatus == 403 || httpStatus == 410 {
		return true
	}
	if httpStatus > 0 {
		return false
	}
	lower := strings.ToLower(reason)
	return strings.Contains(reason, "授权/时效") ||
		strings.Contains(lower, "http 401") ||
		strings.Contains(lower, "http 403") ||
		strings.Contains(lower, "http 410") ||
		strings.Contains(lower, "403 forbidden") ||
		strings.Contains(lower, "410 gone")
}

func IsRateLimitFailure(httpStatus int, reason string) bool {
	if httpStatus == 429 || httpStatus == 503 {
		return true
	}
	lower := strings.ToLower(reason)
	return strings.Contains(lower, "http 429") ||
		strings.Contains(lower, "http 503") ||
		strings.Contains(lower, "限流")
}

func CooldownDelay(failures int) time.Duration {
	idx := clamp(failures-1, 0, len(retryDelays)-1)
	return retryDelays[idx]
}

func CooldownMessage(httpStatus int, until time.Time) string {
	code := ""
	if httpStatus > 0 {
		code = fmt.Sprintf("（HTTP %d）", httpStatus)
	}
	return fmt.Sprintf("源站持续限流%s，已暂停本轮重试。请在 %s 后再点继续，断点已保留", code, until.Format("15:04"))
}

func EncodeOverrides(overrides map[string]int) string {
	clean := make(map[string]int)
	for k, v := range overrides {
		norm := strings.ToLower(strings.TrimSpace(k))
		if _, ok := profileByKey[norm]; ok && (v == FollowGlobal || (v >= 1 && v <= MaxDownloadThreads)) {
			clean[norm] = v
		}
	}
	b, _ := json.Marshal(clean)
	return string(b)
}

func DecodeOverrides(raw string) map[string]int {
	res := make(map[string]int)
	if strings.TrimSpace(raw) == "" {
		return res
	}
	var m map[string]int
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return res
	}
	for k, v := range m {
		norm := strings.ToLower(strings.TrimSpace(k))
		if _, ok := profileByKey[norm]; ok && (v == FollowGlobal || (v >= 1 && v <= MaxDownloadThreads)) {
			res[norm] = v
		}
	}
	return res
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

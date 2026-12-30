package linkbox

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// RouteDecision chooses whether to keep the direct short path or open the staging tray.
type RouteDecision string

const (
	RouteDirectFastPath RouteDecision = "direct_fast_path"
	RouteLinkBoxStaging RouteDecision = "linkbox_staging"
)

type MissingPluginSuggestion struct {
	ProviderID  string `json:"providerId"`
	DisplayName string `json:"displayName"`
	SampleURL   string `json:"sampleUrl"`
}

type LinkBoxItem struct {
	RawURL          string `json:"rawUrl"`
	NormalizedURL   string `json:"normalizedUrl"`
	Fingerprint     string `json:"fingerprint"`
	FileName        string `json:"fileName"`
	SanitizedName   string `json:"sanitizedName"`
	ProviderID      string `json:"providerId"` // empty for direct HTTP(S) links
	GroupKey        string `json:"groupKey"`
	IsMultiVolume   bool   `json:"isMultiVolume"`
	VolumeBase      string `json:"volumeBase,omitempty"`
	VolumePart      int    `json:"volumePart,omitempty"`
	VolumeFormat    string `json:"volumeFormat,omitempty"`
	Selected        bool   `json:"selected"`
	MissingPluginID string `json:"missingPluginId,omitempty"`
}

type LinkBoxSession struct {
	Decision       RouteDecision             `json:"decision"`
	Items          []LinkBoxItem             `json:"items"`
	DuplicatesDrop int                       `json:"duplicatesDropped"`
	MissingPlugins []MissingPluginSuggestion `json:"missingPlugins,omitempty"`
}

var (
	urlExtractRe = regexp.MustCompile(`https?://[^\s"'<>]+`)
	rarPartRe    = regexp.MustCompile(`(?i)^(.+)\.part(\d+)\.rar$`)
	splitNumRe   = regexp.MustCompile(`(?i)^(.+)\.(7z|zip)\.(\d{3})$`)
	zipVolRe     = regexp.MustCompile(`(?i)^(.+)\.z(\d{2})$`)
	rarOldRe     = regexp.MustCompile(`(?i)^(.+)\.r(\d{2})$`)
)

var hostProviderRules = []struct {
	suffix     string
	providerID string
	name       string
}{
	{"pan.quark.cn", "provider.quark", "夸克网盘"},
	{"drive.uc.cn", "provider.uc", "UC 网盘"},
	{"pan.baidu.com", "provider.baidu", "百度网盘"},
	{"alipan.com", "provider.aliyun", "阿里云盘"},
	{"aliyundrive.com", "provider.aliyun", "阿里云盘"},
	{"lanzou", "provider.lanzou", "蓝奏云"},
	{"lanzn.com", "provider.lanzou", "蓝奏云"},
	{"ilanzou.com", "provider.ilanzou", "蓝奏优享"},
	{"pan.xunlei.com", "provider.xunlei", "迅雷云盘"},
	{"123pan.com", "provider.pan123", "123 云盘"},
	{"115.com", "provider.pan115", "115 网盘"},
	{"yun.139.com", "provider.mobile139", "中国移动云盘"},
	{"cloud.189.cn", "provider.tianyi", "天翼云盘"},
	{"weiyun.com", "provider.weiyun", "腾讯微云"},
	{"ctfile.com", "provider.ctfile", "城通网盘"},
}

var reservedWinStems = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true, "com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true, "lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

func normalizeAndFingerprint(raw string) (normalized, host, fp string) {
	trimmed := strings.TrimSpace(raw)
	if idx := strings.IndexByte(trimmed, '#'); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		sum := sha256.Sum256([]byte(trimmed))
		return trimmed, "", hex.EncodeToString(sum[:])
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "utm_") || lk == "spm" || lk == "from" || lk == "fbclid" || lk == "gclid" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	norm := u.String()
	sum := sha256.Sum256([]byte(norm))
	return norm, u.Hostname(), hex.EncodeToString(sum[:])
}

func sanitizeFilename(name string) string {
	var b strings.Builder
	prevSpace := false
	for _, r := range name {
		switch {
		case r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteByte('_')
			prevSpace = false
		case r == ' ':
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
		default:
			b.WriteRune(r)
			prevSpace = false
		}
	}
	out := strings.Trim(b.String(), " ")
	out = strings.TrimRight(out, ". ")
	if out == "" {
		return "unnamed"
	}
	stem := out
	if dot := strings.IndexByte(out, '.'); dot >= 0 {
		stem = out[:dot]
	}
	if reservedWinStems[strings.ToLower(stem)] {
		out = "_" + out
	}
	return out
}

func detectVolume(name string) (isVol bool, base string, part int, format string) {
	if m := rarPartRe.FindStringSubmatch(name); len(m) == 3 {
		p, _ := strconv.Atoi(m[2])
		return true, m[1], p, "rar_part"
	}
	if m := splitNumRe.FindStringSubmatch(name); len(m) == 4 {
		p, _ := strconv.Atoi(m[3])
		return true, m[1], p, strings.ToLower(m[2]) + "_split"
	}
	if m := zipVolRe.FindStringSubmatch(name); len(m) == 3 {
		p, _ := strconv.Atoi(m[2])
		return true, m[1], p, "zip_vol"
	}
	if m := rarOldRe.FindStringSubmatch(name); len(m) == 3 {
		p, _ := strconv.Atoi(m[2])
		return true, m[1], p + 1, "rar_old"
	}
	return false, name, 0, ""
}

func detectProvider(host string) (id, name string) {
	h := strings.ToLower(host)
	for _, r := range hostProviderRules {
		if strings.Contains(h, r.suffix) {
			return r.providerID, r.name
		}
	}
	return "", ""
}

func extractFileName(u *url.URL) string {
	if u == nil {
		return "download"
	}
	p := strings.TrimRight(u.Path, "/")
	if idx := strings.LastIndexByte(p, '/'); idx >= 0 && idx+1 < len(p) {
		if decoded, err := url.PathUnescape(p[idx+1:]); err == nil && decoded != "" {
			return decoded
		}
		return p[idx+1:]
	}
	return "download"
}

// Ingest parses raw mixed text/URLs, deduplicates tracking variants, groups multi-volume
// archives, flags missing plugins, and decides fast-path vs LinkBox staging tray.
func Ingest(rawText string, installedProviders map[string]bool) (*LinkBoxSession, RouteDecision) {
	matches := urlExtractRe.FindAllString(rawText, -1)
	seen := map[string]bool{}
	missingSeen := map[string]bool{}
	sess := &LinkBoxSession{Decision: RouteLinkBoxStaging}

	for _, raw := range matches {
		raw = strings.TrimRight(raw, ".,;)]}>")
		norm, host, fp := normalizeAndFingerprint(raw)
		if seen[fp] {
			sess.DuplicatesDrop++
			continue
		}
		seen[fp] = true

		u, _ := url.Parse(norm)
		fname := extractFileName(u)
		sanitized := sanitizeFilename(fname)
		isVol, base, part, fmtName := detectVolume(sanitized)
		provID, provName := detectProvider(host)

		groupKey := "direct:" + host
		if provID != "" {
			groupKey = provID
		}
		if isVol {
			groupKey = "vol:" + strings.ToLower(base)
		}

		missingID := ""
		if provID != "" && !installedProviders[provID] {
			missingID = provID
			if !missingSeen[provID] {
				missingSeen[provID] = true
				sess.MissingPlugins = append(sess.MissingPlugins, MissingPluginSuggestion{
					ProviderID:  provID,
					DisplayName: provName,
					SampleURL:   norm,
				})
			}
		}

		sess.Items = append(sess.Items, LinkBoxItem{
			RawURL:          raw,
			NormalizedURL:   norm,
			Fingerprint:     fp,
			FileName:        fname,
			SanitizedName:   sanitized,
			ProviderID:      provID,
			GroupKey:        groupKey,
			IsMultiVolume:   isVol,
			VolumeBase:      base,
			VolumePart:      part,
			VolumeFormat:    fmtName,
			Selected:        missingID == "",
			MissingPluginID: missingID,
		})
	}

	// Single direct HTTP(S) file link keeps the short fast path (no staging tray friction).
	if len(sess.Items) == 1 && sess.DuplicatesDrop == 0 && sess.Items[0].ProviderID == "" && !sess.Items[0].IsMultiVolume {
		sess.Decision = RouteDirectFastPath
	} else {
		sess.Decision = RouteLinkBoxStaging
	}
	return sess, sess.Decision
}

func (s *LinkBoxSession) ToggleSelect(index int) {
	if index < 0 || index >= len(s.Items) {
		return
	}
	s.Items[index].Selected = !s.Items[index].Selected
}

func (s *LinkBoxSession) SelectGroup(groupKey string, selected bool) {
	for i := range s.Items {
		if s.Items[i].GroupKey == groupKey {
			s.Items[i].Selected = selected
		}
	}
}

func (s *LinkBoxSession) CommitSelected() []LinkBoxItem {
	var out []LinkBoxItem
	for _, it := range s.Items {
		if it.Selected {
			out = append(out, it)
		}
	}
	return out
}

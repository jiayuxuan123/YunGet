package updater

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultVersionPolicyBaseURL = "https://community.yunget.yunl.us.ci"

	PolicyStatusOK       = "ok"
	PolicyStatusOptional = "optional"
	PolicyStatusWarn     = "warn"
	PolicyStatusRestrict = "restrict"
	PolicyStatusBlock    = "block"
	PolicyStatusRetire   = "retire"

	defaultPolicyTTLOK    = 1800
	defaultPolicyTTLBlock = 300
	maxPolicyPayloadBytes = 256 * 1024
)

// VersionPolicyVerdict 表示服务端版本策略接口返回的当前客户端处置裁决。
// 客户端严禁硬编码版本号黑名单，所有执行与提示均由服务端策略驱动且遵循 Fail-Open。
type VersionPolicyVerdict struct {
	Status            string `json:"status"`
	Title             string `json:"title,omitempty"`
	Message           string `json:"message,omitempty"`
	TargetVersion     string `json:"targetVersion,omitempty"`
	DownloadUrl       string `json:"downloadUrl,omitempty"`
	AllowBackupExport bool   `json:"allowBackupExport"`
	TTLSeconds        int    `json:"ttlSeconds"`
}

func defaultFailOpenVerdict() VersionPolicyVerdict {
	return VersionPolicyVerdict{
		Status:            PolicyStatusOK,
		AllowBackupExport: true,
		TTLSeconds:        defaultPolicyTTLOK,
	}
}

func (v VersionPolicyVerdict) IsBlocking() bool {
	s := strings.ToLower(strings.TrimSpace(v.Status))
	return s == PolicyStatusBlock || s == PolicyStatusRetire
}

func (v VersionPolicyVerdict) IsRestricted() bool {
	return strings.ToLower(strings.TrimSpace(v.Status)) == PolicyStatusRestrict
}

func (v VersionPolicyVerdict) IsWarn() bool {
	return strings.ToLower(strings.TrimSpace(v.Status)) == PolicyStatusWarn
}

// NewPolicyHTTPClient 构建尊重用户代理与可选 DoH 配置的 HTTP 客户端。
func NewPolicyHTTPClient(proxyURL, dohURL string, timeout time.Duration) (*http.Client, error) {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	cl, err := newHTTPClient(proxyURL, timeout)
	if err != nil {
		return nil, err
	}
	doh := strings.TrimSpace(dohURL)
	if strings.TrimSpace(proxyURL) == "" && (strings.HasPrefix(strings.ToLower(doh), "https://") || strings.HasPrefix(strings.ToLower(doh), "http://")) {
		if tr, ok := cl.Transport.(*http.Transport); ok && tr != nil {
			baseDial := (&net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}).DialContext
			dohClient := &http.Client{Timeout: 2500 * time.Millisecond}
			tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, splitErr := net.SplitHostPort(addr)
				if splitErr != nil || net.ParseIP(host) != nil || strings.EqualFold(host, "localhost") {
					return baseDial(ctx, network, addr)
				}
				if ip := resolveHostViaDoH(ctx, dohClient, doh, host); ip != "" {
					if conn, derr := baseDial(ctx, network, net.JoinHostPort(ip, port)); derr == nil {
						return conn, nil
					}
				}
				return baseDial(ctx, network, addr)
			}
		}
	}
	return cl, nil
}

func resolveHostViaDoH(ctx context.Context, cl *http.Client, dohURL, host string) string {
	u, err := url.Parse(dohURL)
	if err != nil || u.Host == "" {
		return ""
	}
	// JSON DoH (/resolve)
	if strings.Contains(strings.ToLower(u.Path), "resolve") {
		q := u.Query()
		q.Set("name", host)
		q.Set("type", "A")
		u.RawQuery = q.Encode()
		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if rerr != nil {
			return ""
		}
		req.Header.Set("Accept", "application/dns-json")
		resp, derr := cl.Do(req)
		if derr != nil {
			return ""
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return ""
		}
		var out struct {
			Answer []struct {
				Type int    `json:"type"`
				Data string `json:"data"`
			} `json:"Answer"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 32*1024)).Decode(&out) != nil {
			return ""
		}
		for _, ans := range out.Answer {
			if ans.Type == 1 && net.ParseIP(ans.Data) != nil {
				return ans.Data
			}
		}
		return ""
	}

	// RFC 8484 wireformat DoH (type A)
	pkt := buildDNSQueryA(host)
	if len(pkt) == 0 {
		return ""
	}
	req, rerr := http.NewRequestWithContext(ctx, http.MethodPost, dohURL, bytes.NewReader(pkt))
	if rerr != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, derr := cl.Do(req)
	if derr != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	if rerr != nil {
		return ""
	}
	return parseDNSResponseA(raw)
}

func buildDNSQueryA(host string) []byte {
	labels := strings.Split(strings.TrimSuffix(strings.TrimSpace(host), "."), ".")
	if len(labels) == 0 {
		return nil
	}
	var buf bytes.Buffer
	// ID=0, RD=1 (0x0100), QDCOUNT=1
	buf.Write([]byte{0x00, 0x00, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00})
	for _, lb := range labels {
		if len(lb) == 0 || len(lb) > 63 {
			return nil
		}
		buf.WriteByte(byte(len(lb)))
		buf.WriteString(lb)
	}
	buf.WriteByte(0)
	// QTYPE=A (1), QCLASS=IN (1)
	buf.Write([]byte{0x00, 0x01, 0x00, 0x01})
	return buf.Bytes()
}

func parseDNSResponseA(pkt []byte) string {
	if len(pkt) < 12 {
		return ""
	}
	qdCount := int(binary.BigEndian.Uint16(pkt[4:6]))
	anCount := int(binary.BigEndian.Uint16(pkt[6:8]))
	off := 12
	skipName := func(pos int) (int, bool) {
		for steps := 0; steps < 64 && pos < len(pkt); steps++ {
			l := int(pkt[pos])
			if l == 0 {
				return pos + 1, true
			}
			if l&0xC0 == 0xC0 {
				if pos+2 > len(pkt) {
					return 0, false
				}
				return pos + 2, true
			}
			pos += 1 + l
		}
		return 0, false
	}
	for i := 0; i < qdCount; i++ {
		next, ok := skipName(off)
		if !ok || next+4 > len(pkt) {
			return ""
		}
		off = next + 4
	}
	for i := 0; i < anCount; i++ {
		next, ok := skipName(off)
		if !ok || next+10 > len(pkt) {
			return ""
		}
		typ := binary.BigEndian.Uint16(pkt[next : next+2])
		rdLen := int(binary.BigEndian.Uint16(pkt[next+8 : next+10]))
		rdataStart := next + 10
		if rdataStart+rdLen > len(pkt) {
			return ""
		}
		if typ == 1 && rdLen == 4 {
			return net.IP(pkt[rdataStart : rdataStart+4]).String()
		}
		off = rdataStart + rdLen
	}
	return ""
}

// FetchVersionPolicy 请求服务端版本策略。
// 任何网络错误、超时、非 200 状态、非法响应或未知状态均遵循 Fail-Open 返回 ok，不持久化锁死。
func FetchVersionPolicy(ctx context.Context, client *http.Client, baseURL, currentVersion, seed string) VersionPolicyVerdict {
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

	u, err := url.Parse(base + "/api/version-policy")
	if err != nil {
		return defaultFailOpenVerdict()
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
		return defaultFailOpenVerdict()
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "YunGet/"+strings.TrimSpace(currentVersion))
	req.Header.Set("X-YunGet-Platform", "windows")
	req.Header.Set("X-YunGet-Version", strings.TrimSpace(currentVersion))

	resp, err := client.Do(req)
	if err != nil {
		return defaultFailOpenVerdict()
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return defaultFailOpenVerdict()
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPolicyPayloadBytes+1))
	if err != nil || len(body) == 0 || len(body) > maxPolicyPayloadBytes {
		return defaultFailOpenVerdict()
	}

	var raw struct {
		Status            string `json:"status"`
		Title             string `json:"title"`
		Message           string `json:"message"`
		TargetVersion     string `json:"targetVersion"`
		DownloadUrl       string `json:"downloadUrl"`
		AllowBackupExport *bool  `json:"allowBackupExport"`
		TTLSeconds        int    `json:"ttlSeconds"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return defaultFailOpenVerdict()
	}

	status := strings.ToLower(strings.TrimSpace(raw.Status))
	switch status {
	case PolicyStatusOK, PolicyStatusOptional, PolicyStatusWarn, PolicyStatusRestrict, PolicyStatusBlock, PolicyStatusRetire:
	default:
		return defaultFailOpenVerdict()
	}

	allowBackup := true
	if raw.AllowBackupExport != nil {
		allowBackup = *raw.AllowBackupExport
	}
	ttl := raw.TTLSeconds
	if ttl <= 0 {
		if status == PolicyStatusBlock || status == PolicyStatusRetire {
			ttl = defaultPolicyTTLBlock
		} else {
			ttl = defaultPolicyTTLOK
		}
	}

	return VersionPolicyVerdict{
		Status:            status,
		Title:             strings.TrimSpace(raw.Title),
		Message:           strings.TrimSpace(raw.Message),
		TargetVersion:     strings.TrimSpace(raw.TargetVersion),
		DownloadUrl:       strings.TrimSpace(raw.DownloadUrl),
		AllowBackupExport: allowBackup,
		TTLSeconds:        ttl,
	}
}

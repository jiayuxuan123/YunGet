package relay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

const (
	defaultRelayPort  = 17890
	maxRelayBodySize  = 1 << 20
	maxRelayUploadLen = 4 << 30 // 4 GiB streaming LAN file transfer cap
	maxRelayURLLen    = 16384
)

var (
	allowedSchemes = []string{
		"http://",
		"https://",
		"magnet:",
		"ed2k://",
		"ftp://",
		"ftps://",
		"sftp://",
	}
	dangerousSchemeRe = regexp.MustCompile(`(?i)\b(?:file|javascript|cmd|vbscript|data|ms-msdt|shell):`)
	shareURLRe        = regexp.MustCompile(`(?i)https?://[^\s<>"']+`)
	shareDomainRe     = regexp.MustCompile(`(?i)(?:pan\.baidu\.com|pan\.quark\.cn|drive\.uc\.cn|pan\.xunlei\.com|123pan\.com|123684\.com|123865\.com|115\.com|115cdn\.com|alipan\.com|aliyundrive\.com|cloud\.189\.cn|caiyun\.139\.com|yun\.139\.com|lanzou[a-z0-9-]*\.com|ilanzou\.com|woozooo\.com|feijipan\.com|feijix\.com|guangyapan\.com|ctfile\.com|mypikpak\.com|pikpak\.com|weiyun\.com|pan\.wo\.cn)`)
	shareKeywordRe    = regexp.MustCompile(`(?:提取码|访问码|密码|口令|链接|分享|网盘|夸克|百度|迅雷|阿里|天翼|微云|蓝奏|城通)`)
)

// IncomingLink 表示来自浏览器扩展或移动端推送的下载/解析请求。
type IncomingLink struct {
	URL      string            `json:"url"`
	Title    string            `json:"title,omitempty"`
	FileName string            `json:"fileName,omitempty"`
	Passcode string            `json:"passcode,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	Mode       string            `json:"mode,omitempty"`
	Source     string            `json:"source,omitempty"`
	Token      string            `json:"token,omitempty"`
	DeliveryID string            `json:"deliveryId,omitempty"`
}

// Server 提供双通道中继：
//   - 本机回环 127.0.0.1:<port> 维持 HTTP，100% 兼容浏览器扩展本机接管；
//   - 开启局域网协作时，在 0.0.0.0:<port+1>（或同端口 TLS）启动 TLS 1.2+ HTTPS 通道并带 ECDSA P-256 证书指纹钉扎，
//     严禁明文暴露局域网跨设备凭证与传输。
type Server struct {
	mu          sync.Mutex
	srv         *http.Server
	ln          net.Listener
	lanSrv      *http.Server
	lanLn       net.Listener
	port        int
	lanPort     int
	lanEnabled  bool
	lanToken    string
	tlsDataDir  string
	tlsIdentity *TLSIdentity
	running        bool
	onLink         func(IncomingLink)
	onExternalSync func(reason string)
	uploadDirFn    func() string
	onUploaded     func(DeliveryReceipt)
	pairing        *PairingManager
}

// SetUploadHandler configures where LAN files sent from paired mobile devices are saved
// and the callback invoked after a file is fully written and SHA-256 verified.
func (s *Server) SetUploadHandler(saveDir func() string, onUploaded func(DeliveryReceipt)) {
	s.mu.Lock()
	s.uploadDirFn = saveDir
	s.onUploaded = onUploaded
	s.mu.Unlock()
}

func sanitizeUploadFileName(raw string) string {
	name := strings.TrimSpace(raw)
	if dec, err := url.QueryUnescape(name); err == nil && dec != "" {
		name = dec
	}
	name = strings.ReplaceAll(name, "\\", "/")
	if idx := strings.LastIndex(name, "/"); idx >= 0 {
		name = name[idx+1:]
	}
	var b strings.Builder
	for _, r := range name {
		if r < 32 || r == 127 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.Trim(b.String(), ". ")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return fmt.Sprintf("mobile-file-%d.bin", time.Now().Unix())
	}
	if rs := []rune(cleaned); len(rs) > 160 {
		cleaned = string(rs[:160])
	}
	return cleaned
}

func uniqueDestPath(dir, fileName string) string {
	cand := filepath.Join(dir, fileName)
	if _, err := os.Stat(cand); os.IsNotExist(err) {
		return cand
	}
	ext := filepath.Ext(fileName)
	stem := strings.TrimSuffix(fileName, ext)
	for i := 1; i < 1000; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Stat(next); os.IsNotExist(err) {
			return next
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
}

// SetOnExternalSync registers a callback invoked when a local authenticated process
// (e.g. yunget-cli or MCP server) notifies the running desktop app to hot-reload immediately.
func (s *Server) SetOnExternalSync(fn func(reason string)) {
	s.mu.Lock()
	s.onExternalSync = fn
	s.mu.Unlock()
}

func (s *Server) SetPairingManager(pm *PairingManager) {
	s.mu.Lock()
	s.pairing = pm
	if pm != nil && s.tlsIdentity != nil && s.lanEnabled {
		pm.SetTLSInfo(s.lanURLUnlocked(), s.tlsIdentity.Fingerprint)
	}
	s.mu.Unlock()
}

// SetTLSDataDir sets the directory used to persist the self-signed ECDSA P-256 LAN TLS certificate.
func (s *Server) SetTLSDataDir(dir string) {
	s.mu.Lock()
	s.tlsDataDir = strings.TrimSpace(dir)
	s.mu.Unlock()
}

// LANPort returns the HTTPS TLS port used for cross-device LAN traffic when LAN relay is enabled.
func (s *Server) LANPort() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lanPort > 0 {
		return s.lanPort
	}
	return s.port + 1
}

// CertFingerprint returns the 64-char hex SHA-256 fingerprint of the active LAN TLS certificate.
func (s *Server) CertFingerprint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tlsIdentity == nil {
		return ""
	}
	return s.tlsIdentity.Fingerprint
}

// LANURL returns the HTTPS endpoint URL for LAN clients (e.g. https://192.168.1.10:17891),
// or empty string when LAN relay is not enabled.
func (s *Server) LANURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.lanEnabled {
		return ""
	}
	return s.lanURLUnlocked()
}

func (s *Server) lanURLUnlocked() string {
	p := s.lanPort
	if p <= 0 {
		p = s.port + 1
	}
	return fmt.Sprintf("https://%s:%d", PrimaryLANIP(), p)
}

func NewServer(port int, onLink func(IncomingLink)) *Server {
	return NewServerWithLAN(port, false, "", onLink)
}

func NewServerWithLAN(port int, lanEnabled bool, lanToken string, onLink func(IncomingLink)) *Server {
	if port <= 0 {
		port = defaultRelayPort
	}
	lanPort := port + 1
	if lanPort > 65535 {
		lanPort = port - 1
	}
	return &Server{
		port:       port,
		lanPort:    lanPort,
		lanEnabled: lanEnabled,
		lanToken:   strings.TrimSpace(lanToken),
		onLink:     onLink,
	}
}

func isLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func isAllowedOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true
	}
	if hasControlChar(origin) {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "chrome-extension", "moz-extension", "edge-extension", "safari-extension":
		return u.Host != ""
	case "http":
		host := strings.ToLower(u.Hostname())
		return host == "127.0.0.1" || host == "localhost"
	default:
		return false
	}
}

func applyCORS(w http.ResponseWriter, r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if !isAllowedOrigin(origin) {
		return false
	}
	if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-YunGet-Token, X-YunGet-Ext-Version, Authorization")
	}
	return true
}

func hasControlChar(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func hasUnsafeControlCharAllowNewline(s string) bool {
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func isNetdiskShareText(s string) bool {
	if dangerousSchemeRe.MatchString(s) {
		return false
	}
	hasDomain := shareDomainRe.MatchString(s)
	hasURL := shareURLRe.MatchString(s)
	hasKeyword := shareKeywordRe.MatchString(s)
	return (hasDomain && (hasURL || hasKeyword)) || (hasURL && hasKeyword)
}

func validateIncomingURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("missing url")
	}
	if len(trimmed) > maxRelayURLLen {
		return "", errors.New("url too long")
	}
	// 纯链接严禁任何控制字符；多行网盘分享文本仅允许 \r/\n/\t 且不得含危险协议
	if hasControlChar(trimmed) {
		if hasUnsafeControlCharAllowNewline(trimmed) || !isNetdiskShareText(trimmed) {
			return "", errors.New("url contains control characters")
		}
		return trimmed, nil
	}

	lower := strings.ToLower(trimmed)
	for _, prefix := range allowedSchemes {
		if strings.HasPrefix(lower, prefix) {
			if prefix == "magnet:" {
				if len(trimmed) <= len("magnet:") {
					return "", errors.New("invalid magnet url")
				}
				return trimmed, nil
			}
			if prefix == "ed2k://" {
				if len(trimmed) <= len("ed2k://") {
					return "", errors.New("invalid ed2k url")
				}
				return trimmed, nil
			}
			// 若是 http(s) 开头但后跟网盘分享口令文本，校验第一段 URL 后放行
			firstToken := strings.Fields(trimmed)[0]
			u, err := url.Parse(firstToken)
			if err != nil || u.Host == "" {
				return "", errors.New("invalid url host")
			}
			if len(firstToken) < len(trimmed) && !isNetdiskShareText(trimmed) {
				return "", errors.New("invalid url whitespace")
			}
			return trimmed, nil
		}
	}

	if isNetdiskShareText(trimmed) {
		return trimmed, nil
	}
	return "", errors.New("unsupported url scheme")
}

func extractHeaderToken(r *http.Request) string {
	if got := strings.TrimSpace(r.Header.Get("X-YunGet-Token")); got != "" {
		return got
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func constantTimeTokenEqual(got, expected string) bool {
	if expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func sanitizeHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		cleanK := strings.TrimSpace(k)
		if cleanK == "" || hasControlChar(cleanK) || hasControlChar(v) {
			continue
		}
		out[cleanK] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	handleHealth := func(w http.ResponseWriter, r *http.Request) {
		if !applyCORS(w, r) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			OK              bool   `json:"ok"`
			App             string `json:"app"`
			Version         string `json:"version"`
			TLS             bool   `json:"tls"`
			LANPort         int    `json:"lanPort,omitempty"`
			CertFingerprint string `json:"certFingerprint,omitempty"`
		}{
			OK:              true,
			App:             "YunGet",
			Version:         version.Current,
			TLS:             r.TLS != nil,
			LANPort:         s.LANPort(),
			CertFingerprint: s.CertFingerprint(),
		})
	}

	handlePush := func(w http.ResponseWriter, r *http.Request) {
		if !applyCORS(w, r) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		loopback := isLoopbackRemote(r.RemoteAddr)
		if !loopback && (!s.lanEnabled || s.lanToken == "") {
			http.Error(w, "lan relay disabled", http.StatusForbidden)
			return
		}

		bodyBytes, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRelayBodySize))
		if err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		var req IncomingLink
		if err := json.NewDecoder(bytes.NewReader(bodyBytes)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}

		gotToken := extractHeaderToken(r)
		if gotToken == "" {
			gotToken = strings.TrimSpace(req.Token)
		}
		var pairedDeviceID string
		if !loopback {
			if s.pairing != nil {
				if dev, ok := s.pairing.Authenticate(gotToken); ok {
					pairedDeviceID = dev.ID
				}
			}
			if pairedDeviceID == "" && !constantTimeTokenEqual(gotToken, s.lanToken) {
				http.Error(w, "invalid lan token", http.StatusUnauthorized)
				return
			}
		} else if gotToken != "" && s.lanToken != "" {
			if s.pairing != nil {
				if dev, ok := s.pairing.Authenticate(gotToken); ok {
					pairedDeviceID = dev.ID
				}
			}
			// 本机请求若显式附带了 Token，也必须与配置匹配
			if pairedDeviceID == "" && !constantTimeTokenEqual(gotToken, s.lanToken) {
				http.Error(w, "invalid lan token", http.StatusUnauthorized)
				return
			}
		}

		validURL, err := validateIncomingURL(req.URL)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req.URL = validURL
		req.Title = strings.TrimSpace(req.Title)
		req.FileName = strings.TrimSpace(req.FileName)
		req.Passcode = strings.TrimSpace(req.Passcode)
		req.Mode = strings.ToLower(strings.TrimSpace(req.Mode))
		if req.Mode != "" && req.Mode != "download" && req.Mode != "resolve" {
			http.Error(w, "invalid mode", http.StatusBadRequest)
			return
		}
		req.Source = strings.TrimSpace(req.Source)
		req.Token = strings.TrimSpace(req.Token)
		req.DeliveryID = strings.TrimSpace(req.DeliveryID)
		req.Headers = sanitizeHeaders(req.Headers)

		// 跨设备投递唯一编号防重
		if s.pairing != nil && req.DeliveryID != "" {
			if dup := s.pairing.RegisterDelivery(req.DeliveryID, pairedDeviceID, req.Title, req.FileName); dup {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true,"duplicate":true}`))
				return
			}
		}

		if s.onLink != nil {
			s.onLink(req)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}

	mux.HandleFunc("/ping", handleHealth)
	mux.HandleFunc("/health", handleHealth)
	mux.HandleFunc("/api/v1/health", handleHealth)
	mux.HandleFunc("/enqueue", handlePush)
	mux.HandleFunc("/api/push", handlePush)
	mux.HandleFunc("/relay", handlePush)
	mux.HandleFunc("/api/v1/pair/complete", func(w http.ResponseWriter, r *http.Request) {
		if !applyCORS(w, r) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost || s.pairing == nil {
			http.Error(w, "pairing unavailable", http.StatusServiceUnavailable)
			return
		}
		var body struct {
			Code       string `json:"code"`
			DeviceID   string `json:"deviceId"`
			DeviceName string `json:"deviceName"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&body); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		dev, err := s.pairing.CompletePair(body.Code, body.DeviceID, body.DeviceName)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dev)
	})
	mux.HandleFunc("/api/v1/receipts", func(w http.ResponseWriter, r *http.Request) {
		if !applyCORS(w, r) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet || s.pairing == nil {
			http.Error(w, "receipts unavailable", http.StatusServiceUnavailable)
			return
		}
		loopback := isLoopbackRemote(r.RemoteAddr)
		dev, ok := s.pairing.Authenticate(extractHeaderToken(r))
		if !ok && !loopback {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if did := strings.TrimSpace(r.URL.Query().Get("deliveryId")); did != "" {
			if rec, found := s.pairing.GetReceipt(did); found {
				if !loopback && (rec.DeviceID == "" || rec.DeviceID != dev.ID) {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				_ = json.NewEncoder(w).Encode(rec)
				return
			}
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		filterDevID := dev.ID
		if !ok && loopback {
			filterDevID = ""
		}
		_ = json.NewEncoder(w).Encode(s.pairing.ListReceipts(filterDevID))
	})
	mux.HandleFunc("/api/v1/fetch", func(w http.ResponseWriter, r *http.Request) {
		if s.pairing == nil {
			http.Error(w, "fetch unavailable", http.StatusServiceUnavailable)
			return
		}
		s.pairing.ServeFetch(w, r)
	})
	mux.HandleFunc("/api/v1/upload", func(w http.ResponseWriter, r *http.Request) {
		if !applyCORS(w, r) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		loopback := isLoopbackRemote(r.RemoteAddr)
		if !loopback && (!s.lanEnabled || s.lanToken == "") {
			http.Error(w, "lan relay disabled", http.StatusForbidden)
			return
		}
		gotToken := extractHeaderToken(r)
		var pairedDeviceID string
		if s.pairing != nil {
			if dev, ok := s.pairing.Authenticate(gotToken); ok {
				pairedDeviceID = dev.ID
			}
		}
		if !loopback && pairedDeviceID == "" && !constantTimeTokenEqual(gotToken, s.lanToken) {
			http.Error(w, "unauthorized device", http.StatusUnauthorized)
			return
		}
		s.mu.Lock()
		dirFn := s.uploadDirFn
		cb := s.onUploaded
		s.mu.Unlock()
		if dirFn == nil {
			http.Error(w, "upload storage unavailable", http.StatusServiceUnavailable)
			return
		}
		baseDir := strings.TrimSpace(dirFn())
		if baseDir == "" {
			http.Error(w, "upload directory empty", http.StatusInternalServerError)
			return
		}
		targetDir := filepath.Join(baseDir, "来自手机")
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			http.Error(w, "failed to create upload dir", http.StatusInternalServerError)
			return
		}
		rawName := r.Header.Get("X-YunGet-FileName")
		if rawName == "" {
			rawName = r.URL.Query().Get("fileName")
		}
		safeName := sanitizeUploadFileName(rawName)
		finalPath := uniqueDestPath(targetDir, safeName)
		partPath := finalPath + ".part"
		f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			http.Error(w, "failed to create temp file", http.StatusInternalServerError)
			return
		}
		h := sha256.New()
		written, copyErr := io.Copy(io.MultiWriter(f, h), http.MaxBytesReader(w, r.Body, maxRelayUploadLen))
		syncErr := f.Sync()
		closeErr := f.Close()
		if copyErr != nil || syncErr != nil || closeErr != nil {
			_ = os.Remove(partPath)
			http.Error(w, "upload write failed", http.StatusBadRequest)
			return
		}
		gotSHA := hex.EncodeToString(h.Sum(nil))
		wantSHA := strings.ToLower(strings.TrimSpace(r.Header.Get("X-YunGet-SHA256")))
		if wantSHA != "" && wantSHA != gotSHA {
			_ = os.Remove(partPath)
			http.Error(w, "sha256 mismatch", http.StatusBadRequest)
			return
		}
		if err := os.Rename(partPath, finalPath); err != nil {
			_ = os.Remove(partPath)
			http.Error(w, "failed to finalize file", http.StatusInternalServerError)
			return
		}
		deliveryID := strings.TrimSpace(r.Header.Get("X-YunGet-Delivery-Id"))
		var rec DeliveryReceipt
		if s.pairing != nil {
			rec = s.pairing.RecordIncomingUpload(deliveryID, pairedDeviceID, filepath.Base(finalPath), finalPath, gotSHA, written)
		} else {
			rec = DeliveryReceipt{
				DeliveryID: deliveryID,
				DeviceID:   pairedDeviceID,
				Title:      "来自手机：" + filepath.Base(finalPath),
				FileName:   filepath.Base(finalPath),
				Status:     "completed",
				Progress:   100,
				TotalBytes: written,
				SHA256:     gotSHA,
				LocalPath:  finalPath,
				UpdatedAt:  time.Now().Unix(),
			}
		}
		if cb != nil {
			cb(rec)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":         true,
			"deliveryId": rec.DeliveryID,
			"fileName":   rec.FileName,
			"size":       written,
			"sha256":     gotSHA,
			"savedPath":  finalPath,
		})
	})
	mux.HandleFunc("/api/v1/internal/sync", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !isLoopbackRemote(r.RemoteAddr) {
			http.Error(w, "loopback only", http.StatusForbidden)
			return
		}
		// Reject browser-initiated cross-site CSRF requests to the internal loopback sync endpoint.
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
			http.Error(w, "browser origin forbidden", http.StatusForbidden)
			return
		}
		if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" && sfs != "none" {
			http.Error(w, "cross-site forbidden", http.StatusForbidden)
			return
		}
		if ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))); ct != "" && !strings.HasPrefix(ct, "application/json") {
			http.Error(w, "invalid content-type", http.StatusUnsupportedMediaType)
			return
		}
		tok := extractHeaderToken(r)
		if s.lanToken == "" || !constantTimeTokenEqual(tok, s.lanToken) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		s.mu.Lock()
		cb := s.onExternalSync
		s.mu.Unlock()
		if cb != nil {
			cb(strings.TrimSpace(req.Reason))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "synced": cb != nil})
	})
	return mux
}

func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return nil
	}

	// 1. Loopback-only HTTP listener (127.0.0.1:<port>) for browser extension compatibility.
	loopAddr := fmt.Sprintf("127.0.0.1:%d", s.port)
	ln, err := net.Listen("tcp", loopAddr)
	if err != nil {
		return err
	}
	h := s.handler()
	srv := &http.Server{
		Addr:              loopAddr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.ln = ln
	s.srv = srv
	s.running = true

	// 2. When LAN relay is enabled, start a dedicated TLS 1.2+ HTTPS listener on 0.0.0.0:<lanPort>
	// so cross-device pairing, tokens, push requests, and file fetches are always encrypted in transit.
	if s.lanEnabled {
		id, tlsErr := LoadOrCreateTLSIdentity(s.tlsDataDir)
		if tlsErr != nil {
			_ = ln.Close()
			s.ln = nil
			s.srv = nil
			s.running = false
			return tlsErr
		}
		s.tlsIdentity = id
		lanAddr := fmt.Sprintf("0.0.0.0:%d", s.lanPort)
		rawLanLn, lanErr := net.Listen("tcp", lanAddr)
		if lanErr != nil {
			_ = ln.Close()
			s.ln = nil
			s.srv = nil
			s.running = false
			return lanErr
		}
		if tcpAddr, ok := rawLanLn.Addr().(*net.TCPAddr); ok && tcpAddr.Port > 0 {
			s.lanPort = tcpAddr.Port
		}
		tlsCfg := &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{id.Certificate},
		}
		lanLn := tls.NewListener(rawLanLn, tlsCfg)
		lanSrv := &http.Server{
			Addr:              lanAddr,
			Handler:           h,
			ReadHeaderTimeout: 5 * time.Second,
		}
		s.lanLn = lanLn
		s.lanSrv = lanSrv
		if s.pairing != nil {
			s.pairing.SetTLSInfo(s.lanURLUnlocked(), id.Fingerprint)
		}
		go func(server *http.Server, listener net.Listener) {
			_ = server.Serve(listener)
			s.mu.Lock()
			if s.lanSrv == server {
				s.lanSrv = nil
				s.lanLn = nil
			}
			s.mu.Unlock()
		}(lanSrv, lanLn)
	}

	go func(server *http.Server, listener net.Listener) {
		_ = server.Serve(listener)
		s.mu.Lock()
		if s.srv == server {
			s.running = false
			s.srv = nil
			s.ln = nil
		}
		s.mu.Unlock()
	}(srv, ln)
	return nil
}

func (s *Server) Stop() {
	s.mu.Lock()
	srv := s.srv
	lanSrv := s.lanSrv
	s.running = false
	s.srv = nil
	s.ln = nil
	s.lanSrv = nil
	s.lanLn = nil
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if srv != nil {
		_ = srv.Shutdown(ctx)
	}
	if lanSrv != nil {
		_ = lanSrv.Shutdown(ctx)
	}
}

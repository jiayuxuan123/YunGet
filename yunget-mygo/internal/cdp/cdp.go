package cdp

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
)

// Cookie 是 CDP Network.getAllCookies 返回的单条 Cookie。
type Cookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
	Path   string `json:"path"`
}

type targetInfo struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

// allocateLoopbackPort 分配一个本机临时端口。
func allocateLoopbackPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// DomainMatches 判断 Cookie 的 domain 是否匹配目标域名后缀（复刻 DesktopBrowserCdp.domainMatches）。
func DomainMatches(cookieDomain, targetSuffix string) bool {
	cd := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(cookieDomain), "."))
	ts := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(targetSuffix), "."))
	if cd == "" || ts == "" {
		return false
	}
	return cd == ts || strings.HasSuffix(cd, "."+ts)
}

// FormatCookieHeader 过滤匹配域名的 Cookie 并拼装为请求头字符串。
func FormatCookieHeader(cookies []Cookie, domainSuffixes []string) string {
	seen := map[string]string{}
	order := make([]string, 0, len(cookies))
	for _, ck := range cookies {
		if ck.Name == "" {
			continue
		}
		matched := len(domainSuffixes) == 0
		for _, dom := range domainSuffixes {
			if DomainMatches(ck.Domain, dom) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if _, ok := seen[ck.Name]; !ok {
			order = append(order, ck.Name)
		}
		seen[ck.Name] = ck.Value
	}
	parts := make([]string, 0, len(order))
	for _, k := range order {
		parts = append(parts, k+"="+seen[k])
	}
	return strings.Join(parts, "; ")
}

// ---------- 极简零依赖 RFC 6455 WebSocket CDP 客户端 ----------

type wsClient struct {
	conn   net.Conn
	br     *bufio.Reader
	wmu    sync.Mutex
	mu     sync.Mutex
	nextID atomic.Int64
	wait   map[int64]chan json.RawMessage
	closed chan struct{}
}

func dialCDP(ctx context.Context, wsURL string) (*wsClient, error) {
	u, err := url.Parse(wsURL)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
	}
	handshakeDeadline := time.Now().Add(8 * time.Second)
	if dline, ok := ctx.Deadline(); ok && dline.Before(handshakeDeadline) {
		handshakeDeadline = dline
	}
	_ = conn.SetDeadline(handshakeDeadline)
	keyBytes := make([]byte, 16)
	_, _ = rand.Read(keyBytes)
	secKey := base64.StdEncoding.EncodeToString(keyBytes)
	path := u.RequestURI()
	if path == "" {
		path = "/"
	}
	req := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		path, u.Host, secKey)
	if _, err := conn.Write([]byte(req)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	br := bufio.NewReaderSize(conn, 64*1024)
	statusLine, err := br.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "101") {
		_ = conn.Close()
		return nil, fmt.Errorf("CDP WebSocket 握手失败: %q %v", strings.TrimSpace(statusLine), err)
	}
	expectedAccept := computeWSAccept(secKey)
	gotAccept := ""
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			_ = conn.Close()
			return nil, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "sec-websocket-accept:") {
			gotAccept = strings.TrimSpace(line[len("sec-websocket-accept:"):])
		}
	}
	if gotAccept != "" && gotAccept != expectedAccept {
		_ = conn.Close()
		return nil, fmt.Errorf("CDP WebSocket Accept 校验失败")
	}
	_ = conn.SetDeadline(time.Time{})
	c := &wsClient{
		conn:   conn,
		br:     br,
		wait:   map[int64]chan json.RawMessage{},
		closed: make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

func computeWSAccept(key string) string {
	h := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(h[:])
}

func (c *wsClient) writeFrame(opcode byte, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	var hdr []byte
	hdr = append(hdr, 0x80|opcode) // FIN=1
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, 0x80|byte(n))
	case n < 65536:
		hdr = append(hdr, 0x80|126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 0x80|127)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(n))
		hdr = append(hdr, b[:]...)
	}
	var mask [4]byte
	_, _ = rand.Read(mask[:])
	hdr = append(hdr, mask[:]...)
	masked := make([]byte, n)
	for i := 0; i < n; i++ {
		masked[i] = payload[i] ^ mask[i%4]
	}
	if _, err := c.conn.Write(hdr); err != nil {
		return err
	}
	_, err := c.conn.Write(masked)
	return err
}

const maxWSMessageSize = 32 << 20

func (c *wsClient) readFrame() (bool, byte, []byte, error) {
	var b [2]byte
	if _, err := io.ReadFull(c.br, b[:]); err != nil {
		return false, 0, nil, err
	}
	fin := (b[0] & 0x80) != 0
	opcode := b[0] & 0x0f
	masked := (b[1] & 0x80) != 0
	length := uint64(b[1] & 0x7f)
	if length == 126 {
		var ext [2]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	} else if length == 127 {
		var ext [8]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	if length > maxWSMessageSize {
		return false, 0, nil, fmt.Errorf("frame too large")
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, mask[:]); err != nil {
			return false, 0, nil, err
		}
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(c.br, payload); err != nil {
		return false, 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return fin, opcode, payload, nil
}

func (c *wsClient) readLoop() {
	defer close(c.closed)
	var fragOpcode byte
	var fragBuf []byte
	for {
		fin, op, payload, err := c.readFrame()
		if err != nil {
			return
		}
		// RFC 6455 允许控制帧穿插在分片数据帧中间，必须先处理且不能破坏 fragBuf
		if op >= 8 {
			switch op {
			case 8: // Close
				return
			case 9: // Ping -> Pong
				_ = c.writeFrame(10, payload)
			}
			continue
		}
		switch op {
		case 1, 2:
			if fragOpcode != 0 {
				return
			}
			if !fin {
				if len(payload) > maxWSMessageSize {
					return
				}
				fragOpcode = op
				fragBuf = append(fragBuf[:0], payload...)
				continue
			}
		case 0:
			if fragOpcode == 0 {
				return
			}
			if len(fragBuf)+len(payload) > maxWSMessageSize {
				return
			}
			fragBuf = append(fragBuf, payload...)
			if !fin {
				continue
			}
			payload = fragBuf
			fragBuf = nil
			fragOpcode = 0
		default:
			continue
		}
		var env struct {
			ID     int64           `json:"id"`
			Result json.RawMessage `json:"result"`
		}
		if json.Unmarshal(payload, &env) == nil && env.ID > 0 {
			c.mu.Lock()
			ch := c.wait[env.ID]
			delete(c.wait, env.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- env.Result
				close(ch)
			}
		}
	}
}

func (c *wsClient) call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	id := c.nextID.Add(1)
	ch := make(chan json.RawMessage, 1)
	c.mu.Lock()
	c.wait[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.wait, id)
		c.mu.Unlock()
	}()

	if params == nil {
		params = map[string]any{}
	}
	raw, _ := json.Marshal(map[string]any{
		"id":     id,
		"method": method,
		"params": params,
	})
	if err := c.writeFrame(1, raw); err != nil {
		return nil, err
	}
	select {
	case res, ok := <-ch:
		if !ok {
			return nil, fmt.Errorf("CDP 连接已关闭")
		}
		return res, nil
	case <-c.closed:
		return nil, fmt.Errorf("CDP 连接已断开")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *wsClient) close() {
	_ = c.conn.Close()
}

func localNoProxyClient() *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
		},
	}
}

func waitForPageTarget(ctx context.Context, port int) (string, error) {
	cl := localNoProxyClient()
	listURL := fmt.Sprintf("http://127.0.0.1:%d/json/list", port)
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
		resp, err := cl.Do(req)
		if err == nil {
			var targets []targetInfo
			_ = json.NewDecoder(resp.Body).Decode(&targets)
			resp.Body.Close()
			for _, t := range targets {
				if t.Type == "page" && t.WebSocketDebuggerURL != "" {
					return t.WebSocketDebuggerURL, nil
				}
			}
		}
		timer := time.NewTimer(250 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	return "", fmt.Errorf("等待本机浏览器 CDP 调试端口超时")
}

// LoginSpec 描述各网盘浏览器自动抓 Cookie 的登录入口、匹配域名与必需字段。
type LoginSpec struct {
	LoginURL     string
	Domains      []string
	RequiredKeys []string
}

func SpecForPlatform(platformKey string) LoginSpec {
	switch platformKey {
	case "quark":
		return LoginSpec{"https://pan.quark.cn/", []string{"quark.cn"}, []string{"__pus", "__puus"}}
	case "baidu":
		return LoginSpec{"https://pan.baidu.com/", []string{"baidu.com"}, []string{"BDUSS"}}
	case "uc":
		return LoginSpec{"https://drive.uc.cn/", []string{"uc.cn"}, []string{"__pus", "__puus"}}
	case "pan115":
		return LoginSpec{"https://115.com/", []string{"115.com"}, []string{"UID", "CID", "SEID"}}
	case "c139":
		return LoginSpec{"https://yun.139.com/", []string{"139.com", "10086.cn"}, []string{"authorization"}}
	case "lanzou":
		return LoginSpec{"https://pc.woozooo.com/account.php?action=login", []string{"woozooo.com"}, []string{"phpdisk_info"}}
	case "bilibili":
		return LoginSpec{"https://www.bilibili.com/", []string{"bilibili.com"}, []string{"SESSDATA", "DedeUserID"}}
	case "xhs":
		return LoginSpec{"https://www.xiaohongshu.com/", []string{"xiaohongshu.com"}, []string{"web_session", "a1"}}
	case "pixiv":
		return LoginSpec{"https://accounts.pixiv.net/login?return_to=https%3A%2F%2Fwww.pixiv.net%2F", []string{"pixiv.net"}, []string{"PHPSESSID"}}
	default:
		return LoginSpec{"", nil, nil}
	}
}

// CaptureWebLoginCookies 启动本机 Edge/Chrome 临时隔离配置目录并自动捕获登录后的 Cookie（1:1 复刻 DesktopBrowserCdp.kt）。
func CaptureWebLoginCookies(ctx context.Context, platformKey string, onStatus func(string)) (string, error) {
	ck, _, err := CaptureWebLoginCookiesVerified(ctx, platformKey, onStatus, nil)
	return ck, err
}

// CaptureWebLoginCookiesVerified 在必需 Cookie 齐全后调用 verify（非空时）做真实登录态验活，彻底拦截游客 Cookie。
func CaptureWebLoginCookiesVerified(ctx context.Context, platformKey string, onStatus func(string), verify func(ctx context.Context, cookie string) (string, bool)) (string, string, error) {
	browser := platform.FindChromiumBrowser()
	if browser == "" {
		return "", "", fmt.Errorf("未检测到本机 Microsoft Edge 或 Google Chrome，请使用应用内嵌网页登录或手动粘贴 Cookie")
	}
	spec := SpecForPlatform(platformKey)
	if spec.LoginURL == "" || len(spec.RequiredKeys) == 0 {
		return "", "", fmt.Errorf("该平台不使用纯 Cookie 网页自动抓包，请使用账号密码 / 短信验证码或手动粘贴凭证")
	}
	port, err := allocateLoopbackPort()
	if err != nil {
		return "", "", err
	}
	tmpProfile, err := os.MkdirTemp("", "yunget-cdp-*")
	if err != nil {
		return "", "", err
	}
	defer removeAllWithRetry(tmpProfile)

	args := []string{
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--user-data-dir=" + tmpProfile,
		"--no-first-run",
		"--no-default-browser-check",
		"--new-window",
		spec.LoginURL,
	}
	cmd := exec.Command(browser, args...)
	if err := cmd.Start(); err != nil {
		return "", "", fmt.Errorf("启动浏览器失败: %w", err)
	}
	job := attachProcessJob(cmd.Process.Pid)
	defer func() {
		if job != nil {
			job.Close()
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	}()

	if onStatus != nil {
		onStatus("已启动 " + filepath.Base(browser) + "，请在弹出的窗口中完成登录（验活通过后将自动捕获并关闭）…")
	}
	wsURL, err := waitForPageTarget(ctx, port)
	if err != nil {
		return "", "", err
	}
	client, err := dialCDP(ctx, wsURL)
	if err != nil {
		return "", "", err
	}
	defer client.close()

	return pollVerifiedCookies(ctx, client, spec, verify, 1500*time.Millisecond, 10*time.Second, time.Now)
}

type cookieCallClient interface {
	call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error)
	closedCh() <-chan struct{}
}

func (c *wsClient) closedCh() <-chan struct{} {
	return c.closed
}

func pollVerifiedCookies(
	ctx context.Context,
	client cookieCallClient,
	spec LoginSpec,
	verify func(ctx context.Context, cookie string) (string, bool),
	pollInterval time.Duration,
	retryCooldown time.Duration,
	nowFn func() time.Time,
) (string, string, error) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	lastCheckedHeader := ""
	var lastFailedAt time.Time
	for {
		select {
		case <-ctx.Done():
			return "", "", fmt.Errorf("登录捕获已取消或超时")
		case <-client.closedCh():
			return "", "", fmt.Errorf("浏览器窗口已关闭，未捕获到有效登录态")
		case <-ticker.C:
			raw, err := client.call(ctx, "Network.getAllCookies", nil)
			if err != nil {
				continue
			}
			var res struct {
				Cookies []Cookie `json:"cookies"`
			}
			if json.Unmarshal(raw, &res) != nil {
				continue
			}
			found := map[string]bool{}
			for _, ck := range res.Cookies {
				if strings.TrimSpace(ck.Value) == "" {
					continue
				}
				for _, d := range spec.Domains {
					if DomainMatches(ck.Domain, d) {
						found[strings.ToLower(ck.Name)] = true
						break
					}
				}
			}
			allOK := len(spec.RequiredKeys) > 0
			for _, reqK := range spec.RequiredKeys {
				if !found[strings.ToLower(reqK)] {
					allOK = false
					break
				}
			}
			if !allOK {
				continue
			}
			header := FormatCookieHeader(res.Cookies, spec.Domains)
			if header == "" {
				continue
			}
			now := nowFn()
			if header == lastCheckedHeader && !lastFailedAt.IsZero() && now.Sub(lastFailedAt) < retryCooldown {
				continue
			}
			if verify != nil {
				vctx, vcancel := context.WithTimeout(ctx, 6*time.Second)
				nick, ok := verify(vctx, header)
				vcancel()
				if !ok {
					lastCheckedHeader = header
					lastFailedAt = nowFn()
					continue
				}
				return header, nick, nil
			}
			return header, "", nil
		}
	}
}

// ExtractPageHTML 使用无头本机 Edge/Chrome 渲染页面并返回 HTML 与 Cookie（用于抖音等 JS 挑战页）。
func ExtractPageHTML(ctx context.Context, targetURL string) (string, string, string, error) {
	browser := platform.FindChromiumBrowser()
	if browser == "" {
		return "", "", "", fmt.Errorf("no chromium browser")
	}
	port, err := allocateLoopbackPort()
	if err != nil {
		return "", "", "", err
	}
	tmpProfile, err := os.MkdirTemp("", "yunget-headless-*")
	if err != nil {
		return "", "", "", err
	}
	defer removeAllWithRetry(tmpProfile)

	args := []string{
		"--headless=new",
		"--disable-gpu",
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--user-data-dir=" + tmpProfile,
		"--no-first-run",
		targetURL,
	}
	cmd := exec.Command(browser, args...)
	if err := cmd.Start(); err != nil {
		return "", "", "", err
	}
	job := attachProcessJob(cmd.Process.Pid)
	defer func() {
		if job != nil {
			job.Close()
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	}()

	wsURL, err := waitForPageTarget(ctx, port)
	if err != nil {
		return "", "", "", err
	}
	client, err := dialCDP(ctx, wsURL)
	if err != nil {
		return "", "", "", err
	}
	defer client.close()

	timer := time.NewTimer(3500 * time.Millisecond)
	select {
	case <-ctx.Done():
		timer.Stop()
		return "", "", "", ctx.Err()
	case <-client.closed:
		timer.Stop()
		return "", "", "", fmt.Errorf("CDP 连接已断开")
	case <-timer.C:
	}
	evalRaw, err := client.call(ctx, "Runtime.evaluate", map[string]any{
		"expression":    "JSON.stringify({html: document.documentElement.outerHTML, url: location.href})",
		"returnByValue": true,
	})
	if err != nil {
		return "", "", "", err
	}
	var evalRes struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	_ = json.Unmarshal(evalRaw, &evalRes)
	var page struct {
		HTML string `json:"html"`
		URL  string `json:"url"`
	}
	_ = json.Unmarshal([]byte(evalRes.Result.Value), &page)

	ckRaw, _ := client.call(ctx, "Network.getAllCookies", nil)
	var ckRes struct {
		Cookies []Cookie `json:"cookies"`
	}
	_ = json.Unmarshal(ckRaw, &ckRes)
	return page.HTML, page.URL, FormatCookieHeader(ckRes.Cookies, nil), nil
}

func removeAllWithRetry(dir string) {
	if dir == "" {
		return
	}
	for i := 0; i < 6; i++ {
		if err := os.RemoveAll(dir); err == nil {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
}

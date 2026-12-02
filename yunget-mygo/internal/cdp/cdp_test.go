package cdp

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDomainMatchesAndFormatCookieHeader(t *testing.T) {
	if !DomainMatches(".pan.quark.cn", "quark.cn") {
		t.Fatal("expected subdomain match")
	}
	if DomainMatches("evilquark.cn", "quark.cn") {
		t.Fatal("unexpected suffix false positive")
	}
	hdr := FormatCookieHeader([]Cookie{
		{Name: "__pus", Value: "aaa", Domain: ".quark.cn"},
		{Name: "other", Value: "bbb", Domain: ".example.com"},
		{Name: "__puus", Value: "ccc", Domain: "pan.quark.cn"},
	}, []string{"quark.cn"})
	if hdr != "__pus=aaa; __puus=ccc" {
		t.Fatalf("unexpected cookie header: %q", hdr)
	}
}

func writeServerWSFrame(w io.Writer, fin bool, opcode byte, payload []byte) error {
	var hdr []byte
	b0 := opcode & 0x0f
	if fin {
		b0 |= 0x80
	}
	hdr = append(hdr, b0)
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n < 65536:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 127)
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		hdr = append(hdr, ext[:]...)
	}
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func readClientWSFrame(r io.Reader) (byte, []byte, error) {
	var b [2]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, nil, err
	}
	op := b[0] & 0x0f
	length := uint64(b[1] & 0x7f)
	if length == 126 {
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	} else if length == 127 {
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	var mask [4]byte
	if (b[1] & 0x80) != 0 {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	if (b[1] & 0x80) != 0 {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return op, payload, nil
}

func TestWSClientFragmentReassemblyAndWaitCleanup(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	pongSeen := make(chan string, 1)
	var srvWg sync.WaitGroup
	srvWg.Add(1)
	go func() {
		defer srvWg.Done()
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)
		var secKey string
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSpace(line)
			if line == "" {
				break
			}
			if strings.HasPrefix(strings.ToLower(line), "sec-websocket-key:") {
				secKey = strings.TrimSpace(line[len("sec-websocket-key:"):])
			}
		}
		h := sha1.Sum([]byte(secKey + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		accept := base64.StdEncoding.EncodeToString(h[:])
		_, _ = fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept)

		// 读第一个请求并分 3 片 + 穿插 Ping 回复超大 HTML JSON
		_, reqBytes, err := readClientWSFrame(br)
		if err != nil {
			return
		}
		var req struct {
			ID int64 `json:"id"`
		}
		_ = json.Unmarshal(reqBytes, &req)
		bigHTML := strings.Repeat("<div>chunk</div>", 16000) // ~256 KB
		fullResp, _ := json.Marshal(map[string]any{
			"id":     req.ID,
			"result": map[string]any{"html": bigHTML},
		})
		cut1 := len(fullResp) / 3
		cut2 := (len(fullResp) * 2) / 3
		_ = writeServerWSFrame(conn, false, 1, fullResp[:cut1])
		_ = writeServerWSFrame(conn, true, 9, []byte("hb")) // 穿插 Ping
		_ = writeServerWSFrame(conn, false, 0, fullResp[cut1:cut2])
		_ = writeServerWSFrame(conn, true, 0, fullResp[cut2:])

		// 读取客户端回复的 Pong
		for {
			op, p, err := readClientWSFrame(br)
			if err != nil {
				return
			}
			if op == 10 {
				pongSeen <- string(p)
				// 接着保持连接等待第二个会超时的请求
			}
		}
	}()

	wsURL := "ws://" + ln.Addr().String() + "/devtools/page/1"
	cl, err := dialCDP(context.Background(), wsURL)
	if err != nil {
		t.Fatalf("dialCDP failed: %v", err)
	}
	defer cl.close()

	res, err := cl.call(context.Background(), "Runtime.evaluate", nil)
	if err != nil {
		t.Fatalf("fragmented call failed: %v", err)
	}
	var parsed struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(res, &parsed); err != nil || len(parsed.HTML) < 200000 {
		t.Fatalf("unexpected fragmented result len=%d err=%v", len(parsed.HTML), err)
	}
	select {
	case p := <-pongSeen:
		if p != "hb" {
			t.Fatalf("unexpected pong payload %q", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected interleaved Ping to trigger Pong")
	}

	// 验证 ctx 取消后 wait map 不泄漏
	cctx, ccancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer ccancel()
	if _, err := cl.call(cctx, "Runtime.neverReplies", nil); err == nil {
		t.Fatal("expected canceled call error")
	}
	cl.mu.Lock()
	leaked := len(cl.wait)
	cl.mu.Unlock()
	if leaked != 0 {
		t.Fatalf("expected wait map to be cleaned up on cancel, got %d entries", leaked)
	}

	cl.close()
	srvWg.Wait()
}

func TestDialCDPHandshakeDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		time.Sleep(2 * time.Second)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = dialCDP(ctx, "ws://"+ln.Addr().String()+"/ws")
	if err == nil {
		t.Fatal("expected dialCDP to fail on stalled handshake")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("dialCDP took too long despite ctx deadline: %v", time.Since(start))
	}
}

type fakeCookieClient struct {
	cookies []Cookie
	closed  chan struct{}
}

func (f *fakeCookieClient) call(_ context.Context, _ string, _ map[string]any) (json.RawMessage, error) {
	b, _ := json.Marshal(map[string]any{"cookies": f.cookies})
	return b, nil
}

func (f *fakeCookieClient) closedCh() <-chan struct{} {
	return f.closed
}

func TestPollVerifiedCookiesRetriesAfterCooldown(t *testing.T) {
	fc := &fakeCookieClient{
		cookies: []Cookie{{Name: "BDUSS", Value: "same-token", Domain: ".baidu.com"}},
		closed:  make(chan struct{}),
	}
	spec := SpecForPlatform("baidu")

	var mu sync.Mutex
	cur := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	failedOnce := false
	nowFn := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		if failedOnce {
			// 失败一次后的后续轮询推进虚拟时间越过 10s 冷却期
			cur = cur.Add(11 * time.Second)
		}
		return cur
	}
	attempts := 0
	verify := func(_ context.Context, cookie string) (string, bool) {
		attempts++
		if attempts == 1 {
			mu.Lock()
			failedOnce = true
			mu.Unlock()
			return "", false
		}
		return "user-nick", true
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	hdr, nick, err := pollVerifiedCookies(ctx, fc, spec, verify, 10*time.Millisecond, 10*time.Second, nowFn)
	if err != nil {
		t.Fatalf("expected retry after cooldown to succeed, got err=%v", err)
	}
	if hdr != "BDUSS=same-token" || nick != "user-nick" || attempts < 2 {
		t.Fatalf("unexpected retry result: hdr=%q nick=%q attempts=%d", hdr, nick, attempts)
	}
}

func TestAttachProcessJobKillsProcessOnClose(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows Job Object test only runs on Windows")
	}
	cmd := exec.Command("cmd.exe", "/c", "ping -n 30 127.0.0.1 >nul")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child failed: %v", err)
	}
	job := attachProcessJob(cmd.Process.Pid)
	if job == nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		t.Fatal("expected non-nil Windows processJob")
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	job.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("expected Job Object Close to terminate process tree promptly")
	}
}

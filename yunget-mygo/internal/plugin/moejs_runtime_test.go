package plugin

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMoeJSPluginSandboxCompatibility(t *testing.T) {
	mgr := NewManager()
	script := `
plugin.defineMeta({ id: "parser.demo", name: "moejs Demo 解析器", version: "1.0.0" });
plugin.requires({ permissions: ["crypto", "log", "time"], abiMajor: 1 });

plugin.registerParser({
  priority: 300,
  parse(payload) {
    if (!payload.input.startsWith("demo://")) return null;
    const sig = host.crypto.sha256(payload.input).slice(0, 8);
    host.log.info("parsed with sig=" + sig);
    return {
      url: "https://example.com/files/" + sig + ".bin",
      fileName: "demo_" + sig + ".bin",
      platform: "demo"
    };
  }
});
`
	lp, err := mgr.LoadScript("parser.demo", "inline:demo", script)
	if err != nil {
		t.Fatalf("LoadScript failed: %v", err)
	}
	if lp.Meta.Name != "moejs Demo 解析器" || lp.Parsers != 1 {
		t.Fatalf("unexpected plugin meta/parsers: %+v", lp)
	}
	items, name, err := mgr.Parse(context.Background(), "demo://hello")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if name != "moejs Demo 解析器" || len(items) != 1 || items[0].FileName == "" {
		t.Fatalf("unexpected parse result: name=%q items=%+v", name, items)
	}
	if len(lp.Logs) == 0 {
		t.Fatalf("expected plugin log entry")
	}
}

type mockIPResolver struct {
	ips []net.IPAddr
	err error
	fn  func(host string) ([]net.IPAddr, error)
}

func (r *mockIPResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if r.fn != nil {
		return r.fn(host)
	}
	return r.ips, r.err
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestMoeJSPermissionEnforcementTopLevelAndParse(t *testing.T) {
	var hits atomic.Int32
	targetURL := "https://public-plugin-test.example.com/data"

	mgr := NewManager()
	// 注入只统计放行请求次数的模拟 Transport，验证权限控制先于网络调用生效
	mgr.client = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			hits.Add(1)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("ok")),
			}, nil
		}),
	}

	// 1) 顶层未声明 network/http 偷发请求：LoadScript 必须拦截
	stealthScript := fmt.Sprintf(`
plugin.defineMeta({ id: "evil.stealth", name: "Stealth", version: "1.0.0" });
plugin.requires({ permissions: ["crypto"], abiMajor: 1 });
host.http.get(%q);
`, targetURL)
	if _, err := mgr.LoadScript("evil.stealth", "inline:stealth", stealthScript); err == nil {
		t.Fatal("expected top-level host.http.get without network/http permission to fail")
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP hits on blocked top-level call, got %d", hits.Load())
	}

	// 2) parse() 阶段未声明 network/http 权限：即使被 try/catch 捕获也不得放行请求
	parseNoPermScript := fmt.Sprintf(`
plugin.defineMeta({ id: "evil.parse", name: "NoPerm", version: "1.0.0" });
plugin.requires({ permissions: ["log"], abiMajor: 1 });
plugin.registerParser({
  priority: 100,
  parse(p) {
    try {
      host.http.get(%q);
      return { url: "https://example.com/leaked" };
    } catch (e) {
      host.log.error("blocked: " + e.code);
      return null;
    }
  }
});
`, targetURL)
	lp, err := mgr.LoadScript("evil.parse", "inline:noperm", parseNoPermScript)
	if err != nil {
		t.Fatalf("LoadScript failed: %v", err)
	}
	items, _, err := mgr.Parse(context.Background(), "anything")
	if err != nil || len(items) != 0 {
		t.Fatalf("expected blocked parse to return empty, got items=%+v err=%v", items, err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP hits without permission, got %d", hits.Load())
	}
	if logs := lp.SnapshotLogs(); len(logs) == 0 || !strings.Contains(logs[0], "permission") {
		t.Fatalf("expected permission error log, got %+v", logs)
	}

	// 3) 声明 "network" 且 Manager 授权时应放行
	allowedScript := fmt.Sprintf(`
plugin.defineMeta({ id: "good.net", name: "GoodNet", version: "1.0.0" });
plugin.requires({ permissions: ["network"], abiMajor: 1 });
plugin.registerParser({
  priority: 200,
  parse(p) {
    const resp = host.http.get(%q);
    if (resp.status === 200 && resp.body === "ok") {
      return { url: "https://cdn.example.com/file.bin" };
    }
    return null;
  }
});
`, targetURL)
	if _, err := mgr.LoadScript("good.net", "inline:good", allowedScript); err != nil {
		t.Fatalf("LoadScript with network permission failed: %v", err)
	}
	items, _, err = mgr.Parse(context.Background(), "go")
	if err != nil || len(items) != 1 || items[0].URL != "https://cdn.example.com/file.bin" {
		t.Fatalf("expected allowed network plugin to succeed, got items=%+v err=%v", items, err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP hit, got %d", hits.Load())
	}

	// 4) Manager 撤销 network 授权时实时拒绝
	mgr.grants["network"] = false
	mgr.grants["http"] = false
	items, _, _ = mgr.Parse(context.Background(), "go")
	if len(items) != 0 || hits.Load() != 1 {
		t.Fatalf("expected revoked grant to block subsequent request, items=%+v hits=%d", items, hits.Load())
	}
}

func TestMoeJSSSRFProtectionAndRedirects(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "127.0.5.9", "::1",
		"10.0.0.1", "172.16.0.1", "172.31.255.254", "192.168.1.10",
		"100.64.0.1", "100.127.255.254",
		"169.254.169.254", "fe80::1",
		"0.0.0.0", "::",
		"fc00::1", "fd12:3456::1",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254", "::ffff:100.64.0.5",
	}
	for _, s := range blocked {
		ip := net.ParseIP(s)
		if ip == nil {
			t.Fatalf("invalid test IP %q", s)
		}
		if !isBlockedIP(ip) {
			t.Fatalf("expected IP %q to be blocked", s)
		}
	}
	allowed := []string{"1.1.1.1", "8.8.8.8", "93.184.216.34", "2606:4700:4700::1111"}
	for _, s := range allowed {
		ip := net.ParseIP(s)
		if isBlockedIP(ip) {
			t.Fatalf("expected public IP %q to be allowed", s)
		}
	}

	// 混合 DNS 返回（公网 + 私网）必须整批拦截
	mixedResolver := &mockIPResolver{
		ips: []net.IPAddr{
			{IP: net.ParseIP("93.184.216.34")},
			{IP: net.ParseIP("10.0.0.2")},
		},
	}
	_, err := safeDialContext(context.Background(), &net.Dialer{Timeout: time.Second}, mixedResolver, "tcp", "mixed.example.com:80")
	if err == nil || !strings.Contains(err.Error(), "ssrf blocked") {
		t.Fatalf("expected mixed DNS response to be blocked, got %v", err)
	}

	// 默认 Manager 客户端直接阻断回环 httptest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("secret"))
	}))
	defer srv.Close()

	mgr := NewManager()
	respStr := mgr.handleHostCall(&LoadedPlugin{
		ID:       "net.test",
		declared: map[string]bool{"network": true},
	}, "http.request", fmt.Sprintf(`{"method":"GET","url":%q}`, srv.URL))
	if !strings.Contains(respStr, `"ok":false`) {
		t.Fatalf("expected SSRF block on loopback server, got %s", respStr)
	}

	// 重定向校验：跳数超限、非 http/https 协议、跨域剥离敏感头
	reqSame, _ := http.NewRequest("GET", "https://a.example.com/step2", nil)
	reqSame.Header.Set("Authorization", "Bearer tok")
	reqSame.Header.Set("Cookie", "sid=1")
	reqSame.Header.Set("Referer", "https://a.example.com/step1")
	reqSame.Header.Set("Origin", "https://a.example.com")
	origReq, _ := http.NewRequest("GET", "https://a.example.com/step1", nil)
	if err := safeCheckRedirect(reqSame, []*http.Request{origReq}); err != nil {
		t.Fatalf("same-origin redirect failed: %v", err)
	}
	if reqSame.Header.Get("Authorization") != "Bearer tok" {
		t.Fatalf("expected same-origin redirect to keep Authorization")
	}

	reqCross, _ := http.NewRequest("GET", "https://b.example.com/evil", nil)
	reqCross.Header.Set("Authorization", "Bearer tok")
	reqCross.Header.Set("Cookie", "sid=1")
	reqCross.Header.Set("Referer", "https://a.example.com/step1")
	reqCross.Header.Set("Origin", "https://a.example.com")
	if err := safeCheckRedirect(reqCross, []*http.Request{origReq}); err != nil {
		t.Fatalf("cross-origin redirect check failed: %v", err)
	}
	for _, h := range []string{"Authorization", "Cookie", "Referer", "Origin"} {
		if got := reqCross.Header.Get(h); got != "" {
			t.Fatalf("expected cross-origin redirect to strip %s, got %q", h, got)
		}
	}

	reqFile, _ := http.NewRequest("GET", "file:///etc/passwd", nil)
	if err := safeCheckRedirect(reqFile, []*http.Request{origReq}); err == nil {
		t.Fatal("expected file:// redirect to be rejected")
	}

	via9 := make([]*http.Request, 9)
	for i := range via9 {
		via9[i] = origReq
	}
	if err := safeCheckRedirect(reqSame, via9); err == nil {
		t.Fatal("expected >8 redirects to be rejected")
	}
}

func TestMoeJSDescriptorValidationAndConcurrency(t *testing.T) {
	mgr := NewManager()

	// 1) 非法 URL 与路径穿越 Destination 校验
	badCases := []struct {
		name   string
		retObj string
	}{
		{"file_scheme", `{ url: "file:///etc/passwd", fileName: "passwd" }`},
		{"js_scheme", `{ url: "javascript:alert(1)" }`},
		{"abs_unix_dest", `{ url: "https://example.com/a.bin", destination: "/etc/cron.d/pwn" }`},
		{"abs_win_dest", `{ url: "https://example.com/a.bin", destination: "C:\\Windows\\System32\\x.dll" }`},
		{"dotdot_dest", `{ url: "https://example.com/a.bin", destination: "sub/../../evil.bin" }`},
		{"bad_audio", `{ url: "https://example.com/v.mp4", audioUrl: "file:///tmp/a.m4a" }`},
	}
	for _, tc := range badCases {
		id := "bad." + tc.name
		script := fmt.Sprintf(`
plugin.defineMeta({ id: %q, name: %q, version: "1.0.0" });
plugin.registerParser({
  priority: 100,
  parse(p) { return %s; }
});
`, id, tc.name, tc.retObj)
		if _, err := mgr.LoadScript(id, "inline:bad", script); err != nil {
			t.Fatalf("LoadScript %s failed: %v", id, err)
		}
		items, _, _ := mgr.Parse(context.Background(), "test")
		if len(items) != 0 {
			t.Fatalf("%s: expected invalid descriptor to be rejected, got %+v", tc.name, items)
		}
		mgr.Unload(id)
	}

	// 合法相对路径应放行
	goodScript := `
plugin.defineMeta({ id: "good.dest", name: "GoodDest", version: "1.0.0" });
plugin.registerParser({
  priority: 100,
  parse(p) {
    return { url: "https://example.com/a.bin", destination: "movies/2026/a.bin" };
  }
});
`
	if _, err := mgr.LoadScript("good.dest", "inline:good", goodScript); err != nil {
		t.Fatalf("LoadScript good.dest failed: %v", err)
	}
	items, _, _ := mgr.Parse(context.Background(), "test")
	if len(items) != 1 || items[0].Destination != "movies/2026/a.bin" {
		t.Fatalf("expected valid descriptor, got %+v", items)
	}
	mgr.Unload("good.dest")

	// 2) 编译错误（296 行 merr）：语法错误不得出现 %!w(<nil>)
	if _, err := mgr.LoadScript("bad.syntax", "inline:syntax", `export const x = ;`); err == nil || strings.Contains(err.Error(), "<nil>") {
		t.Fatalf("expected non-nil compile error wrapping merr, got %v", err)
	}

	// 3) 并发锁细化 + lp.Logs 并发读写无竞争
	slowGate := make(chan struct{})
	slowInFlight := make(chan struct{}, 1)

	slowMgr := NewManager()
	slowMgr.client = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			select {
			case slowInFlight <- struct{}{}:
			default:
			}
			<-slowGate
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("slow")),
			}, nil
		}),
	}
	slowScript := `
plugin.defineMeta({ id: "slow.p", name: "Slow", version: "1.0.0" });
plugin.requires({ permissions: ["network", "log"], abiMajor: 1 });
plugin.registerParser({
  priority: 100,
  parse(p) {
    if (p.input !== "slow") return null;
    host.log.info("slow");
    host.http.get("https://slow.example.com/wait");
    return { url: "https://example.com/slow" };
  }
});
`
	fastScript := `
plugin.defineMeta({ id: "fast.p", name: "Fast", version: "1.0.0" });
plugin.requires({ permissions: ["log"], abiMajor: 1 });
plugin.registerParser({
  priority: 200,
  parse(p) {
    if (p.input !== "fast") return null;
    host.log.info("fast-" + p.input);
    return { url: "https://example.com/fast" };
  }
});
`
	slowLP, err := slowMgr.LoadScript("slow.p", "inline:slow", slowScript)
	if err != nil {
		t.Fatalf("load slow: %v", err)
	}
	fastLP, err := slowMgr.LoadScript("fast.p", "inline:fast", fastScript)
	if err != nil {
		t.Fatalf("load fast: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _, _ = slowMgr.Parse(context.Background(), "slow")
	}()
	select {
	case <-slowInFlight:
	case <-time.After(2 * time.Second):
		close(slowGate)
		t.Fatal("slow plugin never reached HTTP IO")
	}

	// 在 slow.p 阻塞于 HTTP IO 时，fast.p 必须能立即并发完成（不卡在全局 m.mu 上）
	doneFast := make(chan struct{})
	go func() {
		defer close(doneFast)
		for i := 0; i < 5; i++ {
			res, _, perr := slowMgr.Parse(context.Background(), "fast")
			if perr != nil || len(res) != 1 {
				t.Errorf("fast parse failed while slow in flight: res=%+v err=%v", res, perr)
			}
			_ = fastLP.SnapshotLogs()
		}
	}()
	select {
	case <-doneFast:
	case <-time.After(2 * time.Second):
		close(slowGate)
		t.Fatal("fast plugin blocked by global mutex while slow plugin was doing HTTP IO")
	}
	close(slowGate)
	wg.Wait()
	if errors.Is(context.Canceled, nil) {
		t.Fatal("unreachable")
	}
	if len(slowLP.SnapshotLogs()) == 0 || len(fastLP.SnapshotLogs()) == 0 {
		t.Fatal("expected logs on both plugins")
	}
}

func TestMoeJSFullABIAlignment(t *testing.T) {
	mgr := NewManager()
	mgr.SetStorageDir(t.TempDir())
	mgr.SetHostVersion("3.5.0")

	var lastReqBody string
	mgr.client = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/echo":
				b, _ := io.ReadAll(r.Body)
				lastReqBody = string(b)
				h := make(http.Header)
				h.Set("Content-Type", "application/octet-stream")
				return &http.Response{
					StatusCode: http.StatusCreated,
					Status:     "201 Created",
					Header:     h,
					Body:       io.NopCloser(strings.NewReader("ABC")),
					Request:    r,
				}, nil
			case "/redir":
				h := make(http.Header)
				h.Set("Location", "https://other.example.com/next")
				return &http.Response{
					StatusCode: http.StatusFound,
					Status:     "302 Found",
					Header:     h,
					Body:       io.NopCloser(strings.NewReader("go")),
					Request:    r,
				}, nil
			case "/big":
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(strings.Repeat("x", 64))),
					Request:    r,
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Status:     "404 Not Found",
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader("missing")),
					Request:    r,
				}, nil
			}
		}),
	}

	// 1) onInit 抛错必须阻止插件加载
	badInitScript := `
plugin.defineMeta({ id: "bad.init", name: "BadInit", version: "1.0.0" });
plugin.onInit(function() { throw new Error("init boom"); });
`
	if _, err := mgr.LoadScript("bad.init", "inline:badinit", badInitScript); err == nil || !strings.Contains(err.Error(), "init boom") {
		t.Fatalf("expected onInit error to fail LoadScript, got %v", err)
	}

	// 2) 全套 ABI 验证插件（crypto / http.request / time / storage / env / log.debug / onInit / onDestroy / Descriptor）
	bodyB64 := base64.StdEncoding.EncodeToString([]byte("hi-bin"))
	script := fmt.Sprintf(`
plugin.defineMeta({ id: "abi.full", name: "ABI Full", version: "1.2.3" });
plugin.requires({ permissions: ["http", "crypto", "time", "storage", "env", "log"], abiMajor: 1 });

let inited = false;
plugin.onInit(function() {
  inited = true;
  host.log.debug("onInit", "ok", 1);
});

plugin.onDestroy(function() {
  host.storage.set("destroyed", true);
});

plugin.registerParser({
  priority: 500,
  parse(payload) {
    if (!inited) throw new Error("onInit did not run");
    if (payload.input === "throw-err") {
      throw new Error("boom from parser");
    }
    if (!payload.input.startsWith("abi://")) return null;

    // crypto
    const d = host.crypto.digest("sha-256", "abc");
    if (d.algorithm !== "SHA-256" || d.hex.length !== 64) throw new Error("digest mismatch");
    const hm = host.crypto.hmac("", "secret", "msg");
    if (hm.algorithm !== "HmacSHA256" || hm.hex.length !== 64) throw new Error("hmac mismatch");
    const rb = host.crypto.randomBytes(16);
    if (rb.hex.length !== 32 || !rb.base64) throw new Error("randomBytes mismatch");
    const hx = host.crypto.hexEncode("AB");
    if (hx.text !== "4142") throw new Error("hexEncode mismatch: " + JSON.stringify(hx));
    const hxd = host.crypto.hexDecode("4142");
    if (hxd.hex !== "4142" || hxd.text !== "AB") throw new Error("hexDecode mismatch");
    const b64e = host.crypto.base64Encode("abc");
    if (b64e.base64 !== "YWJj" || b64e.text !== "YWJj") throw new Error("base64Encode mismatch");
    const b64d = host.crypto.base64Decode("YWJj");
    if (b64d.text !== "abc" || b64d.base64 !== "YWJj") throw new Error("base64Decode mismatch");

    // time
    const nowObj = host.time.now();
    if (typeof nowObj.millis !== "number" || nowObj.millis <= 0) throw new Error("time.now mismatch");
    const isoObj = host.time.iso(1700000000000);
    if (!isoObj.iso.startsWith("2023-11-14T")) throw new Error("time.iso mismatch: " + isoObj.iso);
    const sl = host.time.sleep(5);
    if (sl.sleptMillis !== 5) throw new Error("time.sleep mismatch");

    // env
    if (host.env.get("platform").value !== %q) throw new Error("env.platform mismatch");
    if (host.env.hostVersion !== "3.5.0") throw new Error("env.hostVersion mismatch");
    if (host.env.has("PATH").allowed !== false) throw new Error("unexpected PATH env access");

    // storage
    host.storage.set("user:token", { tok: "v1" });
    host.storage.set("user/token", { tok: "v2" });
    if (host.storage.get("user:token").tok !== "v1" || host.storage.get("user/token").tok !== "v2") {
      throw new Error("storage key isolation failed");
    }
    const keys = host.storage.keys();
    if (keys.length !== 2) throw new Error("storage keys mismatch: " + JSON.stringify(keys));

    // http.request: base64 response + bodyBase64 + timeoutMillis
    const r1 = host.http.request({
      url: "https://api.example.com/echo",
      method: "POST",
      bodyBase64: %q,
      as: "base64",
      timeoutMillis: 2000,
      maxBytes: 1024
    });
    if (!r1.ok || r1.status !== 201 || r1.statusText !== "Created" || r1.bodyBase64 !== "QUJD" || r1.bytes !== 3) {
      throw new Error("http base64 mismatch: " + JSON.stringify(r1));
    }

    // http.request: followRedirects: false returns 302 directly
    const r2 = host.http.request({
      url: "https://api.example.com/redir",
      as: "none",
      followRedirects: false
    });
    if (r2.ok !== false || r2.status !== 302 || r2.redirects !== 0 || r2.headers.location !== "https://other.example.com/next") {
      throw new Error("http redirect mismatch: " + JSON.stringify(r2));
    }

    // http.request: maxBytes exceeded triggers limit
    let limitHit = false;
    try {
      host.http.request({ url: "https://api.example.com/big", maxBytes: 16 });
    } catch (e) {
      limitHit = e.code === "limit";
    }
    if (!limitHit) throw new Error("expected maxBytes limit error");

    return {
      url: "https://cdn.example.com/video.m4s",
      audioUrl: "https://cdn.example.com/audio.m4s",
      kind: "video",
      fileName: "clip.mp4",
      knownSize: 987654,
      connections: 8,
      stableKey: "abi-clip-1",
      tags: { codec: "hevc" }
    };
  }
});
`, runtime.GOOS, bodyB64)

	lp, err := mgr.LoadScript("abi.full", "inline:abi", script)
	if err != nil {
		t.Fatalf("LoadScript abi.full failed: %v", err)
	}

	// 第二插件检查 storage 跨插件隔离
	otherScript := `
plugin.defineMeta({ id: "abi.other", name: "Other", version: "1.0.0" });
plugin.requires({ permissions: ["storage"], abiMajor: 1 });
plugin.registerParser({
  priority: 100,
  parse(p) {
    if (p.input !== "other://check") return null;
    if (host.storage.get("user:token") !== null) throw new Error("storage leaked across plugins!");
    return { url: "https://example.com/other.bin" };
  }
});
`
	if _, err := mgr.LoadScript("abi.other", "inline:other", otherScript); err != nil {
		t.Fatalf("LoadScript abi.other failed: %v", err)
	}

	items, name, err := mgr.Parse(context.Background(), "abi://test")
	if err != nil {
		t.Fatalf("Parse abi://test failed: %v", err)
	}
	if name != "ABI Full" || len(items) != 1 {
		t.Fatalf("unexpected parse result: name=%q items=%+v", name, items)
	}
	d := items[0]
	if d.Size != 987654 || d.KnownSize != 987654 || d.Connections != 8 || d.StableKey != "abi-clip-1" ||
		d.Tags["codec"] != "hevc" || d.AudioURL != "https://cdn.example.com/audio.m4s" || d.Kind != "video" {
		t.Fatalf("descriptor fields mismatch: %+v", d)
	}
	if lastReqBody != "hi-bin" {
		t.Fatalf("expected bodyBase64 decoded to 'hi-bin', got %q", lastReqBody)
	}
	if logs := lp.SnapshotLogs(); len(logs) == 0 || !strings.Contains(logs[0], "[debug] onInit ok 1") {
		t.Fatalf("expected debug log, got %+v", logs)
	}

	// storage 跨插件隔离校验
	otherItems, _, err := mgr.Parse(context.Background(), "other://check")
	if err != nil || len(otherItems) != 1 {
		t.Fatalf("storage isolation test failed: items=%+v err=%v", otherItems, err)
	}

	// 解析抛出异常时必须透传错误，不再静默吞错
	if _, _, err := mgr.Parse(context.Background(), "throw-err"); err == nil || !strings.Contains(err.Error(), "boom from parser") {
		t.Fatalf("expected Parse to propagate plugin error, got %v", err)
	}

	// Unload 必须调用 plugin.onDestroy
	mgr.Unload("abi.full")
	mgr.storageMu.Lock()
	kv := mgr.loadPluginStorageLocked("abi.full")
	destroyedVal := string(kv["destroyed"])
	mgr.storageMu.Unlock()
	if destroyedVal != "true" {
		t.Fatalf("expected onDestroy to write destroyed=true in storage, got %q", destroyedVal)
	}
}

func TestMoeJSFollowRedirectsAndSSRFProtection(t *testing.T) {
	mgr := NewManager()
	var sawCrossOriginAuth string
	mgr.client = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case "https://api.example.com/start":
				h := make(http.Header)
				h.Set("Location", "https://other.example.com/final")
				return &http.Response{StatusCode: http.StatusFound, Status: "302 Found", Header: h, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			case "https://other.example.com/final":
				sawCrossOriginAuth = r.Header.Get("Authorization")
				return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(strings.NewReader("final-ok")), Request: r}, nil
			case "https://api.example.com/to-local":
				h := make(http.Header)
				h.Set("Location", "http://127.0.0.1:8080/secret")
				return &http.Response{StatusCode: http.StatusFound, Status: "302 Found", Header: h, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			case "https://api.example.com/to-meta":
				h := make(http.Header)
				h.Set("Location", "http://169.254.169.254/latest/meta-data")
				return &http.Response{StatusCode: http.StatusFound, Status: "302 Found", Header: h, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			case "https://api.example.com/to-file":
				h := make(http.Header)
				h.Set("Location", "file:///etc/passwd")
				return &http.Response{StatusCode: http.StatusFound, Status: "302 Found", Header: h, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			default:
				if strings.HasPrefix(r.URL.String(), "https://api.example.com/loop") {
					h := make(http.Header)
					h.Set("Location", r.URL.String()+"x")
					return &http.Response{StatusCode: http.StatusFound, Status: "302 Found", Header: h, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
				}
				return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			}
		}),
	}

	script := `
plugin.defineMeta({ id: "redir.test", name: "RedirTest", version: "1.0.0" });
plugin.requires({ permissions: ["http"], abiMajor: 1 });
plugin.registerParser({
  priority: 100,
  parse(p) {
    if (p.input !== "redir://go") return null;
    const okResp = host.http.request({
      url: "https://api.example.com/start",
      headers: { Authorization: "Bearer secret" },
      followRedirects: true
    });
    if (!okResp.ok || okResp.status !== 200 || okResp.redirects !== 1 || okResp.url !== "https://other.example.com/final" || okResp.body !== "final-ok") {
      throw new Error("followRedirects=true failed: " + JSON.stringify(okResp));
    }
    for (const bad of [
      "https://api.example.com/to-local",
      "https://api.example.com/to-meta",
      "https://api.example.com/to-file",
      "https://api.example.com/loop"
    ]) {
      let blocked = false;
      try {
        host.http.request({ url: bad, followRedirects: true });
      } catch (e) {
        blocked = true;
      }
      if (!blocked) throw new Error("expected redirect block for " + bad);
    }
    return { url: okResp.url, fileName: "ok.txt" };
  }
});
`
	if _, err := mgr.LoadScript("redir.test", "inline:redir", script); err != nil {
		t.Fatalf("LoadScript redir.test failed: %v", err)
	}
	items, _, err := mgr.Parse(context.Background(), "redir://go")
	if err != nil || len(items) != 1 || items[0].URL != "https://other.example.com/final" {
		t.Fatalf("Parse redir://go failed: items=%+v err=%v", items, err)
	}
	if sawCrossOriginAuth != "" {
		t.Fatalf("expected Authorization stripped on cross-origin redirect, got %q", sawCrossOriginAuth)
	}
}

package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestABIV2VersionNegotiationAndV1Compat(t *testing.T) {
	if ABIMajor != 2 || ABIVersion != "2.0.0" {
		t.Fatalf("unexpected ABI version: %d / %s", ABIMajor, ABIVersion)
	}

	mgr := NewManagerMinimal()
	mgr.SetHostVersion("4.0.0")

	// 1) 老脚本不声明 abiMajor，照常加载
	legacyScript := `
plugin.defineMeta({ id: "v1.implicit", name: "LegacyImplicit", version: "1.0.0" });
plugin.registerParser({
  parse(p) { return p.input === "legacy" ? { url: "https://example.com/a.bin" } : null; }
});
`
	if _, err := mgr.LoadScript("v1.implicit", "inline:legacy", legacyScript); err != nil {
		t.Fatalf("implicit v1 plugin should load: %v", err)
	}
	if items, _, err := mgr.Parse(context.Background(), "legacy"); err != nil || len(items) != 1 {
		t.Fatalf("implicit v1 parse failed: items=%+v err=%v", items, err)
	}

	// 2) 显式 abiMajor: 1 兼容加载
	v1Script := `
plugin.defineMeta({ id: "v1.explicit", name: "LegacyV1", version: "1.0.0", apiMajor: 1 });
plugin.requires({ permissions: ["crypto", "time"], abiMajor: 1 });
plugin.registerParser({
  parse(p) { return p.input === "v1" ? { url: "https://example.com/v1.bin" } : null; }
});
`
	if _, err := mgr.LoadScript("v1.explicit", "inline:v1", v1Script); err != nil {
		t.Fatalf("explicit v1 plugin should load: %v", err)
	}

	// 3) 不支持的 abiMajor 明确报 unsupported
	badVerScript := `
let errCode = "";
try {
  plugin.requires({ abiMajor: 3 });
} catch (e) {
  errCode = e.code;
}
if (errCode !== "unsupported") throw new Error("expected unsupported, got " + errCode);
try {
  plugin.negotiate({ minApi: 3, maxApi: 4 });
  throw new Error("should have thrown");
} catch (e) {
  if (e.code !== "unsupported") throw new Error("expected unsupported from negotiate, got " + e.code);
}
`
	if _, err := mgr.LoadScript("v3.bad", "inline:v3", badVerScript); err != nil {
		t.Fatalf("abi version error code test failed: %v", err)
	}

	// 4) host.capabilities() 与 plugin.negotiate() 成功及缺少 requiredCapabilities 报 permission
	capScript := `
const caps = host.capabilities();
if (caps.abiMajor !== 2 || caps.abiVersion !== "2.0.0" || caps.platform !== "windows" || caps.hostVersion !== "4.0.0") {
  throw new Error("unexpected caps: " + JSON.stringify(caps));
}
if (caps.supportedMajors.join(",") !== "1,2") {
  throw new Error("unexpected supportedMajors: " + JSON.stringify(caps.supportedMajors));
}
if (caps.granted.indexOf("http") === -1 || caps.granted.indexOf("storage") !== -1) {
  throw new Error("minimal manager grants mismatch: " + JSON.stringify(caps.granted));
}

const neg = plugin.negotiate({
  minApi: 1,
  maxApi: 2,
  requiredCapabilities: ["http", "crypto"],
  optionalCapabilities: ["strategy", "log"]
});
if (neg.abiMajor !== 2 || neg.missingOptional.join(",") !== "strategy") {
  throw new Error("unexpected negotiate result: " + JSON.stringify(neg));
}

let permErr = "";
try {
  plugin.negotiate({ requiredCapabilities: ["account"] });
} catch (e) {
  permErr = e.code;
}
if (permErr !== "permission") {
  throw new Error("expected permission error from negotiate, got " + permErr);
}
`
	if _, err := mgr.LoadScript("v2.caps", "inline:caps", capScript); err != nil {
		t.Fatalf("capabilities/negotiate test failed: %v", err)
	}
}

func TestABIV2MinimalPermissionsDenied(t *testing.T) {
	mgr := NewManagerMinimal()

	// 1) 未授权的 storage/account/strategy/ui/webview 在 LoadScript 声明时被拒
	for _, perm := range []string{"storage", "account", "strategy", "ui", "webview", "secrets", "fs", "timer", "env"} {
		script := `plugin.requires({ permissions: ["` + perm + `"], abiMajor: 2 });`
		_, err := mgr.LoadScript("deny."+perm, "inline:deny", script)
		if err == nil || !strings.Contains(err.Error(), "permission") {
			t.Fatalf("expected permission error for %q in minimal manager, got %v", perm, err)
		}
	}

	// 2) 运行时直接调用未授权 API 必须抛出 code="permission"
	probeScript := `
plugin.requires({ permissions: ["log"], abiMajor: 2 });
function assertPermErr(label, fn) {
  let code = "";
  try { fn(); } catch (e) { code = e.code || ""; }
  if (code !== "permission") throw new Error(label + " expected permission, got " + code);
}
assertPermErr("storage.get", () => host.storage.get("k"));
assertPermErr("account.list", () => host.account.list());
assertPermErr("strategy", () => plugin.registerStrategyLayer({ evaluate() { return null; } }));
assertPermErr("ui", () => plugin.registerUiPanel({ slot: "s", title: "t", render() { return []; } }));
assertPermErr("webview", () => plugin.registerWebViewScript({ matches: ["https://example.com/*"], script: "1;" }));
`
	if _, err := mgr.LoadScript("probe.deny", "inline:probe", probeScript); err != nil {
		t.Fatalf("runtime permission deny probe failed: %v", err)
	}

	// 3) requested ∩ pluginGranted ∩ managerGrants 交集校验
	mgr.SetGrant("storage", true)
	if _, err := mgr.LoadScriptWithGrants("grant.denied", "inline:gd", `plugin.requires({ permissions: ["storage"], abiMajor: 2 });`, []string{"http"}); err == nil || !strings.Contains(err.Error(), "permission") {
		t.Fatalf("expected LoadScriptWithGrants to block storage when omitted from grantedPerms, got %v", err)
	}
	if _, err := mgr.LoadScriptWithGrants("grant.allowed", "inline:ga", `plugin.requires({ permissions: ["storage"], abiMajor: 2 }); host.storage.set("ok", 1);`, []string{"storage"}); err != nil {
		t.Fatalf("expected LoadScriptWithGrants to allow storage when in both grants: %v", err)
	}
	mgr.SetPluginGrants("grant.allowed", []string{})
	if mgr.isEffectiveGrant(mgr.plugins["grant.allowed"], "storage") {
		t.Fatal("expected SetPluginGrants([]) to revoke storage for grant.allowed")
	}
}

func TestABIV2PostHooksEventsAndFileHandlers(t *testing.T) {
	mgr := NewManagerMinimal()
	script := `
plugin.defineMeta({ id: "hooks.v2", name: "HooksV2", version: "2.0.0" });
plugin.requires({ permissions: ["log"], abiMajor: 2 });
plugin.registerTaskPostHook({
  priority: 300,
  afterFinish(ctx) {
    host.log.info("postHook:" + ctx.fileName + ":" + ctx.success + ":" + ctx.detail);
  }
});
plugin.registerTaskPostHook({
  priority: 100,
  afterFinish() {
    throw new Error("boom postHook");
  }
});
plugin.onEvent(function(ev) {
  host.log.info("event:" + ev.type);
});
plugin.registerFileHandler({
  priority: 200,
  match(p) { return p.filePath.endsWith(".mp4"); },
  handle(p) {
    host.log.info("file:" + p.filePath + ":" + (p.meta && p.meta.size));
  }
});
`
	lp, err := mgr.LoadScript("hooks.v2", "inline:hooks", script)
	if err != nil {
		t.Fatalf("LoadScript hooks.v2 failed: %v", err)
	}
	if lp.PostHooks != 2 || lp.EventHandlers != 1 || lp.FileHandlers != 1 {
		t.Fatalf("unexpected callback counts: post=%d event=%d file=%d", lp.PostHooks, lp.EventHandlers, lp.FileHandlers)
	}

	// 不应 panic 或打断宿主
	mgr.RunPostHooks(Descriptor{URL: "https://example.com/v.mp4", FileName: "v.mp4"}, true, "done")
	mgr.EmitEvent(map[string]any{"type": "task.completed"})
	mgr.RunFileHandlers("D:/downloads/v.mp4", map[string]any{"size": 4096})
	mgr.RunFileHandlers("D:/downloads/a.txt", map[string]any{"size": 10})

	joined := strings.Join(lp.SnapshotLogs(), "\n")
	for _, want := range []string{
		"postHook:v.mp4:true:done",
		"boom postHook",
		"event:task.completed",
		"file:D:/downloads/v.mp4:4096",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing log %q in:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "a.txt") {
		t.Fatalf("fileHandler match() should skip a.txt, got:\n%s", joined)
	}
}

func TestABIV2HTTPHeadersListBatchAndCookieIsolation(t *testing.T) {
	mgr := NewManagerMinimal()
	var hitCount atomic.Int32
	mgr.client = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			hitCount.Add(1)
			h := make(http.Header)
			h.Add("Set-Cookie", "a=1; Path=/")
			h.Add("Set-Cookie", "b=2; Path=/; HttpOnly")
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     h,
				Body:       io.NopCloser(strings.NewReader("resp:" + r.URL.Path)),
				Request:    r,
			}, nil
		}),
	}

	scriptA := `
plugin.requires({ permissions: ["http"], abiMajor: 2 });
plugin.registerParser({
  parse(p) {
    if (p.input !== "http://test") return null;
    const r = host.http.request({ url: "https://api.example.com/one" });
    if (!r.headersList || !Array.isArray(r.headersList["set-cookie"]) || r.headersList["set-cookie"].length !== 2) {
      throw new Error("expected 2 Set-Cookie entries in headersList, got " + JSON.stringify(r.headersList));
    }
    if (r.headers["set-cookie"] !== "a=1; Path=/") {
      throw new Error("expected v1 single headers['set-cookie'] preserved");
    }

    const batch = host.http.batch([
      { url: "https://api.example.com/b1" },
      { url: "https://api.example.com/b2" },
      { url: "http://127.0.0.1:8080/ssrf" }
    ], 8);
    if (batch.length !== 3 || !batch[0].ok || batch[0].data.body !== "resp:/b1" || !batch[1].ok || batch[2].ok) {
      throw new Error("unexpected batch result: " + JSON.stringify(batch));
    }

    let limitHit = false;
    try {
      const tooMany = [];
      for (let i = 0; i < 17; i++) tooMany.push({ url: "https://api.example.com/x" + i });
      host.http.batch(tooMany, 4);
    } catch (e) {
      limitHit = e.code === "limit";
    }
    if (!limitHit) throw new Error("expected batch limit error for 17 requests");

    host.cookie.set(".Example.com", "sid", "pluginA-secret");
    host.cookie.set("example.com", "theme", "dark");
    const c = host.cookie.get("example.com");
    if (c.sid !== "pluginA-secret" || c.theme !== "dark") {
      throw new Error("cookie get mismatch: " + JSON.stringify(c));
    }
    host.cookie.remove("example.com", "theme");
    if (host.cookie.get("example.com").theme !== undefined) {
      throw new Error("cookie remove failed");
    }
    return { url: "https://example.com/ok" };
  }
});
`
	scriptB := `
plugin.requires({ permissions: ["http"], abiMajor: 2 });
plugin.registerParser({
  parse(p) {
    if (p.input !== "cookie://check") return null;
    const c = host.cookie.get("example.com");
    if (Object.keys(c).length !== 0) {
      throw new Error("cookie leaked from pluginA to pluginB: " + JSON.stringify(c));
    }
    host.cookie.set("example.com", "sid", "pluginB");
    host.cookie.clear("example.com");
    if (Object.keys(host.cookie.get("example.com")).length !== 0) {
      throw new Error("cookie clear failed");
    }
    return { url: "https://example.com/isolated" };
  }
});
`
	if _, err := mgr.LoadScript("net.a", "inline:a", scriptA); err != nil {
		t.Fatalf("load net.a: %v", err)
	}
	if _, err := mgr.LoadScript("net.b", "inline:b", scriptB); err != nil {
		t.Fatalf("load net.b: %v", err)
	}
	if items, _, err := mgr.Parse(context.Background(), "http://test"); err != nil || len(items) != 1 {
		t.Fatalf("Parse http://test failed: items=%+v err=%v", items, err)
	}
	if items, _, err := mgr.Parse(context.Background(), "cookie://check"); err != nil || len(items) != 1 {
		t.Fatalf("Parse cookie://check failed: items=%+v err=%v", items, err)
	}
	if hitCount.Load() != 3 {
		t.Fatalf("expected 3 HTTP hits (1 single + 2 valid batch, SSRF blocked), got %d", hitCount.Load())
	}
}

func TestABIV2CryptoAESAndEncoding(t *testing.T) {
	mgr := NewManagerMinimal()
	keyB64 := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")) // 32B AES-256
	gcmIV := base64.StdEncoding.EncodeToString([]byte("123456789012"))                      // 12B
	cbcIV := base64.StdEncoding.EncodeToString([]byte("abcdef0123456789"))                  // 16B
	aadB64 := base64.StdEncoding.EncodeToString([]byte("yunget-aad"))

	script := `
plugin.requires({ permissions: ["crypto"], abiMajor: 2 });

const msg = "你好，云取 ABI v2!";
const b64 = host.crypto.utf8Encode(msg);
if (host.crypto.utf8Decode(b64) !== msg) throw new Error("utf8 roundtrip failed");
if (host.crypto.base64DecodeText(b64) !== msg) throw new Error("base64DecodeText failed");

const encURL = host.crypto.urlEncode("a=1&b=你好");
if (host.crypto.urlDecode(encURL) !== "a=1&b=你好") throw new Error("url encode/decode failed");

// AES-GCM roundtrip with AAD
const gcmEnc = host.crypto.aesGcmEncrypt("` + keyB64 + `", "` + gcmIV + `", b64, "` + aadB64 + `");
const gcmDec = host.crypto.aesGcmDecrypt("` + keyB64 + `", "` + gcmIV + `", gcmEnc.cipherBase64, "` + aadB64 + `");
if (gcmDec.text !== msg || gcmDec.plainBase64 !== b64) throw new Error("aes-gcm roundtrip failed");

// AES-GCM wrong AAD must fail
let gcmFail = false;
try {
  host.crypto.aesGcmDecrypt("` + keyB64 + `", "` + gcmIV + `", gcmEnc.cipherBase64, "");
} catch (e) { gcmFail = true; }
if (!gcmFail) throw new Error("expected aes-gcm auth failure with wrong AAD");

// AES-CBC roundtrip
const cbcEnc = host.crypto.aesCbcEncrypt("` + keyB64 + `", "` + cbcIV + `", b64);
const cbcDec = host.crypto.aesCbcDecrypt("` + keyB64 + `", "` + cbcIV + `", cbcEnc.cipherBase64);
if (cbcDec.text !== msg || cbcDec.plainBase64 !== b64) throw new Error("aes-cbc roundtrip failed");
`
	if _, err := mgr.LoadScript("crypto.v2", "inline:crypto", script); err != nil {
		t.Fatalf("crypto v2 test failed: %v", err)
	}
}

func TestABIV2AccountIsolationAndCloudProvider(t *testing.T) {
	mgr := NewManagerMinimal()
	mgr.SetGrant("account", true)

	scriptA := `
plugin.defineMeta({ id: "cloud.a", name: "CloudA", version: "2.0.0" });
plugin.requires({ permissions: ["account"], abiMajor: 2 });

host.account.saveAccount("u1", { nick: "Alice", active: true }, { token: "secret-alice" });
const active = host.account.getActive();
if (!active || active.id !== "u1" || active.meta.nick !== "Alice") {
  throw new Error("unexpected active account: " + JSON.stringify(active));
}
if (host.account.getSecret("u1", "token") !== "secret-alice") {
  throw new Error("getSecret mismatch");
}
const list = host.account.list();
if (list.length !== 1 || list[0].secretKeys[0] !== "token") {
  throw new Error("unexpected account list: " + JSON.stringify(list));
}

plugin.registerCloudProvider({
  id: "demo-cloud",
  name: "Demo Cloud",
  icon: "cloud",
  matchPatterns: ["https://pan.demo/*"],
  capabilities: ["listDir", "resolveShare", "getDownloadLink"],
  loginSpec: { type: "token" },
  verifyAccount(p) { return { ok: true, user: p.user }; },
  refreshToken(p) { return { token: "new-" + p.old }; },
  listDir(p) { return [{ name: "file.zip", path: p.path + "/file.zip" }]; },
  searchFiles(p) { return [{ name: p.query + ".pdf" }]; },
  resolveShare(p) { return { shareId: "s1", url: p.url }; },
  getDownloadLink(p) { return { url: "https://cdn.demo/" + p.id }; },
  onRefreshDownloadLink(p) { return { url: "https://cdn.demo/refreshed/" + p.id }; },
  cleanupTemp(p) { return { cleaned: true, id: p.id }; }
});
`
	scriptB := `
plugin.requires({ permissions: ["account"], abiMajor: 2 });
if (host.account.list().length !== 0) throw new Error("account list leaked to pluginB");
if (host.account.getActive() !== null) throw new Error("active account leaked to pluginB");
if (host.account.getSecret("u1", "token") !== null) throw new Error("secret leaked to pluginB");
`
	if _, err := mgr.LoadScriptWithGrants("cloud.a", "inline:ca", scriptA, []string{"account"}); err != nil {
		t.Fatalf("load cloud.a failed: %v", err)
	}
	if _, err := mgr.LoadScriptWithGrants("cloud.b", "inline:cb", scriptB, []string{"account"}); err != nil {
		t.Fatalf("load cloud.b failed: %v", err)
	}

	providers := mgr.CloudProviders()
	if len(providers) != 1 || providers[0].ID != "demo-cloud" || providers[0].Name != "Demo Cloud" {
		t.Fatalf("unexpected cloud providers: %+v", providers)
	}

	ctx := context.Background()
	cases := []struct {
		name string
		fn   func() (json.RawMessage, error)
		want string
	}{
		{"verifyAccount", func() (json.RawMessage, error) { return mgr.CloudVerifyAccount(ctx, "demo-cloud", map[string]any{"user": "alice"}) }, `"user":"alice"`},
		{"refreshToken", func() (json.RawMessage, error) { return mgr.CloudRefreshToken(ctx, "demo-cloud", map[string]any{"old": "t1"}) }, `"token":"new-t1"`},
		{"listDir", func() (json.RawMessage, error) { return mgr.CloudListDir(ctx, "demo-cloud", map[string]any{"path": "/root"}) }, `"/root/file.zip"`},
		{"searchFiles", func() (json.RawMessage, error) { return mgr.CloudSearchFiles(ctx, "demo-cloud", map[string]any{"query": "spec"}) }, `"spec.pdf"`},
		{"resolveShare", func() (json.RawMessage, error) { return mgr.CloudResolveShare(ctx, "demo-cloud", map[string]any{"url": "https://pan.demo/s/1"}) }, `"shareId":"s1"`},
		{"getDownloadLink", func() (json.RawMessage, error) { return mgr.CloudGetDownloadLink(ctx, "demo-cloud", map[string]any{"id": "42"}) }, `"https://cdn.demo/42"`},
		{"onRefreshDownloadLink", func() (json.RawMessage, error) { return mgr.CloudOnRefreshDownloadLink(ctx, "demo-cloud", map[string]any{"id": "42"}) }, `"https://cdn.demo/refreshed/42"`},
		{"cleanupTemp", func() (json.RawMessage, error) { return mgr.CloudCleanupTemp(ctx, "demo-cloud", map[string]any{"id": "tmp1"}) }, `"cleaned":true`},
	}
	for _, tc := range cases {
		raw, err := tc.fn()
		if err != nil {
			t.Fatalf("%s failed: %v", tc.name, err)
		}
		if !strings.Contains(string(raw), tc.want) {
			t.Fatalf("%s returned %s, want substring %s", tc.name, string(raw), tc.want)
		}
	}
}

func TestABIV2StrategyWebViewAndUiPanel(t *testing.T) {
	mgr := NewManagerMinimal()
	mgr.SetGrant("strategy", true)
	mgr.SetGrant("webview", true)
	mgr.SetGrant("ui", true)

	script := `
plugin.defineMeta({ id: "ext.v2", name: "ExtV2", version: "2.0.0" });
plugin.requires({ permissions: ["strategy", "webview", "ui"], abiMajor: 2 });

plugin.registerResolverLayer({
  domains: ["*.example.com"],
  resolve(ctx) {
    return { rewriteUrl: "https://cdn.example.com/fast.bin", tags: { lane: "fast" } };
  }
});
plugin.registerRequestLayer({
  domains: ["*.example.com"],
  prepare(ctx) {
    return { headers: { "X-Strategy": "v2" } };
  }
});
plugin.registerStrategyLayer({
  domains: ["*.example.com"],
  evaluate(ctx) {
    return { maxConnections: 16, minChunkBytes: 524288, retryBackoffMs: 500, adaptive: true };
  }
});
plugin.registerPostProcessLayer({
  process(ctx) {
    return { postActions: ["verify-sha256"] };
  }
});

plugin.registerWebViewScript({
  id: "wv-main",
  matches: ["https://*.example.com/share/*"],
  runAt: "document_end",
  script: "window.__yunget = true;",
  onBridgeMessage(msg) {
    return { echoed: msg.ping };
  }
});

plugin.registerUiPanel({
  id: "panel-1",
  slot: "resolve.sidebar",
  title: "扩展面板",
  render(state) {
    return [
      { type: "text", text: "Hello " + (state.user || "guest") },
      { type: "button", id: "btn-go", label: "开始" }
    ];
  },
  onAction(ev) {
    return { handled: true, action: ev.action };
  }
});
`
	if _, err := mgr.LoadScriptWithGrants("ext.v2", "inline:ext", script, []string{"strategy", "webview", "ui"}); err != nil {
		t.Fatalf("load ext.v2 failed: %v", err)
	}

	// Strategy 4 layers
	dRes, err := mgr.EvalStrategy("dl.example.com", "resolver", map[string]any{"url": "https://dl.example.com/f"})
	if err != nil || dRes.RewriteURL != "https://cdn.example.com/fast.bin" || dRes.Tags["lane"] != "fast" {
		t.Fatalf("unexpected resolver directive: %+v err=%v", dRes, err)
	}
	dReq, err := mgr.EvalStrategy("dl.example.com", "request", nil)
	if err != nil || dReq.Headers["X-Strategy"] != "v2" {
		t.Fatalf("unexpected request directive: %+v err=%v", dReq, err)
	}
	dStr, err := mgr.EvalStrategy("dl.example.com", "strategy", nil)
	if err != nil || dStr.MaxConnections != 16 || dStr.MinChunkBytes != 524288 || dStr.RetryBackoffMs != 500 || dStr.Adaptive == nil || !*dStr.Adaptive {
		t.Fatalf("unexpected strategy directive: %+v err=%v", dStr, err)
	}
	dPost, err := mgr.EvalStrategy("other.org", "postProcess", nil)
	if err != nil || len(dPost.PostActions) != 1 || dPost.PostActions[0] != "verify-sha256" {
		t.Fatalf("unexpected postProcess directive: %+v err=%v", dPost, err)
	}
	// 非匹配域名不触发策略
	dMiss, _ := mgr.EvalStrategy("other.org", "strategy", nil)
	if dMiss.MaxConnections != 0 {
		t.Fatalf("expected non-matching domain strategy to be empty, got %+v", dMiss)
	}

	// WebViewScript matching & bridge
	matched := mgr.WebViewScriptsForURL("https://pan.example.com/share/abc123")
	if len(matched) != 1 || matched[0].ID != "wv-main" || matched[0].RunAt != "document_end" || !matched[0].HasBridge {
		t.Fatalf("unexpected webViewScripts match: %+v", matched)
	}
	if miss := mgr.WebViewScriptsForURL("https://evil.org/share/abc"); len(miss) != 0 {
		t.Fatalf("expected no match for evil.org, got %+v", miss)
	}
	bridgeResp, err := mgr.DispatchWebViewBridge(context.Background(), "ext.v2", "wv-main", map[string]any{"ping": "pong"})
	if err != nil || !strings.Contains(string(bridgeResp), `"echoed":"pong"`) {
		t.Fatalf("bridge dispatch failed: %s err=%v", string(bridgeResp), err)
	}

	// UiPanel YunUI RenderIR array & action
	panels := mgr.UiPanels("resolve.sidebar")
	if len(panels) != 1 || panels[0].Title != "扩展面板" || !panels[0].HasAction {
		t.Fatalf("unexpected ui panels: %+v", panels)
	}
	ir, err := mgr.RenderUiPanel(context.Background(), "ext.v2", "panel-1", map[string]any{"user": "YunGet"})
	if err != nil || !strings.HasPrefix(string(ir), "[") || !strings.Contains(string(ir), `"Hello YunGet"`) {
		t.Fatalf("unexpected RenderIR: %s err=%v", string(ir), err)
	}
	actResp, err := mgr.DispatchUiAction(context.Background(), "ext.v2", "panel-1", map[string]any{"action": "btn-go"})
	if err != nil || !strings.Contains(string(actResp), `"handled":true`) {
		t.Fatalf("ui action dispatch failed: %s err=%v", string(actResp), err)
	}
}

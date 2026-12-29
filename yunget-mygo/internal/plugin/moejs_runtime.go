package plugin

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/MoeForge/moejs"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

// Pure-Go JS 插件沙箱：基于 github.com/MoeForge/moejs 完整兼容云取现有 3 原语 ABI
// （__turbodlCall / __turbodlRegister / __turbodlLog），零 QuickJS、零 JNI、零 JVM。

const (
	ABIMajor          = 2
	ABIVersion        = "2.0.0"
	DefaultMemoryCap  = 32 << 20 // 32 MiB
	EvalTimeout       = 5 * time.Second
	InvocationTimeout = 20 * time.Second
)

type Meta struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	APIMajor int    `json:"apiMajor"`
}

type Descriptor struct {
	URL         string            `json:"url"`
	FileName    string            `json:"fileName,omitempty"`
	Title       string            `json:"title,omitempty"`
	Kind        string            `json:"kind,omitempty"`
	Platform    string            `json:"platform,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Size        int64             `json:"size,omitempty"`
	KnownSize   int64             `json:"knownSize,omitempty"`
	Connections int               `json:"connections,omitempty"`
	StableKey   string            `json:"stableKey,omitempty"`
	Tags        map[string]string `json:"tags,omitempty"`
	Quality     string            `json:"quality,omitempty"`
	AudioURL    string            `json:"audioUrl,omitempty"`
	Destination string            `json:"destination,omitempty"`
}

func (d Descriptor) EffectiveSize() int64 {
	if d.Size > 0 {
		return d.Size
	}
	if d.KnownSize > 0 {
		return d.KnownSize
	}
	return 0
}

type LoadedPlugin struct {
	ID             string
	Meta           Meta
	SourceURI      string
	Permissions    []string
	Parsers        int
	PreHooks       int
	PostHooks      int
	EventHandlers  int
	FileHandlers   int
	CloudProviders int
	StrategyHooks  int
	WebViewScripts int
	UiPanels       int
	Logs           []string
	Error          string
	mu             sync.Mutex
	logMu          sync.Mutex
	permMu         sync.RWMutex
	declared       map[string]bool
	grantMask      map[string]bool
	rt             *moejs.Runtime
	dispatch       moejs.Value
	destroyFn      moejs.Value
	hasDestroy     bool
	parserCBs      []registeredCB
	preHookCBs     []registeredCB
	postHookCBs    []registeredCB
	eventCBs       []registeredCB
	fileHandlerCBs []registeredCB
	cloudProviders []cloudProviderEntry
	strategyHooks  []strategyHookEntry
	webViewScripts []webViewScriptEntry
	uiPanels       []uiPanelEntry
}

func (lp *LoadedPlugin) setDeclaredPermissions(perms []string) {
	cp := make([]string, 0, len(perms))
	m := make(map[string]bool, len(perms))
	for _, p := range perms {
		p = strings.TrimSpace(p)
		if p == "" || m[p] {
			continue
		}
		m[p] = true
		cp = append(cp, p)
	}
	lp.permMu.Lock()
	lp.declared = m
	lp.Permissions = cp
	lp.permMu.Unlock()
}

func (lp *LoadedPlugin) hasDeclaredPermission(perm string) bool {
	lp.permMu.RLock()
	defer lp.permMu.RUnlock()
	return lp.declared[perm]
}

// SnapshotLogs 线程安全地读取当前插件日志快照。
func (lp *LoadedPlugin) SnapshotLogs() []string {
	lp.logMu.Lock()
	defer lp.logMu.Unlock()
	out := make([]string, len(lp.Logs))
	copy(out, lp.Logs)
	return out
}

type registeredCB struct {
	id       int
	priority int
}

type Manager struct {
	mu           sync.Mutex
	plugins      map[string]*LoadedPlugin
	client       *http.Client
	grants       map[string]bool
	pluginGrants map[string]map[string]bool
	storageMu    sync.Mutex
	storageDir   string
	memStorage   map[string]map[string][]byte
	cookieMu     sync.Mutex
	cookieJars   map[string]map[string]map[string]string
	accountMu    sync.Mutex
	accountVault AccountVault
	hostVersion  string
}

func NewManager() *Manager {
	return &Manager{
		plugins: make(map[string]*LoadedPlugin),
		client:  newSafeHTTPClient(nil),
		// 保持 ABI v1 默认授权以兼容现有调用与单测；ABI v2 新增敏感权限（timer/secrets/account/fs/webview/ui/strategy）默认关闭。
		// 严格最小权限场景请使用 NewManagerMinimal() + SetPluginGrants / LoadScriptWithGrants。
		grants: map[string]bool{
			"http":    true,
			"network": true,
			"crypto":  true,
			"log":     true,
			"time":    true,
			"storage": true,
			"env":     true,
		},
		pluginGrants: make(map[string]map[string]bool),
		memStorage:   make(map[string]map[string][]byte),
		cookieJars:   make(map[string]map[string]map[string]string),
		accountVault: newMemoryAccountVault(),
		hostVersion:  version.Current,
	}
}

func (m *Manager) SetStorageDir(dir string) {
	m.storageMu.Lock()
	m.storageDir = strings.TrimSpace(dir)
	m.storageMu.Unlock()
}

func (m *Manager) SetHostVersion(ver string) {
	m.mu.Lock()
	if strings.TrimSpace(ver) != "" {
		m.hostVersion = strings.TrimSpace(ver)
	}
	m.mu.Unlock()
}

func (m *Manager) SetGrant(perm string, allowed bool) {
	m.mu.Lock()
	m.grants[perm] = allowed
	m.mu.Unlock()
}

// abiShimJS 在 moejs 沙箱内暴露与云取 docs/PLUGIN-API.md 完全一致的 plugin / host 全局对象。
const abiShimJS = `
const __cbs = new Map();
let __nextCb = 1;
const __meta = { id: __pluginId, name: __pluginId, version: "0.0.0", apiMajor: 2 };
const __reqs = { permissions: [], abiMajor: 2 };
let __initFn = null;
let __destroyFn = null;
let __initSet = false;
let __destroySet = false;

function __unwrap(raw, hostPath) {
  const env = JSON.parse(raw);
  if (env && env.ok) return env.data;
  const err = new Error((env && env.error && env.error.message) || "host error");
  err.code = (env && env.error && env.error.code) || "internal";
  err.hostPath = hostPath;
  throw err;
}

function __bytesToBase64(u8) {
  const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  let out = "";
  for (let i = 0; i < u8.length; i += 3) {
    const a = u8[i];
    const b = i + 1 < u8.length ? u8[i + 1] : 0;
    const c = i + 2 < u8.length ? u8[i + 2] : 0;
    const trip = (a << 16) | (b << 8) | c;
    out += chars[(trip >> 18) & 63];
    out += chars[(trip >> 12) & 63];
    out += i + 1 < u8.length ? chars[(trip >> 6) & 63] : "=";
    out += i + 2 < u8.length ? chars[trip & 63] : "=";
  }
  return out;
}

function __encodeInput(val) {
  if (typeof val === "string") return { input: val };
  if (val instanceof ArrayBuffer) return { inputBase64: __bytesToBase64(new Uint8Array(val)) };
  if (typeof ArrayBuffer !== "undefined" && ArrayBuffer.isView(val)) {
    return { inputBase64: __bytesToBase64(new Uint8Array(val.buffer, val.byteOffset, val.byteLength)) };
  }
  return { input: val === undefined || val === null ? "" : String(val) };
}

function __formatLogArgs(args) {
  const parts = [];
  for (let i = 0; i < args.length; i++) {
    const v = args[i];
    if (typeof v === "string") {
      parts.push(v);
    } else {
      try {
        parts.push(JSON.stringify(v));
      } catch (_) {
        parts.push(String(v));
      }
    }
  }
  let s = parts.join(" ");
  if (s.length > 8192) s = s.slice(0, 8192);
  return s;
}

globalThis.__yungetDispatch = function(cbId, payloadJson) {
  const fn = __cbs.get(cbId);
  if (typeof fn !== "function") return "null";
  const arg = payloadJson ? JSON.parse(payloadJson) : null;
  const res = fn(arg);
  if (res === undefined || res === null) return "null";
  return JSON.stringify(res);
};

globalThis.__yungetMeta = function() {
  return JSON.stringify({ meta: __meta, reqs: __reqs, hasInit: typeof __initFn === "function", hasDestroy: typeof __destroyFn === "function" });
};

globalThis.__yungetInit = function() {
  if (typeof __initFn === "function") __initFn();
};

globalThis.__yungetDestroy = function() {
  if (typeof __destroyFn === "function") __destroyFn();
};

globalThis.plugin = {
  id: __pluginId,
  sourceUri: __sourceUri,
  manifest: { pluginId: __pluginId },
  apiMajor: 2,
  defineMeta(m) {
    if (!m || typeof m !== "object") throw new TypeError("defineMeta expects an object");
    if (m.id) __meta.id = String(m.id);
    if (m.name) __meta.name = String(m.name);
    if (m.version) __meta.version = String(m.version);
    if (typeof m.apiMajor === "number") {
      __meta.apiMajor = m.apiMajor;
      this.requires({ abiMajor: m.apiMajor });
    }
    return this;
  },
  requires(spec) {
    if (!spec || typeof spec !== "object") return __reqs;
    if (typeof spec.abiMajor === "number") {
      __reqs.abiMajor = spec.abiMajor;
      if (spec.abiMajor !== 1 && spec.abiMajor !== 2) {
        const e = new Error("unsupported abiMajor " + spec.abiMajor + ", expected 1 or 2");
        e.code = "unsupported";
        throw e;
      }
    }
    if (spec.permissions) {
      const list = Array.isArray(spec.permissions)
        ? spec.permissions
        : String(spec.permissions).split(/[,\s]+/).filter(Boolean);
      for (const p of list) {
        if (!__reqs.permissions.includes(p)) __reqs.permissions.push(p);
      }
      if (typeof __turbodlPerms === "function") {
        __turbodlPerms(JSON.stringify(__reqs.permissions));
      }
    }
    return __reqs;
  },
  negotiate(spec) {
    spec = spec && typeof spec === "object" ? spec : {};
    const caps = __unwrap(__turbodlCall("host.capabilities", "{}"), "host.capabilities");
    const minApi = typeof spec.minApi === "number" ? spec.minApi : 1;
    const maxApi = typeof spec.maxApi === "number" ? spec.maxApi : caps.abiMajor;
    if (!isFinite(minApi) || !isFinite(maxApi) || minApi > maxApi || minApi > caps.abiMajor || maxApi < 1) {
      const e = new Error("unsupported abi version range [" + minApi + ", " + maxApi + "]");
      e.code = "unsupported";
      throw e;
    }
    const available = Array.isArray(caps.available) ? caps.available : [];
    const granted = Array.isArray(caps.granted) ? caps.granted : [];
    const reqCaps = Array.isArray(spec.requiredCapabilities) ? spec.requiredCapabilities : [];
    const optCaps = Array.isArray(spec.optionalCapabilities) ? spec.optionalCapabilities : [];
    for (let i = 0; i < reqCaps.length; i++) {
      const c = String(reqCaps[i]);
      if (available.indexOf(c) === -1 && c !== "network") {
        const e = new Error("unsupported capability: " + c);
        e.code = "unsupported";
        throw e;
      }
      if (granted.indexOf(c) === -1) {
        const e = new Error("permission denied for required capability: " + c);
        e.code = "permission";
        throw e;
      }
    }
    const missingOptional = [];
    for (let i = 0; i < optCaps.length; i++) {
      const c = String(optCaps[i]);
      if (granted.indexOf(c) === -1) missingOptional.push(c);
    }
    const negotiatedMajor = maxApi < 2 ? 1 : caps.abiMajor;
    __reqs.abiMajor = negotiatedMajor;
    return {
      abiMajor: negotiatedMajor,
      granted: granted.slice(),
      missingOptional: missingOptional
    };
  },
  registerParser(impl) {
    if (!impl || typeof impl.parse !== "function") {
      throw new TypeError("registerParser expects an object with a parse() method");
    }
    const id = __nextCb++;
    const prio = typeof impl.priority === "number" ? impl.priority : 200;
    __cbs.set(id, (p) => impl.parse(p));
    return __unwrap(__turbodlRegister("parser", id, JSON.stringify({ priority: prio })), "plugin.registerParser");
  },
  registerTaskPreHook(impl) {
    if (!impl || typeof impl.beforeSubmit !== "function") {
      throw new TypeError("registerTaskPreHook expects an object with beforeSubmit()");
    }
    const id = __nextCb++;
    const prio = typeof impl.priority === "number" ? impl.priority : 200;
    __cbs.set(id, (p) => impl.beforeSubmit(p));
    return __unwrap(__turbodlRegister("preHook", id, JSON.stringify({ priority: prio })), "plugin.registerTaskPreHook");
  },
  registerTaskPostHook(impl) {
    if (!impl || typeof impl.afterFinish !== "function") {
      throw new TypeError("registerTaskPostHook expects an object with afterFinish()");
    }
    const id = __nextCb++;
    const prio = typeof impl.priority === "number" ? impl.priority : 200;
    __cbs.set(id, (p) => impl.afterFinish(p));
    return __unwrap(__turbodlRegister("postHook", id, JSON.stringify({ priority: prio })), "plugin.registerTaskPostHook");
  },
  registerFileHandler(impl) {
    if (!impl || typeof impl.handle !== "function") {
      throw new TypeError("registerFileHandler expects an object with handle()");
    }
    const id = __nextCb++;
    const prio = typeof impl.priority === "number" ? impl.priority : 200;
    __cbs.set(id, (p) => {
      if (typeof impl.match === "function" && !impl.match(p)) return null;
      return impl.handle(p);
    });
    return __unwrap(__turbodlRegister("fileHandler", id, JSON.stringify({ priority: prio })), "plugin.registerFileHandler");
  },
  registerCloudProvider(spec) {
    if (!spec || typeof spec !== "object" || !spec.id || !spec.name) {
      throw new TypeError("registerCloudProvider expects an object with id and name");
    }
    const cbNames = [
      "verifyAccount", "refreshToken", "listDir", "searchFiles",
      "resolveShare", "getDownloadLink", "getDownloadUrl", "onRefreshDownloadLink", "cleanupTemp",
      "fetchQuota", "createFolder", "renameItem", "moveItems", "deleteItems", "saveShare",
      "startQrLogin", "pollQrLogin", "sendSmsCode", "verifySmsLogin"
    ];
    const callbacks = {};
    for (let i = 0; i < cbNames.length; i++) {
      const k = cbNames[i];
      if (typeof spec[k] === "function") {
        const cid = __nextCb++;
        const fn = spec[k];
        __cbs.set(cid, (p) => fn.call(spec, p));
        callbacks[k] = cid;
      }
    }
    if (!callbacks.getDownloadLink && callbacks.getDownloadUrl) {
      callbacks.getDownloadLink = callbacks.getDownloadUrl;
    }
    if (!callbacks.getDownloadUrl && callbacks.getDownloadLink) {
      callbacks.getDownloadUrl = callbacks.getDownloadLink;
    }
    return __unwrap(__turbodlRegister("cloudProvider", 0, JSON.stringify({
      id: String(spec.id),
      name: String(spec.name),
      icon: spec.icon ? String(spec.icon) : "",
      matchPatterns: Array.isArray(spec.matchPatterns) ? spec.matchPatterns : [],
      capabilities: Array.isArray(spec.capabilities) ? spec.capabilities : [],
      loginSpec: spec.loginSpec === undefined ? null : spec.loginSpec,
      priority: typeof spec.priority === "number" ? spec.priority : 200,
      callbacks: callbacks
    })), "plugin.registerCloudProvider");
  },
  registerResolverLayer(impl) {
    return __registerStrategyHook("resolverLayer", impl, ["resolve", "resolveBatch", "refreshUrl", "evaluate", "fn"]);
  },
  registerRequestLayer(impl) {
    return __registerStrategyHook("requestLayer", impl, ["beforeRequest", "prepare", "evaluate", "fn"]);
  },
  registerStrategyLayer(impl) {
    return __registerStrategyHook("strategyLayer", impl, ["evaluate", "decide", "onInit", "onHttpError", "onSlowTail", "fn"]);
  },
  registerPostProcessLayer(impl) {
    return __registerStrategyHook("postProcessLayer", impl, ["afterDownload", "process", "evaluate", "fn"]);
  },
  registerWebViewScript(spec) {
    if (!spec || typeof spec !== "object") {
      throw new TypeError("registerWebViewScript expects an object");
    }
    let bridgeCbId = 0;
    if (typeof spec.onBridgeMessage === "function") {
      bridgeCbId = __nextCb++;
      const fn = spec.onBridgeMessage;
      __cbs.set(bridgeCbId, (p) => fn.call(spec, p));
    }
    return __unwrap(__turbodlRegister("webViewScript", 0, JSON.stringify({
      id: spec.id ? String(spec.id) : "",
      matches: Array.isArray(spec.matches) ? spec.matches : [],
      runAt: spec.runAt ? String(spec.runAt) : "document_idle",
      script: spec.script ? String(spec.script) : "",
      priority: typeof spec.priority === "number" ? spec.priority : 200,
      bridgeCbId: bridgeCbId
    })), "plugin.registerWebViewScript");
  },
  registerUiPanel(spec) {
    if (!spec || typeof spec !== "object" || typeof spec.render !== "function") {
      throw new TypeError("registerUiPanel expects an object with render()");
    }
    const renderId = __nextCb++;
    __cbs.set(renderId, (p) => spec.render(p));
    let actionCbId = 0;
    if (typeof spec.onAction === "function") {
      actionCbId = __nextCb++;
      const fn = spec.onAction;
      __cbs.set(actionCbId, (p) => fn.call(spec, p));
    }
    return __unwrap(__turbodlRegister("uiPanel", renderId, JSON.stringify({
      id: spec.id ? String(spec.id) : "",
      slot: spec.slot ? String(spec.slot) : "",
      title: spec.title ? String(spec.title) : "",
      priority: typeof spec.priority === "number" ? spec.priority : 200,
      actionCbId: actionCbId
    })), "plugin.registerUiPanel");
  },
  onEvent(fn) {
    if (typeof fn !== "function") throw new TypeError("onEvent expects a function");
    const id = __nextCb++;
    __cbs.set(id, fn);
    return __unwrap(__turbodlRegister("event", id, JSON.stringify({ priority: 0 })), "plugin.onEvent");
  },
  onInit(fn) {
    if (typeof fn !== "function") throw new TypeError("onInit expects a function");
    if (__initSet) throw new Error("onInit can only be registered once");
    __initSet = true;
    __initFn = fn;
  },
  onDestroy(fn) {
    if (typeof fn !== "function") throw new TypeError("onDestroy expects a function");
    if (__destroySet) throw new Error("onDestroy can only be registered once");
    __destroySet = true;
    __destroyFn = fn;
  }
};

function __registerStrategyHook(kind, impl, methodNames) {
  let fn = null;
  let prio = 200;
  let domains = [];
  if (typeof impl === "function") {
    fn = impl;
  } else if (impl && typeof impl === "object") {
    prio = typeof impl.priority === "number" ? impl.priority : 200;
    if (Array.isArray(impl.matchDomains)) domains = impl.matchDomains;
    else if (Array.isArray(impl.domains)) domains = impl.domains;
    let defaultFn = null;
    for (let i = 0; i < methodNames.length; i++) {
      if (typeof impl[methodNames[i]] === "function") {
        const m = impl[methodNames[i]];
        defaultFn = (p) => m.call(impl, p);
        break;
      }
    }
    if (defaultFn) {
      fn = (p) => {
        if (p && typeof p === "object" && typeof p.op === "string") {
          if (typeof impl[p.op] === "function") return impl[p.op](p);
          if (p.op === "resolveBatch") return null;
        }
        return defaultFn(p);
      };
    }
  }
  if (typeof fn !== "function") {
    throw new TypeError(kind + " expects a function or handler object");
  }
  const id = __nextCb++;
  __cbs.set(id, fn);
  return __unwrap(__turbodlRegister(kind, id, JSON.stringify({ priority: prio, domains: domains })), "plugin." + kind);
}

globalThis.host = {
  capabilities() {
    return __unwrap(__turbodlCall("host.capabilities", "{}"), "host.capabilities");
  },
  http: {
    request(req) { return __unwrap(__turbodlCall("http.request", JSON.stringify(req || {})), "host.http.request"); },
    get(url, optsOrHeaders) {
      let req = { method: "GET", url };
      if (optsOrHeaders && typeof optsOrHeaders === "object" && !Array.isArray(optsOrHeaders)) {
        if ("headers" in optsOrHeaders || "timeoutMs" in optsOrHeaders || "followRedirects" in optsOrHeaders || "maxBodyBytes" in optsOrHeaders || "responseType" in optsOrHeaders || "body" in optsOrHeaders) {
          req = Object.assign({ method: "GET", url }, optsOrHeaders);
        } else {
          req.headers = optsOrHeaders;
        }
      }
      return __unwrap(__turbodlCall("http.request", JSON.stringify(req)), "host.http.get");
    },
    post(url, bodyOrOpts, maybeOpts) {
      let req = { method: "POST", url };
      if (maybeOpts !== undefined) {
        if (maybeOpts && typeof maybeOpts === "object") Object.assign(req, maybeOpts);
        if (typeof bodyOrOpts === "string") req.body = bodyOrOpts;
        else if (bodyOrOpts != null) req.body = JSON.stringify(bodyOrOpts);
      } else if (bodyOrOpts && typeof bodyOrOpts === "object" && !Array.isArray(bodyOrOpts) && ("headers" in bodyOrOpts || "body" in bodyOrOpts || "timeoutMs" in bodyOrOpts || "followRedirects" in bodyOrOpts)) {
        Object.assign(req, bodyOrOpts);
      } else if (typeof bodyOrOpts === "string") {
        req.body = bodyOrOpts;
      } else if (bodyOrOpts != null) {
        req.body = JSON.stringify(bodyOrOpts);
      }
      req.method = "POST";
      req.url = url;
      return __unwrap(__turbodlCall("http.request", JSON.stringify(req)), "host.http.post");
    },
    batch(requests, maxConcurrency) {
      const payload = { requests: Array.isArray(requests) ? requests : [] };
      if (typeof maxConcurrency === "number") payload.maxConcurrency = maxConcurrency;
      return __unwrap(__turbodlCall("http.batch", JSON.stringify(payload)), "host.http.batch");
    },
  },
  cookie: {
    get(domain) { return __unwrap(__turbodlCall("cookie.get", JSON.stringify({ domain: domain == null ? "" : String(domain) })), "host.cookie.get"); },
    set(domain, name, value) { return __unwrap(__turbodlCall("cookie.set", JSON.stringify({ domain: domain == null ? "" : String(domain), name: name == null ? "" : String(name), value: value == null ? "" : String(value) })), "host.cookie.set"); },
    remove(domain, name) { return __unwrap(__turbodlCall("cookie.remove", JSON.stringify({ domain: domain == null ? "" : String(domain), name: name == null ? "" : String(name) })), "host.cookie.remove"); },
    clear(domain) { return __unwrap(__turbodlCall("cookie.clear", JSON.stringify(domain == null ? {} : { domain: String(domain) })), "host.cookie.clear"); },
  },
  crypto: {
    md5(s) { return __unwrap(__turbodlCall("crypto.md5", JSON.stringify(__encodeInput(s))), "host.crypto.md5"); },
    sha256(s) { return __unwrap(__turbodlCall("crypto.sha256", JSON.stringify(__encodeInput(s))), "host.crypto.sha256"); },
    hmacSha256(key, s) {
      const kp = __encodeInput(key);
      const dp = __encodeInput(s);
      return __unwrap(__turbodlCall("crypto.hmacSha256", JSON.stringify({ key: kp.input || "", keyBase64: kp.inputBase64 || "", input: dp.input || "", inputBase64: dp.inputBase64 || "" })), "host.crypto.hmacSha256");
    },
    digest(algo, data) {
      const dp = __encodeInput(data);
      return __unwrap(__turbodlCall("crypto.digest", JSON.stringify({ algorithm: algo == null ? "" : String(algo), input: dp.input, inputBase64: dp.inputBase64 })), "host.crypto.digest");
    },
    hmac(algo, key, data) {
      const kp = __encodeInput(key);
      const dp = __encodeInput(data);
      return __unwrap(__turbodlCall("crypto.hmac", JSON.stringify({ algorithm: algo == null ? "" : String(algo), key: kp.input, keyBase64: kp.inputBase64, input: dp.input, inputBase64: dp.inputBase64 })), "host.crypto.hmac");
    },
    randomBytes(length) {
      return __unwrap(__turbodlCall("crypto.randomBytes", JSON.stringify({ length })), "host.crypto.randomBytes");
    },
    hexEncode(data) {
      return __unwrap(__turbodlCall("crypto.hexEncode", JSON.stringify(__encodeInput(data))), "host.crypto.hexEncode");
    },
    hexDecode(text) {
      return __unwrap(__turbodlCall("crypto.hexDecode", JSON.stringify({ input: text == null ? "" : String(text) })), "host.crypto.hexDecode");
    },
    base64Encode(data) {
      return __unwrap(__turbodlCall("crypto.base64Encode", JSON.stringify(__encodeInput(data))), "host.crypto.base64Encode");
    },
    base64Decode(text) {
      return __unwrap(__turbodlCall("crypto.base64Decode", JSON.stringify({ input: text == null ? "" : String(text) })), "host.crypto.base64Decode");
    },
    base64DecodeText(text) {
      return __unwrap(__turbodlCall("crypto.base64DecodeText", JSON.stringify({ input: text == null ? "" : String(text) })), "host.crypto.base64DecodeText");
    },
    utf8Encode(text) {
      return __unwrap(__turbodlCall("crypto.utf8Encode", JSON.stringify({ input: text == null ? "" : String(text) })), "host.crypto.utf8Encode");
    },
    utf8Decode(b64) {
      return __unwrap(__turbodlCall("crypto.utf8Decode", JSON.stringify({ input: b64 == null ? "" : String(b64) })), "host.crypto.utf8Decode");
    },
    urlEncode(text) {
      return __unwrap(__turbodlCall("crypto.urlEncode", JSON.stringify({ input: text == null ? "" : String(text) })), "host.crypto.urlEncode");
    },
    urlDecode(text) {
      return __unwrap(__turbodlCall("crypto.urlDecode", JSON.stringify({ input: text == null ? "" : String(text) })), "host.crypto.urlDecode");
    },
    aesGcmEncrypt(keyB64, ivB64, plainB64, aadB64) {
      return __unwrap(__turbodlCall("crypto.aesGcmEncrypt", JSON.stringify({
        keyB64: keyB64 == null ? "" : String(keyB64),
        ivB64: ivB64 == null ? "" : String(ivB64),
        plainB64: plainB64 == null ? "" : String(plainB64),
        aadB64: aadB64 == null ? "" : String(aadB64)
      })), "host.crypto.aesGcmEncrypt");
    },
    aesGcmDecrypt(keyB64, ivB64, cipherB64, aadB64) {
      return __unwrap(__turbodlCall("crypto.aesGcmDecrypt", JSON.stringify({
        keyB64: keyB64 == null ? "" : String(keyB64),
        ivB64: ivB64 == null ? "" : String(ivB64),
        cipherB64: cipherB64 == null ? "" : String(cipherB64),
        aadB64: aadB64 == null ? "" : String(aadB64)
      })), "host.crypto.aesGcmDecrypt");
    },
    aesCbcEncrypt(keyB64, ivB64, plainB64) {
      return __unwrap(__turbodlCall("crypto.aesCbcEncrypt", JSON.stringify({
        keyB64: keyB64 == null ? "" : String(keyB64),
        ivB64: ivB64 == null ? "" : String(ivB64),
        plainB64: plainB64 == null ? "" : String(plainB64)
      })), "host.crypto.aesCbcEncrypt");
    },
    aesCbcDecrypt(keyB64, ivB64, cipherB64) {
      return __unwrap(__turbodlCall("crypto.aesCbcDecrypt", JSON.stringify({
        keyB64: keyB64 == null ? "" : String(keyB64),
        ivB64: ivB64 == null ? "" : String(ivB64),
        cipherB64: cipherB64 == null ? "" : String(cipherB64)
      })), "host.crypto.aesCbcDecrypt");
    },
  },
  account: {
    list() { return __unwrap(__turbodlCall("account.list", "{}"), "host.account.list"); },
    getActive() { return __unwrap(__turbodlCall("account.getActive", "{}"), "host.account.getActive"); },
    getSecret(accountId, key) {
      return __unwrap(__turbodlCall("account.getSecret", JSON.stringify({
        accountId: accountId == null ? "" : String(accountId),
        key: key == null ? "" : String(key)
      })), "host.account.getSecret");
    },
    saveAccount(accountId, meta, secrets, setActive) {
      const m = meta && typeof meta === "object" ? Object.assign({}, meta) : {};
      if (typeof setActive === "boolean") m.active = setActive;
      return __unwrap(__turbodlCall("account.saveAccount", JSON.stringify({
        accountId: accountId == null ? "" : String(accountId),
        meta: m,
        secrets: secrets && typeof secrets === "object" ? secrets : {},
        setActive: typeof setActive === "boolean" ? setActive : undefined
      })), "host.account.saveAccount");
    },
    setActive(accountId) {
      return __unwrap(__turbodlCall("account.setActive", JSON.stringify({
        accountId: accountId == null ? "" : String(accountId)
      })), "host.account.setActive");
    },
    removeAccount(accountId) {
      return __unwrap(__turbodlCall("account.removeAccount", JSON.stringify({
        accountId: accountId == null ? "" : String(accountId)
      })), "host.account.removeAccount");
    },
  },
  secrets: {
    get(key) {
      return __unwrap(__turbodlCall("secrets.get", JSON.stringify({ key: key == null ? "" : String(key) })), "host.secrets.get");
    },
    set(key, value) {
      return __unwrap(__turbodlCall("secrets.set", JSON.stringify({ key: key == null ? "" : String(key), value: value == null ? "" : String(value) })), "host.secrets.set");
    },
    delete(key) {
      return __unwrap(__turbodlCall("secrets.delete", JSON.stringify({ key: key == null ? "" : String(key) })), "host.secrets.delete");
    },
    remove(key) {
      return __unwrap(__turbodlCall("secrets.delete", JSON.stringify({ key: key == null ? "" : String(key) })), "host.secrets.remove");
    },
    keys() {
      return __unwrap(__turbodlCall("secrets.keys", "{}"), "host.secrets.keys");
    },
  },
  time: {
    now() { return __unwrap(__turbodlCall("time.now", "{}"), "host.time.now"); },
    iso(millis) {
      const payload = arguments.length === 0 || millis === undefined ? {} : { millis };
      return __unwrap(__turbodlCall("time.iso", JSON.stringify(payload)), "host.time.iso");
    },
    sleep(millis) { return __unwrap(__turbodlCall("time.sleep", JSON.stringify({ millis })), "host.time.sleep"); },
  },
  storage: {
    get(key) { return __unwrap(__turbodlCall("storage.get", JSON.stringify({ key })), "host.storage.get"); },
    set(key, value) {
      if (value === undefined) {
        const e = new Error("storage value cannot be undefined");
        e.code = "validation";
        throw e;
      }
      return __unwrap(__turbodlCall("storage.set", JSON.stringify({ key, value })), "host.storage.set");
    },
    remove(key) { return __unwrap(__turbodlCall("storage.remove", JSON.stringify({ key })), "host.storage.remove"); },
    keys() { return __unwrap(__turbodlCall("storage.keys", "{}"), "host.storage.keys"); },
  },
  env: {
    get(name) { return __unwrap(__turbodlCall("env.get", JSON.stringify({ name: name == null ? "" : String(name) })), "host.env.get"); },
    has(name) { return __unwrap(__turbodlCall("env.has", JSON.stringify({ name: name == null ? "" : String(name) })), "host.env.has"); },
    get platform() { return __unwrap(__turbodlCall("env.get", JSON.stringify({ name: "platform" })), "host.env.platform").value; },
    get hostVersion() { return __unwrap(__turbodlCall("env.get", JSON.stringify({ name: "hostVersion" })), "host.env.hostVersion").value; },
  },
  log: {
    info() { __turbodlLog("info", __formatLogArgs(arguments)); },
    warn() { __turbodlLog("warn", __formatLogArgs(arguments)); },
    error() { __turbodlLog("error", __formatLogArgs(arguments)); },
    debug() { __turbodlLog("debug", __formatLogArgs(arguments)); },
  }
};
({ dispatch: globalThis.__yungetDispatch, meta: globalThis.__yungetMeta, init: globalThis.__yungetInit, destroy: globalThis.__yungetDestroy });
`

func (m *Manager) LoadScript(id, sourceURI, script string) (*LoadedPlugin, error) {
	return m.loadScriptWithMask(id, sourceURI, script, nil)
}

func (m *Manager) loadScriptWithMask(id, sourceURI, script string, grantMask map[string]bool) (*LoadedPlugin, error) {
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("plugin id is empty")
	}
	lp := &LoadedPlugin{
		ID:        id,
		SourceURI: sourceURI,
		Meta:      Meta{ID: id, Name: id, Version: "0.0.0", APIMajor: ABIMajor},
		grantMask: grantMask,
	}
	rt := moejs.NewRuntime(moejs.Options{
		MemoryLimit: DefaultMemoryCap,
	})
	lp.rt = rt

	_ = rt.SetGlobal("__pluginId", moejs.String(id))
	_ = rt.SetGlobal("__sourceUri", moejs.String(sourceURI))
	_ = rt.SetGlobal("__turbodlPerms", moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		raw, _ := r.ToString(moejs.Arg(args, 0))
		var perms []string
		if json.Unmarshal([]byte(raw.GoString()), &perms) == nil {
			lp.setDeclaredPermissions(perms)
		}
		return moejs.Undefined(), nil
	}))
	_ = rt.SetGlobal("__turbodlLog", moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		m.mu.Lock()
		logGranted := m.grants["log"]
		m.mu.Unlock()
		if !logGranted {
			return moejs.Undefined(), nil
		}
		lvl, _ := r.ToString(moejs.Arg(args, 0))
		txt, _ := r.ToString(moejs.Arg(args, 1))
		lp.appendLog(lvl.GoString(), txt.GoString())
		return moejs.Undefined(), nil
	}))
	_ = rt.SetGlobal("__turbodlRegister", moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		kindV, _ := r.ToString(moejs.Arg(args, 0))
		idV, _ := r.ToNumber(moejs.Arg(args, 1))
		optsV, _ := r.ToString(moejs.Arg(args, 2))
		var opts struct {
			Priority int `json:"priority"`
		}
		_ = json.Unmarshal([]byte(optsV.GoString()), &opts)
		cb := registeredCB{id: int(idV), priority: opts.Priority}
		switch kindV.GoString() {
		case "parser":
			lp.parserCBs = append(lp.parserCBs, cb)
			lp.Parsers = len(lp.parserCBs)
		case "preHook":
			lp.preHookCBs = append(lp.preHookCBs, cb)
			lp.PreHooks = len(lp.preHookCBs)
		case "postHook":
			lp.postHookCBs = append(lp.postHookCBs, cb)
			lp.PostHooks = len(lp.postHookCBs)
		case "event":
			lp.eventCBs = append(lp.eventCBs, cb)
			lp.EventHandlers = len(lp.eventCBs)
		default:
			if resp, handled := m.handleRegisterV2(lp, kindV.GoString(), cb.id, optsV.GoString()); handled {
				return moejs.String(resp), nil
			}
		}
		return moejs.String(envelopeOK(map[string]any{
			"handle":   cb.id,
			"kind":     kindV.GoString(),
			"priority": cb.priority,
		})), nil
	}))
	_ = rt.SetGlobal("__turbodlCall", moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		pathV, _ := r.ToString(moejs.Arg(args, 0))
		payloadV, _ := r.ToString(moejs.Arg(args, 1))
		return moejs.String(m.handleHostCall(lp, pathV.GoString(), payloadV.GoString())), nil
	}))

	ctx, cancel := context.WithTimeout(context.Background(), EvalTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { rt.Interrupt(context.Cause(ctx)) })
	defer stop()

	shimScript, err := moejs.CompileScript("yunget-abi-shim.js", abiShimJS)
	if err != nil {
		return nil, fmt.Errorf("compile abi shim: %w", err)
	}
	shimExports, err := rt.RunScript(shimScript)
	if err != nil {
		return nil, fmt.Errorf("run abi shim: %w", err)
	}
	if userScript, err := moejs.CompileScript(id+".js", script); err == nil {
		if _, err := rt.RunScript(userScript); err != nil {
			return nil, fmt.Errorf("run plugin %s: %w", id, err)
		}
	} else {
		userMod, merr := moejs.Compile(id+".js", script)
		if merr != nil {
			return nil, fmt.Errorf("compile plugin %s: %w", id, merr)
		}
		if err := rt.Load(userMod); err != nil {
			return nil, fmt.Errorf("load plugin %s: %w", id, err)
		}
	}

	var hasInit, hasDestroy bool
	if metaFn, err := rt.Get(shimExports, "meta"); err == nil {
		if mv, err := rt.CallFunction(metaFn, moejs.Undefined()); err == nil {
			var info struct {
				Meta Meta `json:"meta"`
				Reqs struct {
					Permissions []string `json:"permissions"`
					ABIMajor    int      `json:"abiMajor"`
				} `json:"reqs"`
				HasInit    bool `json:"hasInit"`
				HasDestroy bool `json:"hasDestroy"`
			}
			var metaJSON string
			if err := rt.Unmarshal(mv, &metaJSON); err == nil {
				_ = json.Unmarshal([]byte(metaJSON), &info)
				lp.Meta = info.Meta
				lp.setDeclaredPermissions(info.Reqs.Permissions)
				hasInit = info.HasInit
				hasDestroy = info.HasDestroy
			}
		}
	}
	for _, perm := range lp.Permissions {
		if !m.isEffectiveGrant(lp, perm) {
			return nil, fmt.Errorf("permission denied: plugin %s requires %q", id, perm)
		}
	}
	if hasInit {
		if initFn, gerr := rt.Get(shimExports, "init"); gerr == nil {
			if _, ierr := rt.CallFunction(initFn, moejs.Undefined()); ierr != nil {
				return nil, fmt.Errorf("failed in onInit: %w", ierr)
			}
		}
	}
	if hasDestroy {
		if dfn, derr := rt.Get(shimExports, "destroy"); derr == nil {
			lp.destroyFn = dfn
			lp.hasDestroy = true
		}
	}
	disp, err := rt.Get(shimExports, "dispatch")
	if err != nil {
		return nil, err
	}
	lp.dispatch = disp
	rt.ClearInterrupt()

	m.mu.Lock()
	prev := m.plugins[id]
	m.plugins[id] = lp
	if grantMask != nil {
		if m.pluginGrants == nil {
			m.pluginGrants = make(map[string]map[string]bool)
		}
		m.pluginGrants[id] = grantMask
	}
	m.mu.Unlock()
	if prev != nil {
		m.invokeDestroy(prev)
	}
	return lp, nil
}

func (lp *LoadedPlugin) appendLog(level, msg string) {
	lp.logMu.Lock()
	lp.Logs = append(lp.Logs, fmt.Sprintf("[%s] %s", level, msg))
	if len(lp.Logs) > 50 {
		lp.Logs = lp.Logs[len(lp.Logs)-50:]
	}
	lp.logMu.Unlock()
}

func (m *Manager) isGranted(perm string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.grants[perm]
}

func (m *Manager) invokeDestroy(lp *LoadedPlugin) {
	if lp == nil || !lp.hasDestroy || lp.rt == nil {
		return
	}
	lp.mu.Lock()
	defer lp.mu.Unlock()
	callCtx, cancel := context.WithTimeout(context.Background(), EvalTimeout)
	defer cancel()
	stop := context.AfterFunc(callCtx, func() { lp.rt.Interrupt(context.Cause(callCtx)) })
	defer func() {
		stop()
		lp.rt.ClearInterrupt()
		lp.rt.ReleaseCallData()
	}()
	if _, err := lp.rt.CallFunction(lp.destroyFn, moejs.Undefined()); err != nil {
		lp.appendLog("warn", "onDestroy error: "+err.Error())
	}
}

func (m *Manager) Unload(id string) {
	m.mu.Lock()
	lp := m.plugins[id]
	delete(m.plugins, id)
	m.mu.Unlock()
	m.invokeDestroy(lp)
}

func (m *Manager) List() []*LoadedPlugin {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*LoadedPlugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (m *Manager) Parse(ctx context.Context, input string) ([]Descriptor, string, error) {
	m.mu.Lock()
	plugins := make([]*LoadedPlugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		plugins = append(plugins, p)
	}
	m.mu.Unlock()

	type candidate struct {
		p  *LoadedPlugin
		cb registeredCB
	}
	var cands []candidate
	for _, p := range plugins {
		for _, cb := range p.parserCBs {
			cands = append(cands, candidate{p: p, cb: cb})
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].cb.priority > cands[j].cb.priority })

	payloadBytes, _ := json.Marshal(map[string]string{"input": input})
	var lastErr error
	for _, c := range cands {
		resJSON, err := m.invoke(ctx, c.p, c.cb.id, string(payloadBytes))
		if err != nil {
			lastErr = fmt.Errorf("插件 %s 解析失败: %w", nonEmptyStr(c.p.Meta.Name, c.p.ID), err)
			continue
		}
		if resJSON == "" || resJSON == "null" {
			continue
		}
		var list []Descriptor
		if strings.HasPrefix(strings.TrimSpace(resJSON), "[") {
			if err := json.Unmarshal([]byte(resJSON), &list); err == nil && len(list) > 0 {
				if len(list) > 256 {
					lastErr = fmt.Errorf("插件 %s 返回描述符数量(%d)超过上限 256", nonEmptyStr(c.p.Meta.Name, c.p.ID), len(list))
					continue
				}
				valid := make([]Descriptor, 0, len(list))
				allValid := true
				for i := range list {
					normalizeDescriptor(&list[i])
					if !validateDescriptor(list[i]) {
						allValid = false
						continue
					}
					valid = append(valid, list[i])
				}
				if allValid && len(valid) > 0 {
					return valid, nonEmptyStr(c.p.Meta.Name, c.p.ID), nil
				}
			}
		} else {
			var one Descriptor
			if err := json.Unmarshal([]byte(resJSON), &one); err == nil {
				normalizeDescriptor(&one)
				if validateDescriptor(one) {
					return []Descriptor{one}, nonEmptyStr(c.p.Meta.Name, c.p.ID), nil
				}
			}
		}
	}
	if lastErr != nil {
		return nil, "", lastErr
	}
	return nil, "", nil
}

func nonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}

func normalizeDescriptor(d *Descriptor) {
	if d.Size == 0 && d.KnownSize > 0 {
		d.Size = d.KnownSize
	} else if d.KnownSize == 0 && d.Size > 0 {
		d.KnownSize = d.Size
	}
}

func validateDescriptor(d Descriptor) bool {
	if len(d.URL) > 8192 || !isHTTPURL(d.URL) {
		return false
	}
	if strings.TrimSpace(d.AudioURL) != "" && (len(d.AudioURL) > 8192 || !isHTTPURL(d.AudioURL)) {
		return false
	}
	if d.Connections < 0 || d.Connections > 256 {
		return false
	}
	if utf8.RuneCountInString(d.StableKey) > 200 {
		return false
	}
	if dest := strings.TrimSpace(d.Destination); dest != "" {
		if !isSafeRelativeDestination(dest) {
			return false
		}
	}
	return true
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return scheme == "http" || scheme == "https"
}

func isSafeRelativeDestination(dest string) bool {
	if strings.ContainsRune(dest, 0) {
		return false
	}
	if filepath.IsAbs(dest) || strings.HasPrefix(dest, "/") || strings.HasPrefix(dest, "\\") {
		return false
	}
	if len(dest) >= 2 && ((dest[0] >= 'a' && dest[0] <= 'z') || (dest[0] >= 'A' && dest[0] <= 'Z')) && dest[1] == ':' {
		return false
	}
	segs := strings.FieldsFunc(dest, func(r rune) bool { return r == '/' || r == '\\' })
	for _, seg := range segs {
		if seg == ".." {
			return false
		}
	}
	return true
}

func (m *Manager) invoke(ctx context.Context, lp *LoadedPlugin, cbID int, payloadJSON string) (string, error) {
	lp.mu.Lock()
	defer lp.mu.Unlock()

	callCtx, cancel := context.WithTimeout(ctx, InvocationTimeout)
	defer cancel()
	stop := context.AfterFunc(callCtx, func() { lp.rt.Interrupt(context.Cause(callCtx)) })
	defer func() {
		stop()
		lp.rt.ClearInterrupt()
		lp.rt.ReleaseCallData()
	}()

	res, err := lp.rt.CallFunction(lp.dispatch, moejs.Undefined(), moejs.Number(float64(cbID)), moejs.String(payloadJSON))
	if err != nil {
		return "", err
	}
	var out string
	if err := lp.rt.Unmarshal(res, &out); err != nil {
		return "", err
	}
	return out, nil
}

func (m *Manager) hasPermission(lp *LoadedPlugin, perm string) bool {
	if lp == nil {
		return false
	}
	return lp.hasDeclaredPermission(perm) && m.isEffectiveGrant(lp, perm)
}

func (m *Manager) hasHTTPPermission(lp *LoadedPlugin) bool {
	if lp == nil {
		return false
	}
	for _, p := range []string{"network", "http"} {
		if lp.hasDeclaredPermission(p) && m.isEffectiveGrant(lp, p) {
			return true
		}
	}
	return false
}

const (
	maxCryptoBytes       = 8 << 20
	maxHTTPReqBodyBytes  = 2 << 20
	maxHTTPRespBodyBytes = 8 << 20
	maxHTTPTimeoutMs     = 30_000
	maxStorageKeyRunes   = 64
	maxStorageValBytes   = 256 * 1024
	maxStorageTotalBytes = 4 << 20
)

func resolveCryptoBytes(input, inputB64 string) ([]byte, string, string) {
	if inputB64 != "" {
		b, err := base64.StdEncoding.DecodeString(inputB64)
		if err != nil {
			return nil, "validation", "invalid base64 input: " + err.Error()
		}
		if len(b) > maxCryptoBytes {
			return nil, "limit", "crypto input exceeded 8 MiB limit"
		}
		return b, "", ""
	}
	b := []byte(input)
	if len(b) > maxCryptoBytes {
		return nil, "limit", "crypto input exceeded 8 MiB limit"
	}
	return b, "", ""
}

func normalizeDigestAlgo(raw string) (string, func() hash.Hash, bool) {
	norm := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(raw), "-", ""), "_", ""))
	switch norm {
	case "md5":
		return "MD5", md5.New, true
	case "sha1":
		return "SHA-1", sha1.New, true
	case "sha256":
		return "SHA-256", sha256.New, true
	case "sha512":
		return "SHA-512", sha512.New, true
	default:
		return "", nil, false
	}
}

func normalizeHMACAlgo(raw string) (string, func() hash.Hash, bool) {
	norm := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(raw), "-", ""), "_", ""))
	if norm == "" {
		norm = "hmacsha256"
	}
	switch norm {
	case "hmacsha1", "sha1":
		return "HmacSHA1", sha1.New, true
	case "hmacsha256", "sha256":
		return "HmacSHA256", sha256.New, true
	case "hmacsha512", "sha512":
		return "HmacSHA512", sha512.New, true
	default:
		return "", nil, false
	}
}

func encodeStorageKey(key string) string {
	var b strings.Builder
	for i := 0; i < len(key); i++ {
		c := key[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func decodeStorageKey(name string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		if name[i] == '%' {
			if i+2 >= len(name) {
				return "", false
			}
			v, err := strconv.ParseUint(name[i+1:i+3], 16, 8)
			if err != nil {
				return "", false
			}
			b.WriteByte(byte(v))
			i += 2
		} else {
			b.WriteByte(name[i])
		}
	}
	return b.String(), true
}

func sanitizePluginDir(id string) string {
	var b strings.Builder
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "plugin"
	}
	return b.String()
}

func validateStorageKey(key string) string {
	if key == "" || strings.HasPrefix(key, ".") || utf8.RuneCountInString(key) > maxStorageKeyRunes {
		return "invalid storage key: must be 1..64 chars and not start with '.'"
	}
	return ""
}

func (m *Manager) loadPluginStorageLocked(pluginID string) map[string][]byte {
	if m.storageDir != "" {
		dir := filepath.Join(m.storageDir, sanitizePluginDir(pluginID))
		out := make(map[string][]byte)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return out
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
				continue
			}
			rawKey, ok := decodeStorageKey(strings.TrimSuffix(ent.Name(), ".json"))
			if !ok {
				continue
			}
			if data, err := os.ReadFile(filepath.Join(dir, ent.Name())); err == nil {
				out[rawKey] = data
			}
		}
		return out
	}
	if m.memStorage == nil {
		m.memStorage = make(map[string]map[string][]byte)
	}
	kv := m.memStorage[pluginID]
	if kv == nil {
		kv = make(map[string][]byte)
		m.memStorage[pluginID] = kv
	}
	return kv
}

func (m *Manager) handleHostCall(lp *LoadedPlugin, path, payload string) string {
	switch path {
	case "time.now":
		if !m.hasPermission(lp, "time") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted time permission")
		}
		return envelopeOK(map[string]any{"millis": time.Now().UnixMilli()})
	case "time.iso":
		if !m.hasPermission(lp, "time") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted time permission")
		}
		var raw map[string]json.RawMessage
		_ = json.Unmarshal([]byte(payload), &raw)
		ms := time.Now().UnixMilli()
		if v, exists := raw["millis"]; exists && string(v) != "null" {
			var num float64
			if err := json.Unmarshal(v, &num); err != nil {
				return envelopeErr("validation", "time.iso expects numeric millis")
			}
			ms = int64(num)
		}
		iso := time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05.000Z")
		return envelopeOK(map[string]any{"iso": iso, "millis": ms})
	case "time.sleep":
		if !m.hasPermission(lp, "time") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted time permission")
		}
		var p struct {
			Millis *float64 `json:"millis"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil || p.Millis == nil {
			return envelopeErr("validation", "time.sleep expects numeric millis")
		}
		ms := int64(*p.Millis)
		if ms < 0 {
			return envelopeErr("validation", "time.sleep millis cannot be negative")
		}
		if ms > 5000 {
			ms = 5000
		}
		if ms > 0 {
			time.Sleep(time.Duration(ms) * time.Millisecond)
		}
		return envelopeOK(map[string]any{"sleptMillis": ms})

	case "crypto.md5":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission")
		}
		var p struct {
			Input       string `json:"input"`
			InputBase64 string `json:"inputBase64"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		data, code, msg := resolveCryptoBytes(p.Input, p.InputBase64)
		if code != "" {
			return envelopeErr(code, msg)
		}
		sum := md5.Sum(data)
		return envelopeOK(hex.EncodeToString(sum[:]))
	case "crypto.sha256":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission")
		}
		var p struct {
			Input       string `json:"input"`
			InputBase64 string `json:"inputBase64"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		data, code, msg := resolveCryptoBytes(p.Input, p.InputBase64)
		if code != "" {
			return envelopeErr(code, msg)
		}
		sum := sha256.Sum256(data)
		return envelopeOK(hex.EncodeToString(sum[:]))
	case "crypto.hmacSha256":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission")
		}
		var p struct {
			Key         string `json:"key"`
			KeyBase64   string `json:"keyBase64"`
			Input       string `json:"input"`
			InputBase64 string `json:"inputBase64"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		keyBytes, code, msg := resolveCryptoBytes(p.Key, p.KeyBase64)
		if code != "" {
			return envelopeErr(code, msg)
		}
		data, code, msg := resolveCryptoBytes(p.Input, p.InputBase64)
		if code != "" {
			return envelopeErr(code, msg)
		}
		mac := hmac.New(sha256.New, keyBytes)
		mac.Write(data)
		return envelopeOK(hex.EncodeToString(mac.Sum(nil)))
	case "crypto.digest":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission")
		}
		var p struct {
			Algorithm   string `json:"algorithm"`
			Input       string `json:"input"`
			InputBase64 string `json:"inputBase64"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error())
		}
		canon, newHash, ok := normalizeDigestAlgo(p.Algorithm)
		if !ok {
			return envelopeErr("validation", fmt.Sprintf("unsupported digest algorithm: %q", p.Algorithm))
		}
		data, code, msg := resolveCryptoBytes(p.Input, p.InputBase64)
		if code != "" {
			return envelopeErr(code, msg)
		}
		h := newHash()
		h.Write(data)
		return envelopeOK(map[string]any{
			"algorithm": canon,
			"hex":       hex.EncodeToString(h.Sum(nil)),
		})
	case "crypto.hmac":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission")
		}
		var p struct {
			Algorithm   string `json:"algorithm"`
			Key         string `json:"key"`
			KeyBase64   string `json:"keyBase64"`
			Input       string `json:"input"`
			InputBase64 string `json:"inputBase64"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error())
		}
		canon, newHash, ok := normalizeHMACAlgo(p.Algorithm)
		if !ok {
			return envelopeErr("validation", fmt.Sprintf("unsupported hmac algorithm: %q", p.Algorithm))
		}
		keyBytes, code, msg := resolveCryptoBytes(p.Key, p.KeyBase64)
		if code != "" {
			return envelopeErr(code, msg)
		}
		if len(keyBytes) == 0 {
			return envelopeErr("validation", "hmac key cannot be empty")
		}
		data, code, msg := resolveCryptoBytes(p.Input, p.InputBase64)
		if code != "" {
			return envelopeErr(code, msg)
		}
		mac := hmac.New(newHash, keyBytes)
		mac.Write(data)
		return envelopeOK(map[string]any{
			"algorithm": canon,
			"hex":       hex.EncodeToString(mac.Sum(nil)),
		})
	case "crypto.randomBytes":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission")
		}
		var p struct {
			Length *int `json:"length"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil || p.Length == nil {
			return envelopeErr("validation", "randomBytes expects integer length")
		}
		if *p.Length < 1 || *p.Length > 512 {
			return envelopeErr("limit", "randomBytes length must be between 1 and 512")
		}
		b := make([]byte, *p.Length)
		if _, err := rand.Read(b); err != nil {
			return envelopeErr("internal", err.Error())
		}
		return envelopeOK(map[string]any{
			"base64": base64.StdEncoding.EncodeToString(b),
			"hex":    hex.EncodeToString(b),
		})
	case "crypto.hexEncode":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission")
		}
		var p struct {
			Input       string `json:"input"`
			InputBase64 string `json:"inputBase64"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		data, code, msg := resolveCryptoBytes(p.Input, p.InputBase64)
		if code != "" {
			return envelopeErr(code, msg)
		}
		h := hex.EncodeToString(data)
		return envelopeOK(map[string]any{"text": h, "hex": h})
	case "crypto.hexDecode":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission")
		}
		var p struct {
			Input string `json:"input"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		cleaned := strings.TrimSpace(p.Input)
		if len(cleaned)%2 != 0 {
			return envelopeErr("validation", "hex string length must be even")
		}
		b, err := hex.DecodeString(cleaned)
		if err != nil {
			return envelopeErr("validation", err.Error())
		}
		return envelopeOK(map[string]any{
			"hex":  hex.EncodeToString(b),
			"text": string(b),
		})
	case "crypto.base64Encode":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission")
		}
		var p struct {
			Input       string `json:"input"`
			InputBase64 string `json:"inputBase64"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		data, code, msg := resolveCryptoBytes(p.Input, p.InputBase64)
		if code != "" {
			return envelopeErr(code, msg)
		}
		b64 := base64.StdEncoding.EncodeToString(data)
		return envelopeOK(map[string]any{"base64": b64, "text": b64})
	case "crypto.base64Decode":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission")
		}
		var p struct {
			Input string `json:"input"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		trimmed := strings.TrimSpace(p.Input)
		b, err := base64.StdEncoding.DecodeString(trimmed)
		if err != nil {
			b, err = base64.RawStdEncoding.DecodeString(trimmed)
		}
		if err != nil {
			b, err = base64.URLEncoding.DecodeString(trimmed)
		}
		if err != nil {
			b, err = base64.RawURLEncoding.DecodeString(trimmed)
		}
		if err != nil {
			return envelopeErr("validation", err.Error())
		}
		return envelopeOK(map[string]any{
			"text":   string(b),
			"base64": base64.StdEncoding.EncodeToString(b),
		})

	case "storage.get":
		if !m.hasPermission(lp, "storage") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted storage permission")
		}
		var p struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error())
		}
		if msg := validateStorageKey(p.Key); msg != "" {
			return envelopeErr("validation", msg)
		}
		m.storageMu.Lock()
		kv := m.loadPluginStorageLocked(lp.ID)
		raw, exists := kv[p.Key]
		m.storageMu.Unlock()
		if !exists {
			return envelopeOK(nil)
		}
		return envelopeOK(json.RawMessage(raw))
	case "storage.set":
		if !m.hasPermission(lp, "storage") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted storage permission")
		}
		var p struct {
			Key   string          `json:"key"`
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error())
		}
		if msg := validateStorageKey(p.Key); msg != "" {
			return envelopeErr("validation", msg)
		}
		if len(p.Value) == 0 {
			return envelopeErr("validation", "storage value is required")
		}
		if len(p.Value) > maxStorageValBytes {
			return envelopeErr("limit", "storage value exceeded 256 KiB limit")
		}
		m.storageMu.Lock()
		defer m.storageMu.Unlock()
		kv := m.loadPluginStorageLocked(lp.ID)
		var total int64
		for k, v := range kv {
			if k != p.Key {
				total += int64(len(v))
			}
		}
		if total+int64(len(p.Value)) > maxStorageTotalBytes {
			return envelopeErr("limit", "plugin storage exceeded 4 MiB quota")
		}
		valCopy := append([]byte(nil), p.Value...)
		if m.storageDir != "" {
			dir := filepath.Join(m.storageDir, sanitizePluginDir(lp.ID))
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return envelopeErr("internal", err.Error())
			}
			fPath := filepath.Join(dir, encodeStorageKey(p.Key)+".json")
			if err := os.WriteFile(fPath, valCopy, 0o600); err != nil {
				return envelopeErr("internal", err.Error())
			}
		} else {
			kv[p.Key] = valCopy
		}
		return envelopeOK(map[string]any{"ok": true, "bytes": len(valCopy)})
	case "storage.remove":
		if !m.hasPermission(lp, "storage") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted storage permission")
		}
		var p struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error())
		}
		if msg := validateStorageKey(p.Key); msg != "" {
			return envelopeErr("validation", msg)
		}
		m.storageMu.Lock()
		defer m.storageMu.Unlock()
		kv := m.loadPluginStorageLocked(lp.ID)
		_, existed := kv[p.Key]
		if m.storageDir != "" {
			fPath := filepath.Join(m.storageDir, sanitizePluginDir(lp.ID), encodeStorageKey(p.Key)+".json")
			if err := os.Remove(fPath); err == nil {
				existed = true
			}
		} else {
			delete(kv, p.Key)
		}
		return envelopeOK(map[string]any{"removed": existed})
	case "storage.keys":
		if !m.hasPermission(lp, "storage") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted storage permission")
		}
		m.storageMu.Lock()
		kv := m.loadPluginStorageLocked(lp.ID)
		keys := make([]string, 0, len(kv))
		for k := range kv {
			keys = append(keys, k)
		}
		m.storageMu.Unlock()
		sort.Strings(keys)
		return envelopeOK(keys)

	case "env.get":
		if !m.hasPermission(lp, "env") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted env permission")
		}
		var p struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		if val, ok := m.allowedEnvValue(p.Name); ok {
			return envelopeOK(map[string]any{"value": val})
		}
		return envelopeErr("permission", fmt.Sprintf("env var %q is not in host whitelist", p.Name))
	case "env.has":
		if !m.hasPermission(lp, "env") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted env permission")
		}
		var p struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		_, ok := m.allowedEnvValue(p.Name)
		return envelopeOK(map[string]any{"allowed": ok, "present": ok})

	case "http.request":
		if !m.hasHTTPPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted network/http permission")
		}
		res, code, msg := m.executeHTTPRequest(lp, json.RawMessage(payload))
		if code != "" {
			return envelopeErr(code, msg)
		}
		return envelopeOK(res)
	default:
		if resp, handled := m.handleHostCallV2(lp, path, payload); handled {
			return resp
		}
		return envelopeErr("unsupported", "unknown host path: "+path)
	}
}

func (m *Manager) executeHTTPRequest(lp *LoadedPlugin, reqJSON json.RawMessage) (map[string]any, string, string) {
	var p struct {
		Method          string            `json:"method"`
		URL             string            `json:"url"`
		Headers         map[string]string `json:"headers"`
		Body            string            `json:"body"`
		BodyBase64      string            `json:"bodyBase64"`
		As              string            `json:"as"`
		TimeoutMillis   *float64          `json:"timeoutMillis"`
		MaxBytes        *float64          `json:"maxBytes"`
		OriginURL       string            `json:"originUrl"`
		FollowRedirects *bool             `json:"followRedirects"`
	}
	if err := json.Unmarshal(reqJSON, &p); err != nil {
		return nil, "validation", err.Error()
	}
	if len(p.URL) > 8192 {
		return nil, "limit", "request url exceeds 8192 characters"
	}
	u, err := url.Parse(p.URL)
	if err != nil || (strings.ToLower(u.Scheme) != "http" && strings.ToLower(u.Scheme) != "https") || u.Hostname() == "" {
		return nil, "permission", "only http/https URLs allowed"
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return nil, "permission", "loopback/link-local addresses are blocked"
	}
	if ip := net.ParseIP(host); ip != nil && isBlockedIP(ip) {
		return nil, "permission", "private/loopback/link-local IP addresses are blocked"
	}
	method := strings.ToUpper(strings.TrimSpace(p.Method))
	if method == "" {
		method = http.MethodGet
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodHead, http.MethodDelete, http.MethodPatch, http.MethodOptions:
	default:
		return nil, "permission", "disallowed HTTP method: " + method
	}
	var bodyBytesIn []byte
	if p.BodyBase64 != "" {
		b, berr := base64.StdEncoding.DecodeString(p.BodyBase64)
		if berr != nil {
			return nil, "validation", "invalid bodyBase64: " + berr.Error()
		}
		bodyBytesIn = b
	} else if p.Body != "" {
		bodyBytesIn = []byte(p.Body)
	}
	if len(bodyBytesIn) > maxHTTPReqBodyBytes {
		return nil, "limit", "request body exceeded 2 MiB limit"
	}
	if len(bodyBytesIn) > 0 && (method == http.MethodGet || method == http.MethodHead || method == http.MethodDelete || method == http.MethodOptions) {
		return nil, "permission", method + " requests cannot carry a body"
	}
	asMode := strings.ToLower(strings.TrimSpace(p.As))
	if asMode == "" {
		asMode = "text"
	}
	if asMode != "text" && asMode != "base64" && asMode != "none" {
		return nil, "validation", "invalid 'as' mode: " + p.As
	}
	timeout := time.Duration(maxHTTPTimeoutMs) * time.Millisecond
	if p.TimeoutMillis != nil {
		if *p.TimeoutMillis <= 0 {
			return nil, "validation", "timeoutMillis must be > 0"
		}
		if *p.TimeoutMillis < float64(maxHTTPTimeoutMs) {
			timeout = time.Duration(*p.TimeoutMillis) * time.Millisecond
		}
	}
	maxResp := int64(maxHTTPRespBodyBytes)
	if p.MaxBytes != nil && *p.MaxBytes > 0 && int64(*p.MaxBytes) < maxResp {
		maxResp = int64(*p.MaxBytes)
	}

	var bodyReader io.Reader
	if len(bodyBytesIn) > 0 {
		bodyReader = strings.NewReader(string(bodyBytesIn))
	}
	req, err := http.NewRequest(method, p.URL, bodyReader)
	if err != nil {
		return nil, "validation", err.Error()
	}
	var credOrigin *url.URL
	if strings.TrimSpace(p.OriginURL) != "" {
		if ou, oerr := url.Parse(strings.TrimSpace(p.OriginURL)); oerr == nil {
			credOrigin = ou
		}
	}
	hasUA := false
	for k, v := range p.Headers {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "user-agent" {
			hasUA = true
		}
		if credOrigin != nil && !sameOrigin(credOrigin, u) {
			if lk == "authorization" || lk == "cookie" || lk == "referer" || lk == "origin" || lk == "proxy-authorization" {
				continue
			}
		}
		req.Header.Set(k, v)
	}
	if !hasUA {
		req.Header.Set("User-Agent", "TurboDL-js-plugin/2")
	}

	cl := *m.client
	cl.Timeout = timeout
	followRedirects := p.FollowRedirects != nil && *p.FollowRedirects
	redirectCount := 0
	if !followRedirects {
		// 宿主默认不跟随重定向（followRedirects: false）
		cl.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	} else {
		const maxPluginRedirects = 5
		cl.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) > maxPluginRedirects {
				return fmt.Errorf("stopped after %d redirects", maxPluginRedirects)
			}
			if req.URL == nil {
				return errors.New("redirect target url is nil")
			}
			scheme := strings.ToLower(req.URL.Scheme)
			if scheme != "http" && scheme != "https" {
				return fmt.Errorf("permission denied: redirect to disallowed scheme %q", req.URL.Scheme)
			}
			rhost := strings.ToLower(strings.TrimSuffix(req.URL.Hostname(), "."))
			if rhost == "" || rhost == "localhost" || strings.HasSuffix(rhost, ".localhost") {
				return errors.New("ssrf blocked: loopback/link-local addresses are blocked")
			}
			if rip := net.ParseIP(rhost); rip != nil && isBlockedIP(rip) {
				return fmt.Errorf("ssrf blocked: private/loopback/link-local IP %s is blocked", rip.String())
			}
			if len(via) > 0 {
				prev := via[len(via)-1].URL
				orig := via[0].URL
				if !sameOrigin(prev, req.URL) || !sameOrigin(orig, req.URL) {
					req.Header.Del("Authorization")
					req.Header.Del("Cookie")
					req.Header.Del("Referer")
					req.Header.Del("Origin")
					req.Header.Del("Proxy-Authorization")
				}
			}
			redirectCount++
			return nil
		}
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, "network", err.Error()
	}
	defer resp.Body.Close()

	var respBytes []byte
	var byteCount int64
	if asMode == "none" {
		n, rerr := io.Copy(io.Discard, io.LimitReader(resp.Body, maxResp+1))
		if rerr != nil {
			return nil, "network", rerr.Error()
		}
		if n > maxResp {
			return nil, "limit", "response body exceeded maxBytes limit"
		}
		byteCount = n
	} else {
		raw, rerr := io.ReadAll(io.LimitReader(resp.Body, maxResp+1))
		if rerr != nil {
			return nil, "network", rerr.Error()
		}
		if int64(len(raw)) > maxResp {
			return nil, "limit", "response body exceeded maxBytes limit"
		}
		respBytes = raw
		byteCount = int64(len(raw))
	}

	hdrs := make(map[string]string, len(resp.Header))
	hdrsList := make(map[string][]string, len(resp.Header))
	for k, v := range resp.Header {
		if len(v) > 0 {
			lk := strings.ToLower(k)
			hdrs[lk] = v[0]
			cp := make([]string, len(v))
			copy(cp, v)
			hdrsList[lk] = cp
		}
	}
	statusText := strings.TrimSpace(strings.TrimPrefix(resp.Status, strconv.Itoa(resp.StatusCode)))
	if statusText == "" {
		statusText = http.StatusText(resp.StatusCode)
	}
	finalURL := p.URL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	res := map[string]any{
		"ok":          resp.StatusCode >= 200 && resp.StatusCode < 300,
		"status":      resp.StatusCode,
		"statusText":  statusText,
		"url":         finalURL,
		"redirects":   redirectCount,
		"headers":     hdrs,
		"headersList": hdrsList,
		"bytes":       byteCount,
	}
	switch asMode {
	case "text":
		res["body"] = string(respBytes)
	case "base64":
		res["bodyBase64"] = base64.StdEncoding.EncodeToString(respBytes)
	}
	return res, "", ""
}

func (m *Manager) allowedEnvValue(name string) (string, bool) {
	switch name {
	case "platform":
		return runtime.GOOS, true
	case "hostVersion":
		m.mu.Lock()
		ver := m.hostVersion
		m.mu.Unlock()
		if ver == "" {
			ver = version.Current
		}
		return ver, true
	default:
		return "", false
	}
}

func envelopeOK(data any) string {
	b, _ := json.Marshal(map[string]any{"ok": true, "data": data})
	return string(b)
}

func envelopeErr(code, msg string) string {
	b, _ := json.Marshal(map[string]any{
		"ok":    false,
		"error": map[string]string{"code": code, "message": msg},
	})
	return string(b)
}

type ipResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

var blockedIPv4Prefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
}

var blockedIPv6Prefixes = []netip.Prefix{
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
}

var (
	compatIPv4Prefix = netip.MustParsePrefix("::/96")
	nat64Prefix      = netip.MustParsePrefix("64:ff9b::/96")
)

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	return isBlockedAddr(addr)
}

func isBlockedAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap()
	if addr.IsUnspecified() || addr.IsLoopback() || addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() {
		return true
	}
	if addr.Is4() {
		for _, p := range blockedIPv4Prefixes {
			if p.Contains(addr) {
				return true
			}
		}
		return false
	}
	for _, p := range blockedIPv6Prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	if compatIPv4Prefix.Contains(addr) || nat64Prefix.Contains(addr) {
		b := addr.As16()
		v4 := netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
		return isBlockedAddr(v4)
	}
	return false
}

func newSafeTransport(resolver ipResolver) *http.Transport {
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	dialer := &net.Dialer{
		Timeout:   8 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return safeDialContext(ctx, dialer, resolver, network, addr)
		},
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

func safeDialContext(ctx context.Context, dialer *net.Dialer, resolver ipResolver, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("ssrf blocked: invalid address %q: %w", addr, err)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return nil, fmt.Errorf("ssrf blocked: target IP %s is not allowed", ip.String())
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
	}
	lowerHost := strings.ToLower(strings.TrimSuffix(host, "."))
	if lowerHost == "" || lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") {
		return nil, fmt.Errorf("ssrf blocked: host %q is not allowed", host)
	}
	ips, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("ssrf blocked: no IP resolved for %q", host)
	}
	// 先校验全部解析出的 IP，防止混合公网/私网记录绕过，再直接拨号已校验 IP（防 DNS 重绑定）
	var v4, v6 []net.IP
	for _, ipAddr := range ips {
		if isBlockedIP(ipAddr.IP) {
			return nil, fmt.Errorf("ssrf blocked: resolved IP %s for %q is not allowed", ipAddr.IP.String(), host)
		}
		if ipAddr.IP.To4() != nil {
			v4 = append(v4, ipAddr.IP)
		} else {
			v6 = append(v6, ipAddr.IP)
		}
	}
	return dialValidatedHappyEyeballs(ctx, dialer, network, port, v4, v6)
}

// dialValidatedHappyEyeballs 在已通过 SSRF 校验的 IPv4/IPv6 地址集合上执行 Happy Eyeballs 竞速，
// 避免在无 IPv6 路由网络下按顺序死等 8s IPv6 超时导致网盘列表与解析卡顿。
func dialValidatedHappyEyeballs(ctx context.Context, dialer *net.Dialer, network, port string, v4, v6 []net.IP) (net.Conn, error) {
	dialSeq := func(dctx context.Context, list []net.IP) (net.Conn, error) {
		var lastErr error
		for _, ip := range list {
			conn, err := dialer.DialContext(dctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
			if dctx.Err() != nil {
				break
			}
		}
		return nil, lastErr
	}
	if len(v4) == 0 {
		return dialSeq(ctx, v6)
	}
	if len(v6) == 0 {
		return dialSeq(ctx, v4)
	}

	// 双栈场景：优先拨 IPv4，200ms 内未连通再并发启动 IPv6 竞速，先连通者立即返回并取消另一路
	type dialRes struct {
		conn net.Conn
		err  error
	}
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch := make(chan dialRes, 2)

	go func() {
		conn, err := dialSeq(raceCtx, v4)
		select {
		case ch <- dialRes{conn: conn, err: err}:
		default:
			if conn != nil {
				_ = conn.Close()
			}
		}
	}()

	fallbackTimer := time.NewTimer(200 * time.Millisecond)
	defer fallbackTimer.Stop()

	var firstErr error
	select {
	case res := <-ch:
		if res.err == nil && res.conn != nil {
			return res.conn, nil
		}
		firstErr = res.err
		// IPv4 快速失败，立即尝试 IPv6
		conn, err := dialSeq(raceCtx, v6)
		if err == nil {
			return conn, nil
		}
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, err
	case <-fallbackTimer.C:
		// IPv4 超过 200ms 未连通，启动 IPv6 并发竞速
		go func() {
			conn, err := dialSeq(raceCtx, v6)
			select {
			case ch <- dialRes{conn: conn, err: err}:
			default:
				if conn != nil {
					_ = conn.Close()
				}
			}
		}()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	var lastErr error
	for i := 0; i < 2; i++ {
		select {
		case res := <-ch:
			if res.err == nil && res.conn != nil {
				cancel()
				return res.conn, nil
			}
			if res.err != nil {
				lastErr = res.err
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func newSafeHTTPClient(resolver ipResolver) *http.Client {
	return &http.Client{
		Timeout:       15 * time.Second,
		Transport:     newSafeTransport(resolver),
		CheckRedirect: safeCheckRedirect,
	}
}

func safeCheckRedirect(req *http.Request, via []*http.Request) error {
	const maxRedirects = 8
	if len(via) > maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	scheme := strings.ToLower(req.URL.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("redirect to disallowed scheme %q", req.URL.Scheme)
	}
	if len(via) > 0 {
		prev := via[len(via)-1].URL
		orig := via[0].URL
		if !sameOrigin(prev, req.URL) || !sameOrigin(orig, req.URL) {
			req.Header.Del("Authorization")
			req.Header.Del("Cookie")
			req.Header.Del("Referer")
			req.Header.Del("Origin")
		}
	}
	return nil
}

func sameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	sa := strings.ToLower(a.Scheme)
	sb := strings.ToLower(b.Scheme)
	if sa != sb {
		return false
	}
	return strings.EqualFold(canonicalHostPort(sa, a), canonicalHostPort(sb, b))
}

func canonicalHostPort(scheme string, u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else if scheme == "http" {
			port = "80"
		}
	}
	return host + ":" + port
}

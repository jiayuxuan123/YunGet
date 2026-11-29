package plugin

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moejs"
)

// Pure-Go JS 插件沙箱：基于 github.com/MoeForge/moejs 完整兼容云取现有 3 原语 ABI
// （__turbodlCall / __turbodlRegister / __turbodlLog），零 QuickJS、零 JNI、零 JVM。

const (
	ABIMajor          = 1
	ABIVersion        = "1.0.0"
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
	Quality     string            `json:"quality,omitempty"`
	AudioURL    string            `json:"audioUrl,omitempty"`
	Destination string            `json:"destination,omitempty"`
}

type LoadedPlugin struct {
	ID          string
	Meta        Meta
	SourceURI   string
	Permissions []string
	Parsers     int
	PreHooks    int
	PostHooks   int
	Logs        []string
	Error       string
	rt          *moejs.Runtime
	dispatch    moejs.Value
	parserCBs   []registeredCB
	preHookCBs  []registeredCB
}

type registeredCB struct {
	id       int
	priority int
}

type Manager struct {
	mu      sync.Mutex
	plugins map[string]*LoadedPlugin
	client  *http.Client
	grants  map[string]bool
}

func NewManager() *Manager {
	return &Manager{
		plugins: make(map[string]*LoadedPlugin),
		client:  &http.Client{Timeout: 15 * time.Second},
		grants: map[string]bool{
			"http":   true,
			"crypto": true,
			"log":    true,
			"time":   true,
		},
	}
}

// abiShimJS 在 moejs 沙箱内暴露与云取 docs/PLUGIN-API.md 完全一致的 plugin / host 全局对象。
const abiShimJS = `
const __cbs = new Map();
let __nextCb = 1;
const __meta = { id: __pluginId, name: __pluginId, version: "0.0.0", apiMajor: 1 };
const __reqs = { permissions: [], abiMajor: 1 };

function __unwrap(raw, hostPath) {
  const env = JSON.parse(raw);
  if (env && env.ok) return env.data;
  const err = new Error((env && env.error && env.error.message) || "host error");
  err.code = (env && env.error && env.error.code) || "internal";
  err.hostPath = hostPath;
  throw err;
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
  return JSON.stringify({ meta: __meta, reqs: __reqs });
};

globalThis.plugin = {
  id: __pluginId,
  sourceUri: __sourceUri,
  manifest: { pluginId: __pluginId },
  apiMajor: 1,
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
      if (spec.abiMajor !== 1) {
        const e = new Error("unsupported abiMajor " + spec.abiMajor + ", expected 1");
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
    }
    return __reqs;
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
  onEvent(fn) {
    if (typeof fn !== "function") throw new TypeError("onEvent expects a function");
    const id = __nextCb++;
    __cbs.set(id, fn);
    return __unwrap(__turbodlRegister("event", id, JSON.stringify({ priority: 0 })), "plugin.onEvent");
  }
};

globalThis.host = {
  http: {
    request(req) { return __unwrap(__turbodlCall("http.request", JSON.stringify(req || {})), "host.http.request"); },
    get(url, headers) { return __unwrap(__turbodlCall("http.request", JSON.stringify({ method: "GET", url, headers: headers || {} })), "host.http.get"); },
  },
  crypto: {
    md5(s) { return __unwrap(__turbodlCall("crypto.md5", JSON.stringify({ input: String(s) })), "host.crypto.md5"); },
    sha256(s) { return __unwrap(__turbodlCall("crypto.sha256", JSON.stringify({ input: String(s) })), "host.crypto.sha256"); },
    hmacSha256(key, s) { return __unwrap(__turbodlCall("crypto.hmacSha256", JSON.stringify({ key: String(key), input: String(s) })), "host.crypto.hmacSha256"); },
    base64Encode(s) { return __unwrap(__turbodlCall("crypto.base64Encode", JSON.stringify({ input: String(s) })), "host.crypto.base64Encode"); },
    base64Decode(s) { return __unwrap(__turbodlCall("crypto.base64Decode", JSON.stringify({ input: String(s) })), "host.crypto.base64Decode"); },
  },
  time: {
    now() { return __unwrap(__turbodlCall("time.now", "{}"), "host.time.now"); },
  },
  log: {
    info(t) { __turbodlLog("info", String(t)); },
    warn(t) { __turbodlLog("warn", String(t)); },
    error(t) { __turbodlLog("error", String(t)); },
  }
};
({ dispatch: globalThis.__yungetDispatch, meta: globalThis.__yungetMeta });
`

func (m *Manager) LoadScript(id, sourceURI, script string) (*LoadedPlugin, error) {
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("plugin id is empty")
	}
	lp := &LoadedPlugin{
		ID:        id,
		SourceURI: sourceURI,
		Meta:      Meta{ID: id, Name: id, Version: "0.0.0", APIMajor: ABIMajor},
	}
	rt := moejs.NewRuntime(moejs.Options{
		MemoryLimit: DefaultMemoryCap,
	})
	lp.rt = rt

	_ = rt.SetGlobal("__pluginId", moejs.String(id))
	_ = rt.SetGlobal("__sourceUri", moejs.String(sourceURI))
	_ = rt.SetGlobal("__turbodlLog", moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		lvl, _ := r.ToString(moejs.Arg(args, 0))
		txt, _ := r.ToString(moejs.Arg(args, 1))
		lp.Logs = append(lp.Logs, fmt.Sprintf("[%s] %s", lvl.GoString(), txt.GoString()))
		if len(lp.Logs) > 50 {
			lp.Logs = lp.Logs[len(lp.Logs)-50:]
		}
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
			lp.PostHooks++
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
		return moejs.String(m.handleHostCall(pathV.GoString(), payloadV.GoString())), nil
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
			return nil, fmt.Errorf("compile plugin %s: %w", id, err)
		}
		if err := rt.Load(userMod); err != nil {
			return nil, fmt.Errorf("load plugin %s: %w", id, err)
		}
	}

	if metaFn, err := rt.Get(shimExports, "meta"); err == nil {
		if mv, err := rt.CallFunction(metaFn, moejs.Undefined()); err == nil {
			var info struct {
				Meta Meta `json:"meta"`
				Reqs struct {
					Permissions []string `json:"permissions"`
					ABIMajor    int      `json:"abiMajor"`
				} `json:"reqs"`
			}
			var metaJSON string
			if err := rt.Unmarshal(mv, &metaJSON); err == nil {
				_ = json.Unmarshal([]byte(metaJSON), &info)
				lp.Meta = info.Meta
				lp.Permissions = info.Reqs.Permissions
			}
		}
	}
	for _, perm := range lp.Permissions {
		if !m.grants[perm] {
			return nil, fmt.Errorf("permission denied: plugin %s requires %q", id, perm)
		}
	}
	disp, err := rt.Get(shimExports, "dispatch")
	if err != nil {
		return nil, err
	}
	lp.dispatch = disp
	rt.ClearInterrupt()

	m.mu.Lock()
	m.plugins[id] = lp
	m.mu.Unlock()
	return lp, nil
}

func (m *Manager) Unload(id string) {
	m.mu.Lock()
	delete(m.plugins, id)
	m.mu.Unlock()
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
	for _, c := range cands {
		resJSON, err := m.invoke(ctx, c.p, c.cb.id, string(payloadBytes))
		if err != nil || resJSON == "" || resJSON == "null" {
			continue
		}
		var list []Descriptor
		if strings.HasPrefix(strings.TrimSpace(resJSON), "[") {
			if err := json.Unmarshal([]byte(resJSON), &list); err == nil && len(list) > 0 {
				return list, c.p.Meta.Name, nil
			}
		} else {
			var one Descriptor
			if err := json.Unmarshal([]byte(resJSON), &one); err == nil && one.URL != "" {
				return []Descriptor{one}, c.p.Meta.Name, nil
			}
		}
	}
	return nil, "", nil
}

func (m *Manager) invoke(ctx context.Context, lp *LoadedPlugin, cbID int, payloadJSON string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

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

func (m *Manager) handleHostCall(path, payload string) string {
	switch path {
	case "time.now":
		return envelopeOK(time.Now().UnixMilli())
	case "crypto.md5":
		var p struct{ Input string `json:"input"` }
		_ = json.Unmarshal([]byte(payload), &p)
		sum := md5.Sum([]byte(p.Input))
		return envelopeOK(hex.EncodeToString(sum[:]))
	case "crypto.sha256":
		var p struct{ Input string `json:"input"` }
		_ = json.Unmarshal([]byte(payload), &p)
		sum := sha256.Sum256([]byte(p.Input))
		return envelopeOK(hex.EncodeToString(sum[:]))
	case "crypto.hmacSha256":
		var p struct {
			Key   string `json:"key"`
			Input string `json:"input"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		mac := hmac.New(sha256.New, []byte(p.Key))
		mac.Write([]byte(p.Input))
		return envelopeOK(hex.EncodeToString(mac.Sum(nil)))
	case "crypto.base64Encode":
		var p struct{ Input string `json:"input"` }
		_ = json.Unmarshal([]byte(payload), &p)
		return envelopeOK(base64.StdEncoding.EncodeToString([]byte(p.Input)))
	case "crypto.base64Decode":
		var p struct{ Input string `json:"input"` }
		_ = json.Unmarshal([]byte(payload), &p)
		b, err := base64.StdEncoding.DecodeString(p.Input)
		if err != nil {
			return envelopeErr("invalid", err.Error())
		}
		return envelopeOK(string(b))
	case "http.request":
		var p struct {
			Method  string            `json:"method"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
			Body    string            `json:"body"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("invalid", err.Error())
		}
		u, err := url.Parse(p.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return envelopeErr("security", "only http/https URLs allowed")
		}
		host := strings.ToLower(u.Hostname())
		if host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "169.254.") {
			return envelopeErr("security", "loopback/link-local addresses are blocked")
		}
		if p.Method == "" {
			p.Method = http.MethodGet
		}
		req, err := http.NewRequest(p.Method, p.URL, strings.NewReader(p.Body))
		if err != nil {
			return envelopeErr("invalid", err.Error())
		}
		for k, v := range p.Headers {
			req.Header.Set(k, v)
		}
		resp, err := m.client.Do(req)
		if err != nil {
			return envelopeErr("network", err.Error())
		}
		defer resp.Body.Close()
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		hdrs := make(map[string]string, len(resp.Header))
		for k, v := range resp.Header {
			hdrs[strings.ToLower(k)] = strings.Join(v, ", ")
		}
		return envelopeOK(map[string]any{
			"status":  resp.StatusCode,
			"headers": hdrs,
			"body":    string(bodyBytes),
		})
	default:
		return envelopeErr("unsupported", "unknown host path: "+path)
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

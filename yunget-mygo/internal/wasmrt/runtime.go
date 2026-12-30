package wasmrt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
)

const (
	SupportedABIVersion = 1
	DefaultMemoryPages  = 64 // 4 MiB linear memory cap
	DefaultInvokeTimeout = 5 * time.Second
)

// Config tunes memory and execution limits for a WASM plugin instance.
type Config struct {
	MemoryLimitPages uint32
	InvokeTimeout    time.Duration
}

// HostCallRequest matches the JSON payload emitted by env.yg_host_call inside WASM plugins.
type HostCallRequest struct {
	Cap        string `json:"cap"` // http | fs | account
	URL        string `json:"url,omitempty"`
	Path       string `json:"path,omitempty"`
	ProviderID string `json:"providerId,omitempty"`
	AccountID  string `json:"accountId,omitempty"`
}

// HostCallHandler handles an authorized host call after CapabilityGranter approves it.
type HostCallHandler func(ctx context.Context, req HostCallRequest) ([]byte, error)

// Module wraps a loaded WebAssembly ABI v1 plugin isolated without WASI ambient authority.
type Module struct {
	mu           sync.Mutex
	pluginID     string
	runtime      wazero.Runtime
	mod          api.Module
	fnAlloc      api.Function
	fnFree       api.Function
	fnManifest   api.Function
	fnInvoke     api.Function
	timeout      time.Duration
}

// LoadModule instantiates a WASM plugin with zero WASI imports, bounded linear memory,
// and parameter-level CapabilityGranter mediation for env.yg_host_call.
func LoadModule(
	ctx context.Context,
	pluginID string,
	wasmBytes []byte,
	granter *extkernel.CapabilityGranter,
	handler HostCallHandler,
	cfg Config,
) (*Module, error) {
	if strings.TrimSpace(pluginID) == "" {
		return nil, errors.New("wasmrt: empty pluginID")
	}
	if len(wasmBytes) == 0 {
		return nil, errors.New("wasmrt: empty wasm binary")
	}
	memPages := cfg.MemoryLimitPages
	if memPages == 0 {
		memPages = DefaultMemoryPages
	}
	timeout := cfg.InvokeTimeout
	if timeout <= 0 {
		timeout = DefaultInvokeTimeout
	}

	rCfg := wazero.NewRuntimeConfigInterpreter().
		WithMemoryLimitPages(memPages).
		WithCloseOnContextDone(true)
	rt := wazero.NewRuntimeWithConfig(ctx, rCfg)

	// Register ONLY the single capability-mediated host bridge; NO WASI, NO filesystem, NO network.
	_, err := rt.NewHostModuleBuilder("env").
		NewFunctionBuilder().
		WithFunc(func(callCtx context.Context, m api.Module, reqPtr, reqLen, respPtr, respCap uint32) int32 {
			raw, ok := m.Memory().Read(reqPtr, reqLen)
			if !ok {
				return -1
			}
			var req HostCallRequest
			if err := json.Unmarshal(raw, &req); err != nil {
				return -1
			}
			if granter == nil {
				return -1
			}
			switch strings.ToLower(strings.TrimSpace(req.Cap)) {
			case "http":
				if err := granter.CheckHTTP(pluginID, req.URL); err != nil {
					return -1
				}
			case "fs":
				if err := granter.CheckFS(pluginID, req.Path); err != nil {
					return -1
				}
			case "account":
				if err := granter.CheckAccount(pluginID, req.ProviderID, req.AccountID); err != nil {
					return -1
				}
			default:
				return -1
			}
			var resp []byte
			if handler != nil {
				var herr error
				resp, herr = handler(callCtx, req)
				if herr != nil {
					return -2
				}
			} else {
				resp = []byte(`{"allowed":true}`)
			}
			if uint32(len(resp)) > respCap {
				resp = resp[:respCap]
			}
			if !m.Memory().Write(respPtr, resp) {
				return -3
			}
			return int32(len(resp))
		}).
		Export("yg_host_call").
		Instantiate(ctx)
	if err != nil {
		_ = rt.Close(ctx)
		return nil, fmt.Errorf("wasmrt: instantiate env bridge: %w", err)
	}

	modCfg := wazero.NewModuleConfig().WithName(pluginID)
	mod, err := rt.InstantiateWithConfig(ctx, wasmBytes, modCfg)
	if err != nil {
		_ = rt.Close(ctx)
		return nil, fmt.Errorf("wasmrt: instantiate module %q: %w", pluginID, err)
	}

	fnVer := mod.ExportedFunction("yg_abi_version")
	fnAlloc := mod.ExportedFunction("yg_alloc")
	fnFree := mod.ExportedFunction("yg_free")
	fnManifest := mod.ExportedFunction("yg_manifest")
	fnInvoke := mod.ExportedFunction("yg_invoke")
	if fnVer == nil || fnAlloc == nil || fnFree == nil || fnManifest == nil || fnInvoke == nil {
		_ = rt.Close(ctx)
		return nil, errors.New("wasmrt: missing required ABI v1 exports")
	}

	verRes, err := fnVer.Call(ctx)
	if err != nil || len(verRes) != 1 || int32(verRes[0]) != SupportedABIVersion {
		_ = rt.Close(ctx)
		return nil, fmt.Errorf("wasmrt: unsupported ABI version (err=%v)", err)
	}

	return &Module{
		pluginID:   pluginID,
		runtime:    rt,
		mod:        mod,
		fnAlloc:    fnAlloc,
		fnFree:     fnFree,
		fnManifest: fnManifest,
		fnInvoke:   fnInvoke,
		timeout:    timeout,
	}, nil
}

func (m *Module) Manifest(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	callCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	res, err := m.fnManifest.Call(callCtx)
	if err != nil || len(res) != 1 {
		return "", fmt.Errorf("wasmrt: yg_manifest failed: %w", err)
	}
	return m.readPackedString(res[0])
}

func (m *Module) Invoke(ctx context.Context, op, payloadJSON string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	callCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()

	opPtr, err := m.writeString(callCtx, op)
	if err != nil {
		return "", err
	}
	defer m.freeString(callCtx, opPtr, uint32(len(op)))

	reqPtr, err := m.writeString(callCtx, payloadJSON)
	if err != nil {
		return "", err
	}
	defer m.freeString(callCtx, reqPtr, uint32(len(payloadJSON)))

	res, err := m.fnInvoke.Call(callCtx, uint64(opPtr), uint64(len(op)), uint64(reqPtr), uint64(len(payloadJSON)))
	if err != nil || len(res) != 1 {
		return "", fmt.Errorf("wasmrt: yg_invoke(%s) failed: %w", op, err)
	}
	return m.readPackedString(res[0])
}

func (m *Module) Close(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runtime == nil {
		return nil
	}
	err := m.runtime.Close(ctx)
	m.runtime = nil
	return err
}

func (m *Module) writeString(ctx context.Context, s string) (uint32, error) {
	if len(s) == 0 {
		return 0, nil
	}
	res, err := m.fnAlloc.Call(ctx, uint64(len(s)))
	if err != nil || len(res) != 1 || res[0] == 0 {
		return 0, fmt.Errorf("wasmrt: yg_alloc(%d) failed: %w", len(s), err)
	}
	ptr := uint32(res[0])
	if !m.mod.Memory().Write(ptr, []byte(s)) {
		return 0, fmt.Errorf("wasmrt: linear memory write out of range (ptr=%d len=%d)", ptr, len(s))
	}
	return ptr, nil
}

func (m *Module) freeString(ctx context.Context, ptr, size uint32) {
	if ptr == 0 || size == 0 {
		return
	}
	_, _ = m.fnFree.Call(ctx, uint64(ptr), uint64(size))
}

func (m *Module) readPackedString(packed uint64) (string, error) {
	ptr := uint32(packed >> 32)
	length := uint32(packed & 0xffffffff)
	if length == 0 {
		return "", nil
	}
	data, ok := m.mod.Memory().Read(ptr, length)
	if !ok {
		return "", fmt.Errorf("wasmrt: linear memory read out of range (ptr=%d len=%d)", ptr, length)
	}
	return string(data), nil
}

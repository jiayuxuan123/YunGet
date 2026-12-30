package nativecabi

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/ebitengine/purego"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
)

const (
	SupportedABIVersion = 1
	CrashThreshold      = 2
)

// ExperimentalNativeGate controls access to experimental desktop C-ABI plugins.
//
// Security invariant:
// Default is strictly FALSE (OFF). Plugins, .ygpack archives, CLI flags, environment
// variables, and MCP requests CANNOT override or bypass this gate.
type ExperimentalNativeGate struct {
	mu      sync.RWMutex
	enabled bool
}

func NewExperimentalNativeGate() *ExperimentalNativeGate {
	return &ExperimentalNativeGate{enabled: false}
}

func (g *ExperimentalNativeGate) IsEnabled() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.enabled
}

// SetUserConfirmedEnabled toggles the gate ONLY from explicit interactive user settings.
func (g *ExperimentalNativeGate) SetUserConfirmedEnabled(userExplicit bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.enabled = userExplicit
}

// TryOverrideFromExternal always refuses external attempts (plugin manifest, .ygpack,
// CLI flag, env var, or MCP call) to enable experimental C-ABI loading.
func (g *ExperimentalNativeGate) TryOverrideFromExternal(source string) error {
	return fmt.Errorf("nativecabi: experimental gate cannot be enabled by external source %q", source)
}

// Artifact carries the native DLL path plus mandatory signing & identity metadata.
type Artifact struct {
	PluginID        string
	Path            string
	ExpectedSHA256  string
	KeyID           string
	SignatureBase64 string
}

// LoadedPlugin wraps a verified C-ABI v1 dynamic library loaded via purego (zero CGO).
type LoadedPlugin struct {
	mu        sync.Mutex
	pluginID  string
	handle    uintptr
	fnVersion func() int32
	fnID      func() string
	fnInvoke  func(op, req string, out []byte, outCap int32) int32
}

// Loader enforces the full pre-load gate before touching OS dynamic linking:
//  1. Experimental gate explicitly enabled by user (default OFF, unbypassable externally).
//  2. Cold-start safe mode is NOT active.
//  3. SHA-256 matches expected digest.
//  4. Ed25519 signature verifies against a trusted signing key.
//  5. RevocationStore allows pluginID / keyID / SHA-256.
type Loader struct {
	mu          sync.Mutex
	dataDir     string
	gate        *ExperimentalNativeGate
	trustedKeys map[string]ed25519.PublicKey
	revocations *extkernel.RevocationStore
	crashCounts map[string]int
}

func NewLoader(
	dataDir string,
	gate *ExperimentalNativeGate,
	trustedKeys map[string]ed25519.PublicKey,
	revocations *extkernel.RevocationStore,
) *Loader {
	cp := make(map[string]ed25519.PublicKey, len(trustedKeys))
	for k, v := range trustedKeys {
		cp[k] = v
	}
	return &Loader{
		dataDir:     dataDir,
		gate:        gate,
		trustedKeys: cp,
		revocations: revocations,
		crashCounts: map[string]int{},
	}
}

// VerifyArtifact verifies digest, Ed25519 signature, and revocation status without loading code.
func (l *Loader) VerifyArtifact(art Artifact) (string, error) {
	if strings.TrimSpace(art.PluginID) == "" || strings.TrimSpace(art.Path) == "" {
		return "", errors.New("nativecabi: pluginID and path are required")
	}
	raw, err := os.ReadFile(art.Path)
	if err != nil {
		return "", fmt.Errorf("nativecabi: read artifact: %w", err)
	}
	sum := sha256.Sum256(raw)
	actual := hex.EncodeToString(sum[:])
	if !strings.EqualFold(actual, strings.TrimSpace(art.ExpectedSHA256)) {
		return "", fmt.Errorf("nativecabi: sha256 mismatch (want %s got %s)", art.ExpectedSHA256, actual)
	}
	pub, ok := l.trustedKeys[strings.TrimSpace(art.KeyID)]
	if !ok || len(pub) != ed25519.PublicKeySize {
		return "", fmt.Errorf("nativecabi: untrusted signing keyId %q", art.KeyID)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(art.SignatureBase64))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return "", errors.New("nativecabi: malformed Ed25519 signature")
	}
	if !ed25519.Verify(pub, raw, sig) {
		return "", errors.New("nativecabi: Ed25519 signature verification failed")
	}
	if l.revocations != nil {
		if err := l.revocations.CheckAllowed(art.PluginID, art.KeyID, actual); err != nil {
			return "", fmt.Errorf("nativecabi: blocked by revocation: %w", err)
		}
	}
	return actual, nil
}

// Load runs all security gates and loads the verified C-ABI v1 dynamic library.
func (l *Loader) Load(art Artifact) (*LoadedPlugin, error) {
	if l.gate == nil || !l.gate.IsEnabled() {
		return nil, errors.New("nativecabi: experimental C-ABI gate is disabled by default")
	}
	if sm := extkernel.DetectSafeMode(nil, l.dataDir); sm.Active {
		return nil, fmt.Errorf("nativecabi: safe mode active (%s), refusing native load", sm.Reason)
	}
	if _, err := l.VerifyArtifact(art); err != nil {
		return nil, err
	}
	handle, err := openLibrary(art.Path)
	if err != nil {
		return nil, fmt.Errorf("nativecabi: open library failed: %w", err)
	}
	var fnVer func() int32
	var fnID func() string
	var fnInvoke func(op, req string, out []byte, outCap int32) int32

	purego.RegisterLibFunc(&fnVer, handle, "yg_abi_version")
	purego.RegisterLibFunc(&fnID, handle, "yg_plugin_id")
	purego.RegisterLibFunc(&fnInvoke, handle, "yg_invoke")

	ver := fnVer()
	if ver != SupportedABIVersion {
		_ = closeLibrary(handle)
		return nil, fmt.Errorf("nativecabi: unsupported ABI version %d", ver)
	}
	return &LoadedPlugin{
		pluginID:  art.PluginID,
		handle:    handle,
		fnVersion: fnVer,
		fnID:      fnID,
		fnInvoke:  fnInvoke,
	}, nil
}

// RecordCrash tracks consecutive crashes for a native plugin; after CrashThreshold (2)
// it writes safe_mode.flag so the next cold start enters safe mode automatically.
func (l *Loader) RecordCrash(pluginID, reason string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	id := strings.TrimSpace(pluginID)
	l.crashCounts[id]++
	if l.crashCounts[id] >= CrashThreshold {
		if err := extkernel.EnableSafeModeFlag(l.dataDir, fmt.Sprintf("native_cabi_crash:%s:%s", id, reason)); err != nil {
			return true, err
		}
		return true, nil
	}
	return false, nil
}

func (p *LoadedPlugin) ABIVersion() int32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fnVersion()
}

func (p *LoadedPlugin) ID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fnID()
}

func (p *LoadedPlugin) Invoke(op, reqJSON string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	buf := make([]byte, 64*1024)
	n := p.fnInvoke(op, reqJSON, buf, int32(len(buf)))
	if n < 0 {
		return "", fmt.Errorf("nativecabi: yg_invoke(%s) returned error %d", op, n)
	}
	if int(n) > len(buf) {
		return "", errors.New("nativecabi: output buffer overflow")
	}
	return string(buf[:n]), nil
}

func (p *LoadedPlugin) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handle == 0 {
		return nil
	}
	h := p.handle
	p.handle = 0
	return closeLibrary(h)
}

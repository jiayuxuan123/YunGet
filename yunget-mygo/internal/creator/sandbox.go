package creator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
)

const DefaultWaterfallCapacity = 256

// CreatorModeGate controls experimental AI Creator Mode execution.
//
// Security invariant:
// Defaults strictly to FALSE (OFF). External inputs (plugin manifests, .ygpack archives,
// CLI flags, environment variables, MCP requests, or chat prompts) CANNOT enable or bypass it.
type CreatorModeGate struct {
	mu      sync.RWMutex
	enabled bool
}

func NewCreatorModeGate() *CreatorModeGate {
	return &CreatorModeGate{enabled: false}
}

func (g *CreatorModeGate) IsEnabled() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.enabled
}

// SetUserConfirmedEnabled updates the gate ONLY from explicit interactive host settings.
func (g *CreatorModeGate) SetUserConfirmedEnabled(userExplicit bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.enabled = userExplicit
}

// TryOverrideFromExternal ALWAYS rejects external attempts to enable Creator Mode.
func (g *CreatorModeGate) TryOverrideFromExternal(source string) error {
	return fmt.Errorf("creator_mode_external_override_denied: source %q cannot enable creator mode", source)
}

// WaterfallSpan records one diagnostic step for the Plugin DevTools waterfall panel.
type WaterfallSpan struct {
	Timestamp    int64  `json:"timestamp"`
	PluginID     string `json:"pluginId"`
	Operation    string `json:"operation"`
	Stage        string `json:"stage"`
	DurationMs   int64  `json:"durationMs"`
	Status       string `json:"status"` // ok | denied | error
	DeniedReason string `json:"deniedReason,omitempty"`
}

// DevToolsWaterfall is a bounded ring buffer storing recent extension diagnostic spans.
type DevToolsWaterfall struct {
	mu       sync.Mutex
	capacity int
	spans    []WaterfallSpan
}

func NewDevToolsWaterfall(capacity int) *DevToolsWaterfall {
	if capacity <= 0 {
		capacity = DefaultWaterfallCapacity
	}
	return &DevToolsWaterfall{capacity: capacity}
}

func (w *DevToolsWaterfall) Record(span WaterfallSpan) {
	if span.Timestamp == 0 {
		span.Timestamp = time.Now().UnixMilli()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.spans) >= w.capacity {
		copy(w.spans, w.spans[1:])
		w.spans[len(w.spans)-1] = span
		return
	}
	w.spans = append(w.spans, span)
}

func (w *DevToolsWaterfall) ListByPlugin(pluginID string) []WaterfallSpan {
	pid := strings.TrimSpace(pluginID)
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]WaterfallSpan, 0, len(w.spans))
	for _, s := range w.spans {
		if pid == "" || s.PluginID == pid {
			out = append(out, s)
		}
	}
	return out
}

func (w *DevToolsWaterfall) Summary() map[string]int {
	w.mu.Lock()
	defer w.mu.Unlock()
	res := map[string]int{"total": len(w.spans), "ok": 0, "denied": 0, "error": 0}
	for _, s := range w.spans {
		res[s.Status]++
	}
	return res
}

// FakeAccount represents a synthetic account available strictly inside the Creator Sandbox.
type FakeAccount struct {
	ProviderID  string `json:"providerId"`
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
	Synthetic   bool   `json:"synthetic"`
}

// SandboxRunReport captures the isolated result of running a draft plugin script against synthetic fixtures.
type SandboxRunReport struct {
	PluginID      string   `json:"pluginId"`
	FixtureName   string   `json:"fixtureName"`
	OK            bool     `json:"ok"`
	Providers     []string `json:"providers,omitempty"`
	DurationMs    int64    `json:"durationMs"`
	Error         string   `json:"error,omitempty"`
	UsedSynthetic bool     `json:"usedSynthetic"`
}

// CreatorSandbox runs draft extension scripts strictly against fake accounts and mock fixtures.
// It NEVER attaches real AccountVault credentials, real network access, or untrusted native execution.
type CreatorSandbox struct {
	gate      *CreatorModeGate
	waterfall *DevToolsWaterfall
	aliases   *extkernel.AliasRegistry
	fakeAccts []FakeAccount
}

func NewCreatorSandbox(gate *CreatorModeGate, waterfall *DevToolsWaterfall) *CreatorSandbox {
	if gate == nil {
		gate = NewCreatorModeGate()
	}
	if waterfall == nil {
		waterfall = NewDevToolsWaterfall(DefaultWaterfallCapacity)
	}
	return &CreatorSandbox{
		gate:      gate,
		waterfall: waterfall,
		aliases:   extkernel.NewAliasRegistry(),
		fakeAccts: []FakeAccount{
			{ProviderID: "quark", AccountID: "fake-quark-001", DisplayName: "测试虚构夸克账号", Synthetic: true},
			{ProviderID: "lanzou", AccountID: "fake-lanzou-001", DisplayName: "测试虚构蓝奏账号", Synthetic: true},
		},
	}
}

func (s *CreatorSandbox) Gate() *CreatorModeGate           { return s.gate }
func (s *CreatorSandbox) Waterfall() *DevToolsWaterfall    { return s.waterfall }
func (s *CreatorSandbox) Aliases() *extkernel.AliasRegistry { return s.aliases }

func (s *CreatorSandbox) ListFakeAccounts() []FakeAccount {
	out := make([]FakeAccount, len(s.fakeAccts))
	copy(out, s.fakeAccts)
	return out
}

// ReadRealAccount is unconditionally blocked inside the Creator Sandbox.
func (s *CreatorSandbox) ReadRealAccount(pluginID, providerID, accountID string) error {
	reason := fmt.Sprintf("creator_sandbox_real_account_denied: %s/%s", providerID, accountID)
	s.waterfall.Record(WaterfallSpan{
		PluginID:     pluginID,
		Operation:    "host.read_real_account",
		Stage:        "security_gate",
		Status:       "denied",
		DeniedReason: reason,
	})
	return errors.New(reason)
}

// ExecuteNativeArtifact is unconditionally blocked inside the Creator Sandbox.
func (s *CreatorSandbox) ExecuteNativeArtifact(pluginID, artifactPath string) error {
	reason := fmt.Sprintf("creator_sandbox_untrusted_native_denied: %s", artifactPath)
	s.waterfall.Record(WaterfallSpan{
		PluginID:     pluginID,
		Operation:    "native.exec_untrusted",
		Stage:        "security_gate",
		Status:       "denied",
		DeniedReason: reason,
	})
	return errors.New(reason)
}

// CheckAliasAccess verifies that an alias or redirect_to target NEVER inherits credentials or grants.
func (s *CreatorSandbox) CheckAliasAccess(granter *extkernel.CapabilityGranter, callerID, targetProvider, targetAccount string) error {
	principal := s.aliases.ResolveSecurityPrincipal(callerID)
	if err := granter.CheckAccount(principal, targetProvider, targetAccount); err != nil {
		s.waterfall.Record(WaterfallSpan{
			PluginID:     callerID,
			Operation:    "alias.check_account",
			Stage:        "isolation",
			Status:       "denied",
			DeniedReason: err.Error(),
		})
		return err
	}
	return nil
}

// RunFixtureTest executes a draft JS plugin inside a fresh minimal runtime with NO real account vault.
func (s *CreatorSandbox) RunFixtureTest(ctx context.Context, pluginID, scriptSource, fixtureName string) (*SandboxRunReport, error) {
	if !s.gate.IsEnabled() {
		s.waterfall.Record(WaterfallSpan{
			PluginID:     pluginID,
			Operation:    "creator.run_fixture_test",
			Stage:        "gate",
			Status:       "denied",
			DeniedReason: "creator_mode_disabled",
		})
		return nil, errors.New("creator_mode_disabled: enable Creator Mode explicitly in settings")
	}
	if strings.TrimSpace(pluginID) == "" || strings.TrimSpace(scriptSource) == "" {
		return nil, errors.New("creator: pluginID and scriptSource are required")
	}
	_ = ctx
	start := time.Now()
	pm := plugin.NewManagerMinimal()
	defer pm.UnloadAll()

	// Do NOT attach any real AccountVault or grant network access in fixture sandbox.
	_, err := pm.LoadScript(pluginID, "sandbox://"+pluginID, scriptSource)
	dur := time.Since(start).Milliseconds()
	if err != nil {
		s.waterfall.Record(WaterfallSpan{
			PluginID:     pluginID,
			Operation:    "creator.run_fixture_test",
			Stage:        "eval",
			DurationMs:   dur,
			Status:       "error",
			DeniedReason: err.Error(),
		})
		return &SandboxRunReport{
			PluginID:      pluginID,
			FixtureName:   fixtureName,
			OK:            false,
			DurationMs:    dur,
			Error:         err.Error(),
			UsedSynthetic: true,
		}, nil
	}

	provs := pm.CloudProviders()
	provIDs := make([]string, 0, len(provs))
	for _, p := range provs {
		provIDs = append(provIDs, p.ID)
	}
	s.waterfall.Record(WaterfallSpan{
		PluginID:   pluginID,
		Operation:  "creator.run_fixture_test",
		Stage:      "complete",
		DurationMs: dur,
		Status:     "ok",
	})
	return &SandboxRunReport{
		PluginID:      pluginID,
		FixtureName:   fixtureName,
		OK:            true,
		Providers:     provIDs,
		DurationMs:    dur,
		UsedSynthetic: true,
	}, nil
}

// ValidateManifestJSON checks required fields and rejects untrusted native auto-run flags.
func ValidateManifestJSON(raw []byte) error {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("invalid manifest json: %w", err)
	}
	for _, req := range []string{"id", "name", "version"} {
		v, _ := m[req].(string)
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("manifest missing required field %q", req)
		}
	}
	if auto, _ := m["autoRunNative"].(bool); auto {
		return errors.New("manifest forbidden field: autoRunNative is never permitted")
	}
	return nil
}

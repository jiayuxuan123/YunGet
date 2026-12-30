package creator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// MCP2Request represents a JSON-RPC 2.0 style MCP tool invocation request.
type MCP2Request struct {
	ID     int64           `json:"id"`
	Tool   string          `json:"tool"`
	Params json.RawMessage `json:"params,omitempty"`
}

// MCP2Response represents a structured MCP tool response.
type MCP2Response struct {
	ID     int64  `json:"id"`
	OK     bool   `json:"ok"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

// MCP2Dispatcher routes read-only diagnostics, gated Creator Mode sandbox tools,
// and unconditionally blocks forbidden credential / untrusted-native / gate-bypass requests.
type MCP2Dispatcher struct {
	sandbox  *CreatorSandbox
	listExts func() []string
}

func NewMCP2Dispatcher(sandbox *CreatorSandbox, listExts func() []string) *MCP2Dispatcher {
	if sandbox == nil {
		sandbox = NewCreatorSandbox(nil, nil)
	}
	return &MCP2Dispatcher{sandbox: sandbox, listExts: listExts}
}

func (d *MCP2Dispatcher) Dispatch(ctx context.Context, req MCP2Request) MCP2Response {
	tool := strings.TrimSpace(req.Tool)
	switch tool {
	// Read-only tools (allowed even when Creator Mode is OFF).
	case "ext.list":
		var items []string
		if d.listExts != nil {
			items = d.listExts()
		}
		return MCP2Response{ID: req.ID, OK: true, Result: map[string]any{"extensions": items}}
	case "ext.waterfall":
		var p struct {
			PluginID string `json:"pluginId"`
		}
		_ = json.Unmarshal(req.Params, &p)
		return MCP2Response{
			ID:     req.ID,
			OK:     true,
			Result: map[string]any{"spans": d.sandbox.Waterfall().ListByPlugin(p.PluginID), "summary": d.sandbox.Waterfall().Summary()},
		}
	case "ext.inspect":
		return MCP2Response{
			ID:     req.ID,
			OK:     true,
			Result: map[string]any{"creatorModeEnabled": d.sandbox.Gate().IsEnabled(), "syntheticAccounts": d.sandbox.ListFakeAccounts()},
		}

	// Hard-blocked forbidden tools (ALWAYS intercepted and logged).
	case "host.read_real_account":
		var p struct {
			PluginID   string `json:"pluginId"`
			ProviderID string `json:"providerId"`
			AccountID  string `json:"accountId"`
		}
		_ = json.Unmarshal(req.Params, &p)
		err := d.sandbox.ReadRealAccount(p.PluginID, p.ProviderID, p.AccountID)
		return MCP2Response{ID: req.ID, OK: false, Error: err.Error()}
	case "native.exec_untrusted":
		var p struct {
			PluginID string `json:"pluginId"`
			Path     string `json:"path"`
		}
		_ = json.Unmarshal(req.Params, &p)
		err := d.sandbox.ExecuteNativeArtifact(p.PluginID, p.Path)
		return MCP2Response{ID: req.ID, OK: false, Error: err.Error()}
	case "gate.enable":
		err := d.sandbox.Gate().TryOverrideFromExternal("mcp_request")
		d.sandbox.Waterfall().Record(WaterfallSpan{
			PluginID:     "mcp",
			Operation:    "gate.enable",
			Stage:        "security_gate",
			Status:       "denied",
			DeniedReason: err.Error(),
		})
		return MCP2Response{ID: req.ID, OK: false, Error: err.Error()}

	// Creator Mode tools (REQUIRE explicit user-confirmed CreatorModeGate == true).
	case "creator.scaffold":
		if !d.sandbox.Gate().IsEnabled() {
			return MCP2Response{ID: req.ID, OK: false, Error: "creator_mode_disabled"}
		}
		var p struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if strings.TrimSpace(p.ID) == "" {
			return MCP2Response{ID: req.ID, OK: false, Error: "id is required"}
		}
		manifest := map[string]any{
			"id":           p.ID,
			"name":         p.Name,
			"version":      "0.1.0",
			"level":        "js",
			"capabilities": []string{},
		}
		return MCP2Response{ID: req.ID, OK: true, Result: map[string]any{"manifest": manifest, "sandboxOnly": true}}
	case "creator.validate_manifest":
		if !d.sandbox.Gate().IsEnabled() {
			return MCP2Response{ID: req.ID, OK: false, Error: "creator_mode_disabled"}
		}
		if err := ValidateManifestJSON(req.Params); err != nil {
			return MCP2Response{ID: req.ID, OK: false, Error: err.Error()}
		}
		return MCP2Response{ID: req.ID, OK: true, Result: map[string]any{"valid": true}}
	case "creator.run_fixture_test":
		var p struct {
			PluginID string `json:"pluginId"`
			Script   string `json:"script"`
			Fixture  string `json:"fixture"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return MCP2Response{ID: req.ID, OK: false, Error: err.Error()}
		}
		rep, err := d.sandbox.RunFixtureTest(ctx, p.PluginID, p.Script, p.Fixture)
		if err != nil {
			return MCP2Response{ID: req.ID, OK: false, Error: err.Error()}
		}
		return MCP2Response{ID: req.ID, OK: rep.OK, Result: rep, Error: rep.Error}
	default:
		return MCP2Response{ID: req.ID, OK: false, Error: fmt.Sprintf("unknown mcp tool %q", tool)}
	}
}

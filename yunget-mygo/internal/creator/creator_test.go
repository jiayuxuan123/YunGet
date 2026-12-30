package creator

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
)

func TestCreatorModeGateAndNegativeSecurityBoundaries(t *testing.T) {
	gate := NewCreatorModeGate()
	if gate.IsEnabled() {
		t.Fatal("Creator Mode must default to OFF")
	}
	for _, src := range []string{"plugin_manifest", "ygpack", "cli_flag", "env", "mcp_request", "chat_prompt"} {
		if err := gate.TryOverrideFromExternal(src); err == nil {
			t.Fatalf("external source %q must not bypass CreatorModeGate", src)
		}
	}
	if gate.IsEnabled() {
		t.Fatal("gate must remain OFF after external override attempts")
	}

	wf := NewDevToolsWaterfall(64)
	sb := NewCreatorSandbox(gate, wf)
	mcp := NewMCP2Dispatcher(sb, func() []string { return []string{"quark-demo"} })

	// Read-only allowed while OFF.
	listResp := mcp.Dispatch(context.Background(), MCP2Request{ID: 1, Tool: "ext.list"})
	if !listResp.OK {
		t.Fatalf("ext.list should succeed when OFF: %+v", listResp)
	}
	// Authoring & fixture run blocked while OFF.
	scafOff := mcp.Dispatch(context.Background(), MCP2Request{ID: 2, Tool: "creator.scaffold", Params: json.RawMessage(`{"id":"demo.x","name":"Demo"}`)})
	if scafOff.OK || !strings.Contains(scafOff.Error, "creator_mode_disabled") {
		t.Fatalf("creator.scaffold must be blocked when OFF: %+v", scafOff)
	}
	// MCP gate.enable blocked.
	bypass := mcp.Dispatch(context.Background(), MCP2Request{ID: 3, Tool: "gate.enable"})
	if bypass.OK || gate.IsEnabled() {
		t.Fatalf("MCP gate.enable must be rejected: %+v", bypass)
	}

	// Explicitly enable Creator Mode as user.
	gate.SetUserConfirmedEnabled(true)

	// Real account read ALWAYS intercepted.
	acctResp := mcp.Dispatch(context.Background(), MCP2Request{
		ID:     4,
		Tool:   "host.read_real_account",
		Params: json.RawMessage(`{"pluginId":"draft.ext","providerId":"quark","accountId":"real-user-1"}`),
	})
	if acctResp.OK || !strings.Contains(acctResp.Error, "creator_sandbox_real_account_denied") {
		t.Fatalf("real account read must be 100%% intercepted: %+v", acctResp)
	}

	// Untrusted native execution ALWAYS intercepted.
	nativeResp := mcp.Dispatch(context.Background(), MCP2Request{
		ID:     5,
		Tool:   "native.exec_untrusted",
		Params: json.RawMessage(`{"pluginId":"draft.ext","path":"evil.dll"}`),
	})
	if nativeResp.OK || !strings.Contains(nativeResp.Error, "creator_sandbox_untrusted_native_denied") {
		t.Fatalf("untrusted native execution must be 100%% intercepted: %+v", nativeResp)
	}

	// Cross-source alias / redirect_to MUST NOT inherit canonical grants.
	granter := extkernel.NewCapabilityGranter()
	granter.SetPolicy(extkernel.GrantPolicy{
		PluginID:        "provider.quark",
		AllowedAccounts: map[string][]string{"quark": {"real-acct-1"}},
	})
	if err := sb.Aliases().Register("redirect.quark.alias", "provider.quark", "community-mirror"); err != nil {
		t.Fatalf("register alias: %v", err)
	}
	if err := sb.CheckAliasAccess(granter, "redirect.quark.alias", "quark", "real-acct-1"); err == nil {
		t.Fatal("alias/redirect_to must NOT inherit canonical credentials/grants")
	}

	// Fixture sandbox runs valid draft JS cleanly with zero real vault.
	runResp := mcp.Dispatch(context.Background(), MCP2Request{
		ID:   6,
		Tool: "creator.run_fixture_test",
		Params: json.RawMessage(`{
			"pluginId": "draft.sample",
			"fixture": "basic",
			"script": "plugin.requires({ abiMajor: 2, permissions: [] }); plugin.defineMeta({ id: 'draft.sample', name: 'Draft', version: '0.1.0' }); plugin.registerCloudProvider({ id: 'draft-sample', name: 'Draft', matchPatterns: ['example.test'], parseShare: function() { return { ok: true }; } });"
		}`),
	})
	if !runResp.OK {
		t.Fatalf("fixture test should succeed: %+v", runResp)
	}

	// Confirm waterfall captured denied + ok events.
	sum := wf.Summary()
	if sum["denied"] < 4 || sum["ok"] < 1 {
		t.Fatalf("expected denied>=4 and ok>=1 in waterfall, got %+v", sum)
	}
}

package provider

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

type stubProvider struct {
	meta  ProviderMeta
	match func(string) bool
}

func (s *stubProvider) Meta() ProviderMeta { return s.meta }

func (s *stubProvider) MatchURL(rawURL string) bool {
	if s.match != nil {
		return s.match(rawURL)
	}
	return false
}

func (s *stubProvider) LoginSpec() LoginSpec {
	return LoginSpec{ProviderID: s.meta.ID, Method: "cookie"}
}

func (s *stubProvider) ListDir(_ context.Context, _, _, _ string) (DirPage, error) {
	return DirPage{}, nil
}

func (s *stubProvider) ResolveShare(_ context.Context, shareURL, _ string) (ShareResolution, error) {
	return ShareResolution{ProviderID: s.meta.ID, ShareURL: shareURL}, nil
}

func (s *stubProvider) ResolveDirectLink(_ context.Context, _ string, entry DirEntry) (DirectLinkResult, error) {
	return DirectLinkResult{URL: "https://example.com/" + entry.Name}, nil
}

func TestRegistryPluginOverridesBuiltinAndRestores(t *testing.T) {
	r := NewRegistryWithPureHost(false)
	builtin := &stubProvider{meta: ProviderMeta{ID: "baidu", Name: "Builtin Baidu", Version: "1.0.0", Priority: 100}}
	plugin := &stubProvider{meta: ProviderMeta{ID: "baidu", Name: "Plugin Baidu", Version: "2.0.0", Priority: 100}}

	if err := r.RegisterBuiltin(builtin); err != nil {
		t.Fatalf("RegisterBuiltin failed: %v", err)
	}
	got, ok := r.Get("baidu")
	if !ok || got.Meta().Name != "Builtin Baidu" {
		t.Fatalf("expected built-in provider, got ok=%v meta=%+v", ok, got)
	}

	if err := r.RegisterPlugin(plugin); err != nil {
		t.Fatalf("RegisterPlugin failed: %v", err)
	}
	got, ok = r.Get("baidu")
	if !ok || got.Meta().Name != "Plugin Baidu" {
		t.Fatalf("expected plugin override, got ok=%v meta=%+v", ok, got)
	}

	if !r.Unregister("baidu") {
		t.Fatal("expected unregister to remove plugin override")
	}
	got, ok = r.Get("baidu")
	if !ok || got.Meta().Name != "Builtin Baidu" {
		t.Fatalf("expected built-in fallback after plugin unregister, got ok=%v meta=%+v", ok, got)
	}
}

func TestRegistryURLRoutingAndPriority(t *testing.T) {
	r := NewRegistryWithPureHost(false)
	low := &stubProvider{
		meta: ProviderMeta{
			ID:            "generic-cloud",
			Name:          "Generic",
			Source:        ProviderSourceBuiltin,
			Priority:      50,
			MatchPatterns: []string{"https://*.example.com/s/*"},
		},
	}
	high := &stubProvider{
		meta: ProviderMeta{
			ID:            "fast-cloud",
			Name:          "Fast",
			Source:        ProviderSourceBuiltin,
			Priority:      200,
			MatchPatterns: []string{"https://pan.example.com/s/*"},
		},
	}
	pluginTie := &stubProvider{
		meta: ProviderMeta{
			ID:            "plugin-tie",
			Name:          "PluginTie",
			Source:        ProviderSourcePlugin,
			Priority:      200,
			MatchPatterns: []string{"re:^https://pan\\.example\\.com/s/vip"},
		},
	}
	for _, p := range []*stubProvider{low, high, pluginTie} {
		if err := r.Register(p); err != nil {
			t.Fatalf("Register %s failed: %v", p.meta.ID, err)
		}
	}

	if got, ok := r.ResolveURL("https://other.example.com/s/abc"); !ok || got.Meta().ID != "generic-cloud" {
		t.Fatalf("expected generic-cloud, got ok=%v meta=%+v", ok, got)
	}
	if got, ok := r.ResolveURL("https://pan.example.com/s/123"); !ok || got.Meta().ID != "fast-cloud" {
		t.Fatalf("expected fast-cloud, got ok=%v meta=%+v", ok, got)
	}
	// Tie priority 200: plugin beats built-in.
	if got, ok := r.ResolveURL("https://pan.example.com/s/vip99"); !ok || got.Meta().ID != "plugin-tie" {
		t.Fatalf("expected plugin-tie to win priority tie, got ok=%v meta=%+v", ok, got)
	}
	if _, ok := r.ResolveURL("https://nomatch.invalid/foo"); ok {
		t.Fatal("expected no match for unknown URL")
	}
}

func TestRegistryPureHostBuildMode(t *testing.T) {
	r := NewRegistry()
	if r.IsPureHost() != PureHostBuild {
		t.Fatalf("IsPureHost=%v, want %v", r.IsPureHost(), PureHostBuild)
	}
	builtin := &stubProvider{meta: ProviderMeta{ID: "quark", Name: "Builtin Quark", Priority: 100}}
	plugin := &stubProvider{meta: ProviderMeta{ID: "quark", Name: "Plugin Quark", Priority: 100}}

	err := r.RegisterBuiltin(builtin)
	if PureHostBuild {
		if !errors.Is(err, ErrBuiltinDisabled) {
			t.Fatalf("expected ErrBuiltinDisabled in purehost build, got %v", err)
		}
		if _, ok := r.Get("quark"); ok {
			t.Fatal("built-in should not be registered in purehost build")
		}
	} else if err != nil {
		t.Fatalf("expected RegisterBuiltin success in standard build, got %v", err)
	}

	if err := r.RegisterPlugin(plugin); err != nil {
		t.Fatalf("plugin must still register in both modes: %v", err)
	}
	if got, ok := r.Get("quark"); !ok || got.Meta().Name != "Plugin Quark" {
		t.Fatalf("expected plugin quark active, got ok=%v meta=%+v", ok, got)
	}
}

func TestIsolatedAccountVaultEncryptionIsolationAndExport(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	vault, err := NewIsolatedAccountVault(t.TempDir(), key)
	if err != nil {
		t.Fatalf("NewIsolatedAccountVault failed: %v", err)
	}

	err = vault.PutAccount("provider-a", VaultAccount{
		Summary: AccountSummary{
			AccountID:   "acc1",
			DisplayName: "Alice",
			IsDefault:   true,
		},
		Credentials: map[string]string{
			"cookie": "SECRET_A_TOKEN",
		},
	})
	if err != nil {
		t.Fatalf("PutAccount provider-a failed: %v", err)
	}

	// Cross-provider write mismatch must be rejected.
	err = vault.PutAccount("provider-b", VaultAccount{
		Summary: AccountSummary{
			AccountID:  "acc2",
			ProviderID: "provider-a",
		},
	})
	if !errors.Is(err, ErrCrossNamespaceDenied) {
		t.Fatalf("expected ErrCrossNamespaceDenied, got %v", err)
	}

	// Cross-provider read must not leak provider-a's account.
	if _, err := vault.GetAccount("provider-b", "acc1"); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound for cross-provider read, got %v", err)
	}

	// Disk payload must be AES-256-GCM encrypted (no plaintext secret).
	pathA, err := vault.NamespaceFilePath("provider-a")
	if err != nil {
		t.Fatalf("NamespaceFilePath failed: %v", err)
	}
	rawDisk, err := os.ReadFile(pathA)
	if err != nil {
		t.Fatalf("ReadFile vault failed: %v", err)
	}
	if !strings.HasPrefix(string(rawDisk), vaultFilePrefix) || strings.Contains(string(rawDisk), "SECRET_A_TOKEN") {
		t.Fatalf("vault file is not properly encrypted: %q", string(rawDisk))
	}

	// Swapping provider-a ciphertext into provider-b must fail AAD + derived subkey check.
	pathB, err := vault.NamespaceFilePath("provider-b")
	if err != nil {
		t.Fatalf("NamespaceFilePath b failed: %v", err)
	}
	if err := os.MkdirAll(strings.TrimSuffix(pathB, vaultFileName), 0o700); err != nil {
		t.Fatalf("MkdirAll b failed: %v", err)
	}
	if err := os.WriteFile(pathB, rawDisk, 0o600); err != nil {
		t.Fatalf("WriteFile swapped failed: %v", err)
	}
	if _, err := vault.GetAccount("provider-b", "acc1"); err == nil {
		t.Fatal("expected decryption failure when swapping ciphertext across providers")
	}

	// Export must strip all credentials.
	exported, err := vault.ExportJSON("provider-a")
	if err != nil {
		t.Fatalf("ExportJSON failed: %v", err)
	}
	if strings.Contains(string(exported), "SECRET_A_TOKEN") || strings.Contains(string(exported), "credentials") {
		t.Fatalf("ExportJSON leaked credentials: %s", string(exported))
	}
	if !strings.Contains(string(exported), "Alice") {
		t.Fatalf("ExportJSON missing display name: %s", string(exported))
	}

	// PluginStorageAdapter must stay encrypted, isolated, and unable to read account credentials.
	kvA, err := vault.PluginStorage("provider-a")
	if err != nil {
		t.Fatalf("PluginStorage failed: %v", err)
	}
	if err := kvA.Set("cursor", json.RawMessage(`"page-2"`)); err != nil {
		t.Fatalf("kvA.Set failed: %v", err)
	}
	val, ok, err := kvA.Get("cursor")
	if err != nil || !ok || string(val) != `"page-2"` {
		t.Fatalf("kvA.Get mismatch: ok=%v val=%s err=%v", ok, string(val), err)
	}
	if _, ok, err := kvA.Get("cookie"); err != nil || ok {
		t.Fatalf("plugin storage must not expose account credentials: ok=%v err=%v", ok, err)
	}
}

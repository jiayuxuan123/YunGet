package extkernel

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
)

// GrantPolicy defines parameter-level least-privilege grants for a single extension ID.
type GrantPolicy struct {
	PluginID string `json:"pluginId"`
	// AllowedHTTPHosts allows exact hosts ("api.quark.cn") or leading-dot suffixes (".quark.cn").
	AllowedHTTPHosts []string `json:"allowedHttpHosts,omitempty"`
	// AllowLoopbackForTest should remain false in production; only enabled in isolated local tests.
	AllowLoopbackForTest bool `json:"allowLoopbackForTest,omitempty"`
	// AllowedFSPaths restricts file access to these cleaned directory prefixes.
	AllowedFSPaths []string `json:"allowedFsPaths,omitempty"`
	// AllowedProcesses lists exact executable names or absolute paths allowed for process execution.
	AllowedProcesses []string `json:"allowedProcesses,omitempty"`
	// AllowedAccounts maps providerId -> allowed accountIds (empty slice means deny all).
	AllowedAccounts map[string][]string `json:"allowedAccounts,omitempty"`
}

// CapabilityGranter enforces parameter-level authorization for http/fs/process/account
// calls from JS, WASM, and Sidecar extensions.
type CapabilityGranter struct {
	mu       sync.RWMutex
	policies map[string]GrantPolicy
}

func NewCapabilityGranter() *CapabilityGranter {
	return &CapabilityGranter{policies: map[string]GrantPolicy{}}
}

func (g *CapabilityGranter) SetPolicy(policy GrantPolicy) {
	id := strings.TrimSpace(policy.PluginID)
	if id == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	policy.PluginID = id
	g.policies[id] = policy
}

func (g *CapabilityGranter) GetPolicy(pluginID string) (GrantPolicy, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	p, ok := g.policies[strings.TrimSpace(pluginID)]
	return p, ok
}

func (g *CapabilityGranter) RevokeAll(pluginID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.policies, strings.TrimSpace(pluginID))
}

// CheckHTTP enforces HTTP(S) scheme, SSRF protection (rejecting loopback, private,
// link-local, CGNAT, and reserved IPs unless explicitly opted in for loopback test), and host allowlist.
func (g *CapabilityGranter) CheckHTTP(pluginID, rawURL string) error {
	p, ok := g.GetPolicy(pluginID)
	if !ok || len(p.AllowedHTTPHosts) == 0 {
		return fmt.Errorf("capability denied: plugin %q has no http host grants", pluginID)
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("capability denied: invalid http url %q", rawURL)
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return fmt.Errorf("capability denied: empty host in %q", rawURL)
	}
	if !p.AllowLoopbackForTest {
		if isBlockedHostOrIP(host) {
			return fmt.Errorf("capability denied: host %q is loopback/private/reserved", host)
		}
	}
	for _, pat := range p.AllowedHTTPHosts {
		pat = strings.ToLower(strings.TrimSpace(pat))
		if pat == "" {
			continue
		}
		if pat == host {
			return nil
		}
		if strings.HasPrefix(pat, ".") && (strings.HasSuffix(host, pat) || host == strings.TrimPrefix(pat, ".")) {
			return nil
		}
	}
	return fmt.Errorf("capability denied: plugin %q is not granted http host %q", pluginID, host)
}

// resolveExistingPrefix walks up from path until it finds an existing ancestor,
// evaluates symlinks (and Windows 8.3 short names such as RUNNER~1) on that prefix,
// and re-joins any non-existent trailing path segments.
func resolveExistingPrefix(path string) string {
	cleaned := filepath.Clean(path)
	cur := cleaned
	var missing []string
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			out := resolved
			for i := len(missing) - 1; i >= 0; i-- {
				out = filepath.Join(out, missing[i])
			}
			return out
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cleaned
		}
		missing = append(missing, filepath.Base(cur))
		cur = parent
	}
}

// CheckFS verifies that targetPath stays strictly within one of the plugin's granted directories.
func (g *CapabilityGranter) CheckFS(pluginID, targetPath string) error {
	p, ok := g.GetPolicy(pluginID)
	if !ok || len(p.AllowedFSPaths) == 0 {
		return fmt.Errorf("capability denied: plugin %q has no fs grants", pluginID)
	}
	absTarget, err := filepath.Abs(strings.TrimSpace(targetPath))
	if err != nil {
		return fmt.Errorf("capability denied: invalid path %q: %w", targetPath, err)
	}
	absTarget = resolveExistingPrefix(absTarget)
	for _, root := range p.AllowedFSPaths {
		absRoot, err := filepath.Abs(strings.TrimSpace(root))
		if err != nil {
			continue
		}
		absRoot = resolveExistingPrefix(absRoot)
		rel, err := filepath.Rel(absRoot, absTarget)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return nil
		}
	}
	return fmt.Errorf("capability denied: plugin %q cannot access path %q", pluginID, targetPath)
}

// CheckProcess verifies that execPath/name is explicitly granted to pluginID.
func (g *CapabilityGranter) CheckProcess(pluginID, execPath string) error {
	p, ok := g.GetPolicy(pluginID)
	if !ok || len(p.AllowedProcesses) == 0 {
		return fmt.Errorf("capability denied: plugin %q has no process grants", pluginID)
	}
	target := strings.ToLower(strings.TrimSpace(execPath))
	base := strings.ToLower(filepath.Base(target))
	for _, allowed := range p.AllowedProcesses {
		a := strings.ToLower(strings.TrimSpace(allowed))
		if a == "" {
			continue
		}
		if a == target || a == base {
			return nil
		}
	}
	return fmt.Errorf("capability denied: plugin %q cannot execute %q", pluginID, execPath)
}

// CheckAccount verifies that pluginID is granted access to the specific (providerID, accountID).
// Wildcards are intentionally unsupported to prevent cross-account credential leakage.
func (g *CapabilityGranter) CheckAccount(pluginID, providerID, accountID string) error {
	p, ok := g.GetPolicy(pluginID)
	if !ok || len(p.AllowedAccounts) == 0 {
		return fmt.Errorf("capability denied: plugin %q has no account grants", pluginID)
	}
	prov := strings.ToLower(strings.TrimSpace(providerID))
	acct := strings.TrimSpace(accountID)
	if prov == "" || acct == "" || acct == "*" {
		return errors.New("capability denied: concrete providerId and accountId are required")
	}
	for _, allowed := range p.AllowedAccounts[prov] {
		if strings.TrimSpace(allowed) == acct {
			return nil
		}
	}
	return fmt.Errorf("capability denied: plugin %q cannot access account %s/%s", pluginID, prov, acct)
}

func isBlockedHostOrIP(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || host == "metadata.google.internal" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 0 || ip4[0] >= 224 {
			return true
		}
	}
	return false
}

// ---------- Signed Ed25519 Revocation List ----------

type RevocationPayload struct {
	Version          int               `json:"version"`
	IssuedAt         string            `json:"issuedAt"`
	RevokedKeyIDs    []string          `json:"revokedKeyIds,omitempty"`
	RevokedSHA256    []string          `json:"revokedSha256,omitempty"`
	RevokedPluginIDs []string          `json:"revokedPluginIds,omitempty"`
	Reasons          map[string]string `json:"reasons,omitempty"`
}

type SignedRevocationList struct {
	KeyID        string          `json:"keyId"`
	PayloadBytes json.RawMessage `json:"payload"`
	Signature    string          `json:"signature"`
}

type RevocationStore struct {
	mu          sync.RWMutex
	trustedKeys map[string]ed25519.PublicKey
	current     RevocationPayload
}

func NewRevocationStore(trustedKeys map[string]ed25519.PublicKey) *RevocationStore {
	cp := make(map[string]ed25519.PublicKey, len(trustedKeys))
	for k, v := range trustedKeys {
		cp[k] = v
	}
	return &RevocationStore{trustedKeys: cp}
}

func SignRevocationList(keyID string, priv ed25519.PrivateKey, payload RevocationPayload) (SignedRevocationList, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return SignedRevocationList{}, errors.New("extkernel: invalid ed25519 private key")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return SignedRevocationList{}, err
	}
	sig := ed25519.Sign(priv, raw)
	return SignedRevocationList{
		KeyID:        keyID,
		PayloadBytes: raw,
		Signature:    base64.StdEncoding.EncodeToString(sig),
	}, nil
}

// Apply verifies the Ed25519 signature and monotonic version before activating the revocation list.
func (r *RevocationStore) Apply(signed SignedRevocationList) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	pub, ok := r.trustedKeys[strings.TrimSpace(signed.KeyID)]
	if !ok || len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("extkernel: untrusted revocation keyId %q", signed.KeyID)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signed.Signature))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("extkernel: malformed revocation signature")
	}
	if !ed25519.Verify(pub, signed.PayloadBytes, sig) {
		return errors.New("extkernel: revocation signature verification failed")
	}
	var payload RevocationPayload
	if err := json.Unmarshal(signed.PayloadBytes, &payload); err != nil {
		return fmt.Errorf("extkernel: invalid revocation payload: %w", err)
	}
	if payload.Version < r.current.Version {
		return fmt.Errorf("extkernel: stale revocation version %d < current %d", payload.Version, r.current.Version)
	}
	r.current = payload
	return nil
}

// CheckAllowed returns an error if keyID, artifactSHA256, or pluginID is revoked.
func (r *RevocationStore) CheckAllowed(pluginID, keyID, artifactSHA256 string) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	pid := strings.TrimSpace(pluginID)
	kid := strings.TrimSpace(keyID)
	sha := strings.ToLower(strings.TrimSpace(artifactSHA256))
	for _, x := range r.current.RevokedKeyIDs {
		if kid != "" && strings.EqualFold(strings.TrimSpace(x), kid) {
			return fmt.Errorf("revoked signing key %q: %s", kid, r.current.Reasons[kid])
		}
	}
	for _, x := range r.current.RevokedSHA256 {
		if sha != "" && strings.EqualFold(strings.TrimSpace(x), sha) {
			return fmt.Errorf("revoked artifact digest %q: %s", sha, r.current.Reasons[sha])
		}
	}
	for _, x := range r.current.RevokedPluginIDs {
		if pid != "" && strings.EqualFold(strings.TrimSpace(x), pid) {
			return fmt.Errorf("revoked plugin %q: %s", pid, r.current.Reasons[pid])
		}
	}
	return nil
}

// ---------- Cross-Source Alias Registry (Zero Credential / Permission Inheritance) ----------

type AliasBinding struct {
	AliasID     string `json:"aliasId"`
	CanonicalID string `json:"canonicalId"`
	SourceID    string `json:"sourceId"`
}

// AliasRegistry maps cross-source display/lookup aliases while strictly enforcing that
// an alias NEVER inherits credentials, capability grants, or trust tiers from its target.
type AliasRegistry struct {
	mu      sync.RWMutex
	aliases map[string]AliasBinding
}

func NewAliasRegistry() *AliasRegistry {
	return &AliasRegistry{aliases: map[string]AliasBinding{}}
}

func (a *AliasRegistry) Register(aliasID, canonicalID, sourceID string) error {
	aid := strings.TrimSpace(aliasID)
	cid := strings.TrimSpace(canonicalID)
	if aid == "" || cid == "" || aid == cid {
		return errors.New("extkernel: invalid alias registration")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.aliases[aid] = AliasBinding{AliasID: aid, CanonicalID: cid, SourceID: strings.TrimSpace(sourceID)}
	return nil
}

// ResolveCanonical returns the canonical lookup ID for discovery/routing ONLY.
func (a *AliasRegistry) ResolveCanonical(id string) (string, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	b, ok := a.aliases[strings.TrimSpace(id)]
	if !ok {
		return strings.TrimSpace(id), false
	}
	return b.CanonicalID, true
}

// ResolveSecurityPrincipal ALWAYS returns the caller's own exact ID so cross-source aliases
// NEVER inherit grants, credentials, or trust tiers from the canonical extension.
func (a *AliasRegistry) ResolveSecurityPrincipal(callerID string) string {
	return strings.TrimSpace(callerID)
}

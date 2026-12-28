package provider

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	vaultFilePrefix     = "ygv:v1:"
	vaultMaxIDLen       = 64
	pluginMaxKeyRunes   = 64
	pluginMaxValBytes   = 256 * 1024
	pluginMaxTotalBytes = 4 << 20 // 4 MiB per provider namespace
	vaultFileName       = "vault.enc"
)

var (
	// ErrInvalidKey is returned when the master encryption key is not 32 bytes (AES-256).
	ErrInvalidKey = errors.New("vault: master key must be exactly 32 bytes")
	// ErrInvalidNamespace is returned for malformed providerID or accountID values.
	ErrInvalidNamespace = errors.New("vault: invalid namespace identifier")
	// ErrAccountNotFound is returned when an account does not exist in the specified provider namespace.
	ErrAccountNotFound = errors.New("vault: account not found")
	// ErrCrossNamespaceDenied is returned when an account record's providerID does not match the target namespace.
	ErrCrossNamespaceDenied = errors.New("vault: cross-provider namespace access denied")
	// ErrStorageValidation is returned when a plugin storage key or value violates constraints.
	ErrStorageValidation = errors.New("vault: invalid plugin storage entry")
	// ErrStorageQuotaExceeded is returned when a provider's plugin KV exceeds its quota.
	ErrStorageQuotaExceeded = errors.New("vault: plugin storage quota exceeded")
)

// VaultAccount stores an AccountSummary alongside provider-scoped secret credentials.
type VaultAccount struct {
	Summary     AccountSummary    `json:"summary"`
	Credentials map[string]string `json:"credentials,omitempty"`
}

type namespacePayload struct {
	Version    int                        `json:"version"`
	ProviderID string                     `json:"providerId"`
	Accounts   map[string]VaultAccount    `json:"accounts"`
	PluginKV   map[string]json.RawMessage `json:"pluginKv,omitempty"`
}

// IsolatedAccountVault stores multi-account credentials and isolated plugin KV state
// in separate AES-256-GCM encrypted files per providerID namespace.
// Each namespace derives its own subkey and binds providerID as GCM AAD so ciphertext
// cannot be decrypted or transplanted across providers.
type IsolatedAccountVault struct {
	mu        sync.RWMutex
	baseDir   string
	masterKey []byte
}

// NewIsolatedAccountVault creates a vault backed by baseDir and a 32-byte AES-256 master key.
func NewIsolatedAccountVault(baseDir string, masterKey []byte) (*IsolatedAccountVault, error) {
	dir := strings.TrimSpace(baseDir)
	if dir == "" {
		return nil, errors.New("vault: baseDir is required")
	}
	if len(masterKey) != 32 {
		return nil, ErrInvalidKey
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("vault: create baseDir: %w", err)
	}
	keyCopy := make([]byte, 32)
	copy(keyCopy, masterKey)
	return &IsolatedAccountVault{
		baseDir:   dir,
		masterKey: keyCopy,
	}, nil
}

// NormalizeNamespaceID validates and lowercases a providerID/accountID namespace segment.
// Only ASCII [a-z0-9._-] are permitted (1..64 chars, cannot start with '.' or contain "..").
func NormalizeNamespaceID(raw string) (string, error) {
	id := strings.ToLower(strings.TrimSpace(raw))
	if id == "" || len(id) > vaultMaxIDLen || strings.HasPrefix(id, ".") || strings.Contains(id, "..") {
		return "", fmt.Errorf("%w: %q", ErrInvalidNamespace, raw)
	}
	for i := 0; i < len(id); i++ {
		ch := id[i]
		ok := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '.' || ch == '_' || ch == '-'
		if !ok {
			return "", fmt.Errorf("%w: %q", ErrInvalidNamespace, raw)
		}
	}
	return id, nil
}

func (v *IsolatedAccountVault) deriveNamespaceKey(providerID string) []byte {
	mac := hmac.New(sha256.New, v.masterKey)
	mac.Write([]byte("yunget-vault-ns:v1:"))
	mac.Write([]byte(providerID))
	return mac.Sum(nil)
}

func (v *IsolatedAccountVault) namespaceAAD(providerID string) []byte {
	return []byte("yunget-vault-aad:v1:" + providerID)
}

func (v *IsolatedAccountVault) namespaceFilePath(providerID string) string {
	// Include a short hash suffix so distinct casings/symbols never collide on case-insensitive FS.
	sum := sha256.Sum256([]byte(providerID))
	dirName := providerID + "-" + hex.EncodeToString(sum[:6])
	return filepath.Join(v.baseDir, dirName, vaultFileName)
}

func (v *IsolatedAccountVault) encryptNamespace(providerID string, payload namespacePayload) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(v.deriveNamespaceKey(providerID))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, raw, v.namespaceAAD(providerID))
	encoded := vaultFilePrefix + base64.StdEncoding.EncodeToString(nonce) + ":" + base64.StdEncoding.EncodeToString(ct)
	return []byte(encoded), nil
}

func (v *IsolatedAccountVault) decryptNamespace(providerID string, data []byte) (namespacePayload, error) {
	var empty namespacePayload
	text := strings.TrimSpace(string(data))
	if !strings.HasPrefix(text, vaultFilePrefix) {
		return empty, errors.New("vault: malformed encrypted vault header")
	}
	rest := strings.TrimPrefix(text, vaultFilePrefix)
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 {
		return empty, errors.New("vault: malformed encrypted vault payload")
	}
	nonce, err := base64.StdEncoding.DecodeString(parts[0])
	if err != nil {
		return empty, fmt.Errorf("vault: decode nonce: %w", err)
	}
	ct, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return empty, fmt.Errorf("vault: decode ciphertext: %w", err)
	}
	block, err := aes.NewCipher(v.deriveNamespaceKey(providerID))
	if err != nil {
		return empty, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return empty, err
	}
	plain, err := gcm.Open(nil, nonce, ct, v.namespaceAAD(providerID))
	if err != nil {
		return empty, fmt.Errorf("vault: decrypt namespace %q failed: %w", providerID, err)
	}
	var payload namespacePayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return empty, fmt.Errorf("vault: decode namespace json: %w", err)
	}
	if payload.ProviderID != "" && payload.ProviderID != providerID {
		return empty, ErrCrossNamespaceDenied
	}
	payload.ProviderID = providerID
	if payload.Accounts == nil {
		payload.Accounts = make(map[string]VaultAccount)
	}
	if payload.PluginKV == nil {
		payload.PluginKV = make(map[string]json.RawMessage)
	}
	return payload, nil
}

func (v *IsolatedAccountVault) loadLocked(providerID string) (namespacePayload, error) {
	path := v.namespaceFilePath(providerID)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return namespacePayload{
				Version:    1,
				ProviderID: providerID,
				Accounts:   make(map[string]VaultAccount),
				PluginKV:   make(map[string]json.RawMessage),
			}, nil
		}
		return namespacePayload{}, err
	}
	return v.decryptNamespace(providerID, data)
}

func (v *IsolatedAccountVault) saveLocked(providerID string, payload namespacePayload) error {
	payload.Version = 1
	payload.ProviderID = providerID
	enc, err := v.encryptNamespace(providerID, payload)
	if err != nil {
		return err
	}
	path := v.namespaceFilePath(providerID)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".vault-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(enc); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// NamespaceFilePath returns the encrypted storage path for providerID (for diagnostics/tests).
func (v *IsolatedAccountVault) NamespaceFilePath(providerID string) (string, error) {
	pid, err := NormalizeNamespaceID(providerID)
	if err != nil {
		return "", err
	}
	return v.namespaceFilePath(pid), nil
}

// PutAccount saves or updates an account strictly inside providerID's encrypted namespace.
// If acc.Summary.ProviderID is already set to a different provider, ErrCrossNamespaceDenied is returned.
func (v *IsolatedAccountVault) PutAccount(providerID string, acc VaultAccount) error {
	pid, err := NormalizeNamespaceID(providerID)
	if err != nil {
		return err
	}
	aid, err := NormalizeNamespaceID(acc.Summary.AccountID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(acc.Summary.ProviderID) != "" {
		accPID, err := NormalizeNamespaceID(acc.Summary.ProviderID)
		if err != nil || accPID != pid {
			return ErrCrossNamespaceDenied
		}
	}

	cloned := cloneVaultAccount(acc)
	cloned.Summary.ProviderID = pid
	cloned.Summary.AccountID = aid

	v.mu.Lock()
	defer v.mu.Unlock()
	ns, err := v.loadLocked(pid)
	if err != nil {
		return err
	}
	ns.Accounts[aid] = cloned
	return v.saveLocked(pid, ns)
}

// GetAccount loads an account strictly from providerID's namespace.
func (v *IsolatedAccountVault) GetAccount(providerID, accountID string) (VaultAccount, error) {
	pid, err := NormalizeNamespaceID(providerID)
	if err != nil {
		return VaultAccount{}, err
	}
	aid, err := NormalizeNamespaceID(accountID)
	if err != nil {
		return VaultAccount{}, err
	}

	v.mu.RLock()
	defer v.mu.RUnlock()
	ns, err := v.loadLocked(pid)
	if err != nil {
		return VaultAccount{}, err
	}
	acc, ok := ns.Accounts[aid]
	if !ok {
		return VaultAccount{}, ErrAccountNotFound
	}
	return cloneVaultAccount(acc), nil
}

// GetCredential fetches a single secret value strictly scoped to (providerID, accountID).
func (v *IsolatedAccountVault) GetCredential(providerID, accountID, key string) (string, bool, error) {
	acc, err := v.GetAccount(providerID, accountID)
	if err != nil {
		return "", false, err
	}
	val, ok := acc.Credentials[key]
	return val, ok, nil
}

// DeleteAccount removes accountID strictly from providerID's namespace.
func (v *IsolatedAccountVault) DeleteAccount(providerID, accountID string) error {
	pid, err := NormalizeNamespaceID(providerID)
	if err != nil {
		return err
	}
	aid, err := NormalizeNamespaceID(accountID)
	if err != nil {
		return err
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	ns, err := v.loadLocked(pid)
	if err != nil {
		return err
	}
	if _, ok := ns.Accounts[aid]; !ok {
		return ErrAccountNotFound
	}
	delete(ns.Accounts, aid)
	return v.saveLocked(pid, ns)
}

// ListAccounts returns sorted AccountSummary entries for providerID with all credentials stripped.
func (v *IsolatedAccountVault) ListAccounts(providerID string) ([]AccountSummary, error) {
	pid, err := NormalizeNamespaceID(providerID)
	if err != nil {
		return nil, err
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	ns, err := v.loadLocked(pid)
	if err != nil {
		return nil, err
	}
	out := make([]AccountSummary, 0, len(ns.Accounts))
	for _, acc := range ns.Accounts {
		out = append(out, cloneSummary(acc.Summary))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		return out[i].AccountID < out[j].AccountID
	})
	return out, nil
}

// ExportSummaries returns JSON-safe AccountSummary entries for providerID with all credentials stripped.
func (v *IsolatedAccountVault) ExportSummaries(providerID string) ([]AccountSummary, error) {
	return v.ListAccounts(providerID)
}

// ExportJSON serializes credential-free AccountSummary metadata for providerID.
func (v *IsolatedAccountVault) ExportJSON(providerID string) ([]byte, error) {
	summaries, err := v.ExportSummaries(providerID)
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Version    int              `json:"version"`
		ProviderID string           `json:"providerId"`
		Accounts   []AccountSummary `json:"accounts"`
	}{
		Version:    1,
		ProviderID: strings.ToLower(strings.TrimSpace(providerID)),
		Accounts:   summaries,
	})
}

// PluginStorageAdapter exposes a namespace-scoped encrypted KV interface compatible
// with internal/plugin host storage callbacks (storage.get / set / remove / keys).
// Plugin KV lives in a separate map from account credentials so plugins cannot read raw secrets.
type PluginStorageAdapter struct {
	vault      *IsolatedAccountVault
	providerID string
}

// PluginStorage returns an encrypted KV adapter locked strictly to providerID.
func (v *IsolatedAccountVault) PluginStorage(providerID string) (*PluginStorageAdapter, error) {
	pid, err := NormalizeNamespaceID(providerID)
	if err != nil {
		return nil, err
	}
	return &PluginStorageAdapter{vault: v, providerID: pid}, nil
}

func validatePluginStorageKey(key string) error {
	if key == "" || strings.HasPrefix(key, ".") || utf8.RuneCountInString(key) > pluginMaxKeyRunes {
		return fmt.Errorf("%w: key must be 1..64 chars and not start with '.'", ErrStorageValidation)
	}
	return nil
}

// Get retrieves a JSON value from the adapter's isolated provider namespace.
func (a *PluginStorageAdapter) Get(key string) (json.RawMessage, bool, error) {
	if err := validatePluginStorageKey(key); err != nil {
		return nil, false, err
	}
	a.vault.mu.RLock()
	defer a.vault.mu.RUnlock()
	ns, err := a.vault.loadLocked(a.providerID)
	if err != nil {
		return nil, false, err
	}
	raw, ok := ns.PluginKV[key]
	if !ok {
		return nil, false, nil
	}
	cp := make(json.RawMessage, len(raw))
	copy(cp, raw)
	return cp, true, nil
}

// Set writes a validated JSON value into the adapter's isolated provider namespace.
func (a *PluginStorageAdapter) Set(key string, value json.RawMessage) error {
	if err := validatePluginStorageKey(key); err != nil {
		return err
	}
	if len(value) == 0 || !json.Valid(value) {
		return fmt.Errorf("%w: value must be valid non-empty JSON", ErrStorageValidation)
	}
	if len(value) > pluginMaxValBytes {
		return fmt.Errorf("%w: value exceeded 256 KiB limit", ErrStorageQuotaExceeded)
	}

	a.vault.mu.Lock()
	defer a.vault.mu.Unlock()
	ns, err := a.vault.loadLocked(a.providerID)
	if err != nil {
		return err
	}
	var total int64
	for k, v := range ns.PluginKV {
		if k != key {
			total += int64(len(v))
		}
	}
	if total+int64(len(value)) > pluginMaxTotalBytes {
		return fmt.Errorf("%w: namespace exceeded 4 MiB quota", ErrStorageQuotaExceeded)
	}
	cp := make(json.RawMessage, len(value))
	copy(cp, value)
	ns.PluginKV[key] = cp
	return a.vault.saveLocked(a.providerID, ns)
}

// Remove deletes a key from the adapter's isolated provider namespace.
func (a *PluginStorageAdapter) Remove(key string) (bool, error) {
	if err := validatePluginStorageKey(key); err != nil {
		return false, err
	}
	a.vault.mu.Lock()
	defer a.vault.mu.Unlock()
	ns, err := a.vault.loadLocked(a.providerID)
	if err != nil {
		return false, err
	}
	_, existed := ns.PluginKV[key]
	if !existed {
		return false, nil
	}
	delete(ns.PluginKV, key)
	if err := a.vault.saveLocked(a.providerID, ns); err != nil {
		return false, err
	}
	return true, nil
}

// Keys returns a sorted list of keys in the adapter's isolated provider namespace.
func (a *PluginStorageAdapter) Keys() ([]string, error) {
	a.vault.mu.RLock()
	defer a.vault.mu.RUnlock()
	ns, err := a.vault.loadLocked(a.providerID)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(ns.PluginKV))
	for k := range ns.PluginKV {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, nil
}

func cloneSummary(s AccountSummary) AccountSummary {
	cp := s
	if s.Extra != nil {
		cp.Extra = make(map[string]string, len(s.Extra))
		for k, v := range s.Extra {
			cp.Extra[k] = v
		}
	}
	return cp
}

func cloneVaultAccount(a VaultAccount) VaultAccount {
	cp := VaultAccount{Summary: cloneSummary(a.Summary)}
	if a.Credentials != nil {
		cp.Credentials = make(map[string]string, len(a.Credentials))
		for k, v := range a.Credentials {
			cp.Credentials[k] = v
		}
	}
	return cp
}

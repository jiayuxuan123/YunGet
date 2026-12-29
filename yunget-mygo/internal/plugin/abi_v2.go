package plugin

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

// allCapabilities 定义 ABI v2 宿主公开的完整能力/权限集合（按字典序）。
var allCapabilities = []string{
	"account",
	"crypto",
	"env",
	"fs",
	"http",
	"log",
	"secrets",
	"storage",
	"strategy",
	"time",
	"timer",
	"ui",
	"webview",
}

// NewManagerMinimal 创建严格最小权限默认的插件管理器（仅授予 http / crypto / log / time）。
// storage / env / timer / secrets / account / fs / webview / ui / strategy 均需显式授权。
func NewManagerMinimal() *Manager {
	return &Manager{
		plugins: make(map[string]*LoadedPlugin),
		client:  newSafeHTTPClient(nil),
		grants: map[string]bool{
			"http":   true,
			"crypto": true,
			"log":    true,
			"time":   true,
		},
		pluginGrants: make(map[string]map[string]bool),
		memStorage:   make(map[string]map[string][]byte),
		cookieJars:   make(map[string]map[string]map[string]string),
		accountVault: newMemoryAccountVault(),
		hostVersion:  version.Current,
	}
}

func makePermSet(perms []string) map[string]bool {
	set := make(map[string]bool, len(perms))
	for _, p := range perms {
		p = strings.TrimSpace(p)
		if p != "" {
			set[p] = true
		}
	}
	return set
}

// SetPluginGrants 为指定插件设置分项授权白名单（与 manager.grants 取交集；传空切片表示拒绝全部权限）。
func (m *Manager) SetPluginGrants(pluginID string, perms []string) {
	id := strings.TrimSpace(pluginID)
	if id == "" {
		return
	}
	set := makePermSet(perms)
	m.mu.Lock()
	if m.pluginGrants == nil {
		m.pluginGrants = make(map[string]map[string]bool)
	}
	m.pluginGrants[id] = set
	lp := m.plugins[id]
	m.mu.Unlock()
	if lp != nil {
		lp.permMu.Lock()
		lp.grantMask = set
		lp.permMu.Unlock()
	}
}

// LoadScriptWithGrants 使用显式分项授权加载插件，严格执行 requested ∩ grantedPerms ∩ managerGrants。
func (m *Manager) LoadScriptWithGrants(id, sourceURI, script string, grantedPerms []string) (*LoadedPlugin, error) {
	mask := makePermSet(grantedPerms)
	return m.loadScriptWithMask(id, sourceURI, script, mask)
}

func (m *Manager) isEffectiveGrant(lp *LoadedPlugin, perm string) bool {
	m.mu.Lock()
	mgrAllowed := m.grants[perm]
	var mgrPluginMask map[string]bool
	var hasMgrPluginMask bool
	if lp != nil && m.pluginGrants != nil {
		mgrPluginMask, hasMgrPluginMask = m.pluginGrants[lp.ID]
	}
	m.mu.Unlock()
	if !mgrAllowed {
		return false
	}
	if lp == nil {
		return false
	}
	lp.permMu.RLock()
	lpMask := lp.grantMask
	lp.permMu.RUnlock()
	if lpMask != nil {
		return lpMask[perm]
	}
	if hasMgrPluginMask {
		return mgrPluginMask[perm]
	}
	return true
}

func (m *Manager) hasAccountPermission(lp *LoadedPlugin) bool {
	if lp == nil {
		return false
	}
	return m.hasPermission(lp, "account")
}

func (m *Manager) hasSecretsPermission(lp *LoadedPlugin) bool {
	if lp == nil {
		return false
	}
	return m.hasPermission(lp, "secrets")
}

const internalSecretsSlotID = "__plugin_secrets__"

// HostCapabilities 返回宿主能力快照（不限定单个插件）。
func (m *Manager) HostCapabilities() map[string]any {
	return m.capabilitiesFor(nil)
}

func (m *Manager) capabilitiesFor(lp *LoadedPlugin) map[string]any {
	m.mu.Lock()
	ver := m.hostVersion
	if ver == "" {
		ver = version.Current
	}
	grantsCopy := make(map[string]bool, len(m.grants))
	for k, v := range m.grants {
		grantsCopy[k] = v
	}
	var mgrPluginMask map[string]bool
	var hasMgrPluginMask bool
	if lp != nil && m.pluginGrants != nil {
		mgrPluginMask, hasMgrPluginMask = m.pluginGrants[lp.ID]
	}
	m.mu.Unlock()

	var lpMask map[string]bool
	if lp != nil {
		lp.permMu.RLock()
		lpMask = lp.grantMask
		lp.permMu.RUnlock()
	}

	available := make([]string, len(allCapabilities))
	copy(available, allCapabilities)
	granted := make([]string, 0, len(allCapabilities))
	for _, capName := range allCapabilities {
		if !grantsCopy[capName] {
			continue
		}
		if lp != nil {
			if lpMask != nil && !lpMask[capName] {
				continue
			}
			if lpMask == nil && hasMgrPluginMask && !mgrPluginMask[capName] {
				continue
			}
		}
		granted = append(granted, capName)
	}
	// network 作为 http 的兼容别名，仅当显式授予时出现在 granted 中
	if grantsCopy["network"] {
		allowNet := true
		if lp != nil {
			if lpMask != nil && !lpMask["network"] {
				allowNet = false
			} else if lpMask == nil && hasMgrPluginMask && !mgrPluginMask["network"] {
				allowNet = false
			}
		}
		if allowNet {
			granted = append(granted, "network")
		}
	}
	sort.Strings(granted)

	return map[string]any{
		"abiMajor":        ABIMajor,
		"abiVersion":      ABIVersion,
		"supportedMajors": []int{1, 2},
		"platform":        "windows",
		"hostVersion":     ver,
		"available":       available,
		"granted":         granted,
	}
}

// ---------- AccountVault 多账号凭证隔离接口 ----------

type AccountRecord struct {
	ID         string         `json:"id"`
	Meta       map[string]any `json:"meta,omitempty"`
	Active     bool           `json:"active"`
	Updated    int64          `json:"updated"`
	SecretKeys []string       `json:"secretKeys,omitempty"`
}

type AccountVault interface {
	List(pluginID string) ([]AccountRecord, error)
	GetActive(pluginID string) (*AccountRecord, error)
	GetSecret(pluginID, accountID, key string) (string, bool, error)
	SaveAccount(pluginID, accountID string, meta map[string]any, secrets map[string]string) error
	RemoveAccount(pluginID, accountID string) (bool, error)
}

type memAccountEntry struct {
	meta    map[string]any
	secrets map[string]string
	updated int64
}

type memoryAccountVault struct {
	mu     sync.RWMutex
	data   map[string]map[string]*memAccountEntry // pluginID -> accountID -> entry
	active map[string]string                      // pluginID -> activeAccountID
}

func newMemoryAccountVault() *memoryAccountVault {
	return &memoryAccountVault{
		data:   make(map[string]map[string]*memAccountEntry),
		active: make(map[string]string),
	}
}

func cloneMetaMap(src map[string]any) map[string]any {
	if len(src) == 0 {
		return map[string]any{}
	}
	b, err := json.Marshal(src)
	if err != nil {
		cp := make(map[string]any, len(src))
		for k, v := range src {
			cp[k] = v
		}
		return cp
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func (v *memoryAccountVault) toRecord(accountID string, e *memAccountEntry, activeID string) AccountRecord {
	keys := make([]string, 0, len(e.secrets))
	for k := range e.secrets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return AccountRecord{
		ID:         accountID,
		Meta:       cloneMetaMap(e.meta),
		Active:     accountID == activeID,
		Updated:    e.updated,
		SecretKeys: keys,
	}
}

func (v *memoryAccountVault) List(pluginID string) ([]AccountRecord, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	accts := v.data[pluginID]
	if len(accts) == 0 {
		return []AccountRecord{}, nil
	}
	activeID := v.active[pluginID]
	ids := make([]string, 0, len(accts))
	for id := range accts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]AccountRecord, 0, len(ids))
	for _, id := range ids {
		out = append(out, v.toRecord(id, accts[id], activeID))
	}
	return out, nil
}

func (v *memoryAccountVault) GetActive(pluginID string) (*AccountRecord, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	activeID := v.active[pluginID]
	if activeID == "" {
		return nil, nil
	}
	e, ok := v.data[pluginID][activeID]
	if !ok {
		return nil, nil
	}
	rec := v.toRecord(activeID, e, activeID)
	return &rec, nil
}

func (v *memoryAccountVault) GetSecret(pluginID, accountID, key string) (string, bool, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	accts := v.data[pluginID]
	if accts == nil {
		return "", false, nil
	}
	e := accts[accountID]
	if e == nil {
		return "", false, nil
	}
	val, ok := e.secrets[key]
	return val, ok, nil
}

func (v *memoryAccountVault) SaveAccount(pluginID, accountID string, meta map[string]any, secrets map[string]string) error {
	if strings.TrimSpace(pluginID) == "" {
		return errors.New("pluginID is required")
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" || utf8.RuneCountInString(accountID) > 128 {
		return errors.New("accountId must be 1..128 chars")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	accts := v.data[pluginID]
	if accts == nil {
		accts = make(map[string]*memAccountEntry)
		v.data[pluginID] = accts
	}
	secCopy := make(map[string]string, len(secrets))
	for k, val := range secrets {
		if strings.TrimSpace(k) != "" {
			secCopy[k] = val
		}
	}
	metaCopy := cloneMetaMap(meta)
	accts[accountID] = &memAccountEntry{
		meta:    metaCopy,
		secrets: secCopy,
		updated: time.Now().UnixMilli(),
	}
	if accountID != internalSecretsSlotID {
		if activeFlag, ok := metaCopy["active"].(bool); ok && activeFlag {
			v.active[pluginID] = accountID
		} else if v.active[pluginID] == "" || v.active[pluginID] == internalSecretsSlotID {
			v.active[pluginID] = accountID
		}
	}
	return nil
}

func (v *memoryAccountVault) RemoveAccount(pluginID, accountID string) (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	accts := v.data[pluginID]
	if accts == nil {
		return false, nil
	}
	if _, existed := accts[accountID]; !existed {
		return false, nil
	}
	delete(accts, accountID)
	if v.active[pluginID] == accountID {
		v.active[pluginID] = ""
		if len(accts) > 0 {
			ids := make([]string, 0, len(accts))
			for id := range accts {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			v.active[pluginID] = ids[0]
		}
	}
	return true, nil
}

// SetAccountVault 注入自定义账号凭证存储后端；若为 nil 则回退为默认内存隔离实现。
func (m *Manager) SetAccountVault(v AccountVault) {
	m.accountMu.Lock()
	if v == nil {
		m.accountVault = newMemoryAccountVault()
	} else {
		m.accountVault = v
	}
	m.accountMu.Unlock()
}

func (m *Manager) getAccountVault() AccountVault {
	m.accountMu.Lock()
	defer m.accountMu.Unlock()
	if m.accountVault == nil {
		m.accountVault = newMemoryAccountVault()
	}
	return m.accountVault
}

// ---------- CloudProvider / Strategy / WebView / UiPanel 类型定义 ----------

var allowedCloudProviderCallbacks = map[string]bool{
	"verifyAccount":         true,
	"refreshToken":          true,
	"listDir":               true,
	"searchFiles":           true,
	"resolveShare":          true,
	"getDownloadLink":       true,
	"getDownloadUrl":        true,
	"onRefreshDownloadLink": true,
	"cleanupTemp":           true,
	"fetchQuota":            true,
	"createFolder":          true,
	"renameItem":            true,
	"moveItems":             true,
	"deleteItems":           true,
	"saveShare":             true,
	"startQrLogin":          true,
	"pollQrLogin":           true,
	"sendSmsCode":           true,
	"verifySmsLogin":        true,
}

type CloudProviderSpec struct {
	PluginID      string   `json:"pluginId"`
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Icon          string   `json:"icon,omitempty"`
	MatchPatterns []string `json:"matchPatterns,omitempty"`
	Capabilities  []string `json:"capabilities,omitempty"`
	LoginSpec     any      `json:"loginSpec,omitempty"`
	Priority      int      `json:"priority,omitempty"`
}

type cloudProviderEntry struct {
	spec      CloudProviderSpec
	callbacks map[string]int
}

type StrategyDirective struct {
	PluginID       string            `json:"pluginId,omitempty"`
	Phase          string            `json:"phase"`
	RewriteURL     string            `json:"rewriteUrl,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	MaxConnections int               `json:"maxConnections,omitempty"`
	MinChunkBytes  int64             `json:"minChunkBytes,omitempty"`
	RetryBackoffMs int               `json:"retryBackoffMs,omitempty"`
	Adaptive       *bool             `json:"adaptive,omitempty"`
	RateLimitBps   int64             `json:"rateLimitBps,omitempty"`
	SkipVerify     *bool             `json:"skipVerify,omitempty"`
	Tags           map[string]string `json:"tags,omitempty"`
	Stop           bool              `json:"stop,omitempty"`
	PostActions    []string          `json:"postActions,omitempty"`
	Extra          map[string]any    `json:"extra,omitempty"`
}

type strategyHookEntry struct {
	phase    string // resolver / request / strategy / postProcess
	cbID     int
	priority int
	domains  []string
}

type WebViewScriptSpec struct {
	PluginID  string   `json:"pluginId"`
	ID        string   `json:"id,omitempty"`
	Matches   []string `json:"matches"`
	RunAt     string   `json:"runAt"`
	Script    string   `json:"script"`
	HasBridge bool     `json:"hasBridge"`
	Priority  int      `json:"priority,omitempty"`
}

type webViewScriptEntry struct {
	spec       WebViewScriptSpec
	bridgeCBID int
}

type UiPanelSpec struct {
	PluginID  string `json:"pluginId"`
	ID        string `json:"id"`
	Slot      string `json:"slot"`
	Title     string `json:"title"`
	Priority  int    `json:"priority,omitempty"`
	HasAction bool   `json:"hasAction"`
}

type uiPanelEntry struct {
	spec       UiPanelSpec
	renderCBID int
	actionCBID int
}

// ---------- ABI v2 注册处理 ----------

func (m *Manager) handleRegisterV2(lp *LoadedPlugin, kind string, cbID int, optsJSON string) (string, bool) {
	switch kind {
	case "fileHandler":
		var opts struct {
			Priority int `json:"priority"`
		}
		_ = json.Unmarshal([]byte(optsJSON), &opts)
		cb := registeredCB{id: cbID, priority: opts.Priority}
		lp.fileHandlerCBs = append(lp.fileHandlerCBs, cb)
		lp.FileHandlers = len(lp.fileHandlerCBs)
		return envelopeOK(map[string]any{
			"handle":   cb.id,
			"kind":     kind,
			"priority": cb.priority,
		}), true

	case "cloudProvider":
		var opts struct {
			ID            string         `json:"id"`
			Name          string         `json:"name"`
			Icon          string         `json:"icon"`
			MatchPatterns []string       `json:"matchPatterns"`
			Capabilities  []string       `json:"capabilities"`
			LoginSpec     any            `json:"loginSpec"`
			Priority      int            `json:"priority"`
			Callbacks     map[string]int `json:"callbacks"`
		}
		if err := json.Unmarshal([]byte(optsJSON), &opts); err != nil {
			return envelopeErr("validation", "invalid cloudProvider spec: "+err.Error()), true
		}
		opts.ID = strings.TrimSpace(opts.ID)
		opts.Name = strings.TrimSpace(opts.Name)
		if opts.ID == "" || opts.Name == "" {
			return envelopeErr("validation", "cloudProvider requires non-empty id and name"), true
		}
		cbs := make(map[string]int, len(opts.Callbacks))
		for k, id := range opts.Callbacks {
			if allowedCloudProviderCallbacks[k] && id > 0 {
				cbs[k] = id
			}
		}
		spec := CloudProviderSpec{
			PluginID:      lp.ID,
			ID:            opts.ID,
			Name:          opts.Name,
			Icon:          opts.Icon,
			MatchPatterns: opts.MatchPatterns,
			Capabilities:  opts.Capabilities,
			LoginSpec:     opts.LoginSpec,
			Priority:      opts.Priority,
		}
		lp.cloudProviders = append(lp.cloudProviders, cloudProviderEntry{spec: spec, callbacks: cbs})
		lp.CloudProviders = len(lp.cloudProviders)
		return envelopeOK(map[string]any{"id": opts.ID, "kind": kind}), true

	case "resolverLayer", "requestLayer", "strategyLayer", "postProcessLayer":
		switch kind {
		case "resolverLayer":
			// 同 linkParser 一样无需额外 strategy 权限
		case "postProcessLayer":
			if !m.isEffectiveGrant(lp, "strategy") && !m.isEffectiveGrant(lp, "fs") {
				return envelopeErr("permission", "permission denied: registerPostProcessLayer requires strategy or fs grant"), true
			}
		default:
			if !m.isEffectiveGrant(lp, "strategy") {
				return envelopeErr("permission", "permission denied: plugin requires strategy grant"), true
			}
		}
		var opts struct {
			Priority int      `json:"priority"`
			Domains  []string `json:"domains"`
		}
		_ = json.Unmarshal([]byte(optsJSON), &opts)
		phase := normalizeStrategyPhase(kind)
		normDomains := make([]string, 0, len(opts.Domains))
		for _, d := range opts.Domains {
			d = strings.ToLower(strings.TrimSpace(d))
			if d != "" {
				normDomains = append(normDomains, d)
			}
		}
		lp.strategyHooks = append(lp.strategyHooks, strategyHookEntry{
			phase:    phase,
			cbID:     cbID,
			priority: opts.Priority,
			domains:  normDomains,
		})
		lp.StrategyHooks = len(lp.strategyHooks)
		return envelopeOK(map[string]any{"handle": cbID, "kind": kind, "phase": phase}), true

	case "webViewScript":
		if !m.isEffectiveGrant(lp, "webview") {
			return envelopeErr("permission", "permission denied: plugin requires webview grant"), true
		}
		var opts struct {
			ID         string   `json:"id"`
			Matches    []string `json:"matches"`
			RunAt      string   `json:"runAt"`
			Script     string   `json:"script"`
			BridgeCBID int      `json:"bridgeCbId"`
			Priority   int      `json:"priority"`
		}
		if err := json.Unmarshal([]byte(optsJSON), &opts); err != nil {
			return envelopeErr("validation", "invalid webViewScript spec: "+err.Error()), true
		}
		if len(opts.Matches) == 0 {
			return envelopeErr("validation", "webViewScript requires non-empty matches"), true
		}
		if strings.TrimSpace(opts.Script) == "" {
			return envelopeErr("validation", "webViewScript requires non-empty script"), true
		}
		if len(opts.Script) > 256*1024 {
			return envelopeErr("limit", "webViewScript exceeds 256 KiB limit"), true
		}
		runAt := strings.TrimSpace(opts.RunAt)
		switch runAt {
		case "document_start", "document_end", "document_idle":
		default:
			runAt = "document_idle"
		}
		scriptID := strings.TrimSpace(opts.ID)
		if scriptID == "" {
			scriptID = fmt.Sprintf("%s:wv:%d", lp.ID, len(lp.webViewScripts)+1)
		}
		spec := WebViewScriptSpec{
			PluginID:  lp.ID,
			ID:        scriptID,
			Matches:   opts.Matches,
			RunAt:     runAt,
			Script:    opts.Script,
			HasBridge: opts.BridgeCBID > 0,
			Priority:  opts.Priority,
		}
		lp.webViewScripts = append(lp.webViewScripts, webViewScriptEntry{spec: spec, bridgeCBID: opts.BridgeCBID})
		lp.WebViewScripts = len(lp.webViewScripts)
		return envelopeOK(map[string]any{"id": scriptID, "kind": kind}), true

	case "uiPanel":
		if !m.isEffectiveGrant(lp, "ui") {
			return envelopeErr("permission", "permission denied: plugin requires ui grant"), true
		}
		var opts struct {
			ID         string `json:"id"`
			Slot       string `json:"slot"`
			Title      string `json:"title"`
			Priority   int    `json:"priority"`
			ActionCBID int    `json:"actionCbId"`
		}
		if err := json.Unmarshal([]byte(optsJSON), &opts); err != nil {
			return envelopeErr("validation", "invalid uiPanel spec: "+err.Error()), true
		}
		opts.Slot = strings.TrimSpace(opts.Slot)
		opts.Title = strings.TrimSpace(opts.Title)
		if opts.Slot == "" || opts.Title == "" {
			return envelopeErr("validation", "uiPanel requires non-empty slot and title"), true
		}
		panelID := strings.TrimSpace(opts.ID)
		if panelID == "" {
			panelID = fmt.Sprintf("%s:%s", lp.ID, opts.Slot)
		}
		spec := UiPanelSpec{
			PluginID:  lp.ID,
			ID:        panelID,
			Slot:      opts.Slot,
			Title:     opts.Title,
			Priority:  opts.Priority,
			HasAction: opts.ActionCBID > 0,
		}
		lp.uiPanels = append(lp.uiPanels, uiPanelEntry{
			spec:       spec,
			renderCBID: cbID,
			actionCBID: opts.ActionCBID,
		})
		lp.UiPanels = len(lp.uiPanels)
		return envelopeOK(map[string]any{"id": panelID, "slot": opts.Slot, "kind": kind}), true
	}
	return "", false
}

// ---------- ABI v2 Host 调用处理 ----------

func decodeAnyBase64(s string) ([]byte, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, nil
	}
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
	return b, err
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	padLen := blockSize - (len(data) % blockSize)
	out := make([]byte, len(data)+padLen)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(padLen)
	}
	return out
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, errors.New("invalid padded data length")
	}
	padLen := int(data[len(data)-1])
	if padLen < 1 || padLen > blockSize || padLen > len(data) {
		return nil, errors.New("invalid pkcs7 padding")
	}
	for i := len(data) - padLen; i < len(data); i++ {
		if data[i] != byte(padLen) {
			return nil, errors.New("invalid pkcs7 padding byte")
		}
	}
	return data[:len(data)-padLen], nil
}

func normalizeCookieDomain(raw string) (string, bool) {
	d := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "."))
	if d == "" || len(d) > 253 || strings.ContainsAny(d, " \t\r\n;/\\") {
		return "", false
	}
	return d, true
}

func (m *Manager) handleHostCallV2(lp *LoadedPlugin, path, payload string) (string, bool) {
	switch path {
	case "host.capabilities":
		return envelopeOK(m.capabilitiesFor(lp)), true

	case "http.batch":
		if !m.hasHTTPPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted network/http permission"), true
		}
		var p struct {
			Requests       []json.RawMessage `json:"requests"`
			MaxConcurrency *int              `json:"maxConcurrency"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		const (
			maxBatchRequests    = 16
			maxBatchConcurrency = 4
		)
		if len(p.Requests) > maxBatchRequests {
			return envelopeErr("limit", fmt.Sprintf("http.batch exceeded %d requests limit", maxBatchRequests)), true
		}
		if len(p.Requests) == 0 {
			return envelopeOK([]any{}), true
		}
		conc := maxBatchConcurrency
		if p.MaxConcurrency != nil {
			conc = *p.MaxConcurrency
			if conc < 1 {
				conc = 1
			}
			if conc > maxBatchConcurrency {
				conc = maxBatchConcurrency
			}
		}
		if conc > len(p.Requests) {
			conc = len(p.Requests)
		}
		results := make([]map[string]any, len(p.Requests))
		sem := make(chan struct{}, conc)
		var wg sync.WaitGroup
		for i, rawReq := range p.Requests {
			wg.Add(1)
			go func(idx int, reqJSON json.RawMessage) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				data, code, msg := m.executeHTTPRequest(lp, reqJSON)
				if code != "" {
					results[idx] = map[string]any{
						"ok":    false,
						"error": map[string]string{"code": code, "message": msg},
					}
				} else {
					results[idx] = map[string]any{
						"ok":   true,
						"data": data,
					}
				}
			}(i, rawReq)
		}
		wg.Wait()
		return envelopeOK(results), true

	case "cookie.get":
		if !m.hasHTTPPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted network/http permission"), true
		}
		var p struct {
			Domain string `json:"domain"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		domain, ok := normalizeCookieDomain(p.Domain)
		if !ok {
			return envelopeErr("validation", "invalid cookie domain"), true
		}
		m.cookieMu.Lock()
		jar := m.cookieJars[lp.ID]
		src := jar[domain]
		out := make(map[string]string, len(src))
		for k, v := range src {
			out[k] = v
		}
		m.cookieMu.Unlock()
		return envelopeOK(out), true

	case "cookie.set":
		if !m.hasHTTPPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted network/http permission"), true
		}
		var p struct {
			Domain string `json:"domain"`
			Name   string `json:"name"`
			Value  string `json:"value"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		domain, ok := normalizeCookieDomain(p.Domain)
		if !ok {
			return envelopeErr("validation", "invalid cookie domain"), true
		}
		name := strings.TrimSpace(p.Name)
		if name == "" || strings.ContainsAny(name, " \t\r\n;=") {
			return envelopeErr("validation", "invalid cookie name"), true
		}
		if strings.ContainsAny(p.Value, "\r\n\x00") || len(p.Value) > 8192 {
			return envelopeErr("validation", "invalid cookie value"), true
		}
		m.cookieMu.Lock()
		if m.cookieJars == nil {
			m.cookieJars = make(map[string]map[string]map[string]string)
		}
		jar := m.cookieJars[lp.ID]
		if jar == nil {
			jar = make(map[string]map[string]string)
			m.cookieJars[lp.ID] = jar
		}
		domMap := jar[domain]
		if domMap == nil {
			domMap = make(map[string]string)
			jar[domain] = domMap
		}
		domMap[name] = p.Value
		m.cookieMu.Unlock()
		return envelopeOK(map[string]any{"ok": true}), true

	case "cookie.remove":
		if !m.hasHTTPPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted network/http permission"), true
		}
		var p struct {
			Domain string `json:"domain"`
			Name   string `json:"name"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		domain, ok := normalizeCookieDomain(p.Domain)
		if !ok {
			return envelopeErr("validation", "invalid cookie domain"), true
		}
		m.cookieMu.Lock()
		removed := false
		if domMap := m.cookieJars[lp.ID][domain]; domMap != nil {
			if _, existed := domMap[p.Name]; existed {
				delete(domMap, p.Name)
				removed = true
			}
		}
		m.cookieMu.Unlock()
		return envelopeOK(map[string]any{"removed": removed}), true

	case "cookie.clear":
		if !m.hasHTTPPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted network/http permission"), true
		}
		var p struct {
			Domain string `json:"domain"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		m.cookieMu.Lock()
		cleared := 0
		if jar := m.cookieJars[lp.ID]; jar != nil {
			if strings.TrimSpace(p.Domain) == "" {
				for _, dm := range jar {
					cleared += len(dm)
				}
				delete(m.cookieJars, lp.ID)
			} else if domain, ok := normalizeCookieDomain(p.Domain); ok {
				cleared = len(jar[domain])
				delete(jar, domain)
			} else {
				m.cookieMu.Unlock()
				return envelopeErr("validation", "invalid cookie domain"), true
			}
		}
		m.cookieMu.Unlock()
		return envelopeOK(map[string]any{"cleared": cleared}), true

	case "crypto.base64DecodeText":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission"), true
		}
		var p struct {
			Input string `json:"input"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		b, err := decodeAnyBase64(p.Input)
		if err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		if len(b) > maxCryptoBytes {
			return envelopeErr("limit", "crypto input exceeded 8 MiB limit"), true
		}
		return envelopeOK(string(b)), true

	case "crypto.utf8Encode":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission"), true
		}
		var p struct {
			Input string `json:"input"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		b := []byte(p.Input)
		if len(b) > maxCryptoBytes {
			return envelopeErr("limit", "crypto input exceeded 8 MiB limit"), true
		}
		return envelopeOK(base64.StdEncoding.EncodeToString(b)), true

	case "crypto.utf8Decode":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission"), true
		}
		var p struct {
			Input string `json:"input"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		b, err := decodeAnyBase64(p.Input)
		if err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		if len(b) > maxCryptoBytes {
			return envelopeErr("limit", "crypto input exceeded 8 MiB limit"), true
		}
		return envelopeOK(string(b)), true

	case "crypto.urlEncode":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission"), true
		}
		var p struct {
			Input string `json:"input"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		if len(p.Input) > maxCryptoBytes {
			return envelopeErr("limit", "crypto input exceeded 8 MiB limit"), true
		}
		return envelopeOK(url.QueryEscape(p.Input)), true

	case "crypto.urlDecode":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission"), true
		}
		var p struct {
			Input string `json:"input"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		if len(p.Input) > maxCryptoBytes {
			return envelopeErr("limit", "crypto input exceeded 8 MiB limit"), true
		}
		out, err := url.QueryUnescape(p.Input)
		if err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		return envelopeOK(out), true

	case "crypto.aesGcmEncrypt":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission"), true
		}
		var p struct {
			KeyBase64   string `json:"keyB64"`
			IVBase64    string `json:"ivB64"`
			PlainBase64 string `json:"plainB64"`
			AADBase64   string `json:"aadB64"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		key, err := decodeAnyBase64(p.KeyBase64)
		if err != nil || (len(key) != 16 && len(key) != 24 && len(key) != 32) {
			return envelopeErr("validation", "aesGcmEncrypt requires 16/24/32 byte base64 key"), true
		}
		iv, err := decodeAnyBase64(p.IVBase64)
		if err != nil || len(iv) != 12 {
			return envelopeErr("validation", "aesGcmEncrypt requires 12 byte base64 iv"), true
		}
		plain, err := decodeAnyBase64(p.PlainBase64)
		if err != nil {
			return envelopeErr("validation", "invalid plainB64: "+err.Error()), true
		}
		if len(plain) > maxCryptoBytes {
			return envelopeErr("limit", "crypto input exceeded 8 MiB limit"), true
		}
		var aad []byte
		if strings.TrimSpace(p.AADBase64) != "" {
			aad, err = decodeAnyBase64(p.AADBase64)
			if err != nil {
				return envelopeErr("validation", "invalid aadB64: "+err.Error()), true
			}
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return envelopeErr("crypto", err.Error()), true
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return envelopeErr("crypto", err.Error()), true
		}
		sealed := gcm.Seal(nil, iv, plain, aad)
		b64 := base64.StdEncoding.EncodeToString(sealed)
		tag := sealed[len(sealed)-gcm.Overhead():]
		return envelopeOK(map[string]any{
			"cipherBase64": b64,
			"base64":       b64,
			"tagBase64":    base64.StdEncoding.EncodeToString(tag),
		}), true

	case "crypto.aesGcmDecrypt":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission"), true
		}
		var p struct {
			KeyBase64    string `json:"keyB64"`
			IVBase64     string `json:"ivB64"`
			CipherBase64 string `json:"cipherB64"`
			AADBase64    string `json:"aadB64"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		key, err := decodeAnyBase64(p.KeyBase64)
		if err != nil || (len(key) != 16 && len(key) != 24 && len(key) != 32) {
			return envelopeErr("validation", "aesGcmDecrypt requires 16/24/32 byte base64 key"), true
		}
		iv, err := decodeAnyBase64(p.IVBase64)
		if err != nil || len(iv) != 12 {
			return envelopeErr("validation", "aesGcmDecrypt requires 12 byte base64 iv"), true
		}
		ct, err := decodeAnyBase64(p.CipherBase64)
		if err != nil {
			return envelopeErr("validation", "invalid cipherB64: "+err.Error()), true
		}
		if len(ct) > maxCryptoBytes {
			return envelopeErr("limit", "crypto input exceeded 8 MiB limit"), true
		}
		var aad []byte
		if strings.TrimSpace(p.AADBase64) != "" {
			aad, err = decodeAnyBase64(p.AADBase64)
			if err != nil {
				return envelopeErr("validation", "invalid aadB64: "+err.Error()), true
			}
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return envelopeErr("crypto", err.Error()), true
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return envelopeErr("crypto", err.Error()), true
		}
		if len(ct) < gcm.Overhead() {
			return envelopeErr("validation", "ciphertext shorter than GCM tag"), true
		}
		plain, err := gcm.Open(nil, iv, ct, aad)
		if err != nil {
			return envelopeErr("crypto", "aes-gcm decrypt failed: "+err.Error()), true
		}
		b64 := base64.StdEncoding.EncodeToString(plain)
		return envelopeOK(map[string]any{
			"plainBase64": b64,
			"base64":      b64,
			"text":        string(plain),
		}), true

	case "crypto.aesCbcEncrypt":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission"), true
		}
		var p struct {
			KeyBase64   string `json:"keyB64"`
			IVBase64    string `json:"ivB64"`
			PlainBase64 string `json:"plainB64"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		key, err := decodeAnyBase64(p.KeyBase64)
		if err != nil || (len(key) != 16 && len(key) != 24 && len(key) != 32) {
			return envelopeErr("validation", "aesCbcEncrypt requires 16/24/32 byte base64 key"), true
		}
		iv, err := decodeAnyBase64(p.IVBase64)
		if err != nil || len(iv) != aes.BlockSize {
			return envelopeErr("validation", "aesCbcEncrypt requires 16 byte base64 iv"), true
		}
		plain, err := decodeAnyBase64(p.PlainBase64)
		if err != nil {
			return envelopeErr("validation", "invalid plainB64: "+err.Error()), true
		}
		if len(plain) > maxCryptoBytes {
			return envelopeErr("limit", "crypto input exceeded 8 MiB limit"), true
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return envelopeErr("crypto", err.Error()), true
		}
		padded := pkcs7Pad(plain, aes.BlockSize)
		ct := make([]byte, len(padded))
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, padded)
		b64 := base64.StdEncoding.EncodeToString(ct)
		return envelopeOK(map[string]any{
			"cipherBase64": b64,
			"base64":       b64,
		}), true

	case "crypto.aesCbcDecrypt":
		if !m.hasPermission(lp, "crypto") {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted crypto permission"), true
		}
		var p struct {
			KeyBase64    string `json:"keyB64"`
			IVBase64     string `json:"ivB64"`
			CipherBase64 string `json:"cipherB64"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		key, err := decodeAnyBase64(p.KeyBase64)
		if err != nil || (len(key) != 16 && len(key) != 24 && len(key) != 32) {
			return envelopeErr("validation", "aesCbcDecrypt requires 16/24/32 byte base64 key"), true
		}
		iv, err := decodeAnyBase64(p.IVBase64)
		if err != nil || len(iv) != aes.BlockSize {
			return envelopeErr("validation", "aesCbcDecrypt requires 16 byte base64 iv"), true
		}
		ct, err := decodeAnyBase64(p.CipherBase64)
		if err != nil {
			return envelopeErr("validation", "invalid cipherB64: "+err.Error()), true
		}
		if len(ct) == 0 || len(ct)%aes.BlockSize != 0 {
			return envelopeErr("validation", "ciphertext length must be a non-zero multiple of 16"), true
		}
		if len(ct) > maxCryptoBytes {
			return envelopeErr("limit", "crypto input exceeded 8 MiB limit"), true
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return envelopeErr("crypto", err.Error()), true
		}
		plainBuf := make([]byte, len(ct))
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(plainBuf, ct)
		plain, err := pkcs7Unpad(plainBuf, aes.BlockSize)
		if err != nil {
			return envelopeErr("crypto", err.Error()), true
		}
		b64 := base64.StdEncoding.EncodeToString(plain)
		return envelopeOK(map[string]any{
			"plainBase64": b64,
			"base64":      b64,
			"text":        string(plain),
		}), true

	case "account.list":
		if !m.hasAccountPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted account permission"), true
		}
		list, err := m.getAccountVault().List(lp.ID)
		if err != nil {
			return envelopeErr("internal", err.Error()), true
		}
		filtered := make([]AccountRecord, 0, len(list))
		for _, rec := range list {
			if rec.ID == internalSecretsSlotID {
				continue
			}
			filtered = append(filtered, rec)
		}
		return envelopeOK(filtered), true

	case "account.getActive":
		if !m.hasAccountPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted account permission"), true
		}
		rec, err := m.getAccountVault().GetActive(lp.ID)
		if err != nil {
			return envelopeErr("internal", err.Error()), true
		}
		if rec != nil && rec.ID == internalSecretsSlotID {
			return envelopeOK(nil), true
		}
		return envelopeOK(rec), true

	case "account.getSecret":
		if !m.hasAccountPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted account permission"), true
		}
		var p struct {
			AccountID string `json:"accountId"`
			Key       string `json:"key"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		if strings.TrimSpace(p.AccountID) == "" || strings.TrimSpace(p.AccountID) == internalSecretsSlotID || strings.TrimSpace(p.Key) == "" {
			return envelopeErr("validation", "accountId and key are required"), true
		}
		val, found, err := m.getAccountVault().GetSecret(lp.ID, p.AccountID, p.Key)
		if err != nil {
			return envelopeErr("internal", err.Error()), true
		}
		if !found {
			return envelopeOK(nil), true
		}
		return envelopeOK(val), true

	case "account.saveAccount":
		if !m.hasAccountPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted account permission"), true
		}
		var p struct {
			AccountID string            `json:"accountId"`
			Meta      map[string]any    `json:"meta"`
			Secrets   map[string]string `json:"secrets"`
			SetActive *bool             `json:"setActive"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		if strings.TrimSpace(p.AccountID) == internalSecretsSlotID {
			return envelopeErr("validation", "reserved accountId"), true
		}
		if p.SetActive != nil && *p.SetActive {
			if p.Meta == nil {
				p.Meta = map[string]any{}
			}
			p.Meta["active"] = true
		}
		if err := m.getAccountVault().SaveAccount(lp.ID, p.AccountID, p.Meta, p.Secrets); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		return envelopeOK(map[string]any{"ok": true, "accountId": strings.TrimSpace(p.AccountID)}), true

	case "account.setActive":
		if !m.hasAccountPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted account permission"), true
		}
		var p struct {
			AccountID string `json:"accountId"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		accID := strings.TrimSpace(p.AccountID)
		if accID == "" || accID == internalSecretsSlotID {
			return envelopeErr("validation", "accountId is required"), true
		}
		list, err := m.getAccountVault().List(lp.ID)
		if err != nil {
			return envelopeErr("internal", err.Error()), true
		}
		var found *AccountRecord
		for i := range list {
			if list[i].ID == accID {
				found = &list[i]
				break
			}
		}
		if found == nil {
			return envelopeOK(false), true
		}
		meta := cloneMetaMap(found.Meta)
		meta["active"] = true
		secs := make(map[string]string, len(found.SecretKeys))
		for _, k := range found.SecretKeys {
			if v, ok, gerr := m.getAccountVault().GetSecret(lp.ID, accID, k); gerr == nil && ok {
				secs[k] = v
			}
		}
		if err := m.getAccountVault().SaveAccount(lp.ID, accID, meta, secs); err != nil {
			return envelopeErr("internal", err.Error()), true
		}
		return envelopeOK(true), true

	case "account.removeAccount":
		if !m.hasAccountPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted account permission"), true
		}
		var p struct {
			AccountID string `json:"accountId"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		if strings.TrimSpace(p.AccountID) == internalSecretsSlotID {
			return envelopeErr("validation", "reserved accountId"), true
		}
		removed, err := m.getAccountVault().RemoveAccount(lp.ID, strings.TrimSpace(p.AccountID))
		if err != nil {
			return envelopeErr("internal", err.Error()), true
		}
		return envelopeOK(map[string]any{"removed": removed}), true

	case "secrets.get":
		if !m.hasSecretsPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted secrets permission"), true
		}
		var p struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		k := strings.TrimSpace(p.Key)
		if k == "" {
			return envelopeErr("validation", "key is required"), true
		}
		val, found, err := m.getAccountVault().GetSecret(lp.ID, internalSecretsSlotID, k)
		if err != nil {
			return envelopeErr("internal", err.Error()), true
		}
		if !found {
			return envelopeOK(nil), true
		}
		return envelopeOK(val), true

	case "secrets.set":
		if !m.hasSecretsPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted secrets permission"), true
		}
		var p struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		k := strings.TrimSpace(p.Key)
		if k == "" || len(k) > 128 {
			return envelopeErr("validation", "secret key must be 1..128 chars"), true
		}
		secs := map[string]string{}
		if list, lerr := m.getAccountVault().List(lp.ID); lerr == nil {
			for _, rec := range list {
				if rec.ID == internalSecretsSlotID {
					for _, ek := range rec.SecretKeys {
						if ev, ok, _ := m.getAccountVault().GetSecret(lp.ID, internalSecretsSlotID, ek); ok {
							secs[ek] = ev
						}
					}
					break
				}
			}
		}
		secs[k] = p.Value
		if err := m.getAccountVault().SaveAccount(lp.ID, internalSecretsSlotID, map[string]any{"internal": true}, secs); err != nil {
			return envelopeErr("internal", err.Error()), true
		}
		return envelopeOK(true), true

	case "secrets.delete":
		if !m.hasSecretsPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted secrets permission"), true
		}
		var p struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return envelopeErr("validation", err.Error()), true
		}
		k := strings.TrimSpace(p.Key)
		if k == "" {
			return envelopeOK(false), true
		}
		secs := map[string]string{}
		existed := false
		if list, lerr := m.getAccountVault().List(lp.ID); lerr == nil {
			for _, rec := range list {
				if rec.ID == internalSecretsSlotID {
					for _, ek := range rec.SecretKeys {
						if ek == k {
							existed = true
							continue
						}
						if ev, ok, _ := m.getAccountVault().GetSecret(lp.ID, internalSecretsSlotID, ek); ok {
							secs[ek] = ev
						}
					}
					break
				}
			}
		}
		if existed {
			_ = m.getAccountVault().SaveAccount(lp.ID, internalSecretsSlotID, map[string]any{"internal": true}, secs)
		}
		return envelopeOK(existed), true

	case "secrets.keys":
		if !m.hasSecretsPermission(lp) {
			return envelopeErr("permission", "permission denied: plugin must declare and be granted secrets permission"), true
		}
		keys := []string{}
		if list, lerr := m.getAccountVault().List(lp.ID); lerr == nil {
			for _, rec := range list {
				if rec.ID == internalSecretsSlotID {
					keys = append(keys, rec.SecretKeys...)
					break
				}
			}
		}
		sort.Strings(keys)
		return envelopeOK(keys), true
	}
	return "", false
}

// ---------- 回调调度：postHook / event / fileHandler ----------

func (m *Manager) snapshotPlugins() []*LoadedPlugin {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*LoadedPlugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		out = append(out, p)
	}
	return out
}

func (m *Manager) invokeIsolated(ctx context.Context, lp *LoadedPlugin, cbID int, payloadJSON string, label string) (res string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic in %s: %v", label, r)
			lp.appendLog("error", err.Error())
		}
	}()
	if ctx == nil {
		ctx = context.Background()
	}
	res, err = m.invoke(ctx, lp, cbID, payloadJSON)
	if err != nil {
		lp.appendLog("warn", label+" error: "+err.Error())
	}
	return res, err
}

// RunPostHooks 调度全部已注册的 taskPostHook 回调；异常隔离仅记日志，不中断宿主。
func (m *Manager) RunPostHooks(req Descriptor, success bool, detail string) {
	type cand struct {
		p  *LoadedPlugin
		cb registeredCB
	}
	var cands []cand
	for _, p := range m.snapshotPlugins() {
		for _, cb := range p.postHookCBs {
			cands = append(cands, cand{p: p, cb: cb})
		}
	}
	if len(cands) == 0 {
		return
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].cb.priority > cands[j].cb.priority })
	payload, _ := json.Marshal(map[string]any{
		"descriptor": req,
		"url":        req.URL,
		"fileName":   req.FileName,
		"success":    success,
		"detail":     detail,
	})
	for _, c := range cands {
		_, _ = m.invokeIsolated(context.Background(), c.p, c.cb.id, string(payload), "postHook")
	}
}

// EmitEvent 向全部已注册的 onEvent 回调广播宿主事件；异常隔离仅记日志。
func (m *Manager) EmitEvent(event map[string]any) {
	if event == nil {
		event = map[string]any{}
	}
	payload, _ := json.Marshal(event)
	for _, p := range m.snapshotPlugins() {
		for _, cb := range p.eventCBs {
			_, _ = m.invokeIsolated(context.Background(), p, cb.id, string(payload), "onEvent")
		}
	}
}

// RunFileHandlers 调度全部已注册的 fileHandler 回调；异常隔离仅记日志。
func (m *Manager) RunFileHandlers(filePath string, meta map[string]any) {
	type cand struct {
		p  *LoadedPlugin
		cb registeredCB
	}
	var cands []cand
	for _, p := range m.snapshotPlugins() {
		for _, cb := range p.fileHandlerCBs {
			cands = append(cands, cand{p: p, cb: cb})
		}
	}
	if len(cands) == 0 {
		return
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].cb.priority > cands[j].cb.priority })
	if meta == nil {
		meta = map[string]any{}
	}
	payload, _ := json.Marshal(map[string]any{
		"filePath": filePath,
		"meta":     meta,
	})
	for _, c := range cands {
		_, _ = m.invokeIsolated(context.Background(), c.p, c.cb.id, string(payload), "fileHandler")
	}
}

// ---------- CloudProvider Go 调度 ----------

func (m *Manager) CloudProviders() []CloudProviderSpec {
	var out []CloudProviderSpec
	for _, p := range m.snapshotPlugins() {
		for _, cp := range p.cloudProviders {
			out = append(out, cp.spec)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (m *Manager) CallCloudProvider(ctx context.Context, providerID, method string, payload any) (json.RawMessage, error) {
	if !allowedCloudProviderCallbacks[method] {
		return nil, fmt.Errorf("unsupported cloudProvider method %q", method)
	}
	for _, p := range m.snapshotPlugins() {
		for _, cp := range p.cloudProviders {
			if cp.spec.ID != providerID {
				continue
			}
			cbID, ok := cp.callbacks[method]
			if !ok && method == "getDownloadLink" {
				cbID, ok = cp.callbacks["getDownloadUrl"]
			}
			if !ok && method == "getDownloadUrl" {
				cbID, ok = cp.callbacks["getDownloadLink"]
			}
			if !ok {
				return nil, fmt.Errorf("cloudProvider %q does not implement %q", providerID, method)
			}
			var payloadBytes []byte
			if payload == nil {
				payloadBytes = []byte("{}")
			} else {
				var err error
				payloadBytes, err = json.Marshal(payload)
				if err != nil {
					return nil, err
				}
			}
			res, err := m.invokeIsolated(ctx, p, cbID, string(payloadBytes), "cloudProvider."+method)
			if err != nil {
				return nil, err
			}
			if res == "" {
				return json.RawMessage("null"), nil
			}
			return json.RawMessage(res), nil
		}
	}
	return nil, fmt.Errorf("cloudProvider %q not found", providerID)
}

func (m *Manager) CloudVerifyAccount(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "verifyAccount", payload)
}

func (m *Manager) CloudRefreshToken(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "refreshToken", payload)
}

func (m *Manager) CloudListDir(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "listDir", payload)
}

func (m *Manager) CloudSearchFiles(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "searchFiles", payload)
}

func (m *Manager) CloudResolveShare(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "resolveShare", payload)
}

func (m *Manager) CloudGetDownloadLink(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "getDownloadLink", payload)
}

func (m *Manager) CloudOnRefreshDownloadLink(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "onRefreshDownloadLink", payload)
}

func (m *Manager) CloudCleanupTemp(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "cleanupTemp", payload)
}

func (m *Manager) CloudFetchQuota(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "fetchQuota", payload)
}

func (m *Manager) CloudCreateFolder(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "createFolder", payload)
}

func (m *Manager) CloudRenameItem(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "renameItem", payload)
}

func (m *Manager) CloudMoveItems(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "moveItems", payload)
}

func (m *Manager) CloudDeleteItems(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "deleteItems", payload)
}

func (m *Manager) CloudSaveShare(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "saveShare", payload)
}

func (m *Manager) CloudStartQrLogin(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "startQrLogin", payload)
}

func (m *Manager) CloudPollQrLogin(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "pollQrLogin", payload)
}

func (m *Manager) CloudSendSmsCode(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "sendSmsCode", payload)
}

func (m *Manager) CloudVerifySmsLogin(ctx context.Context, providerID string, payload any) (json.RawMessage, error) {
	return m.CallCloudProvider(ctx, providerID, "verifySmsLogin", payload)
}

// CloudProviderHasMethod 检查指定 providerID 是否注册了对应回调方法。
func (m *Manager) CloudProviderHasMethod(providerID, method string) bool {
	for _, p := range m.snapshotPlugins() {
		for _, cp := range p.cloudProviders {
			if cp.spec.ID != providerID {
				continue
			}
			if _, ok := cp.callbacks[method]; ok {
				return true
			}
			if method == "getDownloadLink" {
				if _, ok := cp.callbacks["getDownloadUrl"]; ok {
					return true
				}
			}
		}
	}
	return false
}

// MatchCloudProvider 按注册优先级匹配首个匹配 rawURL 的 CloudProviderSpec。
func (m *Manager) MatchCloudProvider(rawURL string) *CloudProviderSpec {
	low := strings.ToLower(strings.TrimSpace(rawURL))
	if low == "" {
		return nil
	}
	for _, spec := range m.CloudProviders() {
		for _, pat := range spec.MatchPatterns {
			if matchWebViewPattern(pat, low) || strings.Contains(low, strings.Trim(strings.ToLower(pat), "*")) {
				cp := spec
				return &cp
			}
		}
	}
	return nil
}

// UnloadAll 卸载所有已加载插件（安全模式与按序热重载共用）。
func (m *Manager) UnloadAll() {
	m.mu.Lock()
	list := make([]*LoadedPlugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		list = append(list, p)
	}
	m.plugins = make(map[string]*LoadedPlugin)
	m.mu.Unlock()
	for _, p := range list {
		m.invokeDestroy(p)
	}
}

// ---------- 4 层引擎策略钩子调度 ----------

func normalizeStrategyPhase(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "resolver", "resolverlayer":
		return "resolver"
	case "request", "requestlayer":
		return "request"
	case "strategy", "strategylayer":
		return "strategy"
	case "postprocess", "postprocesslayer", "post_process":
		return "postProcess"
	default:
		return strings.TrimSpace(raw)
	}
}

func domainMatchesList(domain string, patterns []string) bool {
	if len(patterns) == 0 {
		return true
	}
	d := strings.ToLower(strings.TrimSpace(domain))
	for _, pat := range patterns {
		p := strings.ToLower(strings.TrimSpace(pat))
		if p == "*" || p == d {
			return true
		}
		if strings.HasPrefix(p, "*.") {
			suf := strings.TrimPrefix(p, "*.")
			if d == suf || strings.HasSuffix(d, "."+suf) {
				return true
			}
		} else if strings.HasSuffix(d, "."+p) {
			return true
		}
	}
	return false
}

// EvalStrategy 按优先级评估指定阶段与域名的策略钩子，返回合并后的 StrategyDirective。
func (m *Manager) EvalStrategy(domain, phase string, ctxData map[string]any) (StrategyDirective, error) {
	normPhase := normalizeStrategyPhase(phase)
	out := StrategyDirective{Phase: normPhase}
	type cand struct {
		p *LoadedPlugin
		h strategyHookEntry
	}
	var cands []cand
	for _, p := range m.snapshotPlugins() {
		allowed := normPhase == "resolver" ||
			m.isEffectiveGrant(p, "strategy") ||
			(normPhase == "postProcess" && m.isEffectiveGrant(p, "fs"))
		if !allowed {
			continue
		}
		for _, h := range p.strategyHooks {
			if h.phase == normPhase && domainMatchesList(domain, h.domains) {
				cands = append(cands, cand{p: p, h: h})
			}
		}
	}
	if len(cands) == 0 {
		return out, nil
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].h.priority > cands[j].h.priority })
	if ctxData == nil {
		ctxData = map[string]any{}
	}
	payloadMap := make(map[string]any, len(ctxData)+4)
	for k, v := range ctxData {
		payloadMap[k] = v
	}
	payloadMap["domain"] = domain
	if _, hasHost := payloadMap["host"]; !hasHost {
		payloadMap["host"] = domain
	}
	if _, hasPhase := payloadMap["phase"]; !hasPhase {
		payloadMap["phase"] = normPhase
	}
	payloadMap["context"] = ctxData
	payload, _ := json.Marshal(payloadMap)
	for _, c := range cands {
		res, err := m.invokeIsolated(context.Background(), c.p, c.h.cbID, string(payload), "strategy."+normPhase)
		if err != nil || res == "" || res == "null" {
			continue
		}
		var dir StrategyDirective
		if err := json.Unmarshal([]byte(res), &dir); err != nil {
			c.p.appendLog("warn", "strategy."+normPhase+" invalid directive JSON: "+err.Error())
			continue
		}
		// 兼容跨端 ABI v2 字段别名（retryDelayMs / speedLimitBytesPerSec / forceHttp1）
		var alias struct {
			RetryDelayMs          int   `json:"retryDelayMs"`
			SpeedLimitBytesPerSec int64 `json:"speedLimitBytesPerSec"`
		}
		_ = json.Unmarshal([]byte(res), &alias)
		if dir.RetryBackoffMs == 0 && alias.RetryDelayMs > 0 {
			dir.RetryBackoffMs = alias.RetryDelayMs
		}
		if dir.RateLimitBps == 0 && alias.SpeedLimitBytesPerSec > 0 {
			dir.RateLimitBps = alias.SpeedLimitBytesPerSec
		}
		if dir.RewriteURL != "" && isHTTPURL(dir.RewriteURL) {
			out.RewriteURL = dir.RewriteURL
		}
		if len(dir.Headers) > 0 {
			if out.Headers == nil {
				out.Headers = make(map[string]string, len(dir.Headers))
			}
			for k, v := range dir.Headers {
				out.Headers[k] = v
			}
		}
		if dir.MaxConnections > 0 {
			if dir.MaxConnections > 256 {
				dir.MaxConnections = 256
			}
			out.MaxConnections = dir.MaxConnections
		}
		if dir.MinChunkBytes > 0 {
			out.MinChunkBytes = dir.MinChunkBytes
		}
		if dir.RetryBackoffMs > 0 {
			if dir.RetryBackoffMs > 60_000 {
				dir.RetryBackoffMs = 60_000
			}
			out.RetryBackoffMs = dir.RetryBackoffMs
		}
		if dir.Adaptive != nil {
			val := *dir.Adaptive
			out.Adaptive = &val
		}
		if dir.RateLimitBps > 0 {
			out.RateLimitBps = dir.RateLimitBps
		}
		if dir.SkipVerify != nil {
			val := *dir.SkipVerify
			out.SkipVerify = &val
		}
		if len(dir.Tags) > 0 {
			if out.Tags == nil {
				out.Tags = make(map[string]string, len(dir.Tags))
			}
			for k, v := range dir.Tags {
				out.Tags[k] = v
			}
		}
		if len(dir.PostActions) > 0 {
			out.PostActions = append(out.PostActions, dir.PostActions...)
		}
		if len(dir.Extra) > 0 {
			if out.Extra == nil {
				out.Extra = make(map[string]any, len(dir.Extra))
			}
			for k, v := range dir.Extra {
				out.Extra[k] = v
			}
		}
		out.PluginID = c.p.ID
		if dir.Stop {
			out.Stop = true
			break
		}
	}
	return out, nil
}

// ---------- WebViewScript 查询与桥接 ----------

func wildcardMatch(pattern, s string) bool {
	pi, si := 0, 0
	starIdx, matchIdx := -1, 0
	for si < len(s) {
		if pi < len(pattern) && pattern[pi] == s[si] {
			pi++
			si++
		} else if pi < len(pattern) && pattern[pi] == '*' {
			starIdx = pi
			matchIdx = si
			pi++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			si = matchIdx
		} else {
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

func matchWebViewPattern(pattern, rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	pat := strings.TrimSpace(pattern)
	if pat == "" {
		return false
	}
	if pat == "<all_urls>" {
		return true
	}
	sepIdx := strings.Index(pat, "://")
	if sepIdx < 0 {
		return wildcardMatch(pat, rawURL)
	}
	patScheme := strings.ToLower(pat[:sepIdx])
	if patScheme != "*" && patScheme != scheme {
		return false
	}
	rest := pat[sepIdx+3:]
	var patHost, patPath string
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		patHost = strings.ToLower(rest[:slash])
		patPath = rest[slash:]
	} else {
		patHost = strings.ToLower(rest)
		patPath = "/*"
	}
	uHost := strings.ToLower(u.Hostname())
	hostOK := false
	switch {
	case patHost == "*":
		hostOK = true
	case strings.HasPrefix(patHost, "*."):
		base := strings.TrimPrefix(patHost, "*.")
		hostOK = uHost == base || strings.HasSuffix(uHost, "."+base)
	default:
		hostOK = uHost == patHost
	}
	if !hostOK {
		return false
	}
	uPath := u.EscapedPath()
	if uPath == "" {
		uPath = "/"
	}
	if u.RawQuery != "" && strings.Contains(patPath, "?") {
		return wildcardMatch(patPath, uPath+"?"+u.RawQuery)
	}
	return wildcardMatch(patPath, uPath)
}

// WebViewScriptsForURL 返回匹配指定 HTTP(S) URL 的全部已授权 WebView 注入脚本。
func (m *Manager) WebViewScriptsForURL(rawURL string) []WebViewScriptSpec {
	var out []WebViewScriptSpec
	for _, p := range m.snapshotPlugins() {
		if !m.isEffectiveGrant(p, "webview") {
			continue
		}
		for _, entry := range p.webViewScripts {
			for _, pat := range entry.spec.Matches {
				if matchWebViewPattern(pat, rawURL) {
					out = append(out, entry.spec)
					break
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (m *Manager) DispatchWebViewBridge(ctx context.Context, pluginID, scriptID string, msg any) (json.RawMessage, error) {
	m.mu.Lock()
	lp := m.plugins[pluginID]
	m.mu.Unlock()
	if lp == nil {
		return nil, fmt.Errorf("plugin %q not found", pluginID)
	}
	if !m.isEffectiveGrant(lp, "webview") {
		return nil, fmt.Errorf("permission denied: plugin %q lacks webview permission", pluginID)
	}
	for _, entry := range lp.webViewScripts {
		if entry.spec.ID != scriptID {
			continue
		}
		if entry.bridgeCBID <= 0 {
			return nil, fmt.Errorf("webViewScript %q has no onBridgeMessage handler", scriptID)
		}
		payload := []byte("{}")
		if msg != nil {
			var err error
			payload, err = json.Marshal(msg)
			if err != nil {
				return nil, err
			}
		}
		res, err := m.invokeIsolated(ctx, lp, entry.bridgeCBID, string(payload), "webViewScript.onBridgeMessage")
		if err != nil {
			return nil, err
		}
		if res == "" {
			return json.RawMessage("null"), nil
		}
		return json.RawMessage(res), nil
	}
	return nil, fmt.Errorf("webViewScript %q not found in plugin %q", scriptID, pluginID)
}

// ---------- UiPanel 查询与 YunUI RenderIR 调度 ----------

func (m *Manager) UiPanels(slot string) []UiPanelSpec {
	slot = strings.TrimSpace(slot)
	var out []UiPanelSpec
	for _, p := range m.snapshotPlugins() {
		if !m.isEffectiveGrant(p, "ui") {
			continue
		}
		for _, entry := range p.uiPanels {
			if slot == "" || entry.spec.Slot == slot {
				out = append(out, entry.spec)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (m *Manager) RenderUiPanel(ctx context.Context, pluginID, panelID string, state map[string]any) (json.RawMessage, error) {
	m.mu.Lock()
	lp := m.plugins[pluginID]
	m.mu.Unlock()
	if lp == nil {
		return nil, fmt.Errorf("plugin %q not found", pluginID)
	}
	if !m.isEffectiveGrant(lp, "ui") {
		return nil, fmt.Errorf("permission denied: plugin %q lacks ui permission", pluginID)
	}
	for _, entry := range lp.uiPanels {
		if entry.spec.ID != panelID {
			continue
		}
		if state == nil {
			state = map[string]any{}
		}
		payload, _ := json.Marshal(state)
		res, err := m.invokeIsolated(ctx, lp, entry.renderCBID, string(payload), "uiPanel.render")
		if err != nil {
			return nil, err
		}
		if len(res) > 512*1024 {
			return nil, errors.New("uiPanel render output exceeded 512 KiB limit")
		}
		trimmed := bytes.TrimSpace([]byte(res))
		if len(trimmed) == 0 || trimmed[0] != '[' {
			return nil, fmt.Errorf("uiPanel %q render() must return a YunUI RenderIR JSON array", panelID)
		}
		var arr []json.RawMessage
		if err := json.Unmarshal(trimmed, &arr); err != nil {
			return nil, fmt.Errorf("uiPanel %q invalid RenderIR array: %w", panelID, err)
		}
		return json.RawMessage(trimmed), nil
	}
	return nil, fmt.Errorf("uiPanel %q not found in plugin %q", panelID, pluginID)
}

func (m *Manager) DispatchUiAction(ctx context.Context, pluginID, panelID string, event map[string]any) (json.RawMessage, error) {
	m.mu.Lock()
	lp := m.plugins[pluginID]
	m.mu.Unlock()
	if lp == nil {
		return nil, fmt.Errorf("plugin %q not found", pluginID)
	}
	if !m.isEffectiveGrant(lp, "ui") {
		return nil, fmt.Errorf("permission denied: plugin %q lacks ui permission", pluginID)
	}
	for _, entry := range lp.uiPanels {
		if entry.spec.ID != panelID {
			continue
		}
		if entry.actionCBID <= 0 {
			return nil, fmt.Errorf("uiPanel %q has no onAction handler", panelID)
		}
		if event == nil {
			event = map[string]any{}
		}
		payload, _ := json.Marshal(event)
		res, err := m.invokeIsolated(ctx, lp, entry.actionCBID, string(payload), "uiPanel.onAction")
		if err != nil {
			return nil, err
		}
		if res == "" {
			return json.RawMessage("null"), nil
		}
		return json.RawMessage(res), nil
	}
	return nil, fmt.Errorf("uiPanel %q not found in plugin %q", panelID, pluginID)
}

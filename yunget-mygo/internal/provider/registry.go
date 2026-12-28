package provider

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	// ErrInvalidProviderID is returned when a provider ID is empty or contains unsafe characters.
	ErrInvalidProviderID = errors.New("provider: invalid provider id")
	// ErrNilProvider is returned when attempting to register a nil CloudProvider.
	ErrNilProvider = errors.New("provider: nil provider")
	// ErrBuiltinDisabled is returned when registering a built-in provider in purehost mode.
	ErrBuiltinDisabled = errors.New("provider: built-in registration disabled in purehost build")
)

type compiledPattern struct {
	raw     string
	re      *regexp.Regexp
	isRegex bool
}

func compileMatchPattern(pattern string) (compiledPattern, error) {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return compiledPattern{}, errors.New("provider: empty match pattern")
	}
	if strings.HasPrefix(p, "re:") {
		expr := strings.TrimSpace(strings.TrimPrefix(p, "re:"))
		re, err := regexp.Compile(expr)
		if err != nil {
			return compiledPattern{}, fmt.Errorf("provider: invalid regex pattern %q: %w", p, err)
		}
		return compiledPattern{raw: p, re: re, isRegex: true}, nil
	}
	// Glob-style wildcard (* and ?) matching full URL or host+path.
	var b strings.Builder
	b.WriteString("(?i)^")
	for _, r := range p {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteByte('.')
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteByte('$')
	re, err := regexp.Compile(b.String())
	if err != nil {
		return compiledPattern{}, fmt.Errorf("provider: invalid glob pattern %q: %w", p, err)
	}
	return compiledPattern{raw: p, re: re}, nil
}

func (cp compiledPattern) matches(rawURL, hostAndPath string) bool {
	if cp.re == nil {
		return false
	}
	if cp.re.MatchString(rawURL) {
		return true
	}
	if !cp.isRegex && hostAndPath != "" && hostAndPath != rawURL {
		return cp.re.MatchString(hostAndPath)
	}
	return false
}

type registryEntry struct {
	id       string
	meta     ProviderMeta
	provider CloudProvider
	patterns []compiledPattern
}

// Registry is a thread-safe registry for built-in and external plugin CloudProviders.
// External plugins override same-ID built-ins by default without discarding the built-in,
// so unregistering the plugin cleanly restores the built-in (when not in purehost mode).
type Registry struct {
	mu       sync.RWMutex
	pureHost bool
	builtins map[string]registryEntry
	plugins  map[string]registryEntry
}

// NewRegistry returns a Registry initialized with the compile-time PureHostBuild flag.
func NewRegistry() *Registry {
	return NewRegistryWithPureHost(PureHostBuild)
}

// NewRegistryWithPureHost returns a Registry with an explicit pureHost policy.
func NewRegistryWithPureHost(pureHost bool) *Registry {
	return &Registry{
		pureHost: pureHost,
		builtins: make(map[string]registryEntry),
		plugins:  make(map[string]registryEntry),
	}
}

// IsPureHost reports whether built-in provider registrations are skipped.
func (r *Registry) IsPureHost() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.pureHost
}

// Register validates and registers p into the layer matching p.Meta().Source.
// If Source is empty, it defaults to ProviderSourcePlugin.
// In purehost mode, built-in registrations are skipped and return ErrBuiltinDisabled.
func (r *Registry) Register(p CloudProvider) error {
	if p == nil {
		return ErrNilProvider
	}
	meta := p.Meta()
	if meta.Source == "" {
		meta.Source = ProviderSourcePlugin
	}
	return r.registerWithSource(p, meta, meta.Source)
}

// RegisterBuiltin registers a built-in provider unless purehost mode is enabled.
func (r *Registry) RegisterBuiltin(p CloudProvider) error {
	if p == nil {
		return ErrNilProvider
	}
	meta := p.Meta()
	meta.Source = ProviderSourceBuiltin
	return r.registerWithSource(p, meta, ProviderSourceBuiltin)
}

// RegisterPlugin registers a hot-loaded external plugin provider.
// It overrides any built-in provider with the same ID.
func (r *Registry) RegisterPlugin(p CloudProvider) error {
	if p == nil {
		return ErrNilProvider
	}
	meta := p.Meta()
	meta.Source = ProviderSourcePlugin
	return r.registerWithSource(p, meta, ProviderSourcePlugin)
}

func (r *Registry) registerWithSource(p CloudProvider, meta ProviderMeta, source ProviderSource) error {
	id, err := NormalizeNamespaceID(meta.ID)
	if err != nil {
		return fmt.Errorf("%w: %q", ErrInvalidProviderID, meta.ID)
	}
	if source == ProviderSourceBuiltin {
		r.mu.RLock()
		ph := r.pureHost
		r.mu.RUnlock()
		if ph {
			return ErrBuiltinDisabled
		}
	}

	compiled := make([]compiledPattern, 0, len(meta.MatchPatterns))
	for _, pat := range meta.MatchPatterns {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		cp, err := compileMatchPattern(pat)
		if err != nil {
			return err
		}
		compiled = append(compiled, cp)
	}

	meta.ID = id
	meta.Source = source
	if meta.MatchPatterns != nil {
		cp := make([]string, len(meta.MatchPatterns))
		copy(cp, meta.MatchPatterns)
		meta.MatchPatterns = cp
	}
	if meta.Capabilities != nil {
		cp := make([]string, len(meta.Capabilities))
		copy(cp, meta.Capabilities)
		meta.Capabilities = cp
	}

	entry := registryEntry{
		id:       id,
		meta:     meta,
		provider: p,
		patterns: compiled,
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if source == ProviderSourceBuiltin {
		if r.pureHost {
			return ErrBuiltinDisabled
		}
		r.builtins[id] = entry
	} else {
		r.plugins[id] = entry
	}
	return nil
}

// Unregister removes the active entry for id (plugin override first, else built-in).
// Returns true if an entry was removed.
func (r *Registry) Unregister(id string) bool {
	norm, err := NormalizeNamespaceID(id)
	if err != nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.plugins[norm]; ok {
		delete(r.plugins, norm)
		return true
	}
	if _, ok := r.builtins[norm]; ok {
		delete(r.builtins, norm)
		return true
	}
	return false
}

// UnregisterBySource removes the provider entry for id only from the specified source layer.
func (r *Registry) UnregisterBySource(id string, source ProviderSource) bool {
	norm, err := NormalizeNamespaceID(id)
	if err != nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if source == ProviderSourcePlugin {
		if _, ok := r.plugins[norm]; ok {
			delete(r.plugins, norm)
			return true
		}
		return false
	}
	if source == ProviderSourceBuiltin {
		if _, ok := r.builtins[norm]; ok {
			delete(r.builtins, norm)
			return true
		}
		return false
	}
	return false
}

// Get returns the active provider for id (external plugin overrides built-in).
func (r *Registry) Get(id string) (CloudProvider, bool) {
	norm, err := NormalizeNamespaceID(id)
	if err != nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if ent, ok := r.plugins[norm]; ok {
		return ent.provider, true
	}
	if ent, ok := r.builtins[norm]; ok {
		return ent.provider, true
	}
	return nil, false
}

// GetMeta returns the active ProviderMeta for id.
func (r *Registry) GetMeta(id string) (ProviderMeta, bool) {
	norm, err := NormalizeNamespaceID(id)
	if err != nil {
		return ProviderMeta{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if ent, ok := r.plugins[norm]; ok {
		return cloneMeta(ent.meta), true
	}
	if ent, ok := r.builtins[norm]; ok {
		return cloneMeta(ent.meta), true
	}
	return ProviderMeta{}, false
}

// activeEntriesLocked returns active entries sorted by descending Priority,
// then external plugin before built-in, then ascending ID.
func (r *Registry) activeEntriesLocked() []registryEntry {
	merged := make(map[string]registryEntry, len(r.builtins)+len(r.plugins))
	for id, ent := range r.builtins {
		merged[id] = ent
	}
	for id, ent := range r.plugins {
		merged[id] = ent
	}
	out := make([]registryEntry, 0, len(merged))
	for _, ent := range merged {
		out = append(out, ent)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].meta.Priority != out[j].meta.Priority {
			return out[i].meta.Priority > out[j].meta.Priority
		}
		if out[i].meta.Source != out[j].meta.Source {
			return out[i].meta.Source == ProviderSourcePlugin
		}
		return out[i].id < out[j].id
	})
	return out
}

// List returns a sorted snapshot of all active provider metadata.
func (r *Registry) List() []ProviderMeta {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entries := r.activeEntriesLocked()
	out := make([]ProviderMeta, len(entries))
	for i, ent := range entries {
		out[i] = cloneMeta(ent.meta)
	}
	return out
}

// ResolveURL selects the highest-priority active provider matching rawURL via
// compiled matchPatterns or the provider's MatchURL method.
func (r *Registry) ResolveURL(rawURL string) (CloudProvider, bool) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, false
	}
	hostAndPath := ""
	if u, err := url.Parse(trimmed); err == nil && u.Host != "" {
		hostAndPath = u.Host + u.Path
		if u.RawQuery != "" {
			hostAndPath += "?" + u.RawQuery
		}
	}

	r.mu.RLock()
	entries := r.activeEntriesLocked()
	r.mu.RUnlock()

	for _, ent := range entries {
		for _, cp := range ent.patterns {
			if cp.matches(trimmed, hostAndPath) {
				return ent.provider, true
			}
		}
		if ent.provider.MatchURL(trimmed) {
			return ent.provider, true
		}
	}
	return nil, false
}

// ResolveByPattern returns the highest-priority active provider matching rawURL
// strictly through registered matchPatterns.
func (r *Registry) ResolveByPattern(rawURL string) (CloudProvider, bool) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, false
	}
	hostAndPath := ""
	if u, err := url.Parse(trimmed); err == nil && u.Host != "" {
		hostAndPath = u.Host + u.Path
		if u.RawQuery != "" {
			hostAndPath += "?" + u.RawQuery
		}
	}

	r.mu.RLock()
	entries := r.activeEntriesLocked()
	r.mu.RUnlock()

	for _, ent := range entries {
		for _, cp := range ent.patterns {
			if cp.matches(trimmed, hostAndPath) {
				return ent.provider, true
			}
		}
	}
	return nil, false
}

func cloneMeta(m ProviderMeta) ProviderMeta {
	cp := m
	if m.MatchPatterns != nil {
		cp.MatchPatterns = append([]string(nil), m.MatchPatterns...)
	}
	if m.Capabilities != nil {
		cp.Capabilities = append([]string(nil), m.Capabilities...)
	}
	return cp
}

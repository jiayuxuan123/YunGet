package modmgr

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

// ModEntry describes an installed plugin/mod managed by the Windows Mod Manager.
type ModEntry struct {
	ID                   string            `json:"id"`
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Author               string            `json:"author,omitempty"`
	Category             string            `json:"category"` // provider / strategy / userscript / postprocess / engine / ui
	Enabled              bool              `json:"enabled"`
	Order                int               `json:"order"`
	Dependencies         map[string]string `json:"dependencies,omitempty"`         // modID -> SemVer range (>=1.0.0, ^2.0.0, ~2.0.0, or 1.0.0)
	OptionalDependencies map[string]string `json:"optionalDependencies,omitempty"` // modID -> SemVer range (missing does not fail; enforces order & version if active)
	LoadAfter            []string          `json:"loadAfter,omitempty"`            // ordering hint: load after these modIDs if installed
	Conflicts            []string          `json:"conflicts,omitempty"`
	TrustLevel           string            `json:"trustLevel"`
	CrashCount           int               `json:"crashCount,omitempty"`
	Quarantined          bool              `json:"quarantined,omitempty"`
	QuarantineWhy        string            `json:"quarantineWhy,omitempty"`
	LastCrashAt          int64             `json:"lastCrashAt,omitempty"`
}

// DiagnosticIssue represents an actionable dependency/conflict/cycle finding for the UI.
type DiagnosticIssue struct {
	Kind       string `json:"kind"` // missing_dep / version_mismatch / conflict / cycle
	ModID      string `json:"modId"`
	RelatedID  string `json:"relatedId"`
	Message    string `json:"message"`
	ActionHint string `json:"actionHint,omitempty"` // enable_dep / disable_conflict
}

// Profile isolates enabled mods + load order so users can switch cleanly between setups.
type Profile struct {
	Name      string          `json:"name"`
	Enabled   map[string]bool `json:"enabled"`
	LoadOrder []string        `json:"loadOrder"`
	UpdatedAt int64           `json:"updatedAt"`
}

type persistedState struct {
	SafeMode      bool                `json:"safeMode"`
	ActiveProfile string              `json:"activeProfile"`
	Mods          map[string]ModEntry `json:"mods"`
	Profiles      map[string]Profile  `json:"profiles"`
}

const CrashQuarantineThreshold = 2

// Manager provides complete Windows Mod management: SemVer range & conflict resolution,
// dependency topological sorting (required + optional + loadAfter), deterministic Load Order,
// isolated Profiles (create/clone/rename/delete/switch), Crash Circuit-Breaker, and Safe Mode.
type Manager struct {
	mu       sync.Mutex
	path     string
	modTime  time.Time
	lastHash [32]byte
	hasHash  bool
	state    persistedState
}

func Open(dataDir string) (*Manager, error) {
	p := filepath.Join(dataDir, "mods", "mod_manager.json")
	m := &Manager{
		path: p,
		state: persistedState{
			ActiveProfile: "默认方案",
			Mods:          map[string]ModEntry{},
			Profiles: map[string]Profile{
				"默认方案": {Name: "默认方案", Enabled: map[string]bool{}, UpdatedAt: time.Now().Unix()},
			},
		},
	}
	m.loadFromDiskLocked()
	return m, nil
}

func (m *Manager) loadFromDiskLocked() bool {
	fi, err := os.Stat(m.path)
	if err != nil {
		return false
	}
	raw, err := os.ReadFile(m.path)
	if err != nil || len(raw) == 0 {
		return false
	}
	var loaded persistedState
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return false
	}
	if loaded.Mods == nil {
		loaded.Mods = map[string]ModEntry{}
	}
	if loaded.Profiles == nil {
		loaded.Profiles = map[string]Profile{}
	}
	if loaded.ActiveProfile == "" {
		loaded.ActiveProfile = "默认方案"
	}
	if _, ok := loaded.Profiles[loaded.ActiveProfile]; !ok {
		loaded.Profiles[loaded.ActiveProfile] = Profile{Name: loaded.ActiveProfile, Enabled: map[string]bool{}}
	}
	m.state = loaded
	m.modTime = fi.ModTime()
	m.lastHash = sha256.Sum256(raw)
	m.hasHash = true
	return true
}

// ReloadIfChanged reloads mod_manager.json if another process (e.g. yunget-cli / MCP) updated it.
// Compares content SHA-256 so same-tick Windows NTFS rewrites are never missed.
func (m *Manager) ReloadIfChanged() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	raw, err := os.ReadFile(m.path)
	if err != nil || len(raw) == 0 {
		return false
	}
	sum := sha256.Sum256(raw)
	if m.hasHash && sum == m.lastHash {
		return false
	}
	return m.loadFromDiskLocked()
}

func (m *Manager) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m.state, "", "  ")
	if err != nil {
		return err
	}
	if err := store.WithFileLock(m.path, func() error {
		tmp := fmt.Sprintf("%s.%d.tmp", m.path, time.Now().UnixNano())
		if err := os.WriteFile(tmp, raw, 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmp, m.path); err != nil {
			_ = os.WriteFile(m.path, raw, 0o644)
			_ = os.Remove(tmp)
		}
		return nil
	}); err != nil {
		return err
	}
	if fi, serr := os.Stat(m.path); serr == nil {
		m.modTime = fi.ModTime()
	}
	m.lastHash = sha256.Sum256(raw)
	m.hasHash = true
	return nil
}

func (m *Manager) UpsertMod(entry ModEntry) error {
	if strings.TrimSpace(entry.ID) == "" {
		return errors.New("modmgr: empty mod id")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if prev, ok := m.state.Mods[entry.ID]; ok {
		if entry.Order == 0 {
			entry.Order = prev.Order
		}
		if entry.CrashCount == 0 {
			entry.CrashCount = prev.CrashCount
		}
		if !entry.Quarantined && prev.Quarantined {
			entry.Quarantined = prev.Quarantined
			entry.QuarantineWhy = prev.QuarantineWhy
		}
	} else {
		entry.Order = len(m.state.Mods) + 1
	}
	m.state.Mods[entry.ID] = entry
	prof := m.state.Profiles[m.state.ActiveProfile]
	if prof.Enabled == nil {
		prof.Enabled = map[string]bool{}
	}
	prof.Enabled[entry.ID] = entry.Enabled
	if !containsStr(prof.LoadOrder, entry.ID) {
		prof.LoadOrder = append(prof.LoadOrder, entry.ID)
	}
	prof.UpdatedAt = time.Now().Unix()
	m.state.Profiles[m.state.ActiveProfile] = prof
	return m.saveLocked()
}

func (m *Manager) RemoveMod(modID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.state.Mods, modID)
	for name, prof := range m.state.Profiles {
		delete(prof.Enabled, modID)
		next := make([]string, 0, len(prof.LoadOrder))
		for _, id := range prof.LoadOrder {
			if id != modID {
				next = append(next, id)
			}
		}
		prof.LoadOrder = next
		m.state.Profiles[name] = prof
	}
	return m.saveLocked()
}

// ListMods returns all registered mods ordered by the active profile's LoadOrder.
func (m *Manager) ListMods() []ModEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	prof := m.state.Profiles[m.state.ActiveProfile]
	seen := map[string]bool{}
	out := make([]ModEntry, 0, len(m.state.Mods))
	for _, id := range prof.LoadOrder {
		if e, ok := m.state.Mods[id]; ok {
			out = append(out, e)
			seen[id] = true
		}
	}
	var rest []string
	for id := range m.state.Mods {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	sort.Strings(rest)
	for _, id := range rest {
		out = append(out, m.state.Mods[id])
	}
	return out
}

func (m *Manager) SetSafeMode(on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.SafeMode = on
	return m.saveLocked()
}

func (m *Manager) SafeMode() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state.SafeMode
}

func (m *Manager) ActiveProfile() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state.ActiveProfile
}

func (m *Manager) ListProfiles() []Profile {
	m.mu.Lock()
	defer m.mu.Unlock()
	names := make([]string, 0, len(m.state.Profiles))
	for n := range m.state.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]Profile, 0, len(names))
	for _, n := range names {
		out = append(out, m.state.Profiles[n])
	}
	return out
}

// RecordCrash implements the crash circuit-breaker: after CrashQuarantineThreshold consecutive
// crashes, the offending mod is automatically disabled & quarantined so startup cannot enter a loop.
func (m *Manager) RecordCrash(modID, reason string) (quarantined bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.state.Mods[modID]
	if !ok {
		return false, fmt.Errorf("modmgr: unknown mod %q", modID)
	}
	entry.CrashCount++
	entry.LastCrashAt = time.Now().Unix()
	if entry.CrashCount >= CrashQuarantineThreshold {
		entry.Quarantined = true
		entry.Enabled = false
		entry.QuarantineWhy = reason
		prof := m.state.Profiles[m.state.ActiveProfile]
		if prof.Enabled != nil {
			prof.Enabled[modID] = false
			m.state.Profiles[m.state.ActiveProfile] = prof
		}
		quarantined = true
	}
	m.state.Mods[modID] = entry
	return quarantined, m.saveLocked()
}

func (m *Manager) ClearQuarantine(modID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.state.Mods[modID]
	if !ok {
		return fmt.Errorf("modmgr: unknown mod %q", modID)
	}
	entry.Quarantined = false
	entry.QuarantineWhy = ""
	entry.CrashCount = 0
	m.state.Mods[modID] = entry
	return m.saveLocked()
}

func (m *Manager) SetLoadOrder(order []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.setLoadOrderLocked(order)
}

func (m *Manager) setLoadOrderLocked(order []string) error {
	prof := m.state.Profiles[m.state.ActiveProfile]
	seen := map[string]bool{}
	next := make([]string, 0, len(order))
	for i, id := range order {
		if _, exists := m.state.Mods[id]; !exists || seen[id] {
			continue
		}
		seen[id] = true
		next = append(next, id)
		e := m.state.Mods[id]
		e.Order = i + 1
		m.state.Mods[id] = e
	}
	var rest []string
	for id := range m.state.Mods {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	sort.Strings(rest)
	for _, id := range rest {
		next = append(next, id)
		e := m.state.Mods[id]
		e.Order = len(next)
		m.state.Mods[id] = e
	}
	prof.LoadOrder = next
	prof.UpdatedAt = time.Now().Unix()
	m.state.Profiles[m.state.ActiveProfile] = prof
	return m.saveLocked()
}

// MoveOrder shifts modID up (delta < 0) or down (delta > 0) in the active profile's load order.
func (m *Manager) MoveOrder(modID string, delta int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	prof := m.state.Profiles[m.state.ActiveProfile]
	order := append([]string(nil), prof.LoadOrder...)
	idx := -1
	for i, id := range order {
		if id == modID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("modmgr: mod %q not in load order", modID)
	}
	dst := idx + delta
	if dst < 0 {
		dst = 0
	}
	if dst >= len(order) {
		dst = len(order) - 1
	}
	if dst == idx {
		return nil
	}
	order[idx], order[dst] = order[dst], order[idx]
	return m.setLoadOrderLocked(order)
}

// AutoSortByDependencies topologically sorts the active profile so every required dependency,
// present optional dependency, and present loadAfter target loads before its dependents,
// preserving existing relative order among independent mods.
func (m *Manager) AutoSortByDependencies() ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	prof := m.state.Profiles[m.state.ActiveProfile]
	baseOrder := make([]string, 0, len(m.state.Mods))
	seen := map[string]bool{}
	for _, id := range prof.LoadOrder {
		if _, ok := m.state.Mods[id]; ok && !seen[id] {
			baseOrder = append(baseOrder, id)
			seen[id] = true
		}
	}
	var rest []string
	for id := range m.state.Mods {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	sort.Strings(rest)
	baseOrder = append(baseOrder, rest...)

	rank := map[string]int{}
	for i, id := range baseOrder {
		rank[id] = i
	}

	inDegree := map[string]int{}
	dependents := map[string][]string{}
	edgeSeen := map[string]map[string]bool{}
	for _, id := range baseOrder {
		inDegree[id] = 0
		edgeSeen[id] = map[string]bool{}
	}
	addEdge := func(beforeID, afterID string) {
		if beforeID == afterID {
			return
		}
		if _, ok := m.state.Mods[beforeID]; !ok {
			return
		}
		if edgeSeen[beforeID][afterID] {
			return
		}
		edgeSeen[beforeID][afterID] = true
		dependents[beforeID] = append(dependents[beforeID], afterID)
		inDegree[afterID]++
	}
	for _, id := range baseOrder {
		e := m.state.Mods[id]
		for depID := range e.Dependencies {
			addEdge(depID, id)
		}
		for depID := range e.OptionalDependencies {
			addEdge(depID, id)
		}
		for _, afterTarget := range e.LoadAfter {
			addEdge(strings.TrimSpace(afterTarget), id)
		}
	}

	var ready []string
	for _, id := range baseOrder {
		if inDegree[id] == 0 {
			ready = append(ready, id)
		}
	}
	var sorted []string
	for len(ready) > 0 {
		sort.Slice(ready, func(i, j int) bool { return rank[ready[i]] < rank[ready[j]] })
		cur := ready[0]
		ready = ready[1:]
		sorted = append(sorted, cur)
		for _, nxt := range dependents[cur] {
			inDegree[nxt]--
			if inDegree[nxt] == 0 {
				ready = append(ready, nxt)
			}
		}
	}
	if len(sorted) != len(baseOrder) {
		cycle := findCyclePath(m.state.Mods, baseOrder)
		if len(cycle) > 0 {
			return nil, fmt.Errorf("modmgr: circular dependency detected (%s); cannot auto-sort", strings.Join(cycle, " -> "))
		}
		return nil, errors.New("modmgr: circular dependency detected; cannot auto-sort")
	}
	if err := m.setLoadOrderLocked(sorted); err != nil {
		return nil, err
	}
	return sorted, nil
}

// findCyclePath returns a deterministic cycle path A -> B -> ... -> A over Dependencies,
// OptionalDependencies (present), and LoadAfter (present), or nil if acyclic.
func findCyclePath(mods map[string]ModEntry, order []string) []string {
	state := map[string]int{} // 0=unvisited, 1=visiting, 2=done
	stack := make([]string, 0, len(order))
	stackIdx := map[string]int{}
	var found []string

	neighborsOf := func(id string) []string {
		e, ok := mods[id]
		if !ok {
			return nil
		}
		seen := map[string]bool{}
		var out []string
		add := func(dep string) {
			dep = strings.TrimSpace(dep)
			if dep == "" || dep == id || seen[dep] {
				return
			}
			if _, ok := mods[dep]; ok {
				seen[dep] = true
				out = append(out, dep)
			}
		}
		for depID := range e.Dependencies {
			add(depID)
		}
		for depID := range e.OptionalDependencies {
			add(depID)
		}
		for _, target := range e.LoadAfter {
			add(target)
		}
		sort.Strings(out)
		return out
	}

	var dfs func(u string) bool
	dfs = func(u string) bool {
		state[u] = 1
		stackIdx[u] = len(stack)
		stack = append(stack, u)
		for _, v := range neighborsOf(u) {
			if state[v] == 1 {
				start := stackIdx[v]
				found = append([]string(nil), stack[start:]...)
				found = append(found, v)
				return true
			}
			if state[v] == 0 && dfs(v) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		delete(stackIdx, u)
		state[u] = 2
		return false
	}

	for _, id := range order {
		if state[id] == 0 {
			if dfs(id) {
				return found
			}
		}
	}
	return nil
}

func (m *Manager) SaveProfile(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("modmgr: empty profile name")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.state.Profiles[m.state.ActiveProfile]
	enabledCopy := map[string]bool{}
	for k, v := range cur.Enabled {
		enabledCopy[k] = v
	}
	orderCopy := append([]string(nil), cur.LoadOrder...)
	m.state.Profiles[name] = Profile{
		Name:      name,
		Enabled:   enabledCopy,
		LoadOrder: orderCopy,
		UpdatedAt: time.Now().Unix(),
	}
	return m.saveLocked()
}

func (m *Manager) RenameProfile(oldName, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return errors.New("modmgr: empty new profile name")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	prof, ok := m.state.Profiles[oldName]
	if !ok {
		return fmt.Errorf("modmgr: profile %q not found", oldName)
	}
	if _, dup := m.state.Profiles[newName]; dup {
		return fmt.Errorf("modmgr: profile %q already exists", newName)
	}
	delete(m.state.Profiles, oldName)
	prof.Name = newName
	prof.UpdatedAt = time.Now().Unix()
	m.state.Profiles[newName] = prof
	if m.state.ActiveProfile == oldName {
		m.state.ActiveProfile = newName
	}
	return m.saveLocked()
}

func (m *Manager) DeleteProfile(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.state.Profiles) <= 1 {
		return errors.New("modmgr: cannot delete the last remaining profile")
	}
	if name == m.state.ActiveProfile {
		return errors.New("modmgr: switch to another profile before deleting active profile")
	}
	if _, ok := m.state.Profiles[name]; !ok {
		return fmt.Errorf("modmgr: profile %q not found", name)
	}
	delete(m.state.Profiles, name)
	return m.saveLocked()
}

func (m *Manager) SwitchProfile(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	prof, ok := m.state.Profiles[name]
	if !ok {
		return fmt.Errorf("modmgr: profile %q not found", name)
	}
	m.state.ActiveProfile = name
	for id, e := range m.state.Mods {
		if e.Quarantined {
			e.Enabled = false
		} else {
			e.Enabled = prof.Enabled[id]
		}
		m.state.Mods[id] = e
	}
	return m.saveLocked()
}

func (m *Manager) SetEnabled(modID string, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.state.Mods[modID]
	if !ok {
		return fmt.Errorf("modmgr: unknown mod %q", modID)
	}
	if enabled && e.Quarantined {
		return fmt.Errorf("modmgr: mod %q is quarantined (%s); clear quarantine first", modID, e.QuarantineWhy)
	}
	e.Enabled = enabled
	m.state.Mods[modID] = e
	prof := m.state.Profiles[m.state.ActiveProfile]
	if prof.Enabled == nil {
		prof.Enabled = map[string]bool{}
	}
	prof.Enabled[modID] = enabled
	prof.UpdatedAt = time.Now().Unix()
	m.state.Profiles[m.state.ActiveProfile] = prof
	return m.saveLocked()
}

// DiagnoseActive returns structured dependency, version range, conflict, and cycle diagnostics.
func (m *Manager) DiagnoseActive() []DiagnosticIssue {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.diagnoseLocked()
}

func (m *Manager) diagnoseLocked() []DiagnosticIssue {
	if m.state.SafeMode {
		return nil
	}
	active := map[string]ModEntry{}
	for id, e := range m.state.Mods {
		if e.Enabled && !e.Quarantined {
			active[id] = e
		}
	}
	var out []DiagnosticIssue
	ids := make([]string, 0, len(active))
	for id := range active {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		e := active[id]
		for depID, spec := range e.Dependencies {
			dep, ok := active[depID]
			if !ok {
				hint := ""
				if _, installed := m.state.Mods[depID]; installed {
					hint = "enable_dep"
				}
				out = append(out, DiagnosticIssue{
					Kind:       "missing_dep",
					ModID:      id,
					RelatedID:  depID,
					Message:    fmt.Sprintf("%s 缺少依赖 %s (%s)", id, depID, spec),
					ActionHint: hint,
				})
				continue
			}
			if spec != "" && !SatisfiesRange(dep.Version, spec) {
				out = append(out, DiagnosticIssue{
					Kind:      "version_mismatch",
					ModID:     id,
					RelatedID: depID,
					Message:   fmt.Sprintf("%s 需要 %s 满足 %s（当前 %s）", id, depID, spec, dep.Version),
				})
			}
		}
		for depID, spec := range e.OptionalDependencies {
			dep, ok := active[depID]
			if !ok {
				// Optional dependency missing or disabled is NOT an error.
				continue
			}
			if spec != "" && !SatisfiesRange(dep.Version, spec) {
				out = append(out, DiagnosticIssue{
					Kind:      "version_mismatch",
					ModID:     id,
					RelatedID: depID,
					Message:   fmt.Sprintf("%s 的可选依赖 %s 需要满足 %s（当前 %s）", id, depID, spec, dep.Version),
				})
			}
		}
		for _, conflictID := range e.Conflicts {
			if _, hit := active[conflictID]; hit {
				out = append(out, DiagnosticIssue{
					Kind:       "conflict",
					ModID:      id,
					RelatedID:  conflictID,
					Message:    fmt.Sprintf("%s 与 %s 冲突", id, conflictID),
					ActionHint: "disable_conflict",
				})
			}
		}
	}
	if cycle := findCyclePath(active, ids); len(cycle) > 1 {
		out = append(out, DiagnosticIssue{
			Kind:      "cycle",
			ModID:     cycle[0],
			RelatedID: cycle[1],
			Message:   fmt.Sprintf("检测到循环依赖：%s", strings.Join(cycle, " -> ")),
		})
	}
	return out
}

// ResolveActivePlan validates dependencies and conflicts among enabled mods and returns the exact
// deterministic load sequence. In Safe Mode it returns an empty list with no errors.
func (m *Manager) ResolveActivePlan() (loadList []ModEntry, issues []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.SafeMode {
		return nil, nil
	}
	diags := m.diagnoseLocked()
	for _, d := range diags {
		issues = append(issues, d.Message)
	}
	sort.Strings(issues)

	prof := m.state.Profiles[m.state.ActiveProfile]
	active := map[string]ModEntry{}
	for id, e := range m.state.Mods {
		if e.Enabled && !e.Quarantined {
			active[id] = e
		}
	}

	seen := map[string]bool{}
	for _, id := range prof.LoadOrder {
		if e, ok := active[id]; ok {
			loadList = append(loadList, e)
			seen[id] = true
		}
	}
	var rest []string
	for id := range active {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	sort.Strings(rest)
	for _, id := range rest {
		loadList = append(loadList, active[id])
	}
	return loadList, issues
}

// SatisfiesRange evaluates SemVer requirements: ">=1.2.0", "^2.0.0", "~2.1.0", "=1.0.0", or bare "1.2.0" (treated as >=).
func SatisfiesRange(actual, spec string) bool {
	spec = strings.TrimSpace(spec)
	if spec == "" || spec == "*" {
		return true
	}
	switch {
	case strings.HasPrefix(spec, ">="):
		return compareVer(actual, strings.TrimPrefix(spec, ">=")) >= 0
	case strings.HasPrefix(spec, "<="):
		return compareVer(actual, strings.TrimPrefix(spec, "<=")) <= 0
	case strings.HasPrefix(spec, ">"):
		return compareVer(actual, strings.TrimPrefix(spec, ">")) > 0
	case strings.HasPrefix(spec, "<"):
		return compareVer(actual, strings.TrimPrefix(spec, "<")) < 0
	case strings.HasPrefix(spec, "="):
		return compareVer(actual, strings.TrimPrefix(spec, "=")) == 0
	case strings.HasPrefix(spec, "^"):
		base := strings.TrimPrefix(spec, "^")
		if compareVer(actual, base) < 0 {
			return false
		}
		ap, bp := parseVerParts(actual), parseVerParts(base)
		return len(ap) > 0 && len(bp) > 0 && ap[0] == bp[0]
	case strings.HasPrefix(spec, "~"):
		base := strings.TrimPrefix(spec, "~")
		if compareVer(actual, base) < 0 {
			return false
		}
		ap, bp := parseVerParts(actual), parseVerParts(base)
		if len(ap) < 2 || len(bp) < 2 {
			return false
		}
		return ap[0] == bp[0] && ap[1] == bp[1]
	default:
		return compareVer(actual, spec) >= 0
	}
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func compareVer(a, b string) int {
	pa := parseVerParts(a)
	pb := parseVerParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		va, vb := 0, 0
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va != vb {
			if va < vb {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parseVerParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	segs := strings.Split(v, ".")
	out := make([]int, 0, len(segs))
	for _, s := range segs {
		n := 0
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				break
			}
			n = n*10 + int(s[i]-'0')
		}
		out = append(out, n)
	}
	return out
}

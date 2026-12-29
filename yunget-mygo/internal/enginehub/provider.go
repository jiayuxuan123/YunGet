package enginehub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

// Kind identifies how a Windows download engine backend is hosted.
type Kind string

const (
	KindBuiltinTurboDL Kind = "builtin-turbodl"
	KindSameABIDLL     Kind = "same-abi-dll"
	KindAria2RPC       Kind = "aria2-jsonrpc"
	KindGopeedREST     Kind = "gopeed-rest"
	KindYtDlpCLI       Kind = "ytdlp-cli"
)

// Descriptor describes a configured Windows download engine provider.
type Descriptor struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Kind           Kind   `json:"kind"`
	Version        string `json:"version"`
	Endpoint       string `json:"endpoint,omitempty"`       // JSON-RPC / REST URL, DLL path, or yt-dlp exe path
	Secret         string `json:"secret,omitempty"`         // Optional RPC token (never exported to .ygpack)
	ExpectedSHA256 string `json:"expectedSha256,omitempty"` // Optional SHA-256 verification for external DLL
	FormatPreset   string `json:"formatPreset,omitempty"`   // Optional yt-dlp format selector
	BuiltIn        bool   `json:"builtIn"`
}

// HealthStatus reports live reachability and task load for UI diagnostics.
type HealthStatus struct {
	Descriptor  Descriptor `json:"descriptor"`
	Active      bool       `json:"active"`
	Healthy     bool       `json:"healthy"`
	ActiveTasks int        `json:"activeTasks"`
	LastError   string     `json:"lastError,omitempty"`
}

// UnifiedError normalizes engine-specific failures into stable YunGet error codes so UI and retry
// policies behave identically across TurboDL, swapped DLLs, aria2, Gopeed, and yt-dlp.
type UnifiedError struct {
	EngineID   string `json:"engineId"`
	Code       string `json:"code"` // NETWORK, HTTP_403, HTTP_404, HTTP_429, DISK_FULL, ENGINE_UNAVAILABLE, UNKNOWN
	HTTPStatus int    `json:"httpStatus,omitempty"`
	Message    string `json:"message"`
}

func (e *UnifiedError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("[%s:%s] %s", e.EngineID, e.Code, e.Message)
}

// Provider wraps a concrete download engine behind TurboDL's unified state/progress/pause/resume/
// error/stats contract (Guardrail #4).
type Provider interface {
	Descriptor() Descriptor
	Engine() turbodl.Engine
	Healthy() bool
	Close() error
}

// BuiltinProvider wraps the default TurboDL native/fallback engine.
type BuiltinProvider struct {
	desc Descriptor
	eng  turbodl.Engine
}

func NewBuiltinProvider(eng turbodl.Engine, version string) *BuiltinProvider {
	name := "TurboDL 原生引擎"
	if eng != nil && !eng.NativeLoaded() {
		name = "TurboDL 兼容引擎"
	}
	return &BuiltinProvider{
		desc: Descriptor{
			ID:      "turbodl-builtin",
			Name:    name,
			Kind:    KindBuiltinTurboDL,
			Version: version,
			BuiltIn: true,
		},
		eng: eng,
	}
}

func (p *BuiltinProvider) Descriptor() Descriptor { return p.desc }
func (p *BuiltinProvider) Engine() turbodl.Engine { return p.eng }
func (p *BuiltinProvider) Healthy() bool          { return p != nil && p.eng != nil }
func (p *BuiltinProvider) Close() error {
	if p == nil || p.eng == nil {
		return nil
	}
	return p.eng.Close()
}

// SameABIDLLProvider hosts a hot-swapped external TurboDL-compatible C-ABI DLL.
type SameABIDLLProvider struct {
	desc Descriptor
	eng  turbodl.Engine
}

func OpenSameABIDLLProvider(desc Descriptor, opts turbodl.EngineOptions) (*SameABIDLLProvider, error) {
	if strings.TrimSpace(desc.ID) == "" {
		return nil, errors.New("enginehub: empty dll engine id")
	}
	if strings.TrimSpace(desc.Endpoint) == "" {
		return nil, errors.New("enginehub: empty dll path")
	}
	if desc.ExpectedSHA256 != "" {
		if err := VerifyFileSHA256(desc.Endpoint, desc.ExpectedSHA256); err != nil {
			return nil, err
		}
	}
	eng, err := turbodl.OpenDLL(desc.Endpoint, opts)
	if err != nil {
		return nil, fmt.Errorf("enginehub: load external dll %q: %w", desc.Endpoint, err)
	}
	desc.Kind = KindSameABIDLL
	if desc.Version == "" {
		desc.Version = "abi-v1"
	}
	return &SameABIDLLProvider{desc: desc, eng: eng}, nil
}

func (p *SameABIDLLProvider) Descriptor() Descriptor { return p.desc }
func (p *SameABIDLLProvider) Engine() turbodl.Engine { return p.eng }
func (p *SameABIDLLProvider) Healthy() bool          { return p != nil && p.eng != nil }
func (p *SameABIDLLProvider) Close() error {
	if p == nil || p.eng == nil {
		return nil
	}
	return p.eng.Close()
}

type persistedHubConfig struct {
	ActiveID     string       `json:"activeId"`
	AutoFailover bool         `json:"autoFailover"`
	Engines      []Descriptor `json:"engines"`
}

type taskBinding struct {
	engineID  string
	backendID uint64
}

type backendTaskKey struct {
	engineID  string
	backendID uint64
}

// Hub is the complete Windows Engine Replacement Hub. It implements turbodl.Engine directly so the
// application can use Hub transparently anywhere a turbodl.Engine is expected, while assigning
// globally unique host task handles mapped bi-directionally to (engineID, backendTaskID), protecting
// active tasks on engine removal, and buffering overflow events so terminal states are never dropped.
type Hub struct {
	mu            sync.RWMutex
	configPath    string
	engineOpts    turbodl.EngineOptions
	providers     map[string]Provider
	order         []string
	activeID      string
	builtinID     string
	autoFailover  bool
	lastErrors    map[string]string
	nextHostID    uint64
	taskOwner     map[uint64]string
	taskBindings  map[uint64]taskBinding
	reverseBind   map[backendTaskKey]uint64
	pendingEvents []turbodl.Event
}

var _ turbodl.Engine = (*Hub)(nil)

func NewHub(builtin Provider, dataDir string, opts turbodl.EngineOptions) *Hub {
	h := &Hub{
		engineOpts:   opts,
		providers:    map[string]Provider{},
		autoFailover: true,
		lastErrors:   map[string]string{},
		nextHostID:   1,
		taskOwner:    map[uint64]string{},
		taskBindings: map[uint64]taskBinding{},
		reverseBind:  map[backendTaskKey]uint64{},
	}
	if dataDir != "" {
		h.configPath = filepath.Join(dataDir, "engines.json")
	}
	if builtin != nil {
		id := builtin.Descriptor().ID
		h.providers[id] = builtin
		h.order = append(h.order, id)
		h.activeID = id
		h.builtinID = id
	}
	if h.configPath != "" {
		_ = h.loadConfigLocked()
	}
	return h
}

func (h *Hub) loadConfigLocked() error {
	raw, err := os.ReadFile(h.configPath)
	if err != nil || len(raw) == 0 {
		return err
	}
	var cfg persistedHubConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	h.autoFailover = cfg.AutoFailover
	for _, desc := range cfg.Engines {
		if desc.BuiltIn || desc.ID == "" || desc.ID == h.builtinID {
			continue
		}
		p, err := h.instantiateProvider(desc)
		if err != nil {
			h.lastErrors[desc.ID] = err.Error()
			continue
		}
		h.providers[desc.ID] = p
		if !containsString(h.order, desc.ID) {
			h.order = append(h.order, desc.ID)
		}
	}
	if cfg.ActiveID != "" {
		if p, ok := h.providers[cfg.ActiveID]; ok && p.Healthy() {
			h.activeID = cfg.ActiveID
		}
	}
	return nil
}

func (h *Hub) saveConfigLocked() error {
	if h.configPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(h.configPath), 0o755); err != nil {
		return err
	}
	cfg := persistedHubConfig{
		ActiveID:     h.activeID,
		AutoFailover: h.autoFailover,
		Engines:      make([]Descriptor, 0, len(h.order)),
	}
	for _, id := range h.order {
		if p, ok := h.providers[id]; ok {
			desc := p.Descriptor()
			if !desc.BuiltIn {
				cfg.Engines = append(cfg.Engines, desc)
			}
		}
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := h.configPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, h.configPath); err != nil {
		_ = os.WriteFile(h.configPath, raw, 0o600)
		_ = os.Remove(tmp)
	}
	return nil
}

func (h *Hub) instantiateProvider(desc Descriptor) (Provider, error) {
	switch desc.Kind {
	case KindSameABIDLL:
		return OpenSameABIDLLProvider(desc, h.engineOpts)
	case KindAria2RPC:
		return NewAria2JSONRPCProvider(desc.ID, desc.Name, desc.Endpoint, desc.Secret)
	case KindGopeedREST:
		return NewGopeedRESTProvider(desc.ID, desc.Name, desc.Endpoint, desc.Secret)
	case KindYtDlpCLI:
		return NewYtDlpCLIProvider(desc.ID, desc.Name, desc.Endpoint, desc.FormatPreset)
	default:
		return nil, fmt.Errorf("enginehub: unsupported engine kind %q", desc.Kind)
	}
}

// AddAndPersist instantiates, verifies, registers, and persists an external engine descriptor.
func (h *Hub) AddAndPersist(desc Descriptor) error {
	p, err := h.instantiateProvider(desc)
	if err != nil {
		return err
	}
	if err := h.Register(p); err != nil {
		_ = p.Close()
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.saveConfigLocked()
}

func (h *Hub) Register(p Provider) error {
	if p == nil {
		return errors.New("enginehub: nil provider")
	}
	desc := p.Descriptor()
	id := strings.TrimSpace(desc.ID)
	if id == "" {
		return errors.New("enginehub: empty provider id")
	}
	if desc.Kind == KindSameABIDLL && desc.Endpoint != "" && desc.ExpectedSHA256 != "" {
		if err := VerifyFileSHA256(desc.Endpoint, desc.ExpectedSHA256); err != nil {
			return err
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if id == h.builtinID {
		return errors.New("enginehub: cannot overwrite built-in engine")
	}
	if prev, exists := h.providers[id]; exists && prev != p && !prev.Descriptor().BuiltIn {
		if h.countEngineTasksLocked(id) > 0 {
			return fmt.Errorf("enginehub: cannot replace provider %q while tasks are still bound to it", id)
		}
		_ = prev.Close()
	} else if !exists {
		h.order = append(h.order, id)
	}
	h.providers[id] = p
	delete(h.lastErrors, id)
	return nil
}

func (h *Hub) countEngineTasksLocked(engineID string) int {
	n := 0
	for _, b := range h.taskBindings {
		if b.engineID == engineID {
			n++
		}
	}
	return n
}

func (h *Hub) bindTaskLocked(engineID string, backendID uint64) uint64 {
	key := backendTaskKey{engineID: engineID, backendID: backendID}
	if existing, ok := h.reverseBind[key]; ok {
		return existing
	}
	hostID := h.nextHostID
	h.nextHostID++
	h.taskOwner[hostID] = engineID
	h.taskBindings[hostID] = taskBinding{engineID: engineID, backendID: backendID}
	h.reverseBind[key] = hostID
	return hostID
}

func (h *Hub) Remove(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if id == h.builtinID {
		return errors.New("enginehub: cannot remove built-in engine")
	}
	p, ok := h.providers[id]
	if !ok {
		return fmt.Errorf("enginehub: unknown provider %q", id)
	}
	if activeCnt := h.countEngineTasksLocked(id); activeCnt > 0 {
		return fmt.Errorf("enginehub: 引擎 %q 仍有 %d 个关联任务，请先暂停/完成或移除任务后再删除引擎", id, activeCnt)
	}
	_ = p.Close()
	delete(h.providers, id)
	delete(h.lastErrors, id)
	nextOrder := make([]string, 0, len(h.order))
	for _, x := range h.order {
		if x != id {
			nextOrder = append(nextOrder, x)
		}
	}
	h.order = nextOrder
	if h.activeID == id {
		h.activeID = h.builtinID
	}
	return h.saveConfigLocked()
}

func (h *Hub) SetAutoFailover(on bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.autoFailover = on
	return h.saveConfigLocked()
}

func (h *Hub) AutoFailover() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.autoFailover
}

func (h *Hub) List() []Descriptor {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]Descriptor, 0, len(h.order))
	for _, id := range h.order {
		if p, ok := h.providers[id]; ok {
			out = append(out, p.Descriptor())
		}
	}
	return out
}

func (h *Hub) Statuses() []HealthStatus {
	h.mu.RLock()
	order := append([]string(nil), h.order...)
	activeID := h.activeID
	providers := make(map[string]Provider, len(h.providers))
	for k, v := range h.providers {
		providers[k] = v
	}
	counts := map[string]int{}
	for _, owner := range h.taskOwner {
		counts[owner]++
	}
	errs := map[string]string{}
	for k, v := range h.lastErrors {
		errs[k] = v
	}
	h.mu.RUnlock()

	out := make([]HealthStatus, 0, len(order))
	for _, id := range order {
		p, ok := providers[id]
		if !ok {
			continue
		}
		out = append(out, HealthStatus{
			Descriptor:  p.Descriptor(),
			Active:      id == activeID,
			Healthy:     p.Healthy(),
			ActiveTasks: counts[id],
			LastError:   errs[id],
		})
	}
	return out
}

func (h *Hub) ActiveID() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.activeID
}

func (h *Hub) SetActive(id string) error {
	h.mu.Lock()
	p, ok := h.providers[id]
	h.mu.Unlock()
	if !ok {
		return fmt.Errorf("enginehub: unknown provider %q", id)
	}
	if !p.Healthy() {
		return fmt.Errorf("enginehub: provider %q is currently unreachable/unhealthy", id)
	}
	h.mu.Lock()
	h.activeID = id
	err := h.saveConfigLocked()
	h.mu.Unlock()
	return err
}

func (h *Hub) ActiveProvider() (Provider, error) {
	h.mu.RLock()
	active := h.providers[h.activeID]
	builtin := h.providers[h.builtinID]
	failover := h.autoFailover
	activeID := h.activeID
	h.mu.RUnlock()

	if active != nil && active.Healthy() {
		return active, nil
	}
	if failover && builtin != nil && builtin.Healthy() {
		return builtin, nil
	}
	return nil, &UnifiedError{EngineID: activeID, Code: "ENGINE_UNAVAILABLE", Message: "no healthy download engine available"}
}

func (h *Hub) resolveTaskBinding(hostTaskID uint64) (Provider, uint64, error) {
	h.mu.RLock()
	bind, bound := h.taskBindings[hostTaskID]
	var p Provider
	if bound {
		p = h.providers[bind.engineID]
	}
	h.mu.RUnlock()
	if !bound {
		return nil, 0, &UnifiedError{EngineID: "", Code: "TASK_BINDING_MISSING", Message: fmt.Sprintf("task handle %d is not bound to any active engine", hostTaskID)}
	}
	if p == nil || p.Engine() == nil {
		return nil, 0, &UnifiedError{EngineID: bind.engineID, Code: "ENGINE_REMOVED", Message: fmt.Sprintf("owning engine %q is no longer available", bind.engineID)}
	}
	return p, bind.backendID, nil
}

// --- Full turbodl.Engine implementation on Hub ---

func (h *Hub) BackendName() string {
	p, err := h.ActiveProvider()
	if err != nil {
		return "enginehub(offline)"
	}
	return fmt.Sprintf("%s [%s]", p.Descriptor().Name, p.Engine().BackendName())
}

func (h *Hub) NativeLoaded() bool {
	p, err := h.ActiveProvider()
	if err != nil {
		return false
	}
	return p.Engine().NativeLoaded()
}

func (h *Hub) Capabilities() string {
	p, err := h.ActiveProvider()
	if err != nil {
		return ""
	}
	return p.Engine().Capabilities()
}

func (h *Hub) Submit(ctx context.Context, opts turbodl.TaskOptions) (uint64, error) {
	id, _, err := h.SubmitWithOwner(ctx, opts)
	return id, err
}

func (h *Hub) SubmitWithOwner(ctx context.Context, opts turbodl.TaskOptions) (uint64, string, error) {
	p, err := h.ActiveProvider()
	if err != nil {
		return 0, "", err
	}
	backendID, err := p.Engine().Submit(ctx, opts)
	if err != nil {
		h.mu.Lock()
		h.lastErrors[p.Descriptor().ID] = err.Error()
		failover := h.autoFailover
		bp := h.providers[h.builtinID]
		h.mu.Unlock()
		if failover && p.Descriptor().ID != h.builtinID && bp != nil && bp.Healthy() {
			fallbackBackendID, ferr := bp.Engine().Submit(ctx, opts)
			if ferr == nil {
				h.mu.Lock()
				hostID := h.bindTaskLocked(bp.Descriptor().ID, fallbackBackendID)
				h.mu.Unlock()
				return hostID, bp.Descriptor().ID, nil
			}
		}
		return 0, p.Descriptor().ID, NormalizeError(p.Descriptor().ID, err)
	}
	h.mu.Lock()
	hostID := h.bindTaskLocked(p.Descriptor().ID, backendID)
	delete(h.lastErrors, p.Descriptor().ID)
	h.mu.Unlock()
	return hostID, p.Descriptor().ID, nil
}

func (h *Hub) SubmitMedia(ctx context.Context, opts turbodl.TaskOptions, protocol uint32, parallelSegments uint32) (uint64, error) {
	p, err := h.ActiveProvider()
	if err != nil {
		return 0, err
	}
	backendID, err := p.Engine().SubmitMedia(ctx, opts, protocol, parallelSegments)
	if err != nil {
		h.mu.RLock()
		failover := h.autoFailover
		bp := h.providers[h.builtinID]
		h.mu.RUnlock()
		if failover && p.Descriptor().ID != h.builtinID && bp != nil && bp.Healthy() {
			fid, ferr := bp.Engine().SubmitMedia(ctx, opts, protocol, parallelSegments)
			if ferr == nil {
				h.mu.Lock()
				hostID := h.bindTaskLocked(bp.Descriptor().ID, fid)
				h.mu.Unlock()
				return hostID, nil
			}
		}
		return 0, NormalizeError(p.Descriptor().ID, err)
	}
	h.mu.Lock()
	hostID := h.bindTaskLocked(p.Descriptor().ID, backendID)
	h.mu.Unlock()
	return hostID, nil
}

func (h *Hub) SubmitTorrent(ctx context.Context, torrentOrMagnet, destDir, stableKey string, peerLimit uint32) (uint64, error) {
	p, err := h.ActiveProvider()
	if err != nil {
		return 0, err
	}
	backendID, err := p.Engine().SubmitTorrent(ctx, torrentOrMagnet, destDir, stableKey, peerLimit)
	if err != nil {
		return 0, NormalizeError(p.Descriptor().ID, err)
	}
	h.mu.Lock()
	hostID := h.bindTaskLocked(p.Descriptor().ID, backendID)
	h.mu.Unlock()
	return hostID, nil
}

func (h *Hub) ReplaceSource(taskID uint64, newURL string, headers map[string]string) error {
	p, backendID, err := h.resolveTaskBinding(taskID)
	if err != nil {
		return err
	}
	return p.Engine().ReplaceSource(backendID, newURL, headers)
}

func (h *Hub) Control(taskID uint64, command uint32) error {
	p, backendID, err := h.resolveTaskBinding(taskID)
	if err != nil {
		return err
	}
	if err := p.Engine().Control(backendID, command); err != nil {
		return NormalizeError(p.Descriptor().ID, err)
	}
	return nil
}

func (h *Hub) Forget(taskID uint64) error {
	p, backendID, err := h.resolveTaskBinding(taskID)
	if err != nil {
		return err
	}
	ferr := p.Engine().Forget(backendID)
	if ferr == nil {
		h.mu.Lock()
		if bind, ok := h.taskBindings[taskID]; ok {
			delete(h.reverseBind, backendTaskKey{engineID: bind.engineID, backendID: bind.backendID})
			delete(h.taskBindings, taskID)
		}
		delete(h.taskOwner, taskID)
		h.mu.Unlock()
	}
	return ferr
}

func (h *Hub) Query(taskID uint64) (turbodl.Snapshot, error) {
	p, backendID, err := h.resolveTaskBinding(taskID)
	if err != nil {
		return turbodl.Snapshot{}, err
	}
	snap, err := p.Engine().Query(backendID)
	if err != nil {
		return turbodl.Snapshot{}, NormalizeError(p.Descriptor().ID, err)
	}
	snap.TaskID = taskID
	return snap, nil
}

func (h *Hub) QueryTransferStats(taskID uint64) (turbodl.TransferStats, error) {
	p, backendID, err := h.resolveTaskBinding(taskID)
	if err != nil {
		return turbodl.TransferStats{}, err
	}
	return p.Engine().QueryTransferStats(backendID)
}

func (h *Hub) QueryHTTPMetrics(taskID uint64) (turbodl.HTTPMetrics, error) {
	p, backendID, err := h.resolveTaskBinding(taskID)
	if err != nil {
		return turbodl.HTTPMetrics{}, err
	}
	return p.Engine().QueryHTTPMetrics(backendID)
}

func isTerminalEventState(st uint32) bool {
	return st == turbodl.StateCompleted || st == turbodl.StateFailed || st == turbodl.StateCancelled
}

func (h *Hub) Poll(maxEvents int) ([]turbodl.Event, error) {
	h.mu.RLock()
	providers := make([]Provider, 0, len(h.providers))
	for _, id := range h.order {
		if p, ok := h.providers[id]; ok {
			providers = append(providers, p)
		}
	}
	h.mu.RUnlock()

	var polled []turbodl.Event
	for _, p := range providers {
		if p.Engine() == nil {
			continue
		}
		engID := p.Descriptor().ID
		evs, err := p.Engine().Poll(maxEvents)
		if err != nil {
			h.mu.Lock()
			h.lastErrors[engID] = err.Error()
			h.mu.Unlock()
			continue
		}
		if len(evs) > 0 {
			h.mu.RLock()
			for _, ev := range evs {
				if hostID, ok := h.reverseBind[backendTaskKey{engineID: engID, backendID: ev.Snapshot.TaskID}]; ok {
					ev.Snapshot.TaskID = hostID
					polled = append(polled, ev)
				}
			}
			h.mu.RUnlock()
		}
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if len(polled) > 0 {
		h.pendingEvents = append(h.pendingEvents, polled...)
	}
	if len(h.pendingEvents) == 0 {
		return nil, nil
	}
	// Keep chronological per-task order and prevent stale progress from rolling back a terminal event.
	hasTerminalForTask := make(map[uint64]bool)
	for _, ev := range h.pendingEvents {
		if isTerminalEventState(ev.Snapshot.State) {
			hasTerminalForTask[ev.Snapshot.TaskID] = true
		}
	}
	var terminalEvs, progressEvs []turbodl.Event
	seenTerminal := make(map[uint64]bool)
	for _, ev := range h.pendingEvents {
		if isTerminalEventState(ev.Snapshot.State) {
			// Deduplicate repeated identical terminal events for the same task within one batch.
			if !seenTerminal[ev.Snapshot.TaskID] {
				seenTerminal[ev.Snapshot.TaskID] = true
				terminalEvs = append(terminalEvs, ev)
			}
		} else if !hasTerminalForTask[ev.Snapshot.TaskID] {
			progressEvs = append(progressEvs, ev)
		}
	}
	// Emit progress for non-terminal tasks and guaranteed terminal events (never progress after terminal for same task).
	ordered := append(terminalEvs, progressEvs...)
	if maxEvents > 0 && len(ordered) > maxEvents {
		batch := append([]turbodl.Event(nil), ordered[:maxEvents]...)
		h.pendingEvents = append([]turbodl.Event(nil), ordered[maxEvents:]...)
		// Cap backlog of stale non-terminal events so memory stays bounded without duplicating terminal events.
		if len(h.pendingEvents) > 1024 {
			var kept []turbodl.Event
			var nonTerminal []turbodl.Event
			for _, ev := range h.pendingEvents {
				if isTerminalEventState(ev.Snapshot.State) {
					kept = append(kept, ev)
				} else {
					nonTerminal = append(nonTerminal, ev)
				}
			}
			if len(kept) < 512 && len(nonTerminal) > 0 {
				want := 512 - len(kept)
				if want > len(nonTerminal) {
					want = len(nonTerminal)
				}
				kept = append(kept, nonTerminal[len(nonTerminal)-want:]...)
			}
			h.pendingEvents = kept
		}
		return batch, nil
	}
	h.pendingEvents = nil
	return ordered, nil
}

func (h *Hub) SetSpeedLimit(bytesPerSec uint64) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var firstErr error
	for _, p := range h.providers {
		if p.Engine() != nil {
			if err := p.Engine().SetSpeedLimit(bytesPerSec); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (h *Hub) SetTaskSpeedLimit(taskID uint64, bytesPerSec uint64) error {
	p, engID, err := h.resolveTaskBinding(taskID)
	if err != nil {
		return err
	}
	return p.Engine().SetTaskSpeedLimit(engID, bytesPerSec)
}

func (h *Hub) ApplyTaskPolicy(taskID uint64, update turbodl.TaskPolicyUpdate) error {
	p, engID, err := h.resolveTaskBinding(taskID)
	if err != nil {
		return err
	}
	return p.Engine().ApplyTaskPolicy(engID, update)
}

func (h *Hub) SetMaxActiveTasks(maxTasks uint32) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var firstErr error
	for _, p := range h.providers {
		if p.Engine() != nil {
			if err := p.Engine().SetMaxActiveTasks(maxTasks); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (h *Hub) NotifyNetworkChanged() error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, p := range h.providers {
		if p.Engine() != nil {
			_ = p.Engine().NotifyNetworkChanged()
		}
	}
	return nil
}

func (h *Hub) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	var firstErr error
	for _, id := range h.order {
		if p, ok := h.providers[id]; ok {
			if err := p.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// VerifyFileSHA256 checks an external same-ABI DLL against its declared hex SHA-256 digest.
func VerifyFileSHA256(path, expectedHex string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("enginehub: open dll %q: %w", path, err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("enginehub: hash dll %q: %w", path, err)
	}
	actual := hex.EncodeToString(h.Sum(nil))
	want := strings.ToLower(strings.TrimSpace(expectedHex))
	if actual != want {
		return fmt.Errorf("enginehub: dll sha256 mismatch: got %s want %s", actual, want)
	}
	return nil
}

// NormalizeError converts heterogeneous engine error strings into a unified semantic error code.
func NormalizeError(engineID string, err error) *UnifiedError {
	if err == nil {
		return nil
	}
	if ue, ok := err.(*UnifiedError); ok {
		return ue
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	code := "UNKNOWN"
	status := 0
	switch {
	case strings.Contains(low, "403") || strings.Contains(low, "forbidden"):
		code, status = "HTTP_403", 403
	case strings.Contains(low, "404") || strings.Contains(low, "not found"):
		code, status = "HTTP_404", 404
	case strings.Contains(low, "429") || strings.Contains(low, "too many"):
		code, status = "HTTP_429", 429
	case strings.Contains(low, "no space") || strings.Contains(low, "disk full"):
		code = "DISK_FULL"
	case strings.Contains(low, "connection refused") || strings.Contains(low, "unavailable") || strings.Contains(low, "eof"):
		code = "ENGINE_UNAVAILABLE"
	case strings.Contains(low, "timeout") || strings.Contains(low, "network") || strings.Contains(low, "tls"):
		code = "NETWORK"
	}
	return &UnifiedError{EngineID: engineID, Code: code, HTTPStatus: status, Message: msg}
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

var _ = time.Second

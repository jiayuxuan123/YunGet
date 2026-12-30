package extkernel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// FiberState represents the explicit lifecycle state of a managed extension fiber.
type FiberState string

const (
	FiberIdle         FiberState = "idle"
	FiberActivating   FiberState = "activating"
	FiberActive       FiberState = "active"
	FiberDeactivating FiberState = "deactivating"
	FiberFailed       FiberState = "failed"
	FiberQuarantined  FiberState = "quarantined"
)

// Effect represents one reversible side-effect registered during extension activation.
type Effect struct {
	Name string
	Undo func() error
}

// ActivationContext records reversible side-effects for deterministic LIFO teardown.
type ActivationContext struct {
	mu      sync.Mutex
	effects []Effect
}

func (c *ActivationContext) RegisterEffect(name string, undo func() error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.effects = append(c.effects, Effect{Name: name, Undo: undo})
}

func (c *ActivationContext) unwindLIFO() []error {
	c.mu.Lock()
	effects := append([]Effect(nil), c.effects...)
	c.effects = nil
	c.mu.Unlock()

	var errs []error
	for i := len(effects) - 1; i >= 0; i-- {
		if effects[i].Undo == nil {
			continue
		}
		if err := effects[i].Undo(); err != nil {
			errs = append(errs, fmt.Errorf("undo %s: %w", effects[i].Name, err))
		}
	}
	return errs
}

// FiberSpec describes an extension registered with the FiberRuntime.
type FiberSpec struct {
	ID               string
	ActivationEvents []string
	Activate         func(ctx context.Context, act *ActivationContext) error
}

type managedFiber struct {
	spec      FiberSpec
	state     FiberState
	lastError string
	actCtx    *ActivationContext
}

// FiberRuntime manages lazy activation via activationEvents and strict LIFO effect rollback.
type FiberRuntime struct {
	mu       sync.Mutex
	safeMode bool
	fibers   map[string]*managedFiber
}

func NewFiberRuntime(safeMode bool) *FiberRuntime {
	return &FiberRuntime{
		safeMode: safeMode,
		fibers:   map[string]*managedFiber{},
	}
}

func (r *FiberRuntime) SetSafeMode(enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.safeMode = enabled
}

func (r *FiberRuntime) Register(spec FiberSpec) error {
	id := strings.TrimSpace(spec.ID)
	if id == "" || spec.Activate == nil {
		return errors.New("extkernel: fiber id and activate fn are required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	spec.ID = id
	r.fibers[id] = &managedFiber{spec: spec, state: FiberIdle}
	return nil
}

func (r *FiberRuntime) State(id string) FiberState {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.fibers[strings.TrimSpace(id)]
	if !ok {
		return FiberIdle
	}
	return f.state
}

func (r *FiberRuntime) LastError(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.fibers[strings.TrimSpace(id)]
	if !ok {
		return ""
	}
	return f.lastError
}

// Activate activates a single fiber idempotently. If Activate fails, all registered
// effects are immediately unwound in LIFO order.
func (r *FiberRuntime) Activate(ctx context.Context, id string) error {
	r.mu.Lock()
	if r.safeMode {
		r.mu.Unlock()
		return fmt.Errorf("extkernel: safe mode active, refusing to activate %q", id)
	}
	f, ok := r.fibers[strings.TrimSpace(id)]
	if !ok {
		r.mu.Unlock()
		return fmt.Errorf("extkernel: unknown fiber %q", id)
	}
	if f.state == FiberActive {
		r.mu.Unlock()
		return nil
	}
	if f.state == FiberQuarantined {
		r.mu.Unlock()
		return fmt.Errorf("extkernel: fiber %q is quarantined", id)
	}
	f.state = FiberActivating
	actCtx := &ActivationContext{}
	activateFn := f.spec.Activate
	r.mu.Unlock()

	err := activateFn(ctx, actCtx)
	if err != nil {
		undoErrs := actCtx.unwindLIFO()
		r.mu.Lock()
		f.state = FiberFailed
		f.lastError = err.Error()
		f.actCtx = nil
		r.mu.Unlock()
		if len(undoErrs) > 0 {
			return fmt.Errorf("activate %s failed (%w); rollback errors: %v", id, err, undoErrs)
		}
		return err
	}

	r.mu.Lock()
	f.state = FiberActive
	f.lastError = ""
	f.actCtx = actCtx
	r.mu.Unlock()
	return nil
}

// Deactivate tears down an active fiber, running all registered effects in strict LIFO order.
func (r *FiberRuntime) Deactivate(id string) error {
	r.mu.Lock()
	f, ok := r.fibers[strings.TrimSpace(id)]
	if !ok || f.state != FiberActive {
		r.mu.Unlock()
		return nil
	}
	f.state = FiberDeactivating
	actCtx := f.actCtx
	f.actCtx = nil
	r.mu.Unlock()

	var undoErrs []error
	if actCtx != nil {
		undoErrs = actCtx.unwindLIFO()
	}

	r.mu.Lock()
	f.state = FiberIdle
	r.mu.Unlock()

	if len(undoErrs) > 0 {
		return fmt.Errorf("deactivate %s undo errors: %v", id, undoErrs)
	}
	return nil
}

// EmitEvent lazily activates all Idle fibers whose activationEvents match event.
func (r *FiberRuntime) EmitEvent(ctx context.Context, event string) ([]string, map[string]error) {
	ev := strings.TrimSpace(event)
	r.mu.Lock()
	if r.safeMode {
		r.mu.Unlock()
		return nil, nil
	}
	var toActivate []string
	for id, f := range r.fibers {
		if f.state != FiberIdle {
			continue
		}
		if matchesActivationEvent(f.spec.ActivationEvents, ev) {
			toActivate = append(toActivate, id)
		}
	}
	r.mu.Unlock()

	var activated []string
	errs := map[string]error{}
	for _, id := range toActivate {
		if err := r.Activate(ctx, id); err != nil {
			errs[id] = err
		} else {
			activated = append(activated, id)
		}
	}
	return activated, errs
}

func matchesActivationEvent(declared []string, event string) bool {
	if event == "" {
		return false
	}
	for _, pat := range declared {
		p := strings.TrimSpace(pat)
		if p == "*" || p == event {
			return true
		}
		if strings.HasSuffix(p, ":*") && strings.HasPrefix(event, strings.TrimSuffix(p, "*")) {
			return true
		}
	}
	return false
}

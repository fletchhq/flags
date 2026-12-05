package flags

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
)

var (
	// ErrUnknownFlag is returned for a flag that was never defined.
	ErrUnknownFlag = errors.New("flags: unknown flag")
	// ErrTypeMismatch is returned when a value does not have the flag's type.
	ErrTypeMismatch = errors.New("flags: type mismatch")
)

// Manager evaluates flags against a Store.
type Manager struct {
	store        Store
	allowUnknown bool

	mu   sync.RWMutex
	defs map[string]*definition
}

// Option configures a Manager.
type Option func(*Manager)

// WithAllowUnknown makes Active report false, and Set and Forget do nothing,
// for flags that were never defined, instead of returning ErrUnknownFlag.
func WithAllowUnknown() Option { return func(m *Manager) { m.allowUnknown = true } }

// NewManager returns a Manager that persists values in store.
func NewManager(store Store, opts ...Option) *Manager {
	m := &Manager{store: store, defs: map[string]*definition{}}
	for _, o := range opts {
		o(m)
	}
	return m
}

// Define registers a boolean flag.
func (m *Manager) Define(name string, r Resolver[bool]) BoolFlag {
	return DefineBool(m, name, r)
}

// Store returns the manager's Store.
func (m *Manager) Store() Store { return m.store }

// Names returns the defined flag names in order.
func (m *Manager) Names() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make([]string, 0, len(m.defs))
	for n := range m.defs {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

func (m *Manager) register(d *definition) {
	if d.name == "" || d.name == "*" {
		panic("flags: invalid flag name " + d.name)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, dup := m.defs[d.name]; dup {
		panic("flags: flag already defined: " + d.name)
	}
	m.defs[d.name] = d
}

func (m *Manager) registerIfAbsent(d *definition) error {
	if d.name == "" || d.name == everyoneKey {
		return fmt.Errorf("flags: invalid flag name %q", d.name)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.defs[d.name]; !ok {
		m.defs[d.name] = d
	}
	return nil
}

func (m *Manager) lookup(name string) (*definition, error) {
	m.mu.RLock()
	d, ok := m.defs[name]
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownFlag, name)
	}
	return d, nil
}

func (m *Manager) get(ctx context.Context, name string, scope Scope) (any, error) {
	d, err := m.lookup(name)
	if err != nil {
		return nil, err
	}
	key := scopeKey(scope)
	rc := cacheFrom(ctx)
	if rc != nil {
		if v, ok := rc.get(name, key); ok {
			return v, nil
		}
	}
	v, err := m.load(ctx, d, scope, key)
	if err != nil {
		return nil, err
	}
	if rc != nil {
		rc.put(name, key, v)
	}
	return v, nil
}

func (m *Manager) load(ctx context.Context, d *definition, scope Scope, key string) (any, error) {
	keys := []string{everyoneKey, key}
	if key == everyoneKey {
		keys = keys[:1]
	}
	for _, k := range keys {
		raw, ok, err := m.store.Get(ctx, d.name, k)
		if err != nil {
			return nil, err
		}
		if ok {
			v, err := d.decode(raw)
			if err != nil {
				return nil, fmt.Errorf("flags: decode %q for %q: %w", d.name, k, err)
			}
			return v, nil
		}
	}
	v, err := d.resolve(context.WithValue(ctx, flagNameKey{}, d.name), scope)
	if err != nil {
		return nil, fmt.Errorf("flags: resolve %q: %w", d.name, err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("flags: encode %q: %w", d.name, err)
	}
	if err := m.store.Set(ctx, d.name, key, raw); err != nil {
		return nil, err
	}
	return v, nil
}

// Active reports whether the flag is on for scope. A boolean flag is on when
// true; a flag of any other type is on when its value is not the zero value.
func (m *Manager) Active(ctx context.Context, name string, scope Scope) (bool, error) {
	v, err := m.get(ctx, name, scope)
	if err != nil {
		if m.allowUnknown && errors.Is(err, ErrUnknownFlag) {
			return false, nil
		}
		return false, err
	}
	return isActive(v), nil
}

// Value returns the flag's value for scope as type V.
func Value[V any](ctx context.Context, m *Manager, name string, scope Scope) (V, error) {
	var zero V
	a, err := m.get(ctx, name, scope)
	if err != nil {
		return zero, err
	}
	v, ok := a.(V)
	if !ok {
		return zero, fmt.Errorf("%w: flag %q holds %T, asked for %T", ErrTypeMismatch, name, a, zero)
	}
	return v, nil
}

// AllActive returns the sorted names of the defined flags that are on for
// scope.
func (m *Manager) AllActive(ctx context.Context, scope Scope) ([]string, error) {
	var on []string
	for _, n := range m.Names() {
		ok, err := m.Active(ctx, n, scope)
		if err != nil {
			return nil, err
		}
		if ok {
			on = append(on, n)
		}
	}
	return on, nil
}

// Set stores value as the flag's value for scope. value must have the flag's
// type.
func (m *Manager) Set(ctx context.Context, name string, scope Scope, value any) error {
	d, err := m.lookup(name)
	if err != nil {
		if m.allowUnknown && errors.Is(err, ErrUnknownFlag) {
			return nil
		}
		return err
	}
	v, err := d.coerce(value)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("flags: encode %q: %w", name, err)
	}
	key := scopeKey(scope)
	if err := m.store.Set(ctx, name, key, raw); err != nil {
		return err
	}
	m.invalidate(ctx, name, key)
	return nil
}

// SetForEveryone stores value as an override that wins over every scope's own
// value and over the resolver.
func (m *Manager) SetForEveryone(ctx context.Context, name string, value any) error {
	return m.Set(ctx, name, Everyone, value)
}

// Activate turns a boolean flag on for scope.
func (m *Manager) Activate(ctx context.Context, name string, scope Scope) error {
	return m.Set(ctx, name, scope, true)
}

// Deactivate turns a boolean flag off for scope.
func (m *Manager) Deactivate(ctx context.Context, name string, scope Scope) error {
	return m.Set(ctx, name, scope, false)
}

// Forget removes the stored value for scope, so the resolver runs again on
// the next read. Forgetting Everyone removes the override.
func (m *Manager) Forget(ctx context.Context, name string, scope Scope) error {
	if _, err := m.lookup(name); err != nil {
		if m.allowUnknown && errors.Is(err, ErrUnknownFlag) {
			return nil
		}
		return err
	}
	key := scopeKey(scope)
	if err := m.store.Delete(ctx, name, key); err != nil {
		return err
	}
	m.invalidate(ctx, name, key)
	return nil
}

// Purge removes every stored value of the named flags, or of all flags when
// none is named.
func (m *Manager) Purge(ctx context.Context, names ...string) error {
	if err := m.store.Purge(ctx, names...); err != nil {
		return err
	}
	if rc := cacheFrom(ctx); rc != nil {
		rc.dropFlags(names...)
	}
	return nil
}

// FlushCache empties the request cache of ctx. It does nothing when ctx has
// none.
func (m *Manager) FlushCache(ctx context.Context) {
	if rc := cacheFrom(ctx); rc != nil {
		rc.dropFlags()
	}
}

func (m *Manager) invalidate(ctx context.Context, name, key string) {
	rc := cacheFrom(ctx)
	if rc == nil {
		return
	}
	if key == everyoneKey {
		rc.dropFlags(name)
		return
	}
	rc.drop(name, key)
}

// Scoped is a Manager bound to one scope.
type Scoped struct {
	m     *Manager
	scope Scope
}

// For returns a view of the manager for scope.
func (m *Manager) For(scope Scope) Scoped { return Scoped{m: m, scope: scope} }

// Active reports whether the flag is on for the bound scope.
func (s Scoped) Active(ctx context.Context, name string) (bool, error) {
	return s.m.Active(ctx, name, s.scope)
}

// AllActive returns the names of the flags that are on for the bound scope.
func (s Scoped) AllActive(ctx context.Context) ([]string, error) {
	return s.m.AllActive(ctx, s.scope)
}

// Set stores value for the bound scope.
func (s Scoped) Set(ctx context.Context, name string, value any) error {
	return s.m.Set(ctx, name, s.scope, value)
}

// Activate turns the flag on for the bound scope.
func (s Scoped) Activate(ctx context.Context, name string) error {
	return s.m.Activate(ctx, name, s.scope)
}

// Deactivate turns the flag off for the bound scope.
func (s Scoped) Deactivate(ctx context.Context, name string) error {
	return s.m.Deactivate(ctx, name, s.scope)
}

// Forget drops the bound scope's stored value.
func (s Scoped) Forget(ctx context.Context, name string) error {
	return s.m.Forget(ctx, name, s.scope)
}

// ScopedValue returns the value of a flag for the scope bound to s.
func ScopedValue[V any](ctx context.Context, s Scoped, name string) (V, error) {
	return Value[V](ctx, s.m, name, s.scope)
}

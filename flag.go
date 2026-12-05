package flags

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
)

// Resolver computes a flag's value for a scope the first time it is needed.
// The result is stored, so the resolver does not run again for that scope
// until the value is forgotten. FlagName(ctx) returns the flag's name.
type Resolver[V any] func(ctx context.Context, scope Scope) (V, error)

type definition struct {
	name    string
	resolve func(ctx context.Context, scope Scope) (any, error)
	decode  func([]byte) (any, error)
	coerce  func(any) (any, error)
}

func newDefinition[V any](name string, r Resolver[V]) *definition {
	return &definition{
		name: name,
		resolve: func(ctx context.Context, scope Scope) (any, error) {
			return r(ctx, scope)
		},
		decode: func(b []byte) (any, error) {
			var v V
			if err := json.Unmarshal(b, &v); err != nil {
				return nil, err
			}
			return v, nil
		},
		coerce: func(a any) (any, error) {
			v, ok := a.(V)
			if !ok {
				var zero V
				return nil, fmt.Errorf("%w: flag %q holds %T, got %T", ErrTypeMismatch, name, zero, a)
			}
			return v, nil
		},
	}
}

func isActive(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	}
	return !reflect.ValueOf(v).IsZero()
}

// Flag is a defined flag whose values have type V.
type Flag[V any] struct {
	m    *Manager
	name string
}

// BoolFlag is a Flag that is either on or off.
type BoolFlag = Flag[bool]

// Define registers a flag called name with the manager and returns a typed
// handle. It panics if name is empty, r is nil, or name is already defined.
func Define[V any](m *Manager, name string, r Resolver[V]) Flag[V] {
	if r == nil {
		panic("flags: nil resolver for " + name)
	}
	m.register(newDefinition(name, r))
	return Flag[V]{m: m, name: name}
}

// DefineBool is Define for a boolean flag.
func DefineBool(m *Manager, name string, r Resolver[bool]) BoolFlag {
	return Define(m, name, r)
}

// Name returns the flag's name.
func (f Flag[V]) Name() string { return f.name }

// Value returns the flag's value for scope.
func (f Flag[V]) Value(ctx context.Context, scope Scope) (V, error) {
	return Value[V](ctx, f.m, f.name, scope)
}

// Active reports whether the flag is on for scope.
func (f Flag[V]) Active(ctx context.Context, scope Scope) (bool, error) {
	return f.m.Active(ctx, f.name, scope)
}

// Set stores v as the flag's value for scope.
func (f Flag[V]) Set(ctx context.Context, scope Scope, v V) error {
	return f.m.Set(ctx, f.name, scope, v)
}

// Forget drops the stored value for scope so the resolver runs again.
func (f Flag[V]) Forget(ctx context.Context, scope Scope) error {
	return f.m.Forget(ctx, f.name, scope)
}

// DefineLike defines a flag called name whose type is the type of sample and
// whose resolver yields that type's zero value. It does nothing if name is
// already defined. It exists for tools and tests that learn a flag's type
// only at run time; application code uses Define.
func DefineLike(m *Manager, name string, sample any) error {
	typ := reflect.TypeOf(sample)
	if typ == nil {
		return fmt.Errorf("%w: flag %q has a nil sample", ErrTypeMismatch, name)
	}
	d := &definition{
		name: name,
		resolve: func(context.Context, Scope) (any, error) {
			return reflect.Zero(typ).Interface(), nil
		},
		decode: func(b []byte) (any, error) {
			p := reflect.New(typ)
			if err := json.Unmarshal(b, p.Interface()); err != nil {
				return nil, err
			}
			return p.Elem().Interface(), nil
		},
		coerce: func(a any) (any, error) {
			if reflect.TypeOf(a) != typ {
				return nil, fmt.Errorf("%w: flag %q holds %s, got %T", ErrTypeMismatch, name, typ, a)
			}
			return a, nil
		},
	}
	return m.registerIfAbsent(d)
}

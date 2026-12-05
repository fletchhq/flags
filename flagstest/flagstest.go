// Package flagstest helps test code that uses flags: an in-memory manager
// with forced values, and a contract suite for Store implementations.
package flagstest

import (
	"context"
	"testing"

	"github.com/fletchhq/flags"
)

// Tester is a flags.Manager on a MemStore for tests. Flags that are neither
// defined nor forced are off.
type Tester struct {
	*flags.Manager
	tb    testing.TB
	store *flags.MemStore
}

// New returns a Tester.
func New(tb testing.TB) *Tester {
	tb.Helper()
	store := flags.NewMemStore()
	return &Tester{Manager: flags.NewManager(store, flags.WithAllowUnknown()), tb: tb, store: store}
}

// Force makes the flag return val for every scope. The flag is defined if it
// was not, with the type of val; forcing a defined flag with a value of
// another type fails the test.
func (x *Tester) Force(name string, val any) {
	x.tb.Helper()
	if err := flags.DefineLike(x.Manager, name, val); err != nil {
		x.tb.Fatalf("flagstest: force %q: %v", name, err)
	}
	if err := x.SetForEveryone(context.Background(), name, val); err != nil {
		x.tb.Fatalf("flagstest: force %q: %v", name, err)
	}
}

// ForceFor makes the flag return val for scope only.
func (x *Tester) ForceFor(name string, scope flags.Scope, val any) {
	x.tb.Helper()
	if err := flags.DefineLike(x.Manager, name, val); err != nil {
		x.tb.Fatalf("flagstest: force %q: %v", name, err)
	}
	if err := x.Set(context.Background(), name, scope, val); err != nil {
		x.tb.Fatalf("flagstest: force %q: %v", name, err)
	}
}

// Reset removes every forced and stored value. Definitions stay.
func (x *Tester) Reset() {
	x.tb.Helper()
	if err := x.Purge(context.Background()); err != nil {
		x.tb.Fatalf("flagstest: reset: %v", err)
	}
}

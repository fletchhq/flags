package flags

import (
	"context"
	"slices"
	"strings"
	"sync"
)

// Entry is one stored flag value.
type Entry struct {
	Flag  string
	Scope string
	Value []byte
}

// Store persists resolved flag values, keyed by flag name and scope key.
// Values are opaque encoded bytes. Implementations must be safe for
// concurrent use.
type Store interface {
	// Get returns the value stored for flag and scope; ok is false when none
	// is stored.
	Get(ctx context.Context, flag, scope string) (value []byte, ok bool, err error)
	// Set stores value, replacing any earlier value.
	Set(ctx context.Context, flag, scope string, value []byte) error
	// Delete removes one value. Deleting a missing value is not an error.
	Delete(ctx context.Context, flag, scope string) error
	// List returns the entries of flag ordered by scope, or the entries of
	// every flag ordered by flag then scope when flag is empty.
	List(ctx context.Context, flag string) ([]Entry, error)
	// Purge removes every value of the named flags, or of all flags when none
	// is named.
	Purge(ctx context.Context, flags ...string) error
}

type memKey struct{ flag, scope string }

// MemStore is a Store held in memory.
type MemStore struct {
	mu sync.RWMutex
	m  map[memKey][]byte
}

// NewMemStore returns an empty MemStore.
func NewMemStore() *MemStore { return &MemStore{m: map[memKey][]byte{}} }

// Get implements Store.
func (s *MemStore) Get(_ context.Context, flag, scope string) ([]byte, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.m[memKey{flag, scope}]
	return slices.Clone(v), ok, nil
}

// Set implements Store.
func (s *MemStore) Set(_ context.Context, flag, scope string, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[memKey{flag, scope}] = slices.Clone(value)
	return nil
}

// Delete implements Store.
func (s *MemStore) Delete(_ context.Context, flag, scope string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, memKey{flag, scope})
	return nil
}

// List implements Store.
func (s *MemStore) List(_ context.Context, flag string) ([]Entry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Entry
	for k, v := range s.m {
		if flag == "" || k.flag == flag {
			out = append(out, Entry{Flag: k.flag, Scope: k.scope, Value: slices.Clone(v)})
		}
	}
	SortEntries(out)
	return out, nil
}

// Purge implements Store.
func (s *MemStore) Purge(_ context.Context, flags ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.m {
		if len(flags) == 0 || slices.Contains(flags, k.flag) {
			delete(s.m, k)
		}
	}
	return nil
}

// SortEntries orders entries by flag, then scope, the order List promises.
func SortEntries(es []Entry) {
	slices.SortFunc(es, func(a, b Entry) int {
		if a.Flag != b.Flag {
			return strings.Compare(a.Flag, b.Flag)
		}
		return strings.Compare(a.Scope, b.Scope)
	})
}

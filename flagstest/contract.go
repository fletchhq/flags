package flagstest

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/fletchhq/flags"
)

// RunStoreContract runs the behavior every flags.Store must have. factory
// returns an empty Store and is called once per subtest.
func RunStoreContract(t *testing.T, factory func(testing.TB) flags.Store) {
	t.Helper()
	ctx := context.Background()
	cases := []struct {
		name string
		run  func(t *testing.T, s flags.Store)
	}{
		{"GetMissing", func(t *testing.T, s flags.Store) {
			t.Helper()
			_, ok, err := s.Get(ctx, "f", "user:1")
			if err != nil || ok {
				t.Fatalf("Get = ok %v, err %v; want not found", ok, err)
			}
		}},
		{"SetGet", func(t *testing.T, s flags.Store) {
			t.Helper()
			mustSet(t, s, "f", "user:1", `{"a":"b"}`)
			if got := mustGet(t, s, "f", "user:1"); got != `{"a":"b"}` {
				t.Fatalf("Get = %q", got)
			}
		}},
		{"SetOverwrites", func(t *testing.T, s flags.Store) {
			t.Helper()
			mustSet(t, s, "f", "s", "true")
			mustSet(t, s, "f", "s", "false")
			if got := mustGet(t, s, "f", "s"); got != "false" {
				t.Fatalf("Get = %q, want false", got)
			}
			es, err := s.List(ctx, "f")
			if err != nil || len(es) != 1 {
				t.Fatalf("List = %v, %v; want one entry", es, err)
			}
		}},
		{"ScopesAndFlagsAreIndependent", func(t *testing.T, s flags.Store) {
			t.Helper()
			mustSet(t, s, "a", "s1", "1")
			mustSet(t, s, "a", "s2", "2")
			mustSet(t, s, "b", "s1", "3")
			for _, c := range []struct{ f, s, want string }{{"a", "s1", "1"}, {"a", "s2", "2"}, {"b", "s1", "3"}} {
				if got := mustGet(t, s, c.f, c.s); got != c.want {
					t.Errorf("Get(%s, %s) = %q, want %q", c.f, c.s, got, c.want)
				}
			}
			if _, ok, _ := s.Get(ctx, "b", "s2"); ok {
				t.Error("b/s2 should be missing")
			}
		}},
		{"SpecialCharacters", func(t *testing.T, s flags.Store) {
			t.Helper()
			scope := `team:o'brien "x" %_;--`
			mustSet(t, s, "f", scope, `"héllo ✓"`)
			if got := mustGet(t, s, "f", scope); got != `"héllo ✓"` {
				t.Fatalf("Get = %q", got)
			}
		}},
		{"Delete", func(t *testing.T, s flags.Store) {
			t.Helper()
			mustSet(t, s, "f", "s1", "1")
			mustSet(t, s, "f", "s2", "2")
			if err := s.Delete(ctx, "f", "s1"); err != nil {
				t.Fatal(err)
			}
			if _, ok, _ := s.Get(ctx, "f", "s1"); ok {
				t.Error("s1 still present")
			}
			if got := mustGet(t, s, "f", "s2"); got != "2" {
				t.Errorf("s2 = %q", got)
			}
		}},
		{"DeleteMissing", func(t *testing.T, s flags.Store) {
			t.Helper()
			if err := s.Delete(ctx, "nope", "nope"); err != nil {
				t.Fatalf("Delete missing: %v", err)
			}
		}},
		{"ListOrdered", func(t *testing.T, s flags.Store) {
			t.Helper()
			mustSet(t, s, "b", "z", "1")
			mustSet(t, s, "a", "y", "2")
			mustSet(t, s, "a", "x", "3")
			all, err := s.List(ctx, "")
			if err != nil {
				t.Fatal(err)
			}
			if got, want := entryKeys(all), []string{"a/x", "a/y", "b/z"}; !slices.Equal(got, want) {
				t.Fatalf("List(all) = %v, want %v", got, want)
			}
			one, err := s.List(ctx, "a")
			if err != nil {
				t.Fatal(err)
			}
			if got, want := entryKeys(one), []string{"a/x", "a/y"}; !slices.Equal(got, want) {
				t.Fatalf("List(a) = %v, want %v", got, want)
			}
			if !bytes.Equal(one[0].Value, []byte("3")) {
				t.Errorf("List(a)[0].Value = %q", one[0].Value)
			}
			none, err := s.List(ctx, "missing")
			if err != nil || len(none) != 0 {
				t.Fatalf("List(missing) = %v, %v", none, err)
			}
		}},
		{"PurgeNamed", func(t *testing.T, s flags.Store) {
			t.Helper()
			mustSet(t, s, "a", "s", "1")
			mustSet(t, s, "b", "s", "2")
			mustSet(t, s, "c", "s", "3")
			if err := s.Purge(ctx, "a", "b"); err != nil {
				t.Fatal(err)
			}
			all, _ := s.List(ctx, "")
			if got, want := entryKeys(all), []string{"c/s"}; !slices.Equal(got, want) {
				t.Fatalf("after Purge(a, b) = %v, want %v", got, want)
			}
		}},
		{"PurgeAll", func(t *testing.T, s flags.Store) {
			t.Helper()
			mustSet(t, s, "a", "s", "1")
			mustSet(t, s, "b", "s", "2")
			if err := s.Purge(ctx); err != nil {
				t.Fatal(err)
			}
			all, _ := s.List(ctx, "")
			if len(all) != 0 {
				t.Fatalf("after Purge() = %v", entryKeys(all))
			}
		}},
		{"ValuesAreCopied", func(t *testing.T, s flags.Store) {
			t.Helper()
			in := []byte("true")
			if err := s.Set(ctx, "f", "s", in); err != nil {
				t.Fatal(err)
			}
			in[0] = 'X'
			out, _, _ := s.Get(ctx, "f", "s")
			if string(out) != "true" {
				t.Fatalf("stored value changed with caller's slice: %q", out)
			}
		}},
		{"Concurrent", func(t *testing.T, s flags.Store) {
			t.Helper()
			var wg sync.WaitGroup
			for i := range 8 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					scope := fmt.Sprintf("user:%d", i)
					for range 10 {
						if err := s.Set(ctx, "f", scope, []byte("true")); err != nil {
							t.Error(err)
							return
						}
						if _, _, err := s.Get(ctx, "f", scope); err != nil {
							t.Error(err)
							return
						}
					}
				}()
			}
			wg.Wait()
			es, err := s.List(ctx, "f")
			if err != nil || len(es) != 8 {
				t.Fatalf("List = %d entries, %v; want 8", len(es), err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.run(t, factory(t)) })
	}
}

func mustSet(t *testing.T, s flags.Store, flag, scope, value string) {
	t.Helper()
	if err := s.Set(context.Background(), flag, scope, []byte(value)); err != nil {
		t.Fatalf("Set(%s, %s): %v", flag, scope, err)
	}
}

func mustGet(t *testing.T, s flags.Store, flag, scope string) string {
	t.Helper()
	v, ok, err := s.Get(context.Background(), flag, scope)
	if err != nil || !ok {
		t.Fatalf("Get(%s, %s) = ok %v, err %v", flag, scope, ok, err)
	}
	return string(v)
}

func entryKeys(es []flags.Entry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Flag + "/" + e.Scope
	}
	return out
}

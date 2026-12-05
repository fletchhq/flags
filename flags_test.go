package flags_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/fletchhq/fletch/router"

	"github.com/fletchhq/flags"
	"github.com/fletchhq/flags/flagstest"
)

type countingStore struct {
	flags.Store
	gets atomic.Int64
}

func (c *countingStore) Get(ctx context.Context, flag, scope string) ([]byte, bool, error) {
	c.gets.Add(1)
	return c.Store.Get(ctx, flag, scope)
}

func TestMemStoreContract(t *testing.T) {
	flagstest.RunStoreContract(t, func(testing.TB) flags.Store { return flags.NewMemStore() })
}

func TestBoolFlagResolvesAndPersists(t *testing.T) {
	ctx := context.Background()
	m := flags.NewManager(flags.NewMemStore())
	var calls int
	f := flags.DefineBool(m, "beta", func(context.Context, flags.Scope) (bool, error) {
		calls++
		return true, nil
	})
	u := flags.UserScope("1")
	for range 3 {
		on, err := f.Active(ctx, u)
		if err != nil || !on {
			t.Fatalf("Active = %v, %v", on, err)
		}
	}
	if calls != 1 {
		t.Errorf("resolver ran %d times, want 1", calls)
	}
	if err := f.Forget(ctx, u); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Active(ctx, u); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("resolver ran %d times after Forget, want 2", calls)
	}
}

type theme struct {
	Name  string
	Cols  int
	Dense bool
}

func TestTypedFlags(t *testing.T) {
	ctx := context.Background()
	m := flags.NewManager(flags.NewMemStore())
	flags.Define(m, "theme", func(_ context.Context, s flags.Scope) (theme, error) {
		return theme{Name: "dark", Cols: 3, Dense: s != nil && s.ScopeKey() == "user:9"}, nil
	})
	flags.Define(m, "limit", flags.Const(25))
	flags.Define(m, "label", flags.Const(""))

	got, err := flags.Value[theme](ctx, m, "theme", flags.UserScope("9"))
	if err != nil || got != (theme{"dark", 3, true}) {
		t.Fatalf("theme = %+v, %v", got, err)
	}
	if n, err := flags.Value[int](ctx, m, "limit", nil); err != nil || n != 25 {
		t.Fatalf("limit = %d, %v", n, err)
	}
	if _, err := flags.Value[string](ctx, m, "limit", nil); !errors.Is(err, flags.ErrTypeMismatch) {
		t.Errorf("Value[string] on int flag: err = %v, want ErrTypeMismatch", err)
	}
	if on, _ := m.Active(ctx, "limit", nil); !on {
		t.Error("non-zero int flag should be active")
	}
	if on, _ := m.Active(ctx, "label", nil); on {
		t.Error("empty string flag should be inactive")
	}
	if err := m.Set(ctx, "limit", nil, "x"); !errors.Is(err, flags.ErrTypeMismatch) {
		t.Errorf("Set wrong type: err = %v", err)
	}
	if err := m.Set(ctx, "limit", nil, 5); err != nil {
		t.Fatal(err)
	}
	if n, _ := flags.Value[int](ctx, m, "limit", nil); n != 5 {
		t.Errorf("limit after Set = %d", n)
	}
}

func TestStoredValueSurvivesNewManager(t *testing.T) {
	ctx := context.Background()
	store := flags.NewMemStore()
	m1 := flags.NewManager(store)
	flags.Define(m1, "theme", func(context.Context, flags.Scope) (theme, error) { return theme{Name: "x"}, nil })
	if _, err := flags.Value[theme](ctx, m1, "theme", nil); err != nil {
		t.Fatal(err)
	}
	m2 := flags.NewManager(store)
	flags.Define(m2, "theme", func(context.Context, flags.Scope) (theme, error) { return theme{Name: "changed"}, nil })
	got, _ := flags.Value[theme](ctx, m2, "theme", nil)
	if got.Name != "x" {
		t.Errorf("stored value not reused: %+v", got)
	}
}

func TestResolverError(t *testing.T) {
	boom := errors.New("boom")
	store := flags.NewMemStore()
	m := flags.NewManager(store)
	flags.DefineBool(m, "bad", func(context.Context, flags.Scope) (bool, error) { return true, boom })
	if _, err := m.Active(context.Background(), "bad", nil); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if es, _ := store.List(context.Background(), ""); len(es) != 0 {
		t.Error("failed resolution must not be stored")
	}
}

func TestUnknownFlag(t *testing.T) {
	ctx := context.Background()
	m := flags.NewManager(flags.NewMemStore())
	if _, err := m.Active(ctx, "nope", nil); !errors.Is(err, flags.ErrUnknownFlag) {
		t.Errorf("err = %v, want ErrUnknownFlag", err)
	}
	lax := flags.NewManager(flags.NewMemStore(), flags.WithAllowUnknown())
	if on, err := lax.Active(ctx, "nope", nil); on || err != nil {
		t.Errorf("lax Active = %v, %v", on, err)
	}
}

func TestDefinePanics(t *testing.T) {
	m := flags.NewManager(flags.NewMemStore())
	m.Define("a", flags.Const(true))
	for name, fn := range map[string]func(){
		"duplicate":    func() { m.Define("a", flags.Const(true)) },
		"empty name":   func() { m.Define("", flags.Const(true)) },
		"nil resolver": func() { m.Define("b", nil) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			fn()
		}()
	}
}

func TestSetEveryoneAndForget(t *testing.T) {
	ctx := context.Background()
	m := flags.NewManager(flags.NewMemStore())
	m.Define("new-billing", flags.Const(false))
	u := flags.UserScope("1")
	if err := m.Activate(ctx, "new-billing", u); err != nil {
		t.Fatal(err)
	}
	if on, _ := m.Active(ctx, "new-billing", u); !on {
		t.Fatal("user should be on")
	}
	if on, _ := m.Active(ctx, "new-billing", flags.UserScope("2")); on {
		t.Fatal("other user should be off")
	}
	if err := m.SetForEveryone(ctx, "new-billing", false); err != nil {
		t.Fatal(err)
	}
	if on, _ := m.Active(ctx, "new-billing", u); on {
		t.Fatal("override should win over the user's own value")
	}
	if err := m.Forget(ctx, "new-billing", flags.Everyone); err != nil {
		t.Fatal(err)
	}
	if on, _ := m.Active(ctx, "new-billing", u); !on {
		t.Fatal("after removing the override the user's value returns")
	}
	if err := m.Deactivate(ctx, "new-billing", u); err != nil {
		t.Fatal(err)
	}
	if on, _ := m.Active(ctx, "new-billing", u); on {
		t.Fatal("Deactivate should turn it off")
	}
}

func TestPurgeAndAllActive(t *testing.T) {
	ctx := context.Background()
	m := flags.NewManager(flags.NewMemStore())
	m.Define("b", flags.Const(true))
	m.Define("a", flags.Const(true))
	m.Define("c", flags.Const(false))
	got, err := m.AllActive(ctx, nil)
	if err != nil || fmt.Sprint(got) != "[a b]" {
		t.Fatalf("AllActive = %v, %v", got, err)
	}
	if err := m.Deactivate(ctx, "a", nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Purge(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if on, _ := m.Active(ctx, "a", nil); !on {
		t.Error("after Purge the resolver should supply the value again")
	}
	if es, _ := m.Store().List(ctx, ""); len(es) == 0 {
		t.Fatal("expected re-resolved entries")
	}
	if err := m.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	if es, _ := m.Store().List(ctx, ""); len(es) != 0 {
		t.Errorf("Purge() left %d entries", len(es))
	}
}

func TestScopedView(t *testing.T) {
	ctx := context.Background()
	m := flags.NewManager(flags.NewMemStore())
	flags.Define(m, "plan", flags.Const("free"))
	s := m.For(flags.TeamScope("t1"))
	if on, err := s.Active(ctx, "plan"); err != nil || !on {
		t.Fatalf("Active = %v, %v", on, err)
	}
	if err := s.Set(ctx, "plan", "pro"); err != nil {
		t.Fatal(err)
	}
	if v, _ := flags.ScopedValue[string](ctx, s, "plan"); v != "pro" {
		t.Errorf("plan = %q", v)
	}
	if v, _ := flags.Value[string](ctx, m, "plan", flags.TeamScope("t2")); v != "free" {
		t.Errorf("other team plan = %q", v)
	}
	if err := s.Deactivate(ctx, "plan"); !errors.Is(err, flags.ErrTypeMismatch) {
		t.Errorf("Deactivate on string flag: err = %v", err)
	}
}

func TestRolloutDeterministicAndMonotonic(t *testing.T) {
	const users = 2000
	on := func(flag string, pct float64) map[int]bool {
		m := flags.NewManager(flags.NewMemStore())
		flags.DefineBool(m, flag, flags.Rollout(pct))
		out := map[int]bool{}
		for i := range users {
			ok, err := m.Active(context.Background(), flag, flags.UserIDScope(int64(i)))
			if err != nil {
				t.Fatal(err)
			}
			out[i] = ok
		}
		return out
	}
	a, b := on("f", 30), on("f", 30)
	for i := range users {
		if a[i] != b[i] {
			t.Fatalf("user %d flipped between identical runs", i)
		}
	}
	prev := on("f", 0)
	for _, pct := range []float64{10, 25, 50, 75, 100} {
		cur := on("f", pct)
		n := 0
		for i := range users {
			if prev[i] && !cur[i] {
				t.Fatalf("user %d turned off when pct rose to %v", i, pct)
			}
			if cur[i] {
				n++
			}
		}
		if got := float64(n) / users * 100; got < pct-5 || got > pct+5 {
			t.Errorf("pct %v: %.1f%% active, want within 5 points", pct, got)
		}
		prev = cur
	}
	if n := len(onlyTrue(on("f", 0))); n != 0 {
		t.Errorf("0%% activated %d users", n)
	}
	if n := len(onlyTrue(on("f", 100))); n != users {
		t.Errorf("100%% activated %d users", n)
	}
	x, y := on("f", 50), on("g", 50)
	same := 0
	for i := range users {
		if x[i] == y[i] {
			same++
		}
	}
	if same == users {
		t.Error("different flag names produced identical buckets")
	}
}

func onlyTrue(m map[int]bool) []int {
	var out []int
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	return out
}

func TestRolloutVariants(t *testing.T) {
	ctx := context.Background()
	m := flags.NewManager(flags.NewMemStore())
	flags.Define(m, "cta", flags.RolloutVariants(
		flags.Variant[string]{Value: "a", Weight: 50},
		flags.Variant[string]{Value: "b", Weight: 30},
		flags.Variant[string]{Value: "skip", Weight: 0},
		flags.Variant[string]{Value: "c", Weight: 20},
	))
	counts := map[string]int{}
	for i := range 3000 {
		v, err := flags.Value[string](ctx, m, "cta", flags.UserIDScope(int64(i)))
		if err != nil {
			t.Fatal(err)
		}
		counts[v]++
	}
	if counts["skip"] != 0 {
		t.Error("zero-weight variant was chosen")
	}
	for v, want := range map[string]float64{"a": 50, "b": 30, "c": 20} {
		if got := float64(counts[v]) / 30; got < want-5 || got > want+5 {
			t.Errorf("variant %s: %.1f%%, want about %v%%", v, got, want)
		}
	}
	empty := flags.RolloutVariants[string]()
	if v, _ := empty(ctx, nil); v != "" {
		t.Errorf("no variants = %q", v)
	}
}

func TestRequestCacheMemoizes(t *testing.T) {
	cs := &countingStore{Store: flags.NewMemStore()}
	m := flags.NewManager(cs)
	m.Define("f", flags.Const(true))
	u := flags.UserScope("1")

	ctx := flags.WithRequestCache(context.Background())
	for range 5 {
		if _, err := m.Active(ctx, "f", u); err != nil {
			t.Fatal(err)
		}
	}
	if g := cs.gets.Load(); g != 2 {
		t.Errorf("store Gets = %d, want 2 (everyone + scope, once)", g)
	}
	cs.gets.Store(0)
	for range 3 {
		_, _ = m.Active(context.Background(), "f", u)
	}
	if g := cs.gets.Load(); g != 6 {
		t.Errorf("without cache Gets = %d, want 6", g)
	}
	if flags.WithRequestCache(ctx) != ctx {
		t.Error("WithRequestCache should reuse an existing cache")
	}
}

func TestRequestCacheInvalidation(t *testing.T) {
	m := flags.NewManager(flags.NewMemStore())
	m.Define("f", flags.Const(false))
	u := flags.UserScope("1")
	other := flags.UserScope("2")
	ctx := flags.WithRequestCache(context.Background())
	active := func(s flags.Scope) bool {
		t.Helper()
		on, err := m.Active(ctx, "f", s)
		if err != nil {
			t.Fatal(err)
		}
		return on
	}
	if active(u) || active(other) {
		t.Fatal("want both off")
	}

	must(t, m.Set(ctx, "f", u, true))
	if !active(u) || active(other) {
		t.Error("Set must refresh the memoized entry for u only")
	}
	must(t, m.Forget(ctx, "f", u))
	if active(u) {
		t.Error("Forget must drop the memoized entry")
	}
	must(t, m.SetForEveryone(ctx, "f", true))
	if !active(u) || !active(other) {
		t.Error("everyone override must refresh every memoized scope of the flag")
	}
	must(t, m.Purge(ctx, "f"))
	if active(u) {
		t.Error("Purge must drop memoized entries")
	}
	must(t, m.Store().Set(ctx, "f", u.ScopeKey(), []byte("true")))
	if active(u) {
		t.Fatal("cache should still serve the stale value")
	}
	m.FlushCache(ctx)
	if !active(u) {
		t.Error("FlushCache must drop everything")
	}
	m.FlushCache(context.Background())
}

func TestRequireNetHTTP(t *testing.T) {
	m := flags.NewManager(flags.NewMemStore())
	m.Define("on", flags.Const(true))
	m.Define("off", flags.Const(false))
	scope := func(r *http.Request) flags.Scope { return flags.UserScope(r.Header.Get("X-User")) }
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })

	code := func(h http.Handler) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		return rec.Code
	}
	if c := code(flags.Require(m, "on", scope)(ok)); c != http.StatusTeapot {
		t.Errorf("active: %d", c)
	}
	if c := code(flags.Require(m, "off", scope)(ok)); c != http.StatusNotFound {
		t.Errorf("inactive: %d, want 404", c)
	}
	if c := code(flags.Require(m, "off", nil)(ok)); c != http.StatusNotFound {
		t.Errorf("nil scope func: %d", c)
	}
	fb := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusPaymentRequired) })
	if c := code(flags.Require(m, "off", scope, flags.WithFallback(fb))(ok)); c != http.StatusPaymentRequired {
		t.Errorf("fallback: %d", c)
	}
	if c := code(flags.RequireAny(m, scope, "off", "on")(ok)); c != http.StatusTeapot {
		t.Errorf("RequireAny one active: %d", c)
	}
	if c := code(flags.RequireAny(m, scope, "off")(ok)); c != http.StatusNotFound {
		t.Errorf("RequireAny none active: %d", c)
	}
	if c := code(flags.Require(m, "missing", scope)(ok)); c != http.StatusInternalServerError {
		t.Errorf("unknown flag: %d, want 500", c)
	}
	var seen error
	h := flags.Require(m, "missing", scope, flags.WithErrorHandler(func(w http.ResponseWriter, _ *http.Request, err error) {
		seen = err
		w.WriteHeader(http.StatusServiceUnavailable)
	}))(ok)
	if c := code(h); c != http.StatusServiceUnavailable || !errors.Is(seen, flags.ErrUnknownFlag) {
		t.Errorf("custom error handler: %d, %v", c, seen)
	}
}

func TestRequireGivesRequestCache(t *testing.T) {
	cs := &countingStore{Store: flags.NewMemStore()}
	m := flags.NewManager(cs)
	m.Define("f", flags.Const(true))
	h := flags.Require(m, "f", nil)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cs.gets.Store(0)
		_, _ = m.Active(r.Context(), "f", nil)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if g := cs.gets.Load(); g != 0 {
		t.Errorf("handler re-read the store %d times; middleware's lookup should be memoized", g)
	}
}

func TestMemoizeMiddleware(t *testing.T) {
	cs := &countingStore{Store: flags.NewMemStore()}
	m := flags.NewManager(cs)
	m.Define("f", flags.Const(true))
	h := flags.MemoizeMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		for range 4 {
			_, _ = m.Active(r.Context(), "f", nil)
		}
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if g := cs.gets.Load(); g != 2 {
		t.Errorf("Gets = %d, want 2", g)
	}
}

func TestRequireOnFletchRouter(t *testing.T) {
	m := flags.NewManager(flags.NewMemStore())
	m.Define("beta", flags.Const(false))
	m.Define("live", flags.Const(true))
	rt := router.New()
	rt.Group("/beta", flags.Require(m, "beta", nil)).Handle("GET", "/page", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "beta")
	}))
	rt.Group("/live", flags.Require(m, "live", nil)).Handle("GET", "/page", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "live")
	}))
	for path, want := range map[string]int{"/beta/page": 404, "/live/page": 200} {
		rec := httptest.NewRecorder()
		rt.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("%s = %d, want %d", path, rec.Code, want)
		}
	}
}

func TestTemplateFuncs(t *testing.T) {
	m := flags.NewManager(flags.NewMemStore())
	m.Define("on", flags.Const(true))
	flags.Define(m, "plan", flags.Const("pro"))
	fn := flags.TemplateFuncs(flags.WithRequestCache(context.Background()), m, flags.UserScope("1"))
	active := fn["flagActive"].(func(string) bool)
	value := fn["flagValue"].(func(string) any)
	if !active("on") || active("nope") {
		t.Error("flagActive wrong")
	}
	if value("plan") != "pro" || value("nope") != nil {
		t.Errorf("flagValue wrong: %v", value("plan"))
	}
}

func TestFlagstestTester(t *testing.T) {
	ctx := context.Background()
	x := flagstest.New(t)
	if on, err := x.Active(ctx, "undefined", nil); on || err != nil {
		t.Fatalf("undefined = %v, %v", on, err)
	}
	x.Force("beta", true)
	x.Force("limit", 7)
	x.ForceFor("pro", flags.UserScope("1"), true)
	if on, _ := x.Active(ctx, "beta", flags.UserScope("zzz")); !on {
		t.Error("Force should apply to every scope")
	}
	if n, _ := flags.Value[int](ctx, x.Manager, "limit", nil); n != 7 {
		t.Errorf("limit = %d", n)
	}
	if on, _ := x.Active(ctx, "pro", flags.UserScope("1")); !on {
		t.Error("ForceFor scope should be on")
	}
	if on, _ := x.Active(ctx, "pro", flags.UserScope("2")); on {
		t.Error("ForceFor must not leak to other scopes")
	}
	x.Force("beta", false)
	if on, _ := x.Active(ctx, "beta", nil); on {
		t.Error("re-Force should replace the value")
	}
	x.Reset()
	if on, _ := x.Active(ctx, "pro", flags.UserScope("1")); on {
		t.Error("Reset should clear forced values")
	}
}

func TestScopeKeys(t *testing.T) {
	for _, c := range []struct {
		s    flags.Scope
		want string
	}{
		{flags.Global, "global"},
		{flags.Everyone, "*"},
		{flags.UserScope("7"), "user:7"},
		{flags.TeamScope("a"), "team:a"},
		{flags.UserIDScope(42), "user:42"},
		{flags.StringScope("org", "x"), "org:x"},
	} {
		if got := c.s.ScopeKey(); got != c.want {
			t.Errorf("ScopeKey = %q, want %q", got, c.want)
		}
	}
	ctx := context.Background()
	m := flags.NewManager(flags.NewMemStore())
	m.Define("g", flags.Const(true))
	_, _ = m.Active(ctx, "g", nil)
	_, _ = m.Active(ctx, "g", flags.Global)
	if es, _ := m.Store().List(ctx, "g"); len(es) != 1 {
		t.Errorf("nil and Global should share one entry, got %d", len(es))
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

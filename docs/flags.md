# Flags

`github.com/fletchhq/flags` provides typed feature flags for Go applications. The root package uses only the standard library and builds with `CGO_ENABLED=0`. Optional subpackages add SQLite/Postgres persistence through `fletch/nock` and test helpers.

## Packages

- `github.com/fletchhq/flags`: `Manager`, typed `Flag[V]` / `BoolFlag`, scopes, resolvers, `Store` / `MemStore`, request memoization, HTTP middleware, and template helpers. Zero external or database dependencies.
- `github.com/fletchhq/flags/nock`: persistent SQLite and Postgres `Store` via `fletch/nock`, plus `Schema` and `Migrate` for the `feature_flags(flag, scope, value)` table with primary key `(flag, scope)`.
- `github.com/fletchhq/flags/flagstest`: `New(tb)` returning `*Tester` (embedding `*flags.Manager` with `Force`, `ForceFor`, `Reset`) and `RunStoreContract(t, factory)` to verify custom `Store` implementations.

## Defining Flags and Resolvers

Create a `Manager` with a `Store`, then define flags on it using `Define[V]`, `DefineBool`, or `DefineLike`:

```go
mgr := flags.NewManager(flags.NewMemStore())

billingV2 := flags.DefineBool(mgr, "billing_v2", flags.Rollout(25))
theme := flags.Define(mgr, "theme", flags.RolloutVariants(
	flags.Variant[string]{Value: "light", Weight: 50},
	flags.Variant[string]{Value: "dark", Weight: 50},
))
```

A `Resolver[V]` has the signature `func(ctx context.Context, scope flags.Scope) (V, error)`. Built-in resolvers:

- `flags.Rollout(pct)`: deterministic percentage rollout (FNV-1a over `flag:scopeKey` mod 10000). Raising `pct` never turns off a previously included scope. Values `<= 0` match nobody; `>= 100` match everyone.
- `flags.RolloutVariants[V](variants...)`: deterministic weighted variant assignment.
- `flags.Const[V](v)`: always returns `v`.

Inside a custom resolver, call `flags.FlagName(ctx)` to read the name of the flag being resolved. The first resolved value for a `(flag, scope)` pair is stored so subsequent reads remain sticky until forgotten or overridden.

## Scopes

A `Scope` implements `ScopeKey() string`. Built-in scopes:

- `flags.Global`: application-wide scope. A `nil` scope resolves as `Global`.
- `flags.Everyone`: global override scope that wins over per-scope values and resolvers (`SetForEveryone`).
- `flags.UserScope(id)` and `flags.UserIDScope(id)`: per-user scopes.
- `flags.TeamScope(id)`: per-team scope.
- `flags.StringScope(kind, id)`: arbitrary `kind:id` scope.

## Evaluating and Mutating Flags

Use typed `Flag[V]` handles (`Active`, `Value`, `Set`, `Forget`) or `Manager` methods:

- `mgr.Active(ctx, name, scope)` and `mgr.AllActive(ctx, scope)`
- `flags.Value[V](ctx, mgr, name, scope)` (returns `flags.ErrTypeMismatch` if `V` does not match the flag's registered type, or `flags.ErrUnknownFlag` for undefined flags; when `flags.WithAllowUnknown()` is set, unknown flags resolve to `false`, so `Value[bool]` returns `false` while non-`bool` `Value[V]` returns `flags.ErrTypeMismatch`)
- `mgr.Set(ctx, name, scope, value)`, `mgr.Activate`, `mgr.Deactivate`, `mgr.SetForEveryone`
- `mgr.Forget(ctx, name, scope)` and `mgr.Purge(ctx, names...)`
- `mgr.Names()` lists registered flag names; `mgr.Store()` returns the backing `Store`.

### Scoped Views

When handling a request for a single user or team, bind the scope once with `mgr.For(scope)` to get a `Scoped` view, and read typed values with `flags.ScopedValue[V](ctx, scoped, name)`:

```go
scoped := mgr.For(flags.UserScope(userID))
enabled, err := scoped.Active(ctx, "billing_v2")
variant, err := flags.ScopedValue[string](ctx, scoped, "theme")
```

## Storage and Persistence

`Manager` reads and writes overrides through the `Store` interface (`Get`, `Set`, `Delete`, `List`, `Purge`) using `Entry{Flag, Scope, Value []byte}`.

### In-Memory Store

`flags.NewMemStore()` keeps overrides in memory for local development, single-process tools, and tests.

### Nock Store (`flags/nock`)

`github.com/fletchhq/flags/nock` stores overrides in SQLite or Postgres using `fletch/nock`. It defines the `feature_flags(flag, scope, value)` table with primary key `(flag, scope)`:

```go
import flagsnock "github.com/fletchhq/flags/nock"

if err := flagsnock.Migrate(ctx, db); err != nil {
	return err
}
store := flagsnock.New(db)
mgr := flags.NewManager(store)
```

Copy `flagsnock.Schema` into your app's migrations if you manage DDL externally, or call `flagsnock.Migrate(ctx, db)` at startup.

## Request Memoization

Repeated flag checks within one HTTP request can avoid redundant store reads by attaching a request-scoped cache:

- Wrap your HTTP handler with `flags.MemoizeMiddleware` (or attach a cache manually to any context with `flags.WithRequestCache(ctx)`).
- Any mutation through the manager (`Set`, `Forget`, `Purge`, or `FlushCache`) invalidates the cache automatically, so writes within a request are immediately visible to subsequent checks.

## HTTP and Router Middleware

Route gates work with both `net/http` and `fletch/router`. Supply a `ScopeFunc` (`func(r *http.Request) flags.Scope`) to extract the target `Scope` from each request, then wrap handlers with:

- `flags.Require(mgr, name, scopeFn, opts...)`: allows the request only when `name` is active for the resolved scope.
- `flags.RequireAny(mgr, scopeFn, names...)`: allows the request when any listed flag is active.
- `flags.RequireAnyWith(mgr, scopeFn, names, opts...)`: same as `RequireAny`, with middleware options.

Options:

- `flags.WithFallback(handler)`: runs a custom `http.Handler` when the flag check fails instead of the default 404 response.
- `flags.WithErrorHandler(fn)`: handles errors returned by flag evaluation instead of the default 500 response.

```go
scopeFromReq := func(r *http.Request) flags.Scope {
	return flags.UserScope(currentUserID(r))
}

mux.Handle("GET /billing/v2",
	flags.Require(mgr, "billing_v2", scopeFromReq,
		flags.WithFallback(legacyBillingHandler),
	)(v2BillingHandler),
)
```

## Crest and Template Helpers

Call `flags.TemplateFuncs(ctx, mgr, scope)` to build template helper functions bound to the current request context and scope:

- `flagActive(name)`: reports whether `name` is active for `scope` (errors read as `false`).
- `flagValue(name)`: returns the resolved value of `name` for `scope` (errors read as `nil`).

Pass a context from `WithRequestCache` so repeated checks in one template render read the `Store` once.

## Testing (`flagstest`)

`github.com/fletchhq/flags/flagstest` provides two utilities:

1. **`flagstest.New(tb)`**: creates a `*flagstest.Tester` backed by an isolated in-memory store. `*Tester` embeds `*flags.Manager`, so it drops straight into code expecting a `*flags.Manager`, and adds test overrides:
   - `Force(name, val)` to force a flag value globally.
   - `ForceFor(name, scope, val)` to force a flag value for a specific `Scope`.
   - `Reset()` to clear forced and stored values between subtests while keeping definitions.
2. **`flagstest.RunStoreContract(t, factory)`**: runs the full `Store` contract test suite against any custom `Store` implementation (used to verify `MemStore` and `flags/nock`).

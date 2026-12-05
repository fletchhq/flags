---
name: flags
description: "Read when defining, evaluating, persisting, gating routes or templates with, or testing feature flags with github.com/fletchhq/flags."
---

# Flags

Read when a change touches `github.com/fletchhq/flags`. Full guide: `docs/flags.md`.

## Rules

- Keep `github.com/fletchhq/flags` decoupled: the root package is stdlib-only (`CGO_ENABLED=0`). Import `github.com/fletchhq/flags/nock` only where database persistence is wired.
- Register flags up front with `flags.Define[V]`, `flags.DefineBool`, or `flags.DefineLike` instead of relying on unregistered string lookups. Only pass `flags.WithAllowUnknown()` when flags are legitimately created outside Go code.
- Use typed `Flag[V]` handles (`BoolFlag` for booleans) or `flags.Value[V]` / `flags.ScopedValue[V]` so type mismatches surface as `flags.ErrTypeMismatch`.
- Pass explicit scopes (`flags.UserScope`, `flags.UserIDScope`, `flags.TeamScope`, `flags.StringScope`, `flags.Global`, `flags.Everyone`, or a custom `Scope`); a `nil` scope resolves as `flags.Global`.
- Use `flags.Rollout(pct)` for deterministic, monotonic percentage rollouts (FNV-1a over `flag:scopeKey` mod 10000) and `flags.RolloutVariants[V]` for weighted variants. Read the current flag name inside custom `Resolver[V]` functions with `flags.FlagName(ctx)`.
- Mount `flags.MemoizeMiddleware` on HTTP servers (or call `flags.WithRequestCache(ctx)` in workers/jobs) so repeated checks in one request hit the request cache; mutations (`Set`, `Forget`, `Purge`, `FlushCache`) invalidate it automatically.
- Gate HTTP and `fletch/router` routes with `flags.Require`, `flags.RequireAny`, or `flags.RequireAnyWith`, customizing failures with `flags.WithFallback` and `flags.WithErrorHandler`.
- Expose flags to Crest or Go templates via `flags.TemplateFuncs(ctx, mgr, scope)` (`flagActive`, `flagValue`).
- Persist overrides in SQLite or Postgres with `github.com/fletchhq/flags/nock` (`flagsnock.New(db)`, `flagsnock.Migrate(ctx, db)`, `flagsnock.Schema` for `feature_flags(flag, scope, value)` with PK `(flag, scope)`).
- Test flag behavior with `github.com/fletchhq/flags/flagstest` (`flagstest.New(t)` with `Force`, `ForceFor`, `Reset`), and validate any custom `Store` with `flagstest.RunStoreContract(t, factory)`.

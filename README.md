# flags

Typed feature flags for Go services: boolean and rich-value flags, scoped overrides, deterministic percentage rollouts and variants, per-request memoization, HTTP route gates, and Crest template helpers.

Pure Go, `CGO_ENABLED=0`, with only the standard library in the root module. It works with any `net/http` router and is the feature-flag layer for [Fletch](https://github.com/fletchhq/fletch).

```go
import "github.com/fletchhq/flags"

mgr := flags.NewManager(flags.NewMemStore())
newCheckout := flags.DefineBool(mgr, "new_checkout", flags.Rollout(25))

active, err := newCheckout.Active(ctx, flags.UserScope(userID))
```

- `Define[V]`, `DefineBool`, and `DefineLike` register typed flags with `Resolver[V]` defaults (`Rollout`, `RolloutVariants`, `Const`, or custom functions).
- Scopes target `Global`, `Everyone`, or any `Scope` (`UserScope`, `TeamScope`, `UserIDScope`, `StringScope`, or your own type). A nil scope resolves as `Global`.
- `WithRequestCache` and `MemoizeMiddleware` cache evaluations for the life of a request and invalidate automatically on writes (`Set`, `Forget`, `Purge`, `FlushCache`).
- `Require`, `RequireAny`, and `RequireAnyWith` gate `net/http` and `fletch/router` handlers behind flags, with `WithFallback` and `WithErrorHandler` overrides.
- `TemplateFuncs` exposes `flagActive` and `flagValue` to Crest and `html/template` views.
- `flags/nock` persists overrides to SQLite or Postgres via `fletch/nock`, and `flags/flagstest` provides a test manager and store contract suite.

## Packages

| Package | Purpose | Dependencies |
| --- | --- | --- |
| `github.com/fletchhq/flags` | Manager, typed flags, scopes, resolvers, `Store`, `MemStore`, request memoization, HTTP middleware, template helpers | Standard library only |
| `github.com/fletchhq/flags/nock` | Persistent SQLite and Postgres `Store` backed by `feature_flags(flag, scope, value)`, plus `Schema` and `Migrate` | `flags`, `fletch/nock` |
| `github.com/fletchhq/flags/flagstest` | `*Tester` (`Force`, `ForceFor`, `Reset`) and `RunStoreContract` for custom stores | `flags` |

## Docs & agent skills

See [docs/flags.md](docs/flags.md) for the guide and [skills/flags/SKILL.md](skills/flags/SKILL.md) for agent guidance. When this module is in a Fletch app's `go.mod`, `fletch ax sync` and `fletch docs` automatically discover and sync its `docs/` and `skills/`.

## Development

```sh
GOWORK=off CGO_ENABLED=0 go test -race -count=1 ./...
CGO_ENABLED=0 scripts/lint.sh   # golangci-lint v2.15.0
```

## License

MIT or Apache-2.0, at your option. See `LICENSE-MIT` and `LICENSE-APACHE`.

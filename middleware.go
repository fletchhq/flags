package flags

import (
	"net/http"
)

// ScopeFunc picks the scope a request is evaluated for, typically the signed
// in user. A nil ScopeFunc, or one that returns nil, means Global.
type ScopeFunc func(r *http.Request) Scope

// RequireOption configures Require.
type RequireOption func(*requireConfig)

type requireConfig struct {
	fallback http.Handler
	onError  func(w http.ResponseWriter, r *http.Request, err error)
}

// WithFallback sets the handler that runs instead of the route when the flag
// is off. The default responds 404.
func WithFallback(h http.Handler) RequireOption {
	return func(c *requireConfig) {
		if h != nil {
			c.fallback = h
		}
	}
}

// WithErrorHandler sets what happens when evaluating a flag fails. The
// default responds 500.
func WithErrorHandler(fn func(w http.ResponseWriter, r *http.Request, err error)) RequireOption {
	return func(c *requireConfig) {
		if fn != nil {
			c.onError = fn
		}
	}
}

func newRequireConfig(opts []RequireOption) requireConfig {
	c := requireConfig{
		fallback: http.NotFoundHandler(),
		onError: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		},
	}
	for _, o := range opts {
		o(&c)
	}
	return c
}

// Require returns middleware that serves the route only when the flag is
// active for the request's scope, and the fallback (404 by default)
// otherwise. It works with net/http and with github.com/fletchhq/fletch/router,
// whose middleware are func(http.Handler) http.Handler. The request gets a
// request cache if it has none.
func Require(m *Manager, name string, scope ScopeFunc, opts ...RequireOption) func(http.Handler) http.Handler {
	return RequireAnyWith(m, scope, []string{name}, opts...)
}

// RequireAny is Require satisfied by any one of names.
func RequireAny(m *Manager, scope ScopeFunc, names ...string) func(http.Handler) http.Handler {
	return RequireAnyWith(m, scope, names)
}

// RequireAnyWith is RequireAny with options.
func RequireAnyWith(m *Manager, scope ScopeFunc, names []string, opts ...RequireOption) func(http.Handler) http.Handler {
	cfg := newRequireConfig(opts)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r = r.WithContext(WithRequestCache(r.Context()))
			var sc Scope
			if scope != nil {
				sc = scope(r)
			}
			for _, n := range names {
				ok, err := m.Active(r.Context(), n, sc)
				if err != nil {
					cfg.onError(w, r, err)
					return
				}
				if ok {
					next.ServeHTTP(w, r)
					return
				}
			}
			cfg.fallback.ServeHTTP(w, r)
		})
	}
}

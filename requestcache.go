package flags

import (
	"context"
	"net/http"
	"slices"
	"sync"
)

type requestCacheKey struct{}

type cacheKey struct{ flag, scope string }

type requestCache struct {
	mu sync.Mutex
	m  map[cacheKey]any
}

// WithRequestCache returns a context that memoizes flag values: within it,
// each (flag, scope) pair is read from the Store at most once. Set, Forget,
// Purge, and FlushCache on a Manager invalidate the memoized entries. A
// context that already has a request cache is returned unchanged.
func WithRequestCache(ctx context.Context) context.Context {
	if cacheFrom(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, requestCacheKey{}, &requestCache{m: map[cacheKey]any{}})
}

// MemoizeMiddleware gives every request its own request cache.
func MemoizeMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(WithRequestCache(r.Context())))
	})
}

func cacheFrom(ctx context.Context) *requestCache {
	c, _ := ctx.Value(requestCacheKey{}).(*requestCache)
	return c
}

func (c *requestCache) get(flag, scope string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[cacheKey{flag, scope}]
	return v, ok
}

func (c *requestCache) put(flag, scope string, v any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[cacheKey{flag, scope}] = v
}

func (c *requestCache) drop(flag, scope string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, cacheKey{flag, scope})
}

// dropFlags removes every entry of the named flags, or all entries if none.
func (c *requestCache) dropFlags(flags ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		if len(flags) == 0 || slices.Contains(flags, k.flag) {
			delete(c.m, k)
		}
	}
}

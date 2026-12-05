package flags

import (
	"context"
	"hash/fnv"
)

type flagNameKey struct{}

// FlagName returns the name of the flag whose resolver is running, or "" when
// ctx does not belong to a resolver.
func FlagName(ctx context.Context) string {
	n, _ := ctx.Value(flagNameKey{}).(string)
	return n
}

const buckets = 10000

// bucket maps flag and scope to a stable value in [0, buckets).
func bucket(flag, scope string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(flag + ":" + scope))
	return h.Sum64() % buckets
}

// Rollout returns a resolver that is true for roughly pct percent of scopes.
// A scope's bucket depends only on the flag name and the scope key, so a scope
// keeps its answer across calls and raising pct never turns anyone off.
// Values of pct at or below 0 match nobody; at or above 100 match everyone.
func Rollout(pct float64) Resolver[bool] {
	return func(ctx context.Context, scope Scope) (bool, error) {
		return float64(bucket(FlagName(ctx), scopeKey(scope))) < pct*buckets/100, nil
	}
}

// Variant is one outcome of RolloutVariants with its relative weight.
type Variant[V any] struct {
	Value  V
	Weight float64
}

// RolloutVariants returns a resolver that assigns each scope one of the
// variants in proportion to its weight, deterministically per flag and scope.
// Variants with non-positive weight are never chosen; with no positive weight
// the zero V is returned.
func RolloutVariants[V any](variants ...Variant[V]) Resolver[V] {
	var total float64
	for _, v := range variants {
		if v.Weight > 0 {
			total += v.Weight
		}
	}
	return func(ctx context.Context, scope Scope) (V, error) {
		var zero V
		if total == 0 {
			return zero, nil
		}
		pos := float64(bucket(FlagName(ctx), scopeKey(scope))) / buckets * total
		var acc float64
		for _, v := range variants {
			if v.Weight <= 0 {
				continue
			}
			acc += v.Weight
			if pos < acc {
				return v.Value, nil
			}
		}
		return zero, nil
	}
}

// Const returns a resolver that always yields v.
func Const[V any](v V) Resolver[V] {
	return func(context.Context, Scope) (V, error) { return v, nil }
}

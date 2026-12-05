package flags

import "strconv"

// Scope is what a flag is evaluated for: a user, a team, a tenant.
type Scope interface {
	// ScopeKey returns a stable identifier such as "user:42".
	ScopeKey() string
}

const (
	globalKey   = "global"
	everyoneKey = "*"
)

type keyScope string

func (s keyScope) ScopeKey() string { return string(s) }

var (
	// Global is the scope of flags that do not depend on who asks. A nil
	// Scope is treated as Global.
	Global Scope = keyScope(globalKey)

	// Everyone is the scope of an override that applies to every scope.
	// Setting a flag for Everyone wins over per-scope values and resolvers.
	Everyone Scope = keyScope(everyoneKey)
)

// StringScope returns a scope keyed "kind:id".
func StringScope(kind, id string) Scope { return keyScope(kind + ":" + id) }

// UserScope returns the scope of the user with the given ID.
func UserScope(id string) Scope { return StringScope("user", id) }

// TeamScope returns the scope of the team with the given ID.
func TeamScope(id string) Scope { return StringScope("team", id) }

// UserIDScope is UserScope for numeric IDs.
func UserIDScope(id int64) Scope { return UserScope(strconv.FormatInt(id, 10)) }

func scopeKey(s Scope) string {
	if s == nil {
		return globalKey
	}
	return s.ScopeKey()
}

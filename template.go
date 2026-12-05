package flags

import "context"

// TemplateFuncs returns helper functions for templates, bound to ctx and
// scope: flagActive(name) bool and flagValue(name) any. Both treat an
// evaluation error as off (false and nil), so a broken store hides a feature
// instead of failing the page. Merge the map into the template engine's
// function set; pass a context from WithRequestCache so repeated calls in one
// render read the Store once.
func TemplateFuncs(ctx context.Context, m *Manager, scope Scope) map[string]any {
	return map[string]any{
		"flagActive": func(name string) bool {
			ok, err := m.Active(ctx, name, scope)
			return err == nil && ok
		},
		"flagValue": func(name string) any {
			v, err := m.get(ctx, name, scope)
			if err != nil {
				return nil
			}
			return v
		},
	}
}

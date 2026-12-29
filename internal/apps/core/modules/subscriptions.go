package modules

// Subscriptions returns the event subscriptions declared by currently loaded
// modules, keyed by logical scope.
func (r *Runtime) Subscriptions() map[string][]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string][]string)
	for scope, m := range r.mods {
		if len(m.manifest.Events) == 0 {
			continue
		}
		out[scope] = append([]string(nil), m.manifest.Events...)
	}
	return out
}

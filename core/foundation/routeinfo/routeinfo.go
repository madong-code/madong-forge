// Package routeinfo holds the compiled-in permission route catalog used by the
// interface/permission picker. Entries are registered where routes are declared
// (host routes and core/plugin registrations) and carry the full HTTP path
// (/adminapi/... or /api/...), HTTP method, permission code and optional plugin.
package routeinfo

import "sync"

// Entry describes one registered endpoint that can be selected as a permission.
type Entry struct {
	Method    string // GET, POST, PUT, PATCH, DELETE
	Path      string // full path, e.g. /adminapi/system/menu or /api/ai/chat/send
	Code      string // permission code; may be empty for guest API endpoints
	PluginKey string // plugin directory key; empty for core endpoints
}

var (
	mu      sync.RWMutex
	entries []Entry
)

// Register appends permission route entries.
func Register(items ...Entry) {
	mu.Lock()
	defer mu.Unlock()
	entries = append(entries, items...)
}

// All returns a snapshot of all registered entries.
func All() []Entry {
	mu.RLock()
	defer mu.RUnlock()
	return append([]Entry(nil), entries...)
}

// ByCode groups entries by permission code.
func ByCode() map[string][]Entry {
	mu.RLock()
	defer mu.RUnlock()
	out := make(map[string][]Entry, len(entries))
	for _, e := range entries {
		if e.Code == "" {
			continue
		}
		out[e.Code] = append(out[e.Code], e)
	}
	return out
}

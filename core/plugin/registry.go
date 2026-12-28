package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Registry tracks which installed plugin owns each merged dependency — the
// runtime/install/plugin/dependency-usage.json file the PHP
// DependencyRegistry maintained. Shape: {endpoint: {package: [owners]}}.
type Registry struct {
	Owners map[string]map[string][]string `json:"owners"`
	path   string
}

// LoadRegistry reads the usage file, pruning owners whose plugin directory
// no longer carries an installed.json (self-heal for plugins deleted
// directly without an uninstall pass).
func LoadRegistry(p Paths) *Registry {
	reg := &Registry{Owners: map[string]map[string][]string{}, path: p.RegistryPath()}

	if raw, err := os.ReadFile(p.RegistryPath()); err == nil {
		_ = json.Unmarshal(raw, reg)
	}
	if reg.Owners == nil {
		reg.Owners = map[string]map[string][]string{}
	}

	reg.pruneStale(p)

	return reg
}

// Save persists the registry, creating the runtime tree if needed.
func (r *Registry) Save() error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}

	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(r.path, raw, 0o644)
}

// Register records plugin as an owner of each package on endpoint.
func (r *Registry) Register(plugin, endpoint string, packages []string) {
	if r.Owners[endpoint] == nil {
		r.Owners[endpoint] = map[string][]string{}
	}

	for _, pkg := range packages {
		owners := r.Owners[endpoint][pkg]
		if containsString(owners, plugin) {
			continue
		}

		r.Owners[endpoint][pkg] = append(owners, plugin)
	}
}

// Release removes every ownership row plugin holds; released lists the
// packages it solely owned (candidates for removal from the target
// manifests).
func (r *Registry) Release(plugin string) map[string][]string {
	released := map[string][]string{}
	for endpoint, packages := range r.Owners {
		for pkg, owners := range packages {
			kept := withoutString(owners, plugin)
			if len(kept) == len(owners) {
				continue
			}

			if len(kept) == 0 {
				delete(packages, pkg)
				released[endpoint] = append(released[endpoint], pkg)
			} else {
				packages[pkg] = kept
			}
		}

		if len(packages) == 0 {
			delete(r.Owners, endpoint)
		}
	}

	for endpoint := range released {
		sort.Strings(released[endpoint])
	}

	return released
}

// IsUsedByOthers reports whether a package has owners besides plugin.
func (r *Registry) IsUsedByOthers(endpoint, pkg, plugin string) bool {
	for _, owner := range r.Owners[endpoint][pkg] {
		if owner != plugin {
			return true
		}
	}

	return false
}

// pruneStale drops owners whose installed.json vanished.
func (r *Registry) pruneStale(p Paths) {
	for endpoint, packages := range r.Owners {
		for pkg, owners := range packages {
			kept := make([]string, 0, len(owners))
			for _, owner := range owners {
				if _, ok := LoadInstalled(p, owner); ok {
					kept = append(kept, owner)
				}
			}

			if len(kept) == 0 {
				delete(packages, pkg)
			} else {
				packages[pkg] = kept
			}
		}

		if len(packages) == 0 {
			delete(r.Owners, endpoint)
		}
	}
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}

	return false
}

func withoutString(list []string, target string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item != target {
			out = append(out, item)
		}
	}

	return out
}

package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
)

// Dependency merge semantics mirror the PHP DependencyTrait:
//   - merging only records declarations; nothing is downloaded. Newly added
//     packages land as "pending" ("等待手动安装"), packages already present
//     with the same version are "installed" ("已存在，无需安装").
//   - version conflicts default to skip: the target keeps its version and
//     the package is reported with an error note.
//   - uninstall falls back from added_dependencies to the manifest's own
//     declarations and keeps packages still owned by other plugins.

// MergeNpm merges manifest.NpmRequire[endpoint] (+common) into the target
// package.json. It returns the per-package statuses and the list of packages
// this plugin newly introduced.
func MergeNpm(p Paths, manifest *Manifest, endpoint, targetJSON string) (map[string]DepStatus, []string, error) {
	packages := map[string]string{}
	for pkg, version := range manifest.NpmRequire.Admin {
		if endpoint == "admin" {
			packages[pkg] = version
		}
	}

	for pkg, version := range manifest.NpmRequire.Web {
		if endpoint == "web" {
			packages[pkg] = version
		}
	}

	for pkg, version := range manifest.NpmRequire.Common {
		packages[pkg] = version
	}

	statuses := map[string]DepStatus{}
	added := []string{}
	if len(packages) == 0 {
		return statuses, added, nil
	}

	root, err := readJSONObject(targetJSON)
	if err != nil {
		return statuses, added, fmt.Errorf("%s 依赖合并失败: %w", endpoint, err)
	}

	deps, _ := root["dependencies"].(map[string]any)
	if deps == nil {
		deps = map[string]any{}
		root["dependencies"] = deps
	}

	for _, pkg := range sortedKeys(packages) {
		version := packages[pkg]
		current, exists := deps[pkg].(string)

		switch {
		case !exists:
			deps[pkg] = version
			added = append(added, pkg)
			statuses[pkg] = DepStatus{Status: "pending", Version: version, UpdatedAt: nowStamp()}
		case current == version:
			statuses[pkg] = DepStatus{Status: "installed", Version: version, Error: "已存在，无需安装", UpdatedAt: nowStamp()}
		default:
			// Conflict strategy: skip keeps the target version.
			statuses[pkg] = DepStatus{
				Status:    "existing",
				Version:   version,
				Error:     fmt.Sprintf("版本冲突已跳过: 现有 %s, 插件要求 %s", current, version),
				UpdatedAt: nowStamp(),
			}
		}
	}

	if err := writeJSONObject(targetJSON, root); err != nil {
		return statuses, added, fmt.Errorf("%s 依赖写入失败: %w", endpoint, err)
	}

	return statuses, added, nil
}

// ComposerStatuses reports the composer declarations: the Go backend has no
// composer manifest to merge into, so every declared package rides as
// pending until a human resolves it.
func ComposerStatuses(manifest *Manifest) map[string]DepStatus {
	statuses := map[string]DepStatus{}
	for _, pkg := range sortedKeys(manifest.Require.Composer) {
		statuses[pkg] = DepStatus{
			Status:    "pending",
			Version:   manifest.Require.Composer[pkg],
			UpdatedAt: nowStamp(),
		}
	}

	return statuses
}

// RemoveNpm strips the plugin's added packages from the target package.json.
// The fallback chain mirrors the PHP DependencyTrait fix: when
// added_dependencies is empty for the endpoint, fall back to the manifest's
// own declarations. Packages still owned by other plugins stay.
func RemoveNpm(targetJSON string, installed *Installed, manifest *Manifest, endpoint, plugin string, reg *Registry) error {
	added := append([]string{}, installed.AddedDependencies[endpoint]...)
	if len(added) == 0 {
		declared := map[string]string{}
		for pkg, version := range manifest.NpmRequire.Admin {
			if endpoint == "admin" {
				declared[pkg] = version
			}
		}

		for pkg, version := range manifest.NpmRequire.Web {
			if endpoint == "web" {
				declared[pkg] = version
			}
		}

		for pkg, version := range manifest.NpmRequire.Common {
			declared[pkg] = version
		}

		added = sortedKeys(declared)
	}

	if len(added) == 0 {
		return nil
	}

	root, err := readJSONObject(targetJSON)
	if err != nil {
		// A missing package.json has nothing to strip.
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		return err
	}

	removedAny := false
	for _, section := range []string{"dependencies", "devDependencies"} {
		deps, ok := root[section].(map[string]any)
		if !ok {
			continue
		}

		for _, pkg := range added {
			if _, present := deps[pkg]; !present {
				continue
			}

			if reg.IsUsedByOthers(endpoint, pkg, plugin) {
				continue
			}

			delete(deps, pkg)
			removedAny = true
		}
	}

	if removedAny {
		return writeJSONObject(targetJSON, root)
	}

	return nil
}

// readJSONObject parses a JSON object file, reporting a missing file as a
// plain os.IsNotExist error.
func readJSONObject(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}

	return root, nil
}

// writeJSONObject writes pretty-printed JSON with a trailing newline, the
// shape the PHP JSON_PRETTY_PRINT writer produced.
func writeJSONObject(path string, root map[string]any) error {
	raw, err := json.MarshalIndent(root, "", "    ")
	if err != nil {
		return err
	}

	raw = append(raw, '\n')

	return os.WriteFile(path, raw, 0o644)
}

func sortedKeys(mapping map[string]string) []string {
	keys := make([]string, 0, len(mapping))
	for key := range mapping {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

package plugin

import (
	"context"
	"go.laravel.com/db"
	"strings"
)

// SyncPlugins mirrors the PHP develop getList prologue: scan local plugin
// packages, upsert their sys_plugin rows and prune rows whose local package
// no longer exists. It lives in core/plugin so both the admin develop service
// and the command center can reuse it without depending on an application
// module.
func SyncPlugins(ctx context.Context, p Paths) error {
	_, err := SyncPluginsPruned(ctx, p)
	return err
}

// SyncPluginsPruned performs the same sync as SyncPlugins and returns the
// plugin keys pruned from sys_plugin because their local package disappeared.
func SyncPluginsPruned(ctx context.Context, p Paths) ([]string, error) {
	modules := ScanLocalModules(p, "")
	present := make(map[string]bool, len(modules))
	for _, module := range modules {
		key, _ := module["code"].(string)
		if key == "" {
			continue
		}
		present[key] = true

		manifest, err := LoadManifest(p, key)
		if err != nil {
			continue
		}

		var installedAt string
		if marker, ok := LoadInstalled(p, key); ok {
			installedAt = marker.InstalledAt
		}
		if err := upsertSysPlugin(ctx, manifest, installedAt); err != nil {
			return nil, err
		}
	}

	return pruneOrphanPlugins(ctx, p, present)
}

// pruneOrphanPlugins removes sys_plugin rows whose package directory no
// longer exists, together with their plugin logs, menus and release metadata.
// Binary deployments skip pruning because baked plugins are not required to
// ship source directories; the len(present) guard avoids wiping the registry
// when the configured plugin root is missing or misconfigured.
func pruneOrphanPlugins(ctx context.Context, p Paths, present map[string]bool) ([]string, error) {
	if p.IsBinary() || len(present) == 0 {
		return nil, nil
	}

	rows, err := db.Table("sys_plugin").Get[sysPluginRow](ctx)
	if err != nil {
		return nil, err
	}

	orphans := make([]string, 0)
	for _, row := range rows {
		key := strings.TrimSpace(row.Key)
		if key == "" || present[key] || p.Exists(key) {
			continue
		}
		orphans = append(orphans, key)
	}
	if len(orphans) == 0 {
		return nil, nil
	}

	if err := deletePluginRecords(ctx, orphans); err != nil {
		return nil, err
	}
	for _, key := range orphans {
		RemoveRelease(p, key)
	}

	return orphans, nil
}

// deletePluginRecords removes registry, log and menu rows for plugin keys.
func deletePluginRecords(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	if _, err := db.Table("sys_plugin").WhereIn("key", keys).Delete(ctx); err != nil {
		return err
	}
	if _, err := db.Table("sys_plugin_log").WhereIn("key", keys).Delete(ctx); err != nil {
		return err
	}
	sources := make([]string, 0, len(keys))
	for _, key := range keys {
		sources = append(sources, "plugin:"+key)
	}
	_, err := db.Table("sys_menu").WhereIn("source", sources).Delete(ctx)
	return err
}

package plugin

import "context"

// SyncPlugins mirrors the PHP develop getList prologue: scan local plugin
// packages and upsert their sys_plugin registry rows. It lives in core/plugin
// so both the admin develop service and the command center can reuse it
// without depending on an application module.
func SyncPlugins(ctx context.Context, p Paths) error {
	for _, module := range ScanLocalModules(p, "") {
		key, _ := module["code"].(string)
		if key == "" {
			continue
		}

		manifest, err := LoadManifest(p, key)
		if err != nil {
			continue
		}

		var installedAt string
		if marker, ok := LoadInstalled(p, key); ok {
			installedAt = marker.InstalledAt
		}
		if err := upsertSysPlugin(ctx, manifest, installedAt); err != nil {
			return err
		}
	}

	return nil
}

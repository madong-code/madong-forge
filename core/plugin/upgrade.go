package plugin

import (
	"context"
	"os"
	"path/filepath"
)

// Upgrade refreshes an installed plugin to a newer manifest version: it
// backs up the previous install marker into storage/plugin/backup, runs
// pending migrations/seeders, refreshes plugin menus/permission codes and
// frontend templates, merges dependencies and updates the install marker.
// SSE event names follow the same progress/completed/warning/error contract
// as Install and Uninstall.
func Upgrade(ctx context.Context, p Paths, key string, send Sender) error {
	manifest, err := LoadManifest(p, key)
	if err != nil {
		return sendError(send, "插件不存在，无法升级", nil)
	}
	installed, ok := LoadInstalled(p, key)
	if !ok {
		return sendError(send, "插件未安装，无法升级", nil)
	}
	if manifest.Version == installed.Version {
		return sendWarning(send, "插件已是最新版本", map[string]any{"version": installed.Version})
	}

	if err := p.EnsureDirs(); err != nil {
		return sendError(send, err.Error(), nil)
	}

	if err := sendProgress(send, "备份当前安装状态", 10, nil); err != nil {
		return err
	}
	backup := filepath.Join(p.BackupDir(), key+"-"+installed.Version+".json")
	if raw, err := os.ReadFile(p.InstalledPath(key)); err == nil {
		_ = os.WriteFile(backup, raw, 0o644)
	}

	if err := sendProgress(send, "执行升级迁移与种子", 40, nil); err != nil {
		return err
	}
	if _, managed, err := RunMigrations(ctx, p, key); err != nil {
		return sendError(send, err.Error(), nil)
	} else if !managed {
		if _, err := RunInstallSQL(ctx, p, key); err != nil {
			return sendError(send, err.Error(), nil)
		}
	}

	if err := sendProgress(send, "刷新菜单与权限", 60, nil); err != nil {
		return err
	}
	if _, err := ClearPluginMenus(ctx, key); err != nil {
		return sendError(send, err.Error(), nil)
	}
	if _, err := InsertPluginMenus(ctx, p, key); err != nil {
		return sendError(send, err.Error(), nil)
	}

	if err := sendProgress(send, "更新前端模板", 75, nil); err != nil {
		return err
	}
	if _, err := CopyTemplates(p, key); err != nil {
		return sendError(send, err.Error(), nil)
	}

	if err := sendProgress(send, "合并插件依赖", 85, nil); err != nil {
		return err
	}
	marker := NewInstalled(manifest)
	marker.InstalledAt = installed.InstalledAt
	if err := mergeDependencies(p, manifest, marker); err != nil {
		return sendError(send, err.Error(), nil)
	}
	if err := marker.Save(p, key); err != nil {
		return sendError(send, "安装标记写入失败: "+err.Error(), nil)
	}
	if err := upsertSysPlugin(ctx, manifest, marker.InstalledAt); err != nil {
		return sendError(send, err.Error(), nil)
	}
	return sendCompleted(send, "插件升级完成", map[string]any{
		"plugin":       key,
		"from_version": installed.Version,
		"version":      manifest.Version,
	})
}

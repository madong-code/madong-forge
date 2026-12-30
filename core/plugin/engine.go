package plugin

import (
	"context"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"madong/core/foundation/sse"
	"os"
	"time"
)

// Sender delivers one SSE event; returning an error (client disconnect)
// aborts the pipeline.
type Sender func(sse.Event) error

// sendProgress/sendError/sendCompleted are the three shapes the PHP
// generators emitted; messages mirror the PHP Sse calls.
func sendProgress(send Sender, message string, progress int, data any) error {
	return send(sse.Progress(message, progress, data, "", nil, nil))
}

func sendWarning(send Sender, message string, data any) error {
	return send(sse.Warning(message, data, "", nil, nil))
}

func sendCompleted(send Sender, message string, data any) error {
	return send(sse.Completed(message, data, "", nil, nil))
}

func sendError(send Sender, message string, data any) error {
	return send(sse.Error(message, data, "", nil, nil))
}

// Install runs the declarative install pipeline. mode is "local" (the
// package directory already exists) or "remote" (fetch the zip from the
// market first, via downloadRemote). Every step mirrors the PHP
// PluginInstallService generator's progress contract.
func Install(ctx context.Context, p Paths, key, mode string, send Sender) error {
	if err := ensureOperationAllowed("插件安装"); err != nil {
		return sendError(send, err.Error(), nil)
	}
	manifest, err := LoadManifest(p, key)
	if err != nil {
		return sendError(send, err.Error(), nil)
	}

	installed, alreadyInstalled := LoadInstalled(p, key)
	if alreadyInstalled {
		if installed.TemplatesPending {
			if err := sendProgress(send, "检测到上次安装模板未完全落盘，重新部署模板", 2, nil); err != nil {
				return err
			}
		} else {
			return sendWarning(send, "插件已安装，跳过安装", nil)
		}
	}

	if err := sendProgress(send, "插件安装开始", 0, nil); err != nil {
		return err
	}

	if err := sendProgress(send, "检查本地模块", 5, nil); err != nil {
		return err
	}

	localPresent := p.Exists(key)
	switch {
	case mode == "local" && !localPresent:
		return sendError(send, "本地模块不存在，安装失败", nil)
	case localPresent:
		if err := sendProgress(send, "本地模块存在", 10, nil); err != nil {
			return err
		}
	case mode == "remote":
		if err := sendProgress(send, "本地模块不存在，开始远程下载", 10, nil); err != nil {
			return err
		}

		if err := downloadRemote(ctx, p, key, send); err != nil {
			return sendError(send, err.Error(), nil)
		}
	default:
		return sendError(send, "本地模块不存在，安装失败", nil)
	}

	if err := sendProgress(send, "安装检查", 35, nil); err != nil {
		return err
	}

	report := CheckInstall(ctx, p, key)
	if report.OverallStatus != "success" {
		return sendError(send, report.Message, report)
	}

	hooks, _ := InstallHooksFor(key)
	if hooks.BeforeInstall != nil {
		if err := hooks.BeforeInstall(ctx, p, key, manifest.Version, send); err != nil {
			return sendError(send, err.Error(), nil)
		}
	}

	// Versioned migrations + declarative seeders under resource/database.
	if err := sendProgress(send, "执行迁移与种子", 50, nil); err != nil {
		return err
	}

	if _, err := RunMigrations(ctx, p, key); err != nil {
		return sendError(send, err.Error(), nil)
	}

	if err := sendProgress(send, "安装菜单", 60, nil); err != nil {
		return err
	}

	var menuCount int
	if hooks.InstallMenus != nil {
		menuCount, err = hooks.InstallMenus(ctx, p, key, send)
	} else {
		menuCount, err = InsertPluginMenus(ctx, p, key)
	}
	if err != nil {
		return sendError(send, err.Error(), nil)
	}

	if err := sendProgress(send, "模板落盘", 68, nil); err != nil {
		return err
	}

	var templates []TemplateResult
	if hooks.InstallTemplates != nil {
		templates, err = hooks.InstallTemplates(ctx, p, key, send)
	} else {
		templates, err = CopyTemplates(p, key)
	}
	if err != nil {
		return sendError(send, err.Error(), nil)
	}

	templatesPending := false
	for _, template := range templates {
		if template.Pending {
			templatesPending = true
		}
	}

	if err := sendProgress(send, "合并插件依赖", 80, nil); err != nil {
		return err
	}

	marker := NewInstalled(manifest)
	if err := mergeDependencies(p, manifest, marker); err != nil {
		return sendError(send, err.Error(), nil)
	}

	marker.TemplatesPending = templatesPending
	_ = menuCount

	if err := sendProgress(send, "创建安装标记", 90, nil); err != nil {
		return err
	}

	if err := marker.Save(p, key); err != nil {
		return sendError(send, "安装标记写入失败: "+err.Error(), nil)
	}

	if err := upsertSysPlugin(ctx, manifest, marker.InstalledAt); err != nil {
		return sendError(send, err.Error(), nil)
	}

	if err := sendProgress(send, "安装标记创建成功", 95, nil); err != nil {
		return err
	}

	if hooks.AfterInstall != nil {
		if err := hooks.AfterInstall(ctx, p, key, manifest.Version, send); err != nil {
			return sendError(send, err.Error(), nil)
		}
	}

	_ = logPluginAction(ctx, key, "install", "", manifest.Version)

	return sendCompleted(send, "插件安装完成", map[string]any{
		"plugin":            key,
		"version":           manifest.Version,
		"templates_pending": templatesPending,
		"dependency_status": marker.DependencyStatus,
	})
}

// Uninstall reverses the install pipeline in the PHP PluginUninstallService
// order: SQL rollback, menus, templates, dependencies, marker.
func Uninstall(ctx context.Context, p Paths, key string, send Sender) error {
	if err := ensureOperationAllowed("插件卸载"); err != nil {
		return sendError(send, err.Error(), nil)
	}
	manifest, err := LoadManifest(p, key)
	if err != nil {
		return sendError(send, "插件不存在，无法卸载", nil)
	}

	if manifest.Uninstall.Undeletable {
		return sendError(send, "该插件为系统内置插件，不允许卸载", nil)
	}

	if err := sendProgress(send, "插件卸载开始", 10, nil); err != nil {
		return err
	}

	hooks, _ := InstallHooksFor(key)
	if hooks.BeforeUninstall != nil {
		if err := hooks.BeforeUninstall(ctx, p, key, manifest.Version, send); err != nil {
			return sendError(send, err.Error(), nil)
		}
	}

	if manifest.Uninstall.DropTables {
		if err := sendProgress(send, "回滚迁移", 30, nil); err != nil {
			return err
		}

		if err := RollbackMigrations(ctx, p, key); err != nil {
			return sendError(send, err.Error(), nil)
		}
	}

	if err := sendProgress(send, "卸载菜单", 40, nil); err != nil {
		return err
	}

	if hooks.UninstallMenus != nil {
		_, err = hooks.UninstallMenus(ctx, key, send)
	} else {
		_, err = ClearPluginMenus(ctx, key)
	}
	if err != nil {
		return sendError(send, err.Error(), nil)
	}

	if err := sendProgress(send, "清理前端模板", 55, nil); err != nil {
		return err
	}

	if hooks.UninstallTemplates != nil {
		err = hooks.UninstallTemplates(ctx, p, key, send)
	} else {
		err = DeleteTemplates(p, key)
	}
	if err != nil {
		return sendError(send, err.Error(), nil)
	}

	if err := sendProgress(send, "移除依赖声明", 65, nil); err != nil {
		return err
	}

	if err := removeDependencies(p, key, manifest); err != nil {
		return sendError(send, err.Error(), nil)
	}

	if err := sendProgress(send, "删除安装配置", 90, nil); err != nil {
		return err
	}

	if err := RemoveInstalled(p, key); err != nil {
		return sendError(send, err.Error(), nil)
	}
	_, _ = db.Table("sys_plugin").WhereEq("key", key).Update(ctx, db.Values{"installed_at": nil})

	if hooks.AfterUninstall != nil {
		if err := hooks.AfterUninstall(ctx, p, key, manifest.Version, send); err != nil {
			return sendError(send, err.Error(), nil)
		}
	}

	_ = logPluginAction(ctx, key, "uninstall", manifest.Version, "")

	return sendCompleted(send, "插件卸载成功", map[string]any{"plugin": key})
}

// Delete removes the package directory and its sys_plugin row (the PHP
// PluginUninstallService::delete + deletePluginRecord). Refuses when the
// plugin is still installed. When the package directory is already gone but
// a registry row remains, it cleans up the orphan record instead of failing.
func Delete(ctx context.Context, p Paths, key string) error {
	if !p.Exists(key) {
		return deleteOrphanPlugin(ctx, p, key)
	}

	manifest, err := LoadManifest(p, key)
	if err != nil {
		return err
	}

	if manifest.Uninstall.Undeletable {
		return errors.New("系统内置插件不允许删除")
	}

	if _, installed := LoadInstalled(p, key); installed {
		return errors.New("插件已安装，请先卸载后再删除")
	}

	if err := os.RemoveAll(p.pluginDir(key)); err != nil {
		return fmt.Errorf("插件目录删除失败: %w", err)
	}
	RemoveRelease(p, key)

	return deletePluginRecords(ctx, []string{key})
}

// deleteOrphanPlugin cleans up a sys_plugin row whose package directory has
// already been removed (for example after a rename or manual deletion), so
// stale develop-list entries remain deletable.
func deleteOrphanPlugin(ctx context.Context, p Paths, key string) error {
	row, err := db.Table("sys_plugin").WhereEq("key", key).First[sysPluginRow](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return errors.New("插件不存在，无法删除")
		}
		return err
	}
	if _, err := db.Table("sys_plugin").WhereEq("id", row.ID).Delete(ctx); err != nil {
		return err
	}
	_ = deletePluginRecords(ctx, []string{key})
	RemoveRelease(p, key)
	return nil
}

// mergeDependencies merges the manifest's declarations into the frontend
// package.json files and records the per-package states. Nothing is
// downloaded: the plugin install flow only merges declarations (pending),
// exactly like the PHP shouldAutoInstall=false path.
func mergeDependencies(p Paths, manifest *Manifest, marker *Installed) error {
	if p.IsBinary() {
		// Frontend dependencies are resolved when the release binary is built;
		// no template/package.json exists in a deployment.
		return nil
	}

	reg := LoadRegistry(p)

	composer := ComposerStatuses(manifest)
	marker.SetDependency("composer", composer)
	composerAdded := []string{}
	for _, pkg := range sortedKeys(manifest.Require.Composer) {
		if status := composer[pkg]; status.Status == "pending" {
			composerAdded = append(composerAdded, pkg)
		}
	}
	marker.AddedDependencies["composer"] = composerAdded

	endpoints := []struct {
		endpoint string
		target   string
	}{
		{"admin", p.AdminPackageJSON()},
		{"web", p.WebPackageJSON()},
	}

	for _, item := range endpoints {
		statuses, added, err := MergeNpm(p, manifest, item.endpoint, item.target)
		if err != nil {
			return err
		}

		marker.SetDependency(item.endpoint, statuses)
		marker.AddedDependencies[item.endpoint] = added

		packages := append([]string{}, added...)
		for pkg, status := range statuses {
			if status.Status == "installed" || status.Status == "existing" {
				packages = append(packages, pkg)
			}
		}

		if len(packages) > 0 {
			reg.Register(manifest.Key, item.endpoint, packages)
		}
	}

	return reg.Save()
}

// removeDependencies strips the plugin's npm declarations and releases its
// registry ownership (uninstall step).
func removeDependencies(p Paths, key string, manifest *Manifest) error {
	if p.IsBinary() {
		return nil
	}

	installed, _ := LoadInstalled(p, key)
	if installed == nil {
		installed = NewInstalled(manifest)
	}

	reg := LoadRegistry(p)
	for _, item := range []struct {
		endpoint string
		target   string
	}{
		{"admin", p.AdminPackageJSON()},
		{"web", p.WebPackageJSON()},
	} {
		if err := RemoveNpm(item.target, installed, manifest, item.endpoint, key, reg); err != nil {
			return err
		}
	}

	reg.Release(key)

	return reg.Save()
}

// upsertSysPlugin registers or refreshes the plugin row, stamping
// installed_at like the PHP PluginInstalled flow.
func upsertSysPlugin(ctx context.Context, manifest *Manifest, installedAt string) error {
	now := time.Now().Unix()
	values := db.Values{
		"title":       manifest.Title,
		"desc":        manifest.Description,
		"author":      manifest.Author,
		"version":     manifest.Version,
		"type":        manifest.Type,
		"icon":        manifest.Icon,
		"cover":       manifest.Cover,
		"support_app": manifest.supportAppCSV(),
		"status":      1,
		"updated_at":  now,
	}

	if installedAt != "" {
		if stamp, parseErr := time.ParseInLocation("2006-01-02 15:04:05", installedAt, time.Local); parseErr == nil {
			values["installed_at"] = stamp.Unix()
		} else {
			values["installed_at"] = now
		}
	}

	existing, err := db.Table("sys_plugin").WhereEq("key", manifest.Key).First[sysPluginRow](ctx)
	if err == nil && existing.ID > 0 {
		_, err = db.Table("sys_plugin").WhereEq("id", existing.ID).Update(ctx, values)

		return err
	}

	values["id"] = snowflake.Next()
	values["key"] = manifest.Key
	values["created_at"] = now

	return db.Table("sys_plugin").Insert(ctx, values)
}

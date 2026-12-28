// Package demo's install.go mirrors PHP plugin/{key}/Install.php: a plugin can
// override individual install/uninstall steps or add hooks around them while
// core/plugin keeps ownership of the shared pipeline.
package demo

import (
	"context"

	"madong/core/foundation/sse"
	coreplugin "madong/core/plugin"
)

const demoPluginKey = "madong_demo"

func init() {
	coreplugin.RegisterInstallHooks(coreplugin.InstallHooks{
		PluginKey: demoPluginKey,

		BeforeInstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress("madong_demo: beforeInstall", 45, nil, "", nil, nil))
		},
		// Wrap the engine default instead of replacing it (PHP importPluginMenus).
		InstallMenus: func(ctx context.Context, p coreplugin.Paths, key string, send coreplugin.Sender) (int, error) {
			count, err := coreplugin.DefaultInstallMenus(ctx, p, key, send)
			if err == nil {
				err = send(sse.Progress("madong_demo: 菜单注入完成", 62, map[string]any{"count": count}, "", nil, nil))
			}
			return count, err
		},
		AfterInstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress("madong_demo: afterInstall", 96, nil, "", nil, nil))
		},
		BeforeUninstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress("madong_demo: beforeUninstall", 15, nil, "", nil, nil))
		},
		// Wrap the engine default instead of replacing it (PHP deletePluginTemplates).
		UninstallTemplates: func(ctx context.Context, p coreplugin.Paths, key string, send coreplugin.Sender) error {
			if err := coreplugin.DefaultUninstallTemplates(ctx, p, key, send); err != nil {
				return err
			}
			return send(sse.Progress("madong_demo: 模板清理完成", 58, nil, "", nil, nil))
		},
		AfterUninstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress("madong_demo: afterUninstall", 92, nil, "", nil, nil))
		},
	})
}

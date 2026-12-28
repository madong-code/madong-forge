package plugin

import (
	"context"
	"errors"
	"flag"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"madong/apps/commands/internal/cmdutil"
	"madong/apps/commands/registry"
	"madong/core/foundation/sse"
	coreplugin "madong/core/plugin"
)

func init() {
	for _, c := range []laravel.Command{
		&PluginSyncCommand{},
		&PluginExportCommand{},
		&PluginBatchBuildCommand{},
		&PluginBatchInstallCommand{},
		&PluginBatchUninstallCommand{},
	} {
		registry.Register(registry.Entry{Source: "framework", CLI: c})
	}

	registry.Register(registry.Entry{Source: "framework", Target: "madong-plugin:sync", Handler: func(ctx context.Context, args []string) (string, error) {
		keys, err := coreplugin.SyncSource(ctx, cmdutil.PluginPaths(), args)
		if err != nil {
			return "", err
		}
		return "synced " + strings.Join(keys, ", "), nil
	}})
	registry.Register(registry.Entry{Source: "framework", Target: "madong-plugin:batch-build", Handler: func(ctx context.Context, args []string) (string, error) {
		release, err := coreplugin.BatchBuild(ctx, cmdutil.PluginPaths(), args)
		if err != nil {
			return "", err
		}
		return release.ZipPath, nil
	}})
	noopSender := func(sse.Event) error { return nil }
	registry.Register(registry.Entry{Source: "framework", Target: "madong-plugin:batch-install", Handler: func(ctx context.Context, args []string) (string, error) {
		if err := coreplugin.BatchInstall(ctx, cmdutil.PluginPaths(), args, "local", noopSender); err != nil {
			return "", err
		}
		return "batch install completed", nil
	}})
	registry.Register(registry.Entry{Source: "framework", Target: "madong-plugin:batch-uninstall", Handler: func(ctx context.Context, args []string) (string, error) {
		if err := coreplugin.BatchUninstall(ctx, cmdutil.PluginPaths(), args, noopSender); err != nil {
			return "", err
		}
		return "batch uninstall completed", nil
	}})
}

func splitKeys(value string) []string {
	keys := []string{}
	for _, part := range strings.Split(value, ",") {
		if key := strings.TrimSpace(part); key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

// PluginSyncCommand mirrors POST /plugin/sync.
type PluginSyncCommand struct {
	Keys string
}

func (c *PluginSyncCommand) Name() string { return "madong-plugin:sync" }
func (c *PluginSyncCommand) Description() string {
	return "同步本地插件源到 sys_plugin 注册表"
}
func (c *PluginSyncCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.Keys, "keys", "", "Comma-separated plugin keys (default: all)")
}
func (c *PluginSyncCommand) Run(ctx context.Context, out *console.Console) error {
	keys, err := coreplugin.SyncSource(ctx, cmdutil.PluginPaths(), splitKeys(c.Keys))
	if err != nil {
		return err
	}
	out.Successf("synced %d plugin(s): %s", len(keys), strings.Join(keys, ", "))
	return nil
}

// PluginExportCommand mirrors GET /plugin/{key}/export.
type PluginExportCommand struct {
	Out string
}

func (c *PluginExportCommand) Name() string        { return "madong-plugin:export" }
func (c *PluginExportCommand) Description() string { return "导出一个插件的发布 zip 包" }
func (c *PluginExportCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "KEY", Description: "Plugin key", Required: true}}
}
func (c *PluginExportCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.Out, "out", "", "Output zip path (default storage/plugin/<key>.zip)")
}
func (c *PluginExportCommand) Run(ctx context.Context, out *console.Console) error {
	if len(out.Args) == 0 {
		return errors.New("缺少插件标识 KEY")
	}
	key := out.Args[0]
	zipPath, files, err := coreplugin.ExportZip(cmdutil.PluginPaths(), key)
	if err != nil {
		return err
	}
	if c.Out != "" {
		raw, err := os.ReadFile(zipPath)
		if err != nil {
			return err
		}
		if err := cmdutil.WriteFile(c.Out, string(raw)); err != nil {
			return err
		}
		zipPath = c.Out
	}
	out.Successf("exported %s (%d files)", zipPath, files)
	return nil
}

// PluginBatchBuildCommand mirrors POST /plugin/batch-build (select all + zip).
type PluginBatchBuildCommand struct {
	Keys string
	All  bool
}

func (c *PluginBatchBuildCommand) Name() string { return "madong-plugin:batch-build" }
func (c *PluginBatchBuildCommand) Description() string {
	return "批量打包所选或全部插件为一个 zip"
}
func (c *PluginBatchBuildCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.Keys, "keys", "", "Comma-separated plugin keys")
	f.BoolVar(&c.All, "all", false, "Pack every local plugin")
}
func (c *PluginBatchBuildCommand) Run(ctx context.Context, out *console.Console) error {
	keys := splitKeys(c.Keys)
	if !c.All && len(keys) == 0 {
		return errors.New("请使用 --keys 指定插件，或使用 --all 打包全部")
	}
	if c.All {
		keys = nil
	}
	release, err := coreplugin.BatchBuild(ctx, cmdutil.PluginPaths(), keys)
	if err != nil {
		return err
	}
	out.Successf("packed %d plugin(s) into %s (%d files)", len(release.Keys), release.ZipPath, release.Files)
	return nil
}

// PluginBatchInstallCommand mirrors POST /plugin/batch-install.
type PluginBatchInstallCommand struct {
	Keys   string
	Source string
}

func (c *PluginBatchInstallCommand) Name() string        { return "madong-plugin:batch-install" }
func (c *PluginBatchInstallCommand) Description() string { return "批量安装所选或全部插件" }
func (c *PluginBatchInstallCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.Keys, "keys", "", "Comma-separated plugin keys (default: all)")
	f.StringVar(&c.Source, "source", "local", "Install source: local, remote or release")
}
func (c *PluginBatchInstallCommand) Run(ctx context.Context, out *console.Console) error {
	return coreplugin.BatchInstall(ctx, cmdutil.PluginPaths(), splitKeys(c.Keys), c.Source, commandSender(out))
}

// PluginBatchUninstallCommand mirrors POST /plugin/batch-uninstall.
type PluginBatchUninstallCommand struct {
	Keys string
}

func (c *PluginBatchUninstallCommand) Name() string { return "madong-plugin:batch-uninstall" }
func (c *PluginBatchUninstallCommand) Description() string {
	return "批量卸载所选或全部插件"
}
func (c *PluginBatchUninstallCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.Keys, "keys", "", "Comma-separated plugin keys (default: all)")
}
func (c *PluginBatchUninstallCommand) Run(ctx context.Context, out *console.Console) error {
	return coreplugin.BatchUninstall(ctx, cmdutil.PluginPaths(), splitKeys(c.Keys), commandSender(out))
}

var (
	_ laravel.Command = (*PluginSyncCommand)(nil)
	_ laravel.Command = (*PluginExportCommand)(nil)
	_ laravel.Command = (*PluginBatchBuildCommand)(nil)
	_ laravel.Command = (*PluginBatchInstallCommand)(nil)
	_ laravel.Command = (*PluginBatchUninstallCommand)(nil)
)

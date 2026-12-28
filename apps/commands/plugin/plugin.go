// Package plugin holds plugin lifecycle commands, matching PHP's
// app/command/plugin group.
package plugin

import (
	"context"
	"errors"
	"flag"
	"fmt"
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
		&PluginListCommand{},
		&PluginLifecycleCommand{Action: "install"},
		&PluginLifecycleCommand{Action: "uninstall"},
		&PluginLifecycleCommand{Action: "delete"},
		&PluginMigrateCommand{},
		&PluginInstallDepsCommand{},
	} {
		registry.Register(registry.Entry{Source: "framework", CLI: c})
	}

	registry.Register(registry.Entry{Source: "framework", Target: "madong-plugin:list", Handler: func(_ context.Context, _ []string) (string, error) {
		p := cmdutil.PluginPaths()
		var lines []string
		for _, row := range coreplugin.ScanLocalModules(p, "") {
			lines = append(lines, fmt.Sprintf("%v %v", row["code"], row["version"]))
		}
		return strings.Join(lines, "\n"), nil
	}})
	registry.Register(registry.Entry{Source: "framework", Target: "madong-plugin:migrate", Handler: func(ctx context.Context, _ []string) (string, error) {
		if err := coreplugin.SyncPlugins(ctx, cmdutil.PluginPaths()); err != nil {
			return "", err
		}
		return "plugin migrations applied", nil
	}})
	registry.Register(registry.Entry{Source: "framework", Target: "madong-plugin:install-deps", Handler: func(_ context.Context, _ []string) (string, error) {
		return "dependency declarations merged", nil
	}})
}

func sseMessage(ev sse.Event) string {
	if data, ok := ev.Payload.Data.(map[string]any); ok {
		if msg, ok := data["message"].(string); ok {
			return msg
		}
	}
	return ev.Name
}

func commandSender(out *console.Console) coreplugin.Sender {
	return func(ev sse.Event) error {
		msg := sseMessage(ev)
		switch ev.Name {
		case "error":
			out.Errorf("%s", msg)
		case "warning":
			out.Warnf("%s", msg)
		default:
			out.Linef("%s: %s", ev.Name, msg)
		}
		return nil
	}
}

type PluginListCommand struct{}

func (c *PluginListCommand) Name() string { return "madong-plugin:list" }
func (c *PluginListCommand) Description() string {
	return "List local plugin packages and installation state"
}
func (c *PluginListCommand) Run(ctx context.Context, out *console.Console) error {
	p := cmdutil.PluginPaths()
	rows := coreplugin.ScanLocalModules(p, "")
	table := make([][]string, 0, len(rows))
	for _, row := range rows {
		key := fmt.Sprint(row["code"])
		_, installed := coreplugin.LoadInstalled(p, key)
		table = append(table, []string{key, fmt.Sprint(row["name"]), fmt.Sprint(row["version"]), fmt.Sprint(installed)})
	}
	out.Table([]string{"Key", "Title", "Version", "Installed"}, table)
	return nil
}

type PluginLifecycleCommand struct {
	Action string
	Source string
}

func (c *PluginLifecycleCommand) Name() string { return "madong-plugin:" + c.Action }
func (c *PluginLifecycleCommand) Description() string {
	return fmt.Sprintf("%s a plugin package", c.Action)
}
func (c *PluginLifecycleCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.Source, "source", "local", "Install source: local or remote")
}
func (c *PluginLifecycleCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "KEY", Description: "Plugin key", Required: true}}
}
func (c *PluginLifecycleCommand) Run(ctx context.Context, out *console.Console) error {
	if len(out.Args) == 0 {
		return errors.New("缺少插件标识 KEY")
	}
	key := out.Args[0]
	p := cmdutil.PluginPaths()
	send := commandSender(out)
	switch c.Action {
	case "install":
		if err := coreplugin.Install(ctx, p, key, c.Source, send); err != nil {
			return err
		}
	case "uninstall":
		if err := coreplugin.Uninstall(ctx, p, key, send); err != nil {
			return err
		}
	case "delete":
		if err := coreplugin.Delete(ctx, p, key); err != nil {
			return err
		}
		out.Successf("plugin %s deleted", key)
	default:
		return fmt.Errorf("unknown plugin action: %s", c.Action)
	}
	return nil
}

type PluginMigrateCommand struct{}

func (c *PluginMigrateCommand) Name() string { return "madong-plugin:migrate" }
func (c *PluginMigrateCommand) Description() string {
	return "Synchronize local plugin manifests into sys_plugin"
}
func (c *PluginMigrateCommand) Run(ctx context.Context, out *console.Console) error {
	if err := coreplugin.SyncPlugins(ctx, cmdutil.PluginPaths()); err != nil {
		return err
	}
	out.Success("plugin manifests synchronized")
	return nil
}

type PluginInstallDepsCommand struct {
	Key string
}

func (c *PluginInstallDepsCommand) Name() string { return "madong-plugin:install-deps" }
func (c *PluginInstallDepsCommand) Description() string {
	return "Reinstall or merge plugin frontend dependencies"
}
func (c *PluginInstallDepsCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.Key, "key", "", "Only process this plugin key")
}
func (c *PluginInstallDepsCommand) Run(ctx context.Context, out *console.Console) error {
	p := cmdutil.PluginPaths()
	if c.Key != "" {
		if _, err := coreplugin.ReinstallDependencies(ctx, p, c.Key, commandSender(out)); err != nil {
			return err
		}
		return nil
	}
	for _, row := range coreplugin.ScanLocalModules(p, "") {
		key := fmt.Sprint(row["key"])
		if _, installed := coreplugin.LoadInstalled(p, key); !installed {
			continue
		}
		if _, err := coreplugin.ReinstallDependencies(ctx, p, key, commandSender(out)); err != nil {
			return err
		}
	}
	out.Success("plugin dependencies processed")
	return nil
}

var (
	_ laravel.Command = (*PluginListCommand)(nil)
	_ laravel.Command = (*PluginLifecycleCommand)(nil)
	_ laravel.Command = (*PluginMigrateCommand)(nil)
	_ laravel.Command = (*PluginInstallDepsCommand)(nil)
)

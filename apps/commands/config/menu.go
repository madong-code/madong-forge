// Package config holds configuration and menu migration commands, matching
// PHP's app/command/config group.
package config

import (
	"context"
	"flag"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"madong/apps/commands/internal/cmdutil"
	"madong/apps/commands/registry"
	"madong/database/seeders"
)

func init() {
	registry.Register(registry.Entry{Source: "framework", CLI: &MigrateMenuCommand{Endpoint: "admin"}})
	registry.Register(registry.Entry{Source: "framework", CLI: &MigrateMenuCommand{Endpoint: "web"}})

	registry.Register(registry.Entry{Source: "framework", Target: "madong:migrate-admin-menu", Handler: func(ctx context.Context, args []string) (string, error) {
		n, err := seeders.SyncMenus(ctx, "admin", cmdutil.Contains(args, "--full"))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("admin menus synced: %d", n), nil
	}})
	registry.Register(registry.Entry{Source: "framework", Target: "madong:migrate-web-menu", Handler: func(ctx context.Context, args []string) (string, error) {
		n, err := seeders.SyncMenus(ctx, "web", cmdutil.Contains(args, "--full"))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("web menus synced: %d", n), nil
	}})
}

// MigrateMenuCommand syncs database/seeders/data/menu/{admin,web}.json into
// sys_menu or web_menu. --full replaces the table; --sync upserts by code.
type MigrateMenuCommand struct {
	Endpoint string
	Full     bool
	Sync     bool
}

func (c *MigrateMenuCommand) Name() string {
	return "madong:migrate-" + c.Endpoint + "-menu"
}

func (c *MigrateMenuCommand) Description() string {
	return fmt.Sprintf("Migrate %s menu seed JSON into the database", c.Endpoint)
}

func (c *MigrateMenuCommand) Flags(f *flag.FlagSet) {
	f.BoolVar(&c.Full, "full", false, "Replace the menu table with the seed")
	f.BoolVar(&c.Sync, "sync", false, "Upsert seed rows by code without deleting existing rows")
}

func (c *MigrateMenuCommand) Run(ctx context.Context, out *console.Console) error {
	full := c.Full || !c.Sync
	n, err := seeders.SyncMenus(ctx, c.Endpoint, full)
	if err != nil {
		return err
	}
	mode := "sync"
	if full {
		mode = "full"
	}
	out.Successf("%s menus migrated (%s): %d rows", c.Endpoint, mode, n)
	return nil
}

var _ laravel.Command = (*MigrateMenuCommand)(nil)

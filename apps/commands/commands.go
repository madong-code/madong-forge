// Package commands is the command-center facade. Framework commands are
// grouped into PHP-style directories (config, make, metadata, maintenance,
// plugin), each registering into apps/commands/registry from its own init().
// Applications and compiled-in plugins register through the same facade or
// registry API. The terminal HTTP catalog (apps/admin/.../terminal) is a
// separate, Golden-locked fixed-argv whitelist and is intentionally untouched.
package commands

import (
	cmdconfig "madong/apps/commands/config"
	_ "madong/apps/commands/install"
	_ "madong/apps/commands/maintenance"
	_ "madong/apps/commands/make"
	_ "madong/apps/commands/metadata"
	_ "madong/apps/commands/plugin"
	"madong/apps/commands/registry"
)

type (
	CommandResult      = registry.CommandResult
	CommandHandler     = registry.CommandHandler
	Entry              = registry.Entry
	MigrateMenuCommand = cmdconfig.MigrateMenuCommand
)

var (
	Register          = registry.Register
	RegisterCLI       = registry.RegisterCLI
	RegisterCommand   = registry.RegisterCommand
	RegisterPlugin    = registry.RegisterPlugin
	SourceOf          = registry.SourceOf
	Commands          = registry.Commands
	RegisteredTargets = registry.RegisteredTargets
	ExecuteTarget     = registry.ExecuteTarget
)

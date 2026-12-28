package ops

import (
	"context"

	"madong/apps/commands"
)

// CommandResult and CommandHandler alias the command center's types so crontab
// services keep their existing call sites while ownership moves to
// apps/commands.
type CommandResult = commands.CommandResult
type CommandHandler = commands.CommandHandler

// RegisterCommand forwards to the command center's in-process target registry.
func RegisterCommand(name string, handler CommandHandler) {
	commands.RegisterCommand(name, handler)
}

// RegisteredCommands returns the sorted list of allowed crontab targets.
func RegisteredCommands() []string { return commands.RegisteredTargets() }

// ExecuteTarget runs a whitelisted crontab target via the command center.
func ExecuteTarget(ctx context.Context, target string) (CommandResult, error) {
	return commands.ExecuteTarget(ctx, target)
}

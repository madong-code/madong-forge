// Package registry is the shared command-center registry. Command groups under
// apps/commands/<group>, application modules and compiled-in plugins all import
// this package to register CLI commands and whitelisted in-process targets.
// Keeping the registry separate from the root apps/commands facade avoids Go
// import cycles between the facade and its grouped command packages.
package registry

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	coreplugin "madong/core/plugin"
)

// CommandResult captures the outcome of a whitelisted in-process target.
type CommandResult struct {
	Stdout     string
	Stderr     string
	ReturnCode int
	Running    string // seconds formatted to two decimals
}

// CommandHandler is a safe, non-shell handler registered as a crontab target.
type CommandHandler func(ctx context.Context, args []string) (string, error)

// Entry is one command contributed by the framework, an application module or
// a compiled-in plugin. An entry may provide a CLI command, an in-process
// target, or both.
type Entry struct {
	Source  string          // "framework", "app:<name>" or "plugin:<key>"
	CLI     laravel.Command // optional console command
	Target  string          // optional crontab target identifier
	Handler CommandHandler  // required when Target is set
}

type pluginCommand struct {
	reg coreplugin.CommandRegistration
}

func (c pluginCommand) Name() string        { return c.reg.Name }
func (c pluginCommand) Description() string { return c.reg.Description }
func (c pluginCommand) Run(ctx context.Context, out *console.Console) error {
	return c.reg.Run(ctx, out.Args)
}

var (
	registryMu  sync.RWMutex
	cliCommands = map[string]laravel.Command{}
	cliSources  = map[string]string{}
	targets     = map[string]CommandHandler{
		// Legacy PHP verify target kept as an in-process no-op for seeded rows.
		"verify": func(context.Context, []string) (string, error) { return "verify ok", nil },
	}
	targetSources = map[string]string{}
)

// Register adds one command entry. First registration for a given name wins,
// so framework commands are not shadowed by later app or plugin registrations.
func Register(e Entry) {
	registryMu.Lock()
	defer registryMu.Unlock()

	if e.CLI != nil && e.CLI.Name() != "" {
		if _, exists := cliCommands[e.CLI.Name()]; !exists {
			cliCommands[e.CLI.Name()] = e.CLI
			if e.Source != "" {
				cliSources[e.CLI.Name()] = e.Source
			}
		}
	}
	if e.Target != "" && e.Handler != nil {
		if _, exists := targets[e.Target]; !exists {
			targets[e.Target] = e.Handler
			if e.Source != "" {
				targetSources[e.Target] = e.Source
			}
		}
	}
}

// RegisterCLI adds a CLI command to the command center.
func RegisterCLI(c laravel.Command) { Register(Entry{CLI: c}) }

// RegisterCommand adds a safe in-process crontab target.
func RegisterCommand(name string, handler CommandHandler) {
	Register(Entry{Target: name, Handler: handler})
}

// RegisterPlugin adapts a compile-time plugin command into both the CLI and
// in-process target registries without exposing any shell execution.
func RegisterPlugin(reg coreplugin.CommandRegistration) {
	if reg.Name == "" || reg.Run == nil {
		return
	}
	Register(Entry{
		Source: "plugin",
		CLI:    pluginCommand{reg: reg},
		Target: reg.Name,
		Handler: func(ctx context.Context, args []string) (string, error) {
			return "", reg.Run(ctx, args)
		},
	})
}

// SourceOf reports the origin ("framework", "app:<name>", "plugin:<key>") of a
// registered CLI command or in-process target name.
func SourceOf(name string) string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	if source := cliSources[name]; source != "" {
		return source
	}
	return targetSources[name]
}

// Commands returns the registered CLI commands sorted by name.
func Commands() []laravel.Command {
	registryMu.RLock()
	defer registryMu.RUnlock()

	names := make([]string, 0, len(cliCommands))
	for name := range cliCommands {
		names = append(names, name)
	}
	sort.Strings(names)

	out := make([]laravel.Command, 0, len(names))
	for _, name := range names {
		out = append(out, cliCommands[name])
	}
	return out
}

// RegisteredTargets returns the sorted list of allowed in-process targets.
func RegisteredTargets() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()

	names := make([]string, 0, len(targets))
	for name := range targets {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ExecuteTarget runs a whitelisted in-process target. Accepted forms are the
// exact identifier or "command:<identifier> [args...]"; shell strings are
// rejected without spawning a shell.
func ExecuteTarget(ctx context.Context, target string) (CommandResult, error) {
	fields := strings.Fields(strings.TrimSpace(target))
	if len(fields) == 0 {
		return CommandResult{ReturnCode: 1}, errors.New("crontab target 不能为空")
	}
	name := strings.TrimPrefix(fields[0], "command:")
	registryMu.RLock()
	handler, ok := targets[name]
	registryMu.RUnlock()
	if !ok {
		return CommandResult{Stderr: "未注册的命令: " + name, ReturnCode: 1},
			fmt.Errorf("未注册的命令: %s（允许: %s）", name, strings.Join(RegisteredTargets(), ", "))
	}

	out, err := handler(ctx, fields[1:])
	res := CommandResult{ReturnCode: 0, Stdout: out}
	if err != nil {
		res.ReturnCode = 1
		res.Stderr = err.Error()
		return res, err
	}
	return res, nil
}

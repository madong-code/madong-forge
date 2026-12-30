package ops

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"madong/apps/commands"
)

var htmlTagPattern = regexp.MustCompile(`<[^>]*>`)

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

// ExecuteTarget runs a whitelisted crontab target via the command center, or
// performs an HTTP GET for URL targets (matching PHP's UrlTask handler).
func ExecuteTarget(ctx context.Context, target string) (CommandResult, error) {
	cleaned := strings.TrimSpace(target)
	if strings.HasPrefix(cleaned, "http://") || strings.HasPrefix(cleaned, "https://") {
		return executeURLTarget(ctx, cleaned)
	}

	return commands.ExecuteTarget(ctx, target)
}

func executeURLTarget(ctx context.Context, url string) (CommandResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return CommandResult{ReturnCode: 1, Stderr: err.Error()}, err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return CommandResult{ReturnCode: 1, Stderr: err.Error()}, err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 64*1024))
	if err != nil {
		return CommandResult{ReturnCode: 1, Stderr: err.Error()}, err
	}
	if res.StatusCode >= 400 {
		msg := "HTTP " + res.Status
		return CommandResult{ReturnCode: 1, Stderr: msg}, nil
	}
	text := strings.TrimSpace(htmlTagPattern.ReplaceAllString(string(body), " "))
	return CommandResult{ReturnCode: 0, Stdout: text}, nil
}

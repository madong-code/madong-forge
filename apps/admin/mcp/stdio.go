package mcp

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"madong/apps/commands/registry"
	"madong/config"
	coremcp "madong/core/mcp"
)

func init() {
	for _, cmd := range []laravel.Command{&ServeCommand{}, &ListCommand{}, &CallCommand{}} {
		registry.RegisterCLI(cmd)
	}
}

// ServeCommand exposes the MCP server over STDIO for local MCP clients.
type ServeCommand struct{}

func (ServeCommand) Name() string        { return "madong-mcp:serve" }
func (ServeCommand) Description() string { return "Run the madong MCP server over STDIO" }
func (ServeCommand) Flags(*flag.FlagSet) {}

func (ServeCommand) Run(ctx context.Context, _ *console.Console) error {
	cfg := config.Get().MCP
	if !cfg.Enabled() {
		return fmt.Errorf("MCP is disabled (MADONG_MCP_ENABLE=false)")
	}
	user, err := coremcp.AuthenticateStdio(ctx, cfg, coremcp.ConfiguredAPIKeyVerifier(cfg), JWTVerifier())
	if err != nil {
		return err
	}
	return coremcp.ServeStdio(ctx, cfg, user, coremcp.DefaultAuthorizer())
}

// ListCommand prints the registered MCP tool catalog as JSON.
type ListCommand struct{}

func (ListCommand) Name() string        { return "madong-mcp:list" }
func (ListCommand) Description() string { return "List registered MCP tools as JSON" }
func (ListCommand) Flags(*flag.FlagSet) {}

func (ListCommand) Run(_ context.Context, out *console.Console) error {
	raw, err := json.MarshalIndent(coremcp.Catalog(), "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(out.Stdout(), string(raw))
	return nil
}

// CallCommand calls one MCP tool in-process using the SDK client/server pair.
type CallCommand struct {
	Args string
}

func (CallCommand) Name() string { return "madong-mcp:call" }
func (CallCommand) Description() string {
	return "Call an MCP tool: madong-mcp:call <tool> [json-args]"
}
func (CallCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "tool", Description: "MCP tool name", Required: true},
		{Name: "args", Description: "JSON arguments for the tool (default {})"},
	}
}
func (c *CallCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.Args, "args", "{}", "JSON arguments for the tool")
}

func (c *CallCommand) Run(ctx context.Context, out *console.Console) error {
	if len(out.Args) == 0 {
		return fmt.Errorf("missing tool name")
	}
	name := out.Args[0]
	argsJSON := c.Args
	if len(out.Args) > 1 {
		argsJSON = out.Args[1]
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Errorf("invalid JSON arguments: %w", err)
	}

	cfg := config.Get().MCP
	user, err := coremcp.AuthenticateStdio(ctx, cfg, coremcp.ConfiguredAPIKeyVerifier(cfg), JWTVerifier())
	if err != nil {
		return err
	}
	ctx = coremcp.WithUser(ctx, user)

	serverToClient, clientToServer := sdkmcp.NewInMemoryTransports()
	server := coremcp.NewServer(ctx, cfg, coremcp.DefaultAuthorizer())
	serverSession, err := server.Connect(ctx, serverToClient, nil)
	if err != nil {
		return err
	}
	defer serverSession.Close()

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "madong-mcp-cli", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientToServer, nil)
	if err != nil {
		return err
	}
	defer clientSession.Close()

	result, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(out.Stdout(), string(raw))
	return nil
}

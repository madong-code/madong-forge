package tool

import (
	"context"
	"strings"
	"testing"

	coremcp "madong/core/mcp"
)

type localPingOut struct {
	Pong string `json:"pong"`
}

func TestCallLocalMCP(t *testing.T) {
	coremcp.Reset()
	t.Cleanup(coremcp.Reset)
	coremcp.Register[struct{}, localPingOut](coremcp.ToolSpec{
		Name: "demo_ping", Title: "Demo Ping", Description: "ping", Permission: "mcp:ping",
		Source: "plugin:madong_demo", ReadOnly: true,
	}, func(_ context.Context, _ *coremcp.CallToolRequest, _ struct{}) (*coremcp.CallToolResult, localPingOut, error) {
		return nil, localPingOut{Pong: "ok"}, nil
	})

	e := Executor{}
	res, err := e.callLocalMCP(context.Background(), "mcp:demo_ping", map[string]any{}, ToolContext{
		Permissions: []string{"mcp:ping"},
	}, nil)
	if err != nil || res.Status != "success" || !strings.Contains(res.Summary, "ok") {
		t.Fatalf("local MCP call = %+v, err = %v", res, err)
	}

	res, err = e.callLocalMCP(context.Background(), "mcp:demo_ping", map[string]any{}, ToolContext{}, nil)
	if err != nil || res.Error != "ai_tool_denied" {
		t.Fatalf("unauthorized local MCP call = %+v, err = %v", res, err)
	}
}

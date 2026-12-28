// Package mcp demonstrates registering an MCP tool from a Go plugin.
// No host code imports this package: plugin/madong_demo/register.go blank-imports
// it so its init() adds the tool to core/mcp at bootstrap time.
package mcp

import (
	"context"

	coremcp "madong/core/mcp"
	svcn "madong/plugin/madong_demo/internal/services/note"
)

type notesCountOut struct {
	Count int `json:"count"`
}

func init() {
	coremcp.Register[struct{}, notesCountOut](coremcp.ToolSpec{
		Name:        "demo_notes_count",
		Title:       "Demo Notes Count",
		Description: "查看示例插件 madong_demo 的 demo_notes 记录数（插件注册 MCP 工具示例）。",
		Permission:  "",
		Source:      "plugin:madong_demo",
		ReadOnly:    true,
	}, func(ctx context.Context, _ *coremcp.CallToolRequest, _ struct{}) (*coremcp.CallToolResult, notesCountOut, error) {
		count, err := svcn.Count(ctx)
		if err != nil {
			return nil, notesCountOut{}, err
		}
		return nil, notesCountOut{Count: count}, nil
	})
}

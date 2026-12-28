// Package mcp provides the protocol core and compile-time tool registry for
// madong's MCP server. Applications and plugins register tools from their own
// init() functions; the host builds an SDK server from the collected registry.
//
// core/ must not depend on madong/apps/* or any plugin package. Authentication
// and authorization are injected by the host so this package stays app-agnostic.
package mcp

import (
	"context"
	"sort"
	"sync"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ToolSpec describes a registered MCP tool. Permission uses the same values as
// PHP's McpTool attribute: "" for anonymous tools, "login" for authenticated
// users without a specific code, and "mcp:..." for RBAC permission codes.
type ToolSpec struct {
	Name         string
	Title        string
	Description  string
	Permission   string
	Source       string
	ReadOnly     bool
	OutputSchema any // optional JSON Schema override when inference produces an unrestricted property
}

// Descriptor is the public catalog entry for a registered tool.
type Descriptor struct {
	ToolSpec
}

// CallToolRequest / CallToolResult alias the SDK types so applications and
// plugins only need to import core/mcp when registering tools.
type CallToolRequest = sdkmcp.CallToolRequest
type CallToolResult = sdkmcp.CallToolResult

// ToolHandlerFor matches the official Go SDK's generic tool handler shape.
type ToolHandlerFor[In, Out any] func(context.Context, *CallToolRequest, In) (*CallToolResult, Out, error)

type registration struct {
	spec ToolSpec
	bind func(*sdkmcp.Server, Authorizer)
}

var (
	mu       sync.RWMutex
	registry = map[string]registration{}
)

// Register adds a tool to the global compile-time registry. Input and output
// JSON schemas are inferred from In and Out by the official Go SDK.
func Register[In, Out any](spec ToolSpec, handler ToolHandlerFor[In, Out]) {
	if spec.Name == "" {
		panic("core/mcp: empty tool name")
	}
	entry := registration{spec: spec}
	entry.bind = func(server *sdkmcp.Server, authorize Authorizer) {
		sdkTool := &sdkmcp.Tool{
			Name:        spec.Name,
			Title:       spec.Title,
			Description: spec.Description,
			Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: spec.ReadOnly},
		}
		if spec.OutputSchema != nil {
			sdkTool.OutputSchema = spec.OutputSchema
		}
		sdkmcp.AddTool(server, sdkTool, func(ctx context.Context, req *sdkmcp.CallToolRequest, in In) (*sdkmcp.CallToolResult, Out, error) {
			var zero Out
			if err := authorize(ctx, spec.Permission); err != nil {
				return nil, zero, err
			}
			return handler(ctx, req, in)
		})
	}

	mu.Lock()
	defer mu.Unlock()
	if _, exists := registry[spec.Name]; exists {
		panic("core/mcp: duplicate tool name " + spec.Name)
	}
	registry[spec.Name] = entry
}

// Catalog returns every registered tool sorted by name.
func Catalog() []Descriptor {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Descriptor, 0, len(registry))
	for _, entry := range registry {
		out = append(out, Descriptor{ToolSpec: entry.spec})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func snapshot() []registration {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]registration, 0, len(registry))
	for _, entry := range registry {
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].spec.Name < out[j].spec.Name })
	return out
}

// Reset clears the registry; intended for tests and isolated server instances.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	registry = map[string]registration{}
}

package mcp

import (
	"context"
	"encoding/json"
	"net/http"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"madong/config"
)

var schemaCache = sdkmcp.NewSchemaCache()

// statefulProtocolVersions keeps stateful Streamable HTTP sessions (GET/DELETE)
// compatible with modern 2026-07-28 clients by negotiating 2025-11-25.
var statefulProtocolVersions = []string{
	"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05",
}

// NewServer builds an SDK server from the current tool registry, filtered by
// the caller's authorization context (visibility == executability).
func NewServer(ctx context.Context, cfg config.MCPConfig, authorize Authorizer) *sdkmcp.Server {
	if authorize == nil {
		authorize = DefaultAuthorizer()
	}
	opts := &sdkmcp.ServerOptions{SchemaCache: schemaCache}
	if !cfg.IsStateless() {
		opts.SupportedProtocolVersions = statefulProtocolVersions
	}
	server := sdkmcp.NewServer(&sdkmcp.Implementation{
		Name:    cfg.ServerName,
		Version: cfg.ServerVersion,
	}, opts)

	for _, entry := range snapshot() {
		if enabled, ok := cfg.Tools[entry.spec.Name]; ok && !enabled {
			continue
		}
		if err := authorize(ctx, entry.spec.Permission); err != nil {
			continue
		}
		entry.bind(server, authorize)
	}
	return server
}

// Handler wraps the SDK Streamable HTTP handler with the enable switch and
// dual-channel authentication, storing the resolved user in the request context.
func Handler(cfg config.MCPConfig, authorize Authorizer, keys APIKeyVerifier, jwt JWTVerifier) http.Handler {
	if authorize == nil {
		authorize = DefaultAuthorizer()
	}
	sdkHandler := sdkmcp.NewStreamableHTTPHandler(func(r *http.Request) *sdkmcp.Server {
		return NewServer(r.Context(), cfg, authorize)
	}, &sdkmcp.StreamableHTTPOptions{Stateless: cfg.IsStateless()})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !cfg.Enabled() {
			http.NotFound(w, r)
			return
		}
		user, err := Authenticate(r, cfg, keys, jwt)
		if err != nil {
			writeJSONRPCError(w, http.StatusUnauthorized, err.Error())
			return
		}
		sdkHandler.ServeHTTP(w, r.WithContext(WithUser(r.Context(), user)))
	})
}

// ServeStdio runs an MCP server over stdin/stdout using the supplied identity.
func ServeStdio(ctx context.Context, cfg config.MCPConfig, user User, authorize Authorizer) error {
	if authorize == nil {
		authorize = DefaultAuthorizer()
	}
	server := NewServer(WithUser(ctx, user), cfg, authorize)
	return server.Run(WithUser(ctx, user), &sdkmcp.StdioTransport{})
}

func writeJSONRPCError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      nil,
		"error":   map[string]any{"code": -32000, "message": message},
	})
}

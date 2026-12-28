package mcp

import (
	"net/http"

	"madong/config"
	coremcp "madong/core/mcp"
)

// Handler returns the HTTP transport for /mcp, including enable switch and
// dual-channel authentication.
func Handler() http.Handler {
	cfg := config.Get().MCP
	return coremcp.Handler(cfg, coremcp.DefaultAuthorizer(),
		coremcp.ConfiguredAPIKeyVerifier(cfg), JWTVerifier())
}

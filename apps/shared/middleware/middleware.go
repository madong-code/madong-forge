package middleware

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	appconfig "madong/config"
	"strings"
	"time"
)

// Register wires the global middleware stack. The api group stays empty;
// auth and permission middleware are attached per route group in routes.
func Register(m *laravel.Middleware, cfg *config.Config) {
	m.Global = append(m.Global, Lang{}, RateLimiter{}, Playground{})
	// MCP clients authenticate with X-Mcp-Api-Key or Bearer JWT rather than
	// browser session cookies, so the endpoint is exempt from CSRF checks.
	m.Replace(middleware.ValidateCSRFToken{
		Except: []string{strings.Trim(appconfig.Get().MCP.Endpoint, "/")},
	})
	m.Replace(middleware.HandleCORS{
		Paths:            []string{"adminapi/*", "api/*", "upload/*", "install/*", "mcp", "mcp/*"},
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type", "Accept-Language", "X-Tenant-Id", "X-Requested-With", "X-Mcp-Api-Key", "X-Visitor-Id"},
		ExposedHeaders:   []string{"Authorization"},
		AllowCredentials: false,
		MaxAge:           time.Hour,
	})
}

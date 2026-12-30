// Package routes declares the AI plugin's compile-time HTTP routes for the
// admin (/adminapi/ai/*), public client (/api/ai/*) and WebSocket (/ws/ai)
// surfaces, mirroring PHP config/route.php + OpenApi controller attributes.
package routes

import (
	"net/http"

	coreplugin "madong/core/plugin"
	"madong/plugin/ai/internal/realtime"
)

// Register mounts all AI plugin routes and the raw WebSocket handler.
func Register() {
	coreplugin.RegisterAdminRoutes(Admin()...)
	coreplugin.RegisterPublicAPIRoutes(PublicAPI()...)
	coreplugin.RegisterRawHandlers(coreplugin.RawHandlerRegistration{
		Path: "/ws/ai", Handler: http.HandlerFunc(realtime.ServeWS),
	})
}

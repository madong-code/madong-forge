// Package server serves GET /ops/server: the {cpu,memory,disk,php} monitor
// payload the PHP ServerController assembles from ServerMonitor.
//
// Endpoints and permissions (no #[AllowAnonymous]):
//   - GET /ops/server -> monitor:server:read
package server

import (
	"go.laravel.com/web"
	svcops "madong/apps/admin/services/ops"
	"madong/core/foundation/envelope"
)

// Index answers GET /ops/server.
func Index(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", svcops.ServerMonitor(r.Context()))
}

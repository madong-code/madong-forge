// Package redis serves GET /ops/redis: the Redis monitor payload the PHP
// ServerMonitor::getRedisInfo builds.
//
// Endpoints and permissions (no #[AllowAnonymous]):
//   - GET /ops/redis -> monitor:redis:read
package redis

import (
	"go.laravel.com/web"
	svcops "madong/apps/admin/services/ops"
	"madong/core/foundation/envelope"
)

// Index answers GET /ops/redis.
func Index(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", svcops.RedisMonitor(r.Context()))
}

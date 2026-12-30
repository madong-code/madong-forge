// Package ratelimiter serves /ops/rate-limiter/*, mirroring the PHP
// RateLimiterController over sys_rate_limiter.
//
// Endpoints and permissions (no #[AllowAnonymous]):
//   - GET    /ops/rate-limiter                    -> gateway:limiter:list
//   - GET    /ops/rate-limiter/{id}               -> gateway:limiter:read
//   - POST   /ops/rate-limiter                    -> gateway:limiter:create
//   - PUT    /ops/rate-limiter/{id}               -> gateway:limiter:update
//   - PUT    /ops/rate-limiter/{id}/change-status -> gateway:limiter:status
//   - DELETE /ops/rate-limiter                    -> gateway:limiter:delete
//   - DELETE /ops/rate-limiter/{id}               -> gateway:limiter:delete
package ratelimiter

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/ops/opscommon"
	svcops "madong/apps/admin/services/ops"
	"madong/apps/shared"
	"madong/apps/shared/middleware"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

// Index answers GET /ops/rate-limiter.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcops.RateLimiterOptions)
}

// Show answers GET /ops/rate-limiter/{id}.
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcops.RateLimiterOptions)
}

// Store answers POST /ops/rate-limiter.
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcops.RateLimiterWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(data) == 0 {
		return envelope.FailMsg("插入失败")
	}

	uid, ok := shared.RequestUserID(r)
	id, err := svcops.RateLimiterStore(r.Context(), data, uid, ok)
	if err != nil {
		return envelope.Fail(err)
	}
	middleware.InvalidateGatewayRules()

	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /ops/rate-limiter/{id}.
func Update(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcops.RateLimiterWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	uid, ok := shared.RequestUserID(r)
	if err := svcops.RateLimiterUpdate(r.Context(), crud.PathID(r), data, uid, ok); err != nil {
		return envelope.Fail(err)
	}
	middleware.InvalidateGatewayRules()

	return envelope.SuccessMsg("ok", []any{})
}

// ChangeStatus answers PUT /ops/rate-limiter/{id}/change-status.
func ChangeStatus(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcops.RateLimiterWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	uid, ok := shared.RequestUserID(r)
	if err := svcops.RateLimiterChangeStatus(r.Context(), crud.PathID(r), data, uid, ok); err != nil {
		return envelope.Fail(err)
	}
	middleware.InvalidateGatewayRules()

	return envelope.SuccessMsg("ok", []any{})
}

// Destroy answers DELETE /ops/rate-limiter/{id}.
func Destroy(r *web.Request) *web.Response {
	res := opscommon.HardDestroy(r, svcops.RateLimiterOptions.Table)
	middleware.InvalidateGatewayRules()
	return res
}

// BatchDelete answers DELETE /ops/rate-limiter.
func BatchDelete(r *web.Request) *web.Response {
	res := opscommon.HardDestroy(r, svcops.RateLimiterOptions.Table)
	middleware.InvalidateGatewayRules()
	return res
}

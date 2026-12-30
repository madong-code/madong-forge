// Package raterestrictions serves /ops/rate-restrictions/*, mirroring the PHP
// RateRestrictionsController over sys_rate_restrictions (including the
// start_date/end_date <-> start_time/end_time conversion).
//
// Endpoints and permissions (no #[AllowAnonymous]):
//   - GET    /ops/rate-restrictions              -> gateway:blacklist:list
//   - GET    /ops/rate-restrictions/{id}         -> gateway:blacklist:read
//   - POST   /ops/rate-restrictions              -> gateway:blacklist:create
//   - PUT    /ops/rate-restrictions/{id}         -> gateway:blacklist:update
//   - PUT    /ops/rate-restrictions/{id}/status  -> gateway:blacklist:status
//   - DELETE /ops/rate-restrictions              -> gateway:blacklist:delete
//   - DELETE /ops/rate-restrictions/{id}         -> gateway:blacklist:delete
package raterestrictions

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

// Index answers GET /ops/rate-restrictions.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcops.RateRestrictionsOptions)
}

// Show answers GET /ops/rate-restrictions/{id}.
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcops.RateRestrictionsOptions)
}

// Store answers POST /ops/rate-restrictions.
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcops.RateRestrictionsWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(data) == 0 {
		return envelope.FailMsg("插入失败")
	}

	uid, ok := shared.RequestUserID(r)
	id, err := svcops.RateRestrictionsStore(r.Context(), data, uid, ok)
	if err != nil {
		return envelope.Fail(err)
	}
	middleware.InvalidateGatewayRules()

	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /ops/rate-restrictions/{id}.
func Update(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcops.RateRestrictionsWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	uid, ok := shared.RequestUserID(r)
	if err := svcops.RateRestrictionsUpdate(r.Context(), crud.PathID(r), data, uid, ok); err != nil {
		return envelope.Fail(err)
	}
	middleware.InvalidateGatewayRules()

	return envelope.SuccessMsg("ok", []any{})
}

// ChangeStatus answers PUT /ops/rate-restrictions/{id}/status.
func ChangeStatus(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcops.RateRestrictionsWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	uid, ok := shared.RequestUserID(r)
	if err := svcops.RateRestrictionsChangeStatus(r.Context(), crud.PathID(r), data, uid, ok); err != nil {
		return envelope.Fail(err)
	}
	middleware.InvalidateGatewayRules()

	return envelope.SuccessMsg("ok", []any{})
}

// Destroy answers DELETE /ops/rate-restrictions/{id}.
func Destroy(r *web.Request) *web.Response {
	res := opscommon.HardDestroy(r, svcops.RateRestrictionsOptions.Table)
	middleware.InvalidateGatewayRules()
	return res
}

// BatchDelete answers DELETE /ops/rate-restrictions.
func BatchDelete(r *web.Request) *web.Response {
	res := opscommon.HardDestroy(r, svcops.RateRestrictionsOptions.Table)
	middleware.InvalidateGatewayRules()
	return res
}

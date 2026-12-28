// Package loginlog serves /ops/login-log/*, mirroring the PHP
// LoginLogController over sys_login_log and its account relation.
//
// Endpoints and permissions (no #[AllowAnonymous]):
//   - GET    /ops/login-log      -> logs:login:list
//   - GET    /ops/login-log/{id} -> logs:login:read
//   - DELETE /ops/login-log      -> logs:login:delete
//   - DELETE /ops/login-log/{id} -> logs:login:delete
package loginlog

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/ops/opscommon"
	"madong/apps/admin/services/ops"
	svcops "madong/apps/admin/services/ops"
	"madong/core/crud"
	"madong/core/foundation/envelope"
)

// Index answers GET /ops/login-log, including the account relation.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcops.LoginLogOptions)
}

// Show answers GET /ops/login-log/{id}, flattening account onto the top
// level the way LoginLogController::show does.
func Show(r *web.Request) *web.Response {
	out, err := svcops.LoginLogShow(r.Context(), crud.PathID(r))
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", out)
}

// Destroy answers DELETE /ops/login-log/{id}.
func Destroy(r *web.Request) *web.Response {
	return opscommon.HardDestroy(r, ops.TableLoginLog)
}

// BatchDelete answers DELETE /ops/login-log.
func BatchDelete(r *web.Request) *web.Response {
	return opscommon.HardDestroy(r, ops.TableLoginLog)
}

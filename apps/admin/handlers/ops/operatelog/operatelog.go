// Package operatelog serves /ops/operate-log/* and DELETE /logs/operate/{id},
// mirroring the PHP OperateLogController over sys_operate_log.
//
// Endpoints and permissions (no #[AllowAnonymous]):
//   - GET    /ops/operate-log      -> logs:operate:list
//   - GET    /ops/operate-log/{id} -> logs:operate:read
//   - DELETE /ops/operate-log      -> logs:operate:delete
//   - DELETE /logs/operate/{id}    -> logs:operate:delete
package operatelog

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/ops/opscommon"
	"madong/apps/admin/services/ops"
	svcops "madong/apps/admin/services/ops"
	"madong/core/crud"
)

// Index answers GET /ops/operate-log.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcops.OperateLogOptions)
}

// Show answers GET /ops/operate-log/{id}.
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcops.OperateLogOptions)
}

// Destroy answers DELETE /logs/operate/{id}.
func Destroy(r *web.Request) *web.Response {
	return opscommon.HardDestroy(r, ops.TableOperateLog)
}

// BatchDelete answers DELETE /ops/operate-log.
func BatchDelete(r *web.Request) *web.Response {
	return opscommon.HardDestroy(r, ops.TableOperateLog)
}

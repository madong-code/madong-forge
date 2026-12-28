// Package crontablog serves /ops/crontab-log/*, mirroring the PHP
// CrontabLogController over sys_crontab_log.
//
// Endpoints and permissions (no #[AllowAnonymous]):
//   - GET    /ops/crontab-log       -> crontab:log:list
//   - GET    /ops/crontab-log/{id}  -> crontab:log:read
//   - DELETE /ops/crontab-log       -> crontab:log:delete
//   - DELETE /ops/crontab-log/{id}  -> crontab:log:delete
package crontablog

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/ops/opscommon"
	"madong/apps/admin/services/ops"
	svcops "madong/apps/admin/services/ops"
	"madong/core/crud"
)

// Index answers GET /ops/crontab-log.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcops.CrontabLogOptions)
}

// Show answers GET /ops/crontab-log/{id}.
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcops.CrontabLogOptions)
}

// Destroy answers DELETE /ops/crontab-log/{id}.
func Destroy(r *web.Request) *web.Response {
	return opscommon.HardDestroy(r, ops.TableCrontabLog)
}

// BatchDelete answers DELETE /ops/crontab-log.
func BatchDelete(r *web.Request) *web.Response {
	return opscommon.HardDestroy(r, ops.TableCrontabLog)
}

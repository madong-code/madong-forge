// Package crontab serves /ops/crontab/*, mirroring the PHP CrontabController
// and CrontabService (cycle_rule flattening, cron rule generation, task
// pause/resume/execute, and the task log cleanup on destroy).
//
// Endpoints and permissions (no #[AllowAnonymous]):
//   - GET    /ops/crontab               -> crontab:task:list
//   - GET    /ops/crontab/{id}          -> crontab:task:read
//   - POST   /ops/crontab               -> crontab:task:create
//   - PUT    /ops/crontab/{id}          -> crontab:task:update
//   - DELETE /ops/crontab               -> crontab:task:delete
//   - DELETE /ops/crontab/{id}          -> crontab:task:delete
//   - PUT    /ops/crontab/{id}/execute  -> crontab:task:execute
//   - PUT    /ops/crontab/{id}/pause    -> crontab:task:pause
//   - PUT    /ops/crontab/{id}/resume   -> crontab:task:resume
package crontab

import (
	"errors"
	"go.laravel.com/web"
	svcops "madong/apps/admin/services/ops"
	"madong/apps/shared"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

// Index answers GET /ops/crontab.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcops.CrontabOptions)
}

// Show answers GET /ops/crontab/{id}, flattening cycle_rule onto the top
// level and removing the cycle_rule key like CrontabController::show.
func Show(r *web.Request) *web.Response {
	out, err := svcops.CrontabShow(r.Context(), crud.PathID(r))
	if err != nil {
		if errors.Is(err, svcops.ErrRecordNotFound) {
			return envelope.FailMsg("数据未找到")
		}
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", out)
}

// Store answers POST /ops/crontab.
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, crud.WriteOptions{
		Table:   svcops.CrontabOptions.Table,
		Columns: svcops.CrontabOptions.Columns,
		Keep:    svcops.CycleFields,
	})
	if err != nil {
		return envelope.Fail(err)
	}

	uid, ok := shared.RequestUserID(r)
	id, err := svcops.CrontabStore(r.Context(), data, uid, ok)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /ops/crontab/{id}.
func Update(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, crud.WriteOptions{
		Table:   svcops.CrontabOptions.Table,
		Columns: svcops.CrontabOptions.Columns,
		Keep:    svcops.CycleFields,
	})
	if err != nil {
		return envelope.Fail(err)
	}

	uid, ok := shared.RequestUserID(r)
	if err := svcops.CrontabUpdate(r.Context(), crud.PathID(r), data, uid, ok); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// Destroy answers DELETE /ops/crontab/{id} and DELETE /ops/crontab.
func Destroy(r *web.Request) *web.Response {
	return deleteCrontabs(r)
}

// BatchDelete answers DELETE /ops/crontab.
func BatchDelete(r *web.Request) *web.Response {
	return deleteCrontabs(r)
}

func deleteCrontabs(r *web.Request) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(ids) == 0 {
		return envelope.FailMsg("参数错误")
	}

	deleted, err := svcops.CrontabDelete(r.Context(), ids)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", deleted)
}

// Pause answers PUT /ops/crontab/{id}/pause.
func Pause(r *web.Request) *web.Response {
	return setEnabled(r, 0)
}

// Resume answers PUT /ops/crontab/{id}/resume.
func Resume(r *web.Request) *web.Response {
	return setEnabled(r, 1)
}

func setEnabled(r *web.Request, enabled int64) *web.Response {
	id := crud.PathID(r)
	if id == 0 {
		return envelope.FailMsg("参数错误")
	}

	if err := svcops.CrontabSetEnabled(r.Context(), id, enabled); err != nil {
		if errors.Is(err, svcops.ErrRecordNotFound) {
			return envelope.FailMsg("数据未找到")
		}
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("执行完成", []any{})
}

// Execute answers PUT /ops/crontab/{id}/execute: records one run in
// sys_crontab_log and bumps the task's execution counters.
func Execute(r *web.Request) *web.Response {
	data, err := svcops.CrontabExecute(r.Context(), crud.PathID(r))
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("执行完成", data)
}

// Package dept serves /system/dept/*: the org-department CRUD surface with
// the leader pivot sync and the slim selector tree. Business logic lives in
// services/system and data access in services/system.
package dept

import (
	"errors"
	"go.laravel.com/web"
	svcsystem "madong/apps/admin/services/system"
	"madong/apps/shared"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

// Index answers GET /system/dept with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcsystem.DeptOptions)
}

// Show answers GET /system/dept/{id}.
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcsystem.DeptOptions)
}

// Store answers POST /system/dept, syncing leaders when present.
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.DeptWriteOptionsKeep)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(data) == 0 {
		return envelope.FailMsg("插入失败")
	}
	uid, _ := shared.RequestUserID(r)
	id, err := svcsystem.DeptInsert(r.Context(), data, uid)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /system/dept/{id} and unconditionally resyncs leaders.
func Update(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.DeptWriteOptionsKeep)
	if err != nil {
		return envelope.Fail(err)
	}
	if err := svcsystem.DeptUpdate(r.Context(), crud.PathID(r), data); err != nil {
		if errors.Is(err, svcsystem.ErrRecordNotFound) {
			return envelope.FailMsg("数据未找到")
		}
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", []any{})
}

// Destroy and BatchDelete answer DELETE /system/dept/{id} and DELETE
// /system/dept.
func Destroy(r *web.Request) *web.Response {
	return crud.Destroy(r, svcsystem.DeptWriteOptions)
}

func BatchDelete(r *web.Request) *web.Response {
	return crud.Destroy(r, svcsystem.DeptWriteOptions)
}

// Tree answers GET /system/dept/tree.
func Tree(r *web.Request) *web.Response {
	tree, err := svcsystem.DeptTree(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", tree)
}

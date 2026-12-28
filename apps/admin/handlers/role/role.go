// Package role serves /system/role/*: the role CRUD surface with the
// role-menu permission sync, data-scope assignment, and the scope-dept
// tree. The handlers mirror the PHP RoleController + RoleService pair.
// Business logic lives in services/system and data access in services/system.
package role

import (
	"errors"
	"go.laravel.com/web"
	svcsystem "madong/apps/admin/services/system"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

// Index answers GET /system/role with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcsystem.RoleOptions)
}

// Show answers GET /system/role/{id} with the scopes relation attached
// (the PHP get($id, ['*'], ['scopes']) shape).
func Show(r *web.Request) *web.Response {
	detail, err := svcsystem.RoleShow(r.Context(), crud.PathID(r))
	if err != nil {
		if errors.Is(err, svcsystem.ErrRecordNotFound) {
			return envelope.FailMsg("数据未找到")
		}

		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", detail)
}

// Store answers POST /system/role.
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.RoleWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	id, err := svcsystem.RoleStore(r.Context(), data)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /system/role/{id}; a missing role silently succeeds,
// exactly like the PHP RoleService::update early return.
func Update(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.RoleUpdateWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcsystem.RoleUpdate(r.Context(), crud.PathID(r), data); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// Destroy and BatchDelete answer DELETE /system/role/{id} and DELETE
// /system/role; both walk the RoleService::destroy loop.
func Destroy(r *web.Request) *web.Response {
	return batchDeleteRoles(r)
}

func BatchDelete(r *web.Request) *web.Response {
	return batchDeleteRoles(r)
}

func batchDeleteRoles(r *web.Request) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}

	deleted, err := svcsystem.RoleBatchDelete(r.Context(), ids)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", deleted)
}

// DataScope answers PUT /system/role/{id}/data-scope: save the role row,
// then sync sys_role_scope_dept unless data_scope moved off the custom
// value (2), which clears the scope list.
func DataScope(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.RoleDataScopeWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcsystem.RoleDataScope(r.Context(), crud.PathID(r), data); err != nil {
		if errors.Is(err, svcsystem.ErrRecordNotFound) {
			return envelope.FailMsg("数据未找到")
		}

		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// ChangeStatus answers PUT /system/role/{id}/change-status via the shared
// Crud action (body primary key + fill + save).
func ChangeStatus(r *web.Request) *web.Response {
	return crud.ChangeStatus(r, crud.WriteOptions{
		Table:   svcsystem.RoleOptions.Table,
		Columns: svcsystem.RoleOptions.Columns,
	})
}

// ScopeDept answers GET /system/role/scope/dept: the whole dept tree in the
// slim {name,value,id,pid} shape, ordered by created_at.
func ScopeDept(r *web.Request) *web.Response {
	tree, err := svcsystem.RoleScopeDept(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", tree)
}

// Package menu serves /system/menu/*: the menu CRUD surface with the
// recursive child deletion, permission-cache sync on update, batch menu
// creation, and the app selector list. It mirrors the PHP MenuController +
// MenuService pair. Business logic lives in services/system and data
// access in services/system.
package menu

import (
	"errors"
	"go.laravel.com/web"
	svcsystem "madong/apps/admin/services/system"
	"madong/apps/shared"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

// Index answers GET /system/menu with the four list formats, always ordered
// by sort like MenuDao::selectList.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcsystem.MenuOptions)
}

// Show answers GET /system/menu/{id} (the PHP Crud::show over
// BaseService::get, which hides trashed rows).
func Show(r *web.Request) *web.Response {
	row, err := svcsystem.MenuShow(r.Context(), crud.PathID(r))
	if err != nil {
		if errors.Is(err, svcsystem.ErrRecordNotFound) {
			return envelope.FailMsg("数据未找到")
		}

		return envelope.Fail(err)
	}

	// pass the pointer so the MarshalJSON casts actually apply.
	return envelope.SuccessMsg("ok", row)
}

// Store answers POST /system/menu: sys_menu carries snowflake primary keys
// minted here, with created_by stamped from the JWT claims like the PHP
// BaseModel creating hook.
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.MenuWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	if len(data) == 0 {
		return envelope.FailMsg("插入失败")
	}

	uid, _ := shared.RequestUserID(r)
	id, err := svcsystem.MenuStore(r.Context(), data, uid)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /system/menu/{id}: findOrFail, fill, save, then clear
// the user-info caches of every admin whose roles hold this menu (the PHP
// MenuService::update + syncPermissionCacheAfterUpdate pair).
func Update(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.MenuWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	uid, _ := shared.RequestUserID(r)
	row, err := svcsystem.MenuUpdate(r.Context(), crud.PathID(r), data, uid)
	if err != nil {
		return envelope.Fail(err)
	}

	// the PHP controller answers Json::success('更新成功', model->toArray()).
	return envelope.SuccessMsg("更新成功", row)
}

// Destroy answers DELETE /system/menu: every id soft-deletes with its whole
// subtree, the role-menu pivots drop, and the unique id list rides back as
// data (the PHP MenuController::destroy + MenuService::batchDelete pair).
func Destroy(r *web.Request) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if len(ids) == 0 {
		return envelope.FailMsg("参数错误")
	}

	deleted, err := svcsystem.MenuDestroy(r.Context(), ids)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", deleted)
}

// Delete answers DELETE /system/menu/{id}: the single-menu template delete
// carries no permission code and reports no data (Json::success('删除成功')).
func Delete(r *web.Request) *web.Response {
	if _, err := svcsystem.MenuDestroy(r.Context(), []int64{crud.PathID(r)}); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("删除成功", []any{})
}

// BatchStore answers POST /system/menu/batch-store: every menus entry goes
// through the column filter and inserts with a fresh snowflake id, created_by
// stamped like the BaseModel creating hook.
func BatchStore(r *web.Request) *web.Response {
	var payload struct {
		Menus []map[string]any `json:"menus"`
	}
	if err := r.BindInto(&payload); err != nil {
		return envelope.Fail(err)
	}

	uid, _ := shared.RequestUserID(r)
	if err := svcsystem.MenuBatchStore(r.Context(), payload.Menus, uid); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// AppList answers GET /system/menu/app/list: the fixed admin app plus one
// entry per plugin row (the PHP formatAppSelect; sys_plugin carries title,
// not name/real_name). Errors collapse to the PHP failure copy.
func AppList(r *web.Request) *web.Response {
	apps, err := svcsystem.MenuAppList(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", apps)
}

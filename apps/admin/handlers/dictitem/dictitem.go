// Package dictitem serves /system/dict-item/*: the plain dictionary-item
// CRUD surface. Business logic lives in services/system.
package dictitem

import (
	"go.laravel.com/web"
	svcsystem "madong/apps/admin/services/system"
	"madong/apps/shared"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

var writeOptions = crud.WriteOptions{
	Table:      svcsystem.DictItemOptions.Table,
	Columns:    svcsystem.DictItemOptions.Columns,
	SoftDelete: true,
}

// Index answers GET /system/dict-item with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcsystem.DictItemOptions)
}

// Show answers GET /system/dict-item/{id}.
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcsystem.DictItemOptions)
}

// Store answers POST /system/dict-item.
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, writeOptions)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(data) == 0 {
		return envelope.FailMsg("插入失败")
	}
	uid, _ := shared.RequestUserID(r)
	id, err := svcsystem.DictItemInsert(r.Context(), data, uid)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /system/dict-item/{id}.
func Update(r *web.Request) *web.Response {
	return crud.Update(r, writeOptions)
}

// Destroy answers both DELETE /system/dict-item/{id} and batch DELETE.
func Destroy(r *web.Request) *web.Response {
	return crud.Destroy(r, writeOptions)
}

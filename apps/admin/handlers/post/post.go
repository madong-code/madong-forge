// Package post serves /system/post/*: the org-post CRUD surface with the
// belongsTo dept relation attached on index/show. Business logic lives in
// services/system and data access in services/system.
package post

import (
	"errors"
	"go.laravel.com/web"
	svcsystem "madong/apps/admin/services/system"
	"madong/apps/shared"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

// Index answers GET /system/post with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcsystem.PostOptions)
}

// Show answers GET /system/post/{id} with the dept relation attached.
func Show(r *web.Request) *web.Response {
	row, err := svcsystem.PostShow(r.Context(), crud.PathID(r))
	if err != nil {
		if errors.Is(err, svcsystem.ErrRecordNotFound) {
			return envelope.FailMsg("数据未找到")
		}
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", row)
}

// Store answers POST /system/post with a snowflake primary key.
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.PostWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(data) == 0 {
		return envelope.FailMsg("插入失败")
	}
	uid, _ := shared.RequestUserID(r)
	id, err := svcsystem.PostInsert(r.Context(), data, uid)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /system/post/{id}.
func Update(r *web.Request) *web.Response {
	return crud.Update(r, svcsystem.PostWriteOptions)
}

// Destroy and BatchDelete answer DELETE /system/post/{id} and DELETE
// /system/post.
func Destroy(r *web.Request) *web.Response {
	return crud.Destroy(r, svcsystem.PostWriteOptions)
}

func BatchDelete(r *web.Request) *web.Response {
	return crud.Destroy(r, svcsystem.PostWriteOptions)
}

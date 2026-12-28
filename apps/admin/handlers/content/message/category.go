// Package message implements /content/message/* (PHP message controllers).
//
// Permission-code mapping for route registration (all routes require JWT):
//
//	GET    /content/message/category                    message:category:list
//	POST   /content/message/category                    message:category:create
//	DELETE /content/message/category                    message:category:delete
//	GET    /content/message/category/all                message:category:list
//	GET    /content/message/category/{id}               message:category:read
//	PUT    /content/message/category/{id}               message:category:update
//	DELETE /content/message/category/{id}               message:category:delete
//	GET    /content/message/category/{id}/definitions   token only (AllowAnonymous requirePermission:false)
//	GET    /content/message/category/{id}/modules       token only (AllowAnonymous requirePermission:false)
//	GET    /content/message/manage                      message:manage:list
//	POST   /content/message/manage                      message:manage:create
//	DELETE /content/message/manage                      message:manage:delete
//	GET    /content/message/manage/{id}                 message:manage:read
//	PUT    /content/message/manage/{id}                 message:manage:update
//	DELETE /content/message/manage/{id}                 message:manage:delete
//	GET    /content/message/manage/{id}/templates       message:manage:read
//	POST   /content/message/manage/{id}/templates       message:manage:update
//	GET    /content/message/notify                      token only
//	DELETE /content/message/notify/batch-delete         token only
//	PUT    /content/message/notify/batch-read           token only
//	PUT    /content/message/notify/read-all             token only
//	GET    /content/message/notify/unread-count         token only
//	GET    /content/message/notify/{id}                 token only
//	DELETE /content/message/notify/{id}                 token only
//	PUT    /content/message/notify/{id}/read            token only
//	GET    /content/message/subscribe                   message:subscribe:list
//	POST   /content/message/subscribe/batch-set         message:subscribe:batch-set
//	POST   /content/message/subscribe/init              message:subscribe:init
//	GET    /content/message/template                    message:template:list
//	POST   /content/message/template                    message:template:create
//	DELETE /content/message/template                    message:template:delete
//	POST   /content/message/template/preview            message:template:read
//	GET    /content/message/template/registered         message:template:list
//	GET    /content/message/template/{id}               message:template:read
//	PUT    /content/message/template/{id}               message:template:update
//	DELETE /content/message/template/{id}               message:template:delete
//	PUT    /content/message/template/{id}/enabled       message:template:update
//	POST   /content/message/template/{id}/restore       message:template:update
package message

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svcmsg "madong/apps/admin/services/content/message"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

// Index answers GET /content/message/category.
func CategoryIndex(r *web.Request) *web.Response {
	return crud.Index(r, svcmsg.CategoryOptions)
}

// Show answers GET /content/message/category/{id}.
func CategoryShow(r *web.Request) *web.Response {
	return crud.Show(r, svcmsg.CategoryOptions)
}

// Store answers POST /content/message/category: computes level/path from the
// parent and marks the row as user-created (is_system=0, source=user).
func CategoryStore(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, crud.WriteOptions{
		Table: svcmsg.CategoryOptions.Table, Columns: svcmsg.CategoryOptions.Columns,
	})
	if err != nil {
		return envelope.Fail(err)
	}
	key := crud.ToString(data["key"])
	name := crud.ToString(data["name"])
	if key == "" {
		return envelope.FailMsg("分类标识必须填写")
	}
	if name == "" {
		return envelope.FailMsg("分类名称必须填写")
	}
	pid, _ := crud.ToID(data["pid"])
	id, err := svcmsg.CategoryStore(r.Context(), data, key, name, pid)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /content/message/category/{id}: preserves the key of
// system categories and bumps updated_at.
func CategoryUpdate(r *web.Request) *web.Response {
	id := content.PathID(r)
	if id == 0 {
		return envelope.FailMsg("参数异常缺少参数:id")
	}
	data, err := crud.InputFilter(r, crud.WriteOptions{
		Table: svcmsg.CategoryOptions.Table, Columns: svcmsg.CategoryOptions.Columns,
	})
	if err != nil {
		return envelope.Fail(err)
	}
	if err := svcmsg.CategoryUpdate(r.Context(), id, data); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", []any{})
}

// Destroy and BatchDelete answer DELETE /content/message/category/{id} and
// DELETE /content/message/category.
func CategoryDestroy(r *web.Request) *web.Response     { return categoryDelete(r) }
func CategoryBatchDelete(r *web.Request) *web.Response { return categoryDelete(r) }

func categoryDelete(r *web.Request) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}
	if err := svcmsg.CategoryDelete(r.Context(), ids); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", []any{})
}

// CategoryAll answers GET /content/message/category/all with root categories
// and their enabled definitions attached.
func CategoryAll(r *web.Request) *web.Response {
	items, err := svcmsg.CategoryAll(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.Success(items)
}

// CategoryDefinitions and CategoryModules answer the two compatibility paths.
func CategoryDefinitions(r *web.Request) *web.Response {
	return envelope.Success(svcmsg.DefinitionsByCategory(r.Context(), content.PathID(r)))
}

func CategoryModules(r *web.Request) *web.Response {
	return CategoryDefinitions(r)
}

// Package notepad implements /content/notepad/* (PHP document + folder controllers).
//
// Permission-code mapping for route registration (all routes require JWT,
// AllowAnonymous requireToken:true, requirePermission:false -> no permission code):
//
//	GET    /content/notepad/document          token only
//	POST   /content/notepad/document          token only
//	GET    /content/notepad/document/{id}     token only
//	PUT    /content/notepad/document/{id}     token only
//	DELETE /content/notepad/document/{id}     token only
//	PUT    /content/notepad/document/{id}/move token only
//	GET    /content/notepad/folder            token only
//	POST   /content/notepad/folder            token only
//	GET    /content/notepad/folder/tree       token only
//	PUT    /content/notepad/folder/{id}       token only
//	DELETE /content/notepad/folder/{id}       token only
package notepad

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svcnotepad "madong/apps/admin/services/content/notepad"
	"madong/core/foundation/envelope"
)

// DocumentIndex answers GET /content/notepad/document: owned documents,
// optionally filtered by folder_id (or "recent") and title/content keyword.
func DocumentIndex(r *web.Request) *web.Response {
	uid := content.UserID(r)
	if uid == 0 {
		return content.OKMsg("获取成功", []any{})
	}
	rows, err := svcnotepad.DocumentIndex(r.Context(), uid,
		content.ParamString(r, "folder_id"), content.ParamString(r, "keyword"))
	if err != nil {
		return envelope.Fail(err)
	}
	return content.OKMsg("获取成功", rows)
}

// DocumentShow answers GET /content/notepad/document/{id}.
func DocumentShow(r *web.Request) *web.Response {
	doc, err := svcnotepad.DocumentShow(r.Context(), content.UserID(r), content.PathID(r))
	if err != nil {
		return envelope.FailMsg("文档不存在")
	}
	return content.OKMsg("获取成功", doc)
}

// DocumentStore answers POST /content/notepad/document and increments the
// owning folder's doc_count.
func DocumentStore(r *web.Request) *web.Response {
	uid := content.UserID(r)
	body := content.Body(r)
	if uid == 0 {
		return envelope.FailMsg("用户未登录，无法创建文档")
	}
	folderID, ok := svcnotepad.BodyInt(body, "folder_id")
	if !ok {
		return envelope.FailMsg("请选择文件夹")
	}
	doc, err := svcnotepad.DocumentStore(r.Context(), uid, folderID, body)
	if err != nil {
		return envelope.Fail(err)
	}
	return content.OKMsg("创建成功", doc)
}

// DocumentUpdate answers PUT /content/notepad/document/{id}, keeping folder
// doc_count in sync when the folder changes.
func DocumentUpdate(r *web.Request) *web.Response {
	uid := content.UserID(r)
	updated, err := svcnotepad.DocumentUpdate(r.Context(), uid, content.PathID(r), content.Body(r))
	if err != nil {
		return envelope.FailMsg("文档不存在")
	}
	return content.OKMsg("更新成功", updated)
}

// DocumentMove answers PUT /content/notepad/document/{id}/move.
func DocumentMove(r *web.Request) *web.Response {
	uid := content.UserID(r)
	newFolder, ok := svcnotepad.BodyInt(content.Body(r), "folder_id")
	if !ok {
		return envelope.FailMsg("请选择目标文件夹")
	}
	if err := svcnotepad.DocumentMove(r.Context(), uid, content.PathID(r), newFolder); err != nil {
		return envelope.FailMsg("文档不存在")
	}
	return content.OKMsg("移动成功", nil)
}

// DocumentDelete answers DELETE /content/notepad/document/{id}.
func DocumentDelete(r *web.Request) *web.Response {
	uid := content.UserID(r)
	if err := svcnotepad.DocumentDelete(r.Context(), uid, content.PathID(r)); err != nil {
		return envelope.FailMsg("文档不存在")
	}
	return content.OKMsg("删除成功", nil)
}

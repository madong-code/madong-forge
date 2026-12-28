package notepad

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svcnotepad "madong/apps/admin/services/content/notepad"
	"madong/core/foundation/envelope"
	"strings"
)

// FolderTree answers GET /content/notepad/folder/tree: nested folder tree
// rooted at pid=0, sorted by sort.
func FolderTree(r *web.Request) *web.Response {
	uid := content.UserID(r)
	if uid == 0 {
		return content.OKMsg("获取成功", []any{})
	}
	tree, err := svcnotepad.FolderTree(r.Context(), uid)
	if err != nil {
		return envelope.Fail(err)
	}
	return content.OKMsg("获取成功", tree)
}

// FolderIndex answers GET /content/notepad/folder (flat list).
func FolderIndex(r *web.Request) *web.Response {
	uid := content.UserID(r)
	if uid == 0 {
		return content.OKMsg("获取成功", []any{})
	}
	rows, err := svcnotepad.FolderIndex(r.Context(), uid)
	if err != nil {
		return envelope.Fail(err)
	}
	return content.OKMsg("获取成功", rows)
}

// FolderStore answers POST /content/notepad/folder.
func FolderStore(r *web.Request) *web.Response {
	uid := content.UserID(r)
	body := content.Body(r)
	if uid == 0 {
		return envelope.FailMsg("用户未登录，无法创建文件夹")
	}
	name := strings.TrimSpace(svcnotepad.ContentParamString(body, "name"))
	if name == "" {
		return envelope.FailMsg("文件夹名称不能为空")
	}
	folder, err := svcnotepad.FolderStore(r.Context(), uid, body)
	if err != nil {
		return envelope.Fail(err)
	}
	return content.OKMsg("创建成功", folder)
}

// FolderUpdate answers PUT /content/notepad/folder/{id}.
func FolderUpdate(r *web.Request) *web.Response {
	uid := content.UserID(r)
	if err := svcnotepad.FolderUpdate(r.Context(), uid, content.PathID(r), content.Body(r)); err != nil {
		return envelope.FailMsg("文件夹不存在")
	}
	return content.OKMsg("更新成功", nil)
}

// FolderDelete answers DELETE /content/notepad/folder/{id}: cascades to all
// descendant folders and their documents.
func FolderDelete(r *web.Request) *web.Response {
	uid := content.UserID(r)
	if err := svcnotepad.FolderDelete(r.Context(), uid, content.PathID(r)); err != nil {
		return envelope.FailMsg("文件夹不存在")
	}
	return content.OKMsg("删除成功", nil)
}

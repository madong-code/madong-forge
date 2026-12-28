package message

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svccontent "madong/apps/admin/services/content"
	svcmsg "madong/apps/admin/services/content/message"
	"madong/core/foundation/envelope"
)

// NotifyIndex answers GET /content/message/notify with the current user's
// messages, enriched with category/definition names and sender info.
func NotifyIndex(r *web.Request) *web.Response {
	page, limit := content.PageLimit(r, 15)
	data, err := svcmsg.NotifyIndex(r.Context(), svccontent.NotifyFilter{
		UserID:       content.UserID(r),
		CategoryID:   content.ParamInt(r, "category_id", 0),
		DefinitionID: content.ParamInt(r, "definition_id", 0),
		ModuleID:     content.ParamInt(r, "module_id", 0),
		Status:       content.ParamString(r, "status"),
		Keyword:      content.ParamString(r, "keyword"),
		Order:        content.ParamString(r, "order"),
		Page:         page,
		Limit:        limit,
	})
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.Success(data)
}

// NotifyShow answers GET /content/message/notify/{id}.
func NotifyShow(r *web.Request) *web.Response {
	item, err := svcmsg.NotifyShow(r.Context(), content.PathID(r), content.UserID(r))
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.Success(item)
}

// NotifyMarkRead answers PUT /content/message/notify/{id}/read.
func NotifyMarkRead(r *web.Request) *web.Response {
	if err := svcmsg.NotifyMarkRead(r.Context(), content.PathID(r), content.UserID(r)); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", nil)
}

// NotifyBatchRead answers PUT /content/message/notify/batch-read.
func NotifyBatchRead(r *web.Request) *web.Response {
	ids := content.BodyIDs(r, "ids", "data")
	if err := svcmsg.NotifyBatchRead(r.Context(), content.UserID(r), ids); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", nil)
}

// NotifyReadAll answers PUT /content/message/notify/read-all.
func NotifyReadAll(r *web.Request) *web.Response {
	if err := svcmsg.NotifyReadAll(r.Context(), content.UserID(r)); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", nil)
}

// NotifyDestroy answers DELETE /content/message/notify/{id}.
func NotifyDestroy(r *web.Request) *web.Response {
	if err := svcmsg.NotifyDestroy(r.Context(), content.PathID(r), content.UserID(r)); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", nil)
}

// NotifyBatchDelete answers DELETE /content/message/notify/batch-delete.
func NotifyBatchDelete(r *web.Request) *web.Response {
	ids := content.BodyIDs(r, "ids", "data")
	if err := svcmsg.NotifyBatchDelete(r.Context(), content.UserID(r), ids); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", nil)
}

// NotifyUnreadCount answers GET /content/message/notify/unread-count: total
// unread plus a per-category breakdown.
func NotifyUnreadCount(r *web.Request) *web.Response {
	data, err := svcmsg.NotifyUnreadCount(r.Context(), content.UserID(r))
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.Success(data)
}

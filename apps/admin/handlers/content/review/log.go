package review

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svcreview "madong/apps/admin/services/content/review"
	"madong/core/crud"
	"madong/core/foundation/envelope"
)

// LogIndex answers GET /content/review/log with the review title/content
// snapshot attached to each log entry.
func LogIndex(r *web.Request) *web.Response {
	page, limit := content.PageLimit(r, 20)
	items, total, err := svcreview.LogIndex(r.Context(),
		content.ParamInt(r, "review_id", 0),
		content.ParamInt(r, "operator_id", 0),
		content.ParamString(r, "action"),
		page, limit)
	if err != nil {
		return envelope.Fail(err)
	}
	return content.Items(items, total)
}

// LogDestroy answers DELETE /content/review/log (soft-delete ids from body).
func LogDestroy(r *web.Request) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}
	deleted, err := svcreview.LogDestroy(r.Context(), ids)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", deleted)
}

// LogClean answers POST /content/review/log/clean: removes logs older than
// days (default 90), returning the deleted count.
func LogClean(r *web.Request) *web.Response {
	count, err := svcreview.LogClean(r.Context(), content.ParamInt(r, "days", 90))
	if err != nil {
		return envelope.Fail(err)
	}
	return content.OKMsg("common.operation.success", map[string]any{"count": count})
}

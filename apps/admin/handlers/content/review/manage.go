package review

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svcreview "madong/apps/admin/services/content/review"
	"madong/core/foundation/envelope"
	"strconv"
	"strings"
)

// Index answers GET /content/review/manage (running sys_review rows only).
func ManageIndex(r *web.Request) *web.Response {
	page, limit := content.PageLimit(r, 20)
	items, total, err := svcreview.ManageIndex(r.Context(), parseReviewFilter(r, false), page, limit)
	if err != nil {
		return envelope.Fail(err)
	}
	return content.Items(items, total)
}

// Archive answers GET /content/review/manage/archive (finished archive rows).
func ManageArchive(r *web.Request) *web.Response {
	page, limit := content.PageLimit(r, 20)
	items, total, err := svcreview.ManageArchive(r.Context(), parseReviewFilter(r, false), page, limit)
	if err != nil {
		return envelope.Fail(err)
	}
	return content.Items(items, total)
}

// Detail answers GET /content/review/manage/{id}: running row first, archive
// fallback for terminated reviews.
func ManageDetail(r *web.Request) *web.Response {
	detail, err := svcreview.ManageDetail(r.Context(), content.PathID(r))
	if err != nil {
		return envelope.FailMsg("审核记录不存在")
	}
	return envelope.SuccessMsg("ok", detail)
}

// ArchiveDetail answers GET /content/review/manage/archive/{id}.
func ManageArchiveDetail(r *web.Request) *web.Response {
	detail, err := svcreview.ManageArchiveDetail(r.Context(), content.PathID(r))
	if err != nil {
		return envelope.FailMsg("归档记录不存在")
	}
	return envelope.SuccessMsg("ok", detail)
}

// ManageApprove answers POST /content/review/manage/{id}/approve.
func ManageApprove(r *web.Request) *web.Response {
	ok, err := svcreview.ApproveReview(r.Context(), content.PathID(r), content.UserID(r),
		content.ParamString(r, "reason"), content.ParamBool(r, "force"))
	if err != nil {
		return envelope.Fail(err)
	}
	if !ok {
		return envelope.FailMsg("审核失败")
	}
	return content.OKMsg("审核通过", nil)
}

// ManageReject answers POST /content/review/manage/{id}/reject.
func ManageReject(r *web.Request) *web.Response {
	reason := content.ParamString(r, "reason")
	if strings.TrimSpace(reason) == "" {
		return envelope.FailMsg("拒绝/取消原因不能为空")
	}
	ok, err := svcreview.RejectReview(r.Context(), content.PathID(r), content.UserID(r), reason, content.ParamBool(r, "force"))
	if err != nil {
		return envelope.Fail(err)
	}
	if !ok {
		return envelope.FailMsg("操作失败")
	}
	return content.OKMsg("已拒绝", nil)
}

// ManageCancel answers POST /content/review/manage/{id}/cancel.
func ManageCancel(r *web.Request) *web.Response {
	ok, err := svcreview.CancelReview(r.Context(), content.PathID(r), content.UserID(r), content.ParamString(r, "reason"))
	if err != nil {
		return envelope.Fail(err)
	}
	if !ok {
		return envelope.FailMsg("操作失败")
	}
	return content.OKMsg("已取消", nil)
}

// ManageBatchApprove answers POST /content/review/manage/batch-approve.
func ManageBatchApprove(r *web.Request) *web.Response {
	ids := content.BodyIDs(r, "ids", "data")
	if len(ids) == 0 {
		return envelope.FailMsg("请选择审核记录")
	}
	count, firstErr := svcreview.BatchApproveReview(r.Context(), ids, content.UserID(r), content.ParamBool(r, "force"))
	if count == 0 && firstErr != nil {
		return envelope.Fail(firstErr)
	}
	return content.OKMsg("已通过 "+strconv.Itoa(count)+" 条", map[string]any{"count": count})
}

// ManageBatchReject answers POST /content/review/manage/batch-reject.
func ManageBatchReject(r *web.Request) *web.Response {
	ids := content.BodyIDs(r, "ids", "data")
	if len(ids) == 0 {
		return envelope.FailMsg("请选择审核记录")
	}
	reason := content.ParamString(r, "reason")
	if strings.TrimSpace(reason) == "" {
		return envelope.FailMsg("拒绝/取消原因不能为空")
	}
	count, firstErr := svcreview.BatchRejectReview(r.Context(), ids, content.UserID(r), reason, content.ParamBool(r, "force"))
	if count == 0 && firstErr != nil {
		return envelope.Fail(firstErr)
	}
	return content.OKMsg("已拒绝 "+strconv.Itoa(count)+" 条", map[string]any{"count": count})
}

// ManageTypes answers GET /content/review/manage/types.
func ManageTypes(r *web.Request) *web.Response {
	return content.Success(svcreview.ReviewTypes(r.Context()))
}

// ManageStatistics answers GET /content/review/manage/statistics.
func ManageStatistics(r *web.Request) *web.Response {
	stats, err := svcreview.ManageStatistics(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}
	return content.OK(stats)
}

// ManageFlowProgress answers GET /content/review/manage/{id}/flow-progress.
// The default NullApprovalFlowGateway exposes no external progress steps.
func ManageFlowProgress(r *web.Request) *web.Response {
	return content.OK(svcreview.ManageFlowProgress(r.Context(), content.PathID(r)))
}

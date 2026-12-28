package review

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"madong/core/foundation/snowflake"
	"strings"
)

var (
	errEmptyReason    = errors.New("拒绝原因不能为空")
	errFlowLocked     = errors.New("该记录已进入外部审批流，请前往审批中心处理；仅超级管理员可超审批")
	errRecordMissing  = errors.New("审核记录不存在")
	errAlreadyHandled = errors.New("该记录已处理")
	errArchiveMissing = errors.New("归档记录不存在")
)

// ManageIndex lists running (non-trashed) review rows.
func ManageIndex(ctx context.Context, f content.ReviewFilter, page, limit int) ([]map[string]any, int64, error) {
	rows, total, err := content.PageActiveReviews(ctx, f, page, limit)
	if err != nil {
		return nil, 0, err
	}
	items := make([]map[string]any, 0, len(rows))
	for i := range rows {
		items = append(items, MapReviewRow(ctx, ReviewRowMap(&rows[i])))
	}
	return items, int64(total), nil
}

// ManageArchive lists finished archive rows.
func ManageArchive(ctx context.Context, f content.ReviewFilter, page, limit int) ([]map[string]any, int64, error) {
	rows, total, err := content.PageArchiveReviews(ctx, f, page, limit)
	if err != nil {
		return nil, 0, err
	}
	items := make([]map[string]any, 0, len(rows))
	for i := range rows {
		items = append(items, MapReviewRow(ctx, ArchiveRowMap(&rows[i])))
	}
	return items, int64(total), nil
}

// ManageDetail returns a running row first, falling back to the archive.
func ManageDetail(ctx context.Context, id int64) (map[string]any, error) {
	row, err := content.FindActiveReview(ctx, id)
	if err == nil {
		return ReviewDetail(ctx, ReviewRowMap(row), false), nil
	}
	archived, err := content.FindArchiveReview(ctx, id)
	if err == nil {
		return ReviewDetail(ctx, ArchiveRowMap(archived), true), nil
	}
	return nil, errRecordMissing
}

// ManageArchiveDetail returns one archived review.
func ManageArchiveDetail(ctx context.Context, id int64) (map[string]any, error) {
	archived, err := content.FindArchiveReview(ctx, id)
	if err != nil {
		return nil, errArchiveMissing
	}
	return ReviewDetail(ctx, ArchiveRowMap(archived), true), nil
}

// ApproveReview applies an approve transition to one review.
func ApproveReview(ctx context.Context, id, operatorID int64, reason string, force bool) (bool, error) {
	return transitionReview(ctx, id, operatorID, "approve", StatusApproved, reason, force)
}

// RejectReview applies a reject transition to one review.
func RejectReview(ctx context.Context, id, operatorID int64, reason string, force bool) (bool, error) {
	if strings.TrimSpace(reason) == "" {
		return false, errEmptyReason
	}
	return transitionReview(ctx, id, operatorID, "reject", StatusRejected, reason, force)
}

// CancelReview applies a cancel transition to one review.
func CancelReview(ctx context.Context, id, operatorID int64, reason string) (bool, error) {
	return transitionReview(ctx, id, operatorID, "cancel", StatusCanceled, reason, true)
}

// BatchApproveReview approves each id, returning the count and the first error.
func BatchApproveReview(ctx context.Context, ids []int64, operatorID int64, force bool) (int, error) {
	count, firstErr := 0, error(nil)
	for _, id := range ids {
		if ok, err := ApproveReview(ctx, id, operatorID, "", force); err == nil && ok {
			count++
		} else if firstErr == nil && err != nil {
			firstErr = err
		}
	}
	return count, firstErr
}

// BatchRejectReview rejects each id, returning the count and the first error.
func BatchRejectReview(ctx context.Context, ids []int64, operatorID int64, reason string, force bool) (int, error) {
	count, firstErr := 0, error(nil)
	for _, id := range ids {
		if ok, err := RejectReview(ctx, id, operatorID, reason, force); err == nil && ok {
			count++
		} else if firstErr == nil && err != nil {
			firstErr = err
		}
	}
	return count, firstErr
}

// ManageStatistics returns pending, processing and archived counts.
func ManageStatistics(ctx context.Context) (map[string]any, error) {
	pending, err := content.CountActiveReviewsByStatus(ctx, StatusPending)
	if err != nil {
		return nil, err
	}
	processing, err := content.CountActiveReviewsByStatus(ctx, StatusProcessing)
	if err != nil {
		return nil, err
	}
	archived, err := content.CountArchivedReviews(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"pending": pending, "processing": processing, "archived": archived,
	}, nil
}

// ManageFlowProgress returns external flow steps (empty for the default gateway).
func ManageFlowProgress(ctx context.Context, id int64) []any {
	row, err := content.FindActiveReview(ctx, id)
	if err != nil || row.FlowInstanceID == nil || *row.FlowInstanceID == "" {
		return []any{}
	}
	return []any{}
}

// transitionReview applies one review state change in three writes: update
// the running row, append sys_review_log, upsert the finished archive row,
// and soft-delete the running row (the PHP ReviewService double-table flow).
func transitionReview(ctx context.Context, id, operatorID int64, action string, newStatus int64, reason string, force bool) (bool, error) {
	row, err := content.FindActiveReview(ctx, id)
	if err != nil {
		return false, errRecordMissing
	}
	if isTerminated(row.Status) {
		return false, errAlreadyHandled
	}
	if row.FlowType == "workflow" && !force && !isSuperAdmin(ctx, operatorID) {
		return false, errFlowLocked
	}

	now := svccontent.Now()
	values := db.Values{
		"status": newStatus, "reviewer_id": operatorID, "reviewed_at": now,
		"updated_by": operatorID, "updated_at": now,
	}
	if reason != "" {
		values["reason"] = reason
	}
	if action == "cancel" {
		values["cancel_reason"] = reason
	}
	if _, err := content.UpdateReview(ctx, id, values); err != nil {
		return false, err
	}

	logID := snowflake.Next()
	if err := content.InsertReviewLog(ctx, db.Values{
		"id": logID, "review_id": id, "action": action,
		"operator_id": operatorID, "reason": reason,
		"created_by": operatorID, "updated_by": operatorID,
		"created_at": now, "updated_at": now,
	}); err != nil {
		return false, err
	}

	archiveValues := db.Values{
		"reviewable_type": row.ReviewableType, "reviewable_id": row.ReviewableID,
		"status": newStatus, "reviewer_id": operatorID, "reviewed_at": now,
		"flow_type": row.FlowType, "flow_instance_id": row.FlowInstanceID,
		"extra_data": row.ExtraData, "created_by": row.CreatedBy,
		"updated_by": operatorID, "created_at": row.CreatedAt,
		"updated_at": now, "archived_at": now, "deleted_at": nil,
	}
	if reason != "" {
		archiveValues["reason"] = reason
	}
	if action == "cancel" {
		archiveValues["cancel_reason"] = reason
	}
	exists, err := content.ExistsArchiveReview(ctx, id)
	if err != nil {
		return false, err
	}
	if exists {
		if _, err := content.UpdateArchiveReview(ctx, id, archiveValues); err != nil {
			return false, err
		}
	} else {
		archiveValues["id"] = id
		if err := content.InsertArchiveReview(ctx, archiveValues); err != nil {
			return false, err
		}
	}

	if _, err := content.UpdateReview(ctx, id, db.Values{"deleted_at": now}); err != nil {
		return false, err
	}
	return true, nil
}

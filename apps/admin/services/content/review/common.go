// Package review holds the business logic for /content/review/*.
package review

import (
	"context"
	"madong/apps/admin/services/admin"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"madong/apps/shared/morph"
	"sort"
)

const (
	StatusPending    int64 = 0
	StatusApproved   int64 = 1
	StatusRejected   int64 = 2
	StatusCanceled   int64 = 3
	StatusProcessing int64 = 4
)

func statusLabel(status int64) string {
	switch status {
	case StatusPending:
		return "待审核"
	case StatusProcessing:
		return "审批中"
	case StatusApproved:
		return "已通过"
	case StatusRejected:
		return "已拒绝"
	case StatusCanceled:
		return "已取消"
	default:
		return "未知"
	}
}

func actionLabel(action string) string {
	switch action {
	case "approve":
		return "通过"
	case "reject":
		return "拒绝"
	case "cancel":
		return "取消"
	case "submit":
		return "发起"
	default:
		return action
	}
}

func isTerminated(status int64) bool {
	return status == StatusApproved || status == StatusRejected || status == StatusCanceled
}

// ReviewTypes mirrors ReviewFieldMapper::getTypes: every registered built-in
// or plugin morph alias (with its display label) plus any distinct types
// present in the review tables.
func ReviewTypes(ctx context.Context) []map[string]any {
	items := []map[string]any{}
	seen := map[string]bool{}
	for _, reg := range morph.All() {
		if reg.Alias == "" || seen[reg.Alias] {
			continue
		}
		seen[reg.Alias] = true
		label := reg.Label
		if label == "" {
			label = reg.Alias
		}
		items = append(items, map[string]any{"value": reg.Alias, "label": label})
	}
	for _, key := range content.ListDistinctReviewableTypes(ctx) {
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, map[string]any{"value": key, "label": key})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i]["value"].(string) < items[j]["value"].(string)
	})
	return items
}

// MapReviewRow converts a review/archive row into the mapped shape PHP
// ReviewFieldMapper emits: base fields plus title/content/applicant from
// extra_data, status_text, reviewer_name, display_name, morph_alias.
func MapReviewRow(ctx context.Context, row map[string]any) map[string]any {
	extra := svccontent.DecodeObject(row["extra_data"])
	status, _ := row["status"].(int64)
	flowType := svccontent.DerefStr(row["flow_type"])
	if flowType == "" {
		flowType = "simple"
	}
	reviewType := svccontent.DerefStr(row["reviewable_type"])
	reviewerName := ""
	if reviewerID := svccontent.DerefInt(row["reviewer_id"]); reviewerID > 0 {
		reviewerName = content.LookupReviewerName(ctx, reviewerID)
	}

	title := ""
	body := ""
	applicant := ""
	if extra != nil {
		title = svccontent.ContentString(extra["title"])
		body = svccontent.ContentString(extra["content"])
		applicant = svccontent.ContentString(extra["applicant"])
	}

	// When extra_data lacks a field, resolve it from the polymorphic target
	// row through the registered morph/review field mapping (plugins included).
	if title == "" || body == "" || applicant == "" {
		target := map[string]any{}
		if table, ok := morph.TableOf(reviewType); ok {
			if loaded, err := content.LoadMorphTarget(ctx, table, svccontent.DerefInt(row["reviewable_id"])); err == nil && loaded != nil {
				target = loaded
			}
		}
		for key, value := range extra {
			target[key] = value
		}
		if title == "" {
			title = morph.ResolveField(ctx, reviewType, "title", target)
		}
		if body == "" {
			body = morph.ResolveField(ctx, reviewType, "content", target)
		}
		if applicant == "" {
			applicant = morph.ResolveField(ctx, reviewType, "applicant", target)
		}
	}
	if title == "" {
		title = "数据不存在"
	}
	if applicant == "" {
		applicant = "未知"
	}

	displayName := reviewType
	if reviewType != "" {
		displayName = morph.LabelOf(reviewType)
	}
	mapped := map[string]any{
		"title": title, "content": body, "applicant": applicant,
		"status_text": statusLabel(status), "reviewer_name": reviewerName,
		"flow_type": flowType, "display_name": displayName, "morph_alias": reviewType,
		"cancel_reason": row["cancel_reason"],
	}
	for key, value := range row {
		if key == "extra_data" {
			if extra != nil {
				mapped[key] = extra
			} else {
				mapped[key] = nil
			}
			continue
		}
		mapped[key] = value
	}
	if mapped["flow_type"] == "" {
		mapped["flow_type"] = "simple"
	}
	return mapped
}

func isSuperAdmin(ctx context.Context, uid int64) bool {
	if uid == 0 {
		return false
	}
	adm, err := admin.FindAdminByID(ctx, uid)
	return err == nil && adm.IsSuper == 1
}

// ReviewDetail builds the detail payload for a running or archived review.
func ReviewDetail(ctx context.Context, row map[string]any, fromArchive bool) map[string]any {
	extra := svccontent.DecodeObject(row["extra_data"])
	if extra == nil {
		extra = map[string]any{}
	}
	status, _ := row["status"].(int64)
	events := loadReviewEvents(ctx, svccontent.DerefInt(row["id"]))

	return map[string]any{
		"is_archived": fromArchive,
		"review_info": MapReviewRow(ctx, row),
		"form":        extra,
		"status": map[string]any{
			"status":           status,
			"status_text":      statusLabel(status),
			"flow_type":        svccontent.DerefStr(row["flow_type"]),
			"flow_instance_id": row["flow_instance_id"],
			"reviewer_id":      row["reviewer_id"],
			"reviewed_at":      row["reviewed_at"],
			"reason":           row["reason"],
			"cancel_reason":    row["cancel_reason"],
		},
		"events": events,
	}
}

func loadReviewEvents(ctx context.Context, reviewID int64) []map[string]any {
	rows, err := content.ListReviewEvents(ctx, reviewID)
	if err != nil {
		return []map[string]any{}
	}
	events := make([]map[string]any, 0, len(rows))
	for _, log := range rows {
		events = append(events, map[string]any{
			"id": log.ID, "action": log.Action,
			"action_text": actionLabel(log.Action),
			"operator_id": log.OperatorID, "reason": log.Reason,
			"created_at": log.CreatedAt, "created_by": log.CreatedBy,
		})
	}
	return events
}

// ReviewRowMap converts a running review row to the mapped shape.
func ReviewRowMap(row *content.ReviewRow) map[string]any {
	return map[string]any{
		"id": row.ID, "reviewable_type": row.ReviewableType, "reviewable_id": row.ReviewableID,
		"status": row.Status, "reason": row.Reason, "reviewer_id": row.ReviewerID,
		"reviewed_at": row.ReviewedAt, "flow_instance_id": row.FlowInstanceID,
		"extra_data": row.ExtraData, "flow_type": row.FlowType,
		"cancel_reason": row.CancelReason, "created_by": row.CreatedBy,
		"updated_by": row.UpdatedBy, "created_at": row.CreatedAt,
		"updated_at": row.UpdatedAt, "deleted_at": row.DeletedAt,
		"archived_at": nil,
	}
}

// ArchiveRowMap converts an archive row to the mapped shape.
func ArchiveRowMap(row *content.ArchiveRow) map[string]any {
	return map[string]any{
		"id": row.ID, "reviewable_type": row.ReviewableType, "reviewable_id": row.ReviewableID,
		"status": row.Status, "reason": row.Reason, "reviewer_id": row.ReviewerID,
		"reviewed_at": row.ReviewedAt, "extra_data": row.ExtraData,
		"flow_type": row.FlowType, "flow_instance_id": row.FlowInstanceID,
		"cancel_reason": row.CancelReason, "created_by": row.CreatedBy,
		"updated_by": row.UpdatedBy, "created_at": row.CreatedAt,
		"updated_at": row.UpdatedAt, "deleted_at": row.DeletedAt,
		"archived_at": row.ArchivedAt,
	}
}

// DerefInt dereferences a nullable int64 or an int64 value.
func DerefInt(value any) int64 { return svccontent.DerefInt(value) }

// ContentString renders an extra_data value as text.
func ContentString(value any) string { return svccontent.ContentString(value) }

// DecodeObject decodes a JSON object carried as a string or map.
func DecodeObject(raw any) map[string]any { return svccontent.DecodeObject(raw) }

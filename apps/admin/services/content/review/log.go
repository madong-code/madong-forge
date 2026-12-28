package review

import (
	"context"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"madong/core/crud"
	"time"
)

// LogIndex lists review logs with the review title/content snapshot attached.
func LogIndex(ctx context.Context, reviewID, operatorID int64, action string, page, limit int) ([]map[string]any, int64, error) {
	rows, total, err := content.PageReviewLogs(ctx, reviewID, operatorID, action, page, limit)
	if err != nil {
		return nil, 0, err
	}
	items := make([]map[string]any, 0, len(rows))
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		items = append(items, logRowMap(&row))
		if row.ReviewID != nil {
			ids = append(ids, *row.ReviewID)
		}
	}
	attachReviewSnapshots(ctx, items, ids)
	return items, int64(total), nil
}

func logRowMap(row *content.LogRow) map[string]any {
	return map[string]any{
		"id": row.ID, "review_id": row.ReviewID, "action": row.Action,
		"operator_id": row.OperatorID, "reason": row.Reason,
		"created_by": row.CreatedBy, "updated_by": row.UpdatedBy,
		"created_at": row.CreatedAt, "updated_at": row.UpdatedAt,
		"deleted_at": row.DeletedAt, "title": "", "content": "",
	}
}

func attachReviewSnapshots(ctx context.Context, items []map[string]any, ids []int64) {
	if len(ids) == 0 {
		return
	}
	snapshot := map[int64]map[string]string{}
	fill := func(table string, targets []int64) {
		if len(targets) == 0 {
			return
		}
		rows, err := content.FindReviewSnapshots(ctx, table, targets)
		if err != nil {
			return
		}
		for _, row := range rows {
			extra := svccontent.DecodeObject(row.ExtraData)
			if extra == nil {
				extra = map[string]any{}
			}
			snapshot[row.ID] = map[string]string{
				"title":   svccontent.ContentString(extra["title"]),
				"content": svccontent.ContentString(extra["content"]),
			}
		}
	}
	fill(content.TableReview, ids)
	missing := make([]int64, 0)
	for _, id := range ids {
		if _, ok := snapshot[id]; !ok {
			missing = append(missing, id)
		}
	}
	fill(content.TableReviewArchive, missing)

	for _, item := range items {
		reviewID := svccontent.DerefInt(item["review_id"])
		if info := snapshot[reviewID]; info != nil {
			item["title"] = info["title"]
			item["content"] = info["content"]
		}
	}
}

// LogDestroy soft-deletes the listed log ids, returning the deleted id strings.
func LogDestroy(ctx context.Context, ids []int64) ([]string, error) {
	deleted := make([]string, 0, len(ids))
	now := time.Now().Unix()
	for _, id := range ids {
		exists, err := content.ExistsLiveReviewLog(ctx, id)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		if _, err := content.UpdateReviewLogDeletedAt(ctx, id, now); err != nil {
			return nil, err
		}
		deleted = append(deleted, crud.ToString(id))
	}
	return deleted, nil
}

// LogClean removes logs older than days (default 90), returning the deleted count.
func LogClean(ctx context.Context, days int64) (int64, error) {
	if days < 1 {
		days = 1
	}
	before := svccontent.Now() - days*86400
	return content.DeleteOldReviewLogs(ctx, before)
}

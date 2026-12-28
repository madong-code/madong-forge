package review

import (
	"context"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"sort"
)

// RecordIndex merges running and finished review rows (or queries one table
// when status filters target a single set).
func RecordIndex(ctx context.Context, f content.ReviewFilter, page, limit int) ([]map[string]any, int64, error) {
	onlyFinished, onlyActive := classifyStatuses(f)
	switch {
	case onlyFinished:
		return queryArchiveRecords(ctx, f, page, limit)
	case onlyActive:
		return queryActiveRecords(ctx, f, page, limit)
	default:
		activeItems, err := collectActiveRecords(ctx, f)
		if err != nil {
			return nil, 0, err
		}
		archiveItems, err := collectArchiveRecords(ctx, f)
		if err != nil {
			return nil, 0, err
		}
		all := append(activeItems, archiveItems...)
		sort.SliceStable(all, func(i, j int) bool {
			return svccontent.DerefInt(all[i]["id"]) > svccontent.DerefInt(all[j]["id"])
		})
		items, total := paginateRecords(all, page, limit)
		return items, int64(total), nil
	}
}

func classifyStatuses(f content.ReviewFilter) (onlyFinished, onlyActive bool) {
	if !f.HasStatus || len(f.StatusList) == 0 {
		return false, false
	}
	finished := map[int64]bool{StatusApproved: true, StatusRejected: true, StatusCanceled: true}
	active := map[int64]bool{StatusPending: true, StatusProcessing: true}
	onlyFinished, onlyActive = true, true
	for _, status := range f.StatusList {
		if !finished[status] {
			onlyFinished = false
		}
		if !active[status] {
			onlyActive = false
		}
	}
	return onlyFinished, onlyActive
}

func queryActiveRecords(ctx context.Context, f content.ReviewFilter, page, limit int) ([]map[string]any, int64, error) {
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

func queryArchiveRecords(ctx context.Context, f content.ReviewFilter, page, limit int) ([]map[string]any, int64, error) {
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

func collectActiveRecords(ctx context.Context, f content.ReviewFilter) ([]map[string]any, error) {
	rows, err := content.ListActiveReviews(ctx, f)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(rows))
	for i := range rows {
		items = append(items, MapReviewRow(ctx, ReviewRowMap(&rows[i])))
	}
	return items, nil
}

func collectArchiveRecords(ctx context.Context, f content.ReviewFilter) ([]map[string]any, error) {
	rows, err := content.ListArchiveReviews(ctx, f)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(rows))
	for i := range rows {
		items = append(items, MapReviewRow(ctx, ArchiveRowMap(&rows[i])))
	}
	return items, nil
}

func paginateRecords(all []map[string]any, page, limit int) ([]map[string]any, int) {
	total := len(all)
	offset := (page - 1) * limit
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return all[offset:end], total
}

// RecordArchive returns archived review rows.
func RecordArchive(ctx context.Context, f content.ReviewFilter, page, limit int) ([]map[string]any, int64, error) {
	return queryArchiveRecords(ctx, f, page, limit)
}

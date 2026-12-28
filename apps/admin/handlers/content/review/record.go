package review

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svcreview "madong/apps/admin/services/content/review"
	"madong/core/foundation/envelope"
)

// RecordIndex answers GET /content/review/record: merges running and finished
// review rows (or queries one table when status filters target a single set).
func RecordIndex(r *web.Request) *web.Response {
	page, limit := content.PageLimit(r, 20)
	items, total, err := svcreview.RecordIndex(r.Context(), parseReviewFilter(r, true), page, limit)
	if err != nil {
		return envelope.Fail(err)
	}
	return content.Items(items, total)
}

// RecordArchive answers GET /content/review/record/archive.
func RecordArchive(r *web.Request) *web.Response {
	page, limit := content.PageLimit(r, 20)
	items, total, err := svcreview.RecordArchive(r.Context(), parseReviewFilter(r, true), page, limit)
	if err != nil {
		return envelope.Fail(err)
	}
	return content.Items(items, total)
}

// RecordDetail answers GET /content/review/record/{id}.
func RecordDetail(r *web.Request) *web.Response { return ManageDetail(r) }

// RecordArchiveDetail answers GET /content/review/record/archive/{id}.
func RecordArchiveDetail(r *web.Request) *web.Response { return ManageArchiveDetail(r) }

// RecordTypes answers GET /content/review/record/types.
func RecordTypes(r *web.Request) *web.Response { return ManageTypes(r) }

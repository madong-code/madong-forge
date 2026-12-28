// Package review implements /content/review/* (PHP manage, log, record controllers).
//
// Permission-code mapping for route registration (all routes require JWT):
//
//	GET    /content/review/manage                       content:review:manage:list
//	GET    /content/review/manage/archive               content:review:manage:archive
//	GET    /content/review/manage/archive/{id}          content:review:manage:archive:read
//	GET    /content/review/manage/statistics            content:review:manage:index
//	GET    /content/review/manage/types                 content:review:manage:index
//	GET    /content/review/manage/{id}                  content:review:manage:read
//	GET    /content/review/manage/{id}/flow-progress    content:review:manage:read
//	POST   /content/review/manage/batch-approve         content:review:manage:approve
//	POST   /content/review/manage/batch-reject          content:review:manage:reject
//	POST   /content/review/manage/{id}/approve          content:review:manage:approve
//	POST   /content/review/manage/{id}/cancel           content:review:manage:cancel
//	POST   /content/review/manage/{id}/reject           content:review:manage:reject
//	GET    /content/review/log                          content:review:log:list
//	DELETE /content/review/log                          content:review:log:delete
//	POST   /content/review/log/clean                    content:review:log:clean
//	GET    /content/review/record                       content:review:record:list
//	GET    /content/review/record/archive               content:review:record:archive
//	GET    /content/review/record/archive/{id}          content:review:record:archive:read
//	GET    /content/review/record/types                 content:review:record:index
//	GET    /content/review/record/{id}                  content:review:record:read
package review

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svccontent "madong/apps/admin/services/content"
	"strconv"
	"strings"
	"time"
)

func parseReviewFilter(r *web.Request, recordMode bool) svccontent.ReviewFilter {
	var f svccontent.ReviewFilter
	f.ReviewableType = strings.TrimSpace(content.ParamString(r, "reviewable_type"))
	f.FlowType = strings.TrimSpace(content.ParamString(r, "flow_type"))
	f.Keyword = strings.TrimSpace(content.ParamString(r, "keyword"))

	statusRaw := content.ParamString(r, "status")
	if recordMode {
		if raw := content.Param(r, "IN_status"); raw != nil {
			statusRaw = content.ParamString(r, "IN_status")
		}
	}
	if statusRaw != "" {
		ids := content.IDs(statusRaw)
		if len(ids) > 0 {
			f.StatusList = ids
			f.HasStatus = true
		}
	}

	if raw := content.Param(r, "BETWEEN_created_at"); raw != nil {
		var parts []any
		switch typed := raw.(type) {
		case []any:
			parts = typed
		case string:
			for _, part := range strings.Split(typed, ",") {
				parts = append(parts, strings.TrimSpace(part))
			}
		}
		if len(parts) == 2 {
			from, okFrom := parseTimestamp(parts[0])
			to, okTo := parseTimestamp(parts[1])
			if okFrom && okTo {
				f.DateFrom, f.DateTo, f.HasDate = from, to, true
			}
		}
	}
	return f
}

func parseTimestamp(raw any) (int64, bool) {
	switch typed := raw.(type) {
	case float64:
		return normalizeUnix(int64(typed)), true
	case int64:
		return normalizeUnix(typed), true
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return 0, false
		}
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return normalizeUnix(n), true
		}
		for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
			if t, err := time.ParseInLocation(layout, text, time.Local); err == nil {
				return t.Unix(), true
			}
		}
	}
	return 0, false
}

func normalizeUnix(value int64) int64 {
	if value > 1e11 {
		return value / 1000
	}
	return value
}

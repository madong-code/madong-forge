// Package rule serves /system/rule*, /system/rule-cate and
// POST /system/rule/refresh: the interface/permission catalog that replaces
// the PHP MetadataCollectorService controller scan. The Go port derives the
// catalog from sys_menu permission codes (type 2/3 rows carrying ':' codes),
// grouped by their parent menu title, with md5 category ids like the PHP
// RuleService. Business logic lives in services/system and data access
// in services/system.
package rule

import (
	"go.laravel.com/web"
	svcsystem "madong/apps/admin/services/system"
	"madong/core/foundation/envelope"
)

// Permissions (from PHP RuleController):
// GET /system/rule-cate        system:rule:cate
// GET /system/rule             system:rule:list
// POST /system/rule/refresh    system:rule:refresh

// Cate answers GET /system/rule-cate: category nodes keyed by md5(tag).
func Cate(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", svcsystem.RuleCate(r.Context()))
}

// Index answers GET /system/rule: filter by cate_id and/or keyword.
func Index(r *web.Request) *web.Response {
	query := r.URL.Query()
	return envelope.SuccessMsg("ok", svcsystem.RuleIndex(r.Context(), query.Get("cate_id"), query.Get("keyword")))
}

// Refresh answers POST /system/rule/refresh: invalidate the in-memory catalog.
func Refresh(r *web.Request) *web.Response {
	svcsystem.RuleRefresh(r.Context())

	return envelope.SuccessMsg("刷新成功", []any{})
}

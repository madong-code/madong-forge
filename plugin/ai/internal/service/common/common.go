// Package common holds shared handler/service helpers used by both admin and
// api domains: pagination, localized error mapping and owner scoping.
package common

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	ailang "madong/plugin/ai/internal/lang"
	"madong/plugin/ai/internal/support"
)

// Page reads page/limit query parameters with sane bounds.
func Page(r *web.Request, defaultLimit, maxLimit int) (page, limit int) {
	if defaultLimit <= 0 {
		defaultLimit = 20
	}
	if maxLimit <= 0 {
		maxLimit = 100
	}
	page = 1
	limit = defaultLimit
	if r != nil {
		if n := support.IntOf(r.URL.Query().Get("page")); n > 0 {
			page = n
		}
		if n := support.IntOf(r.URL.Query().Get("limit")); n > 0 {
			limit = n
		}
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return page, limit
}

// List responds with PHP-compatible pagination keys plus envelope.List keys.
func List(items any, total int64, page, limit int) *web.Response {
	return envelope.Success(map[string]any{
		"items": items, "total": total,
		"page": page, "limit": limit,
		"page_no": page, "page_size": limit,
	})
}

var errorCodeMap = map[string]string{
	"ai_model_not_configured":     "ai.model.not_configured",
	"ai_model_capability_missing": "ai.model.capability_missing",
	"ai_model_neuron_missing":     "ai.model.neuron_missing",
	"ai_model_upstream_error":     "ai.model.upstream_error",
	"ai_model_structured_invalid": "ai.model.structured_invalid",
	"ai_assistant_busy":           "ai.assistant.busy",
	"ai_base_queue_failed":        "ai.base.queue_failed",
	"ai_base_secret_missing":      "ai.base.secret_missing",
	"ai_model_in_use":             "ai.model.in_use",
	"ai_model_code_duplicated":    "ai.model.code_duplicated",
	"ai_model_embedding_required": "ai.model.embedding_required",
	"ai_agent_model_invalid":      "ai.agent.model_invalid",
}

// Fail maps well-known domain error codes to localized plugin messages and
// localizes any Chinese literal error via the plugin's errors dictionary.
func Fail(r *web.Request, err error) *web.Response {
	if err == nil {
		return envelope.FailMsg("")
	}
	msg := err.Error()
	if code, ok := errorCodeMap[msg]; ok {
		return ailang.Fail(r, code, "", nil, 0)
	}
	if strings.HasPrefix(msg, "ai_model_upstream_error: ") {
		return ailang.FailMsg(r, "模型调用失败："+strings.TrimPrefix(msg, "ai_model_upstream_error: "), 0)
	}
	if strings.HasPrefix(msg, "ai_") {
		return ailang.Fail(r, msg, "", nil, 0)
	}
	return ailang.FailMsg(r, msg, 0)
}

// FailCode returns a localized failure with an explicit business message.
func FailCode(r *web.Request, msg string, status int) *web.Response {
	return ailang.FailMsg(r, msg, status)
}

// OwnerScope applies web ownership filters to a query.
func OwnerScope(q *db.Query, info support.AiRequestContext, withChannel bool) *db.Query {
	if withChannel {
		q = q.WhereEq("channel", "web")
	}
	q = q.WhereEq("user_type", info.UserType).WhereEq("user_id", info.UserID)
	if info.UserType == "guest" {
		q = q.WhereEq("visitor_id", info.VisitorID)
	}
	return q
}

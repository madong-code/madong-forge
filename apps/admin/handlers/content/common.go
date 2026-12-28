// Package content holds shared request/response helpers for the content-domain
// handlers (message, notepad, review). The PHP Json envelope converts >15-digit
// numbers to strings; app/support/envelope does the same on every response.
package content

import (
	"encoding/json"
	"go.laravel.com/web"
	"madong/apps/shared"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
	"strings"
	"time"
)

// PathID reads the {id} route segment as an int64 (0 when absent/invalid).
func PathID(r *web.Request) int64 { return crud.PathID(r) }

// Body decodes the JSON request body; BindInto rewinds so it is repeatable.
func Body(r *web.Request) map[string]any {
	var body map[string]any
	_ = r.BindInto(&body)
	return body
}

// Param reads one parameter from the query string, falling back to the body.
func Param(r *web.Request, key string) any {
	if raw, ok := r.URL.Query()[key]; ok && len(raw) > 0 {
		return raw[0]
	}
	if r.Method == "GET" || r.Method == "HEAD" {
		return nil
	}
	return Body(r)[key]
}

// ParamString flattens a request parameter to its string form.
func ParamString(r *web.Request, key string) string {
	return crud.ToString(Param(r, key))
}

// ParamInt parses a request parameter as an integer with a fallback.
func ParamInt(r *web.Request, key string, fallback int64) int64 {
	raw := Param(r, key)
	if raw == nil {
		return fallback
	}
	switch typed := raw.(type) {
	case json.Number:
		if n, err := typed.Int64(); err == nil {
			return n
		}
	case float64:
		return int64(typed)
	case int64:
		return typed
	case int:
		return int64(typed)
	case bool:
		if typed {
			return 1
		}
		return 0
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64); err == nil {
			return n
		}
	}
	return fallback
}

// ParamBool interprets truthy values (true, 1, "1", "true", "yes", "on").
func ParamBool(r *web.Request, key string) bool {
	raw := Param(r, key)
	switch typed := raw.(type) {
	case bool:
		return typed
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "1", "true", "yes", "on":
			return true
		}
	default:
		return ParamInt(r, key, 0) != 0
	}
	return false
}

// IDs parses an id list carried as an array, comma string, or scalar.
func IDs(raw any) []int64 {
	ids, _ := crud.ParseIDList(raw)
	return ids
}

// BodyIDs reads ids from the body (accepting ids, data, or id list keys).
func BodyIDs(r *web.Request, keys ...string) []int64 {
	body := Body(r)
	if len(keys) == 0 {
		keys = []string{"ids", "data", "template_ids"}
	}
	for _, key := range keys {
		if ids := IDs(body[key]); len(ids) > 0 {
			return ids
		}
	}
	return nil
}

// UserID returns the authenticated admin ID from the JWT context (0 if none).
func UserID(r *web.Request) int64 {
	uid, _ := shared.RequestUserID(r)
	return uid
}

// Now returns the current unix timestamp in seconds.
func Now() int64 { return time.Now().Unix() }

// DateText renders a unix timestamp the way PHP BaseModel created_date does.
func DateText(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).Format("2006-01-02 15:04:05")
}

// PageLimit parses paging with a clamped limit and positive page.
func PageLimit(r *web.Request, defaultLimit int) (int, int) {
	page := int(ParamInt(r, "page", 1))
	limit := int(ParamInt(r, "limit", int64(defaultLimit)))
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = defaultLimit
	}
	if limit > 10000 {
		limit = 10000
	}
	return page, limit
}

// Success renders a success envelope with msg "操作成功" (PHP Json::success($data)).
func Success(data any) *web.Response { return envelope.Success(data) }

// OK renders a success envelope with msg "ok".
func OK(data any) *web.Response { return envelope.SuccessMsg("ok", data) }

// OKMsg renders a success envelope with a custom message (nil data omitted).
func OKMsg(msg string, data any) *web.Response { return envelope.SuccessMsg(msg, data) }

// Items renders the PHP Crud::formatNormal {"items","total"} payload.
func Items(items any, total int64) *web.Response {
	return envelope.SuccessMsg("ok", map[string]any{"items": items, "total": total})
}

// JSONText encodes v as compact JSON (used for seed snapshots and JSON columns).
func JSONText(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}

// DecodeObject decodes a JSON object carried as a string or map.
func DecodeObject(raw any) map[string]any {
	switch typed := raw.(type) {
	case map[string]any:
		return typed
	case string:
		var out map[string]any
		_ = json.Unmarshal([]byte(typed), &out)
		return out
	case []byte:
		var out map[string]any
		_ = json.Unmarshal(typed, &out)
		return out
	default:
		return nil
	}
}

// StringIDs renders int64 ids as strings (the PHP Json::success id shape).
func StringIDs(ids []int64) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, strconv.FormatInt(id, 10))
	}
	return out
}

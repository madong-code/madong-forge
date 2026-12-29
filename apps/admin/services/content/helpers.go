// Package content holds shared pure helpers for the content-domain services.
// Services never touch web.Request/web.Response or go.laravel.com/db directly.
package content

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Now returns the current unix timestamp in seconds.
func Now() int64 { return time.Now().Unix() }

// DateText renders a unix timestamp the way PHP BaseModel created_date does.
func DateText(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).Format("2006-01-02 15:04:05")
}

// ISOTime renders a unix timestamp the way Eloquent serializes Carbon
// dates (toJSON/toISOString: UTC with microseconds). Missing/zero values
// become nil, matching PHP null timestamp columns.
func ISOTime(ts *int64) any {
	if ts == nil || *ts <= 0 {
		return nil
	}
	return time.Unix(*ts, 0).UTC().Format("2006-01-02T15:04:05.000000Z")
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

// ValStr dereferences a nullable string column.
func ValStr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// DerefInt dereferences a nullable int64 column or an int64 value.
func DerefInt(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case *int64:
		if typed != nil {
			return *typed
		}
	}
	return 0
}

// DerefStr dereferences a nullable string column or a string value.
func DerefStr(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case *string:
		if typed != nil {
			return *typed
		}
	}
	return ""
}

// ContentString renders a JSON-extracted extra_data value as text.
func ContentString(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return strings.TrimSpace(JSONText(value))
}

// ToInt64 parses a request parameter into a non-zero int64.
func ToInt64(raw any) (int64, bool) {
	switch typed := raw.(type) {
	case int64:
		return typed, typed != 0
	case int:
		return int64(typed), typed != 0
	case float64:
		return int64(typed), typed != 0
	case json.Number:
		id, err := typed.Int64()
		return id, err == nil && id != 0
	case string:
		id, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return id, err == nil && id != 0
	default:
		return 0, false
	}
}

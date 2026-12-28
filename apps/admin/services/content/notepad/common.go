// Package notepad holds the business logic for /content/notepad/*.
package notepad

import (
	"madong/core/crud"
	"strconv"
	"strings"
)

func toInt64(raw any) (int64, bool) {
	switch typed := raw.(type) {
	case int64:
		return typed, typed != 0
	case int:
		return int64(typed), typed != 0
	case float64:
		return int64(typed), typed != 0
	case string:
		id, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return id, err == nil && id != 0
	default:
		return 0, false
	}
}

// BodyInt parses a body parameter as a non-zero int64.
func BodyInt(body map[string]any, key string) (int64, bool) {
	return toInt64(body[key])
}

// ContentParamString reads a string parameter from a decoded body.
func ContentParamString(body map[string]any, key string) string {
	if raw, ok := body[key]; ok && raw != nil {
		if text, ok := raw.(string); ok {
			return text
		}
		return strings.TrimSpace(crud.ToString(raw))
	}
	return ""
}

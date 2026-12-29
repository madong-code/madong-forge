package communication

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

func stringPtr(value string) *string { return &value }

// Stringify renders a decoded JSON value using PHP-ish casting rules.
func Stringify(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		if typed {
			return "1"
		}
		return ""
	case float64:
		return formatFloat(typed)
	case float32:
		return formatFloat(float64(typed))
	case int:
		return strconv.FormatInt(int64(typed), 10)
	case int64:
		return strconv.FormatInt(typed, 10)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case json.Number:
		return typed.String()
	default:
		return MarshalJSON(typed)
	}
}

func formatFloat(value float64) string {
	if math.Trunc(value) == value && !math.IsInf(value, 0) && math.Abs(value) < 1e15 {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func parseIntPrefix(text string) int {
	trimmed := strings.TrimSpace(text)
	index := 0
	if index < len(trimmed) && (trimmed[index] == '-' || trimmed[index] == '+') {
		index++
	}
	start := index
	for index < len(trimmed) && trimmed[index] >= '0' && trimmed[index] <= '9' {
		index++
	}
	if start == index {
		return 0
	}
	number, err := strconv.ParseInt(trimmed[:index], 10, 64)
	if err != nil {
		return 0
	}
	return int(number)
}

// BoolValue mirrors PHP truthiness for decoded JSON values.
func BoolValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case bool:
		return typed
	case string:
		return typed != "" && typed != "0"
	case float64:
		return typed != 0
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case json.Number:
		return typed.String() != "" && typed.String() != "0"
	default:
		return true
	}
}

// IntValue mirrors PHP's (int) cast over decoded JSON values.
func IntValue(value any) int {
	switch typed := value.(type) {
	case nil:
		return 0
	case bool:
		if typed {
			return 1
		}
		return 0
	case string:
		return parseIntPrefix(typed)
	case float64:
		return int(typed)
	case int:
		return typed
	case int64:
		return int(typed)
	case int32:
		return int(typed)
	case json.Number:
		if number, err := typed.Int64(); err == nil {
			return int(number)
		}
		return 0
	default:
		return 0
	}
}

// MarshalJSON encodes v compactly without HTML escaping (PHP
// JSON_UNESCAPED_UNICODE|JSON_UNESCAPED_SLASHES shape).
func MarshalJSON(value any) string {
	var builder strings.Builder
	encoder := json.NewEncoder(&builder)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return ""
	}
	return strings.TrimRight(builder.String(), "\n")
}

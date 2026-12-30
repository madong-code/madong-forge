package web

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// AsBool mirrors the PHP truthiness table used by the config services.
func AsBool(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != "" && v != "0"
	case float64:
		return v != 0
	case int:
		return v != 0
	case int64:
		return v != 0
	case json.Number:
		s := v.String()
		return s != "" && s != "0"
	default:
		return true
	}
}

// AsBoolLoose mirrors the PHP in_array strict set [1,'1','true','on','yes'].
func AsBoolLoose(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "1" || v == "true" || v == "on" || v == "yes"
	case float64:
		return v == 1
	case int:
		return v == 1
	case int64:
		return v == 1
	case json.Number:
		return v.String() == "1"
	default:
		return false
	}
}

// AsInt mirrors the PHP (int) cast over decoded JSON values.
func AsInt(value any) int64 {
	switch v := value.(type) {
	case nil:
		return 0
	case bool:
		if v {
			return 1
		}
		return 0
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0
		}
		return int64(number)
	case float64:
		return int64(v)
	case int:
		return int64(v)
	case int64:
		return v
	case json.Number:
		number, err := v.Float64()
		if err != nil {
			return 0
		}
		return int64(number)
	default:
		return 0
	}
}

// AsString mirrors the PHP (string) cast over decoded JSON values.
func AsString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "1"
		}
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(v, 10)
	case json.Number:
		return v.String()
	default:
		buf, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(buf)
	}
}

// TruncateRunes trims and caps a string by rune count, like mb_substr(trim()).
func TruncateRunes(value string, max int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > max {
		return string(runes[:max])
	}

	return value
}

// StampID serializes an int64 id as a string like the PHP model 'id' cast.
func StampID(id int64) string { return strconv.FormatInt(id, 10) }

// PtrID renders a nullable int64 id as a string or nil.
func PtrID(value *int64) any {
	if value == nil {
		return nil
	}
	return StampID(*value)
}

// PtrString dereferences a nullable string.
func PtrString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// PtrInt64 dereferences a nullable int64.
func PtrInt64(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

// ValidLinkURL mirrors Laravel's url validation rule (scheme + host).
func ValidLinkURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" {
		return false
	}
	if parsed.Scheme == "http" || parsed.Scheme == "https" {
		return parsed.Host != ""
	}

	return true
}

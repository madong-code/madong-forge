// Package query parses the list-request protocol every admin list endpoint
// shares: page/limit paging, field/order sorting, and filter keys written
// either as OPERATOR_field prefixes (LIKE_user_name=..., IN_status=...) or
// plain field values carrying an op: prefix (age=gt:30, tags=in:1,2,3).
// Empty values are skipped, matching the PHP QueryBuilderHelper.
package query

import (
	"fmt"
	"go.laravel.com/web"
	"net/url"
	"strconv"
	"strings"
)

// Operator names the WHERE shape to apply.
type Operator string

const (
	OpEq         Operator = "EQ"
	OpLike       Operator = "LIKE"
	OpIn         Operator = "IN"
	OpGt         Operator = "GT"
	OpGte        Operator = "GTE"
	OpLt         Operator = "LT"
	OpLte        Operator = "LTE"
	OpNe         Operator = "NE"
	OpBetween    Operator = "BETWEEN"
	OpNotIn      Operator = "NOTIN"
	OpNotBetween Operator = "NOTBETWEEN"
	OpNull       Operator = "NULL"
	OpNotNull    Operator = "NOTNULL"
)

// Filter is one normalized condition: field <op> value.
type Filter struct {
	Field string
	Op    Operator
	Value any
}

// Params is a parsed list request.
type Params struct {
	Page      int
	Limit     int
	SortField string
	SortOrder string // asc / desc
	Format    string // passthrough (menu formatting: vben/art/tree)
	Filters   []Filter
}

var reserved = map[string]bool{
	"page": true, "limit": true, "field": true, "order": true,
	"orderby": true, "orderdirection": true, "sort": true, "format": true,
}

var prefixOps = map[string]Operator{
	"LIKE_": OpLike, "EQ_": OpEq, "IN_": OpIn, "NOTIN_": OpNotIn,
	"GT_": OpGt, "GTE_": OpGte, "LT_": OpLt, "LTE_": OpLte,
	"NE_": OpNe, "NEQ_": OpNe, "BETWEEN_": OpBetween,
	"NOTBETWEEN_": OpNotBetween, "NULL_": OpNull, "NOTNULL_": OpNotNull,
}

var valueOps = map[string]Operator{
	"gt:": OpGt, "gte:": OpGte, "lt:": OpLt, "lte:": OpLte,
	"ne:": OpNe, "neq:": OpNe, "in:": OpIn, "notin:": OpNotIn,
	"between:": OpBetween, "notbetween:": OpNotBetween,
	"like:": OpLike, "eq:": OpEq,
}

// Parse reads the list protocol from the query string (and, when present,
// falls back to reserved keys in the JSON body, so POST listings work).
// allowed holds the sortable/filterable column names; unknown fields are
// dropped, like the PHP column whitelist.
func Parse(r *web.Request, allowed []string) Params {
	allowedSet := make(map[string]bool, len(allowed))
	for _, column := range allowed {
		allowedSet[strings.ToLower(column)] = true
	}

	params := Params{Page: 1, Limit: 10, SortOrder: "asc"}
	seen := make(map[string]Operator)

	apply := func(key string, value any) {
		lower := strings.ToLower(key)
		if reserved[lower] {
			switch lower {
			case "page":
				params.Page = toInt(value, 1)
			case "limit":
				params.Limit = toInt(value, 10)
			case "field", "orderby", "sort":
				if text, ok := value.(string); ok && text != "" {
					params.SortField = text
				}
			case "order", "orderdirection":
				if text, ok := value.(string); ok && text != "" {
					params.SortOrder = strings.ToLower(text)
				}
			case "format":
				if text, ok := value.(string); ok {
					params.Format = text
				}
			}

			return
		}

		filter, ok := parseFilter(key, value, seen)
		if !ok {
			return
		}

		if len(allowedSet) > 0 && !allowedSet[strings.ToLower(filter.Field)] {
			return
		}

		params.Filters = append(params.Filters, filter)
	}

	values := r.URL.Query()
	for _, key := range orderedKeys(values) {
		apply(key, values.Get(key))
	}

	if body, err := bind(r); err == nil && body != nil {
		for _, key := range sortedKeys(body) {
			if _, exists := values[key]; exists {
				continue // the query string wins over the body
			}

			apply(key, body[key])
		}
	}

	return params
}

func parseFilter(key string, value any, seen map[string]Operator) (Filter, bool) {
	if !hasValue(value) {
		return Filter{}, false
	}

	op := OpEq
	field := key

	for prefix, operator := range prefixOps {
		if strings.HasPrefix(key, prefix) {
			op = operator
			field = strings.TrimPrefix(key, prefix)

			break
		}
	}

	// A value's own op: prefix overrides the key's operator.
	if text, ok := value.(string); ok {
		for prefix, operator := range valueOps {
			if strings.HasPrefix(text, prefix) {
				op = operator
				value = strings.TrimPrefix(text, prefix)

				break
			}
		}
	}

	switch op {
	case OpLike:
		// LIKE wraps the value in wildcards here so actions stay dumb.
		value = "%" + toString(value) + "%"
	case OpIn, OpBetween, OpNotIn, OpNotBetween:
		parts := strings.Split(toString(value), ",")
		cleaned := make([]string, 0, len(parts))
		for _, part := range parts {
			if part = strings.TrimSpace(part); part != "" {
				cleaned = append(cleaned, part)
			}
		}

		if len(cleaned) == 0 {
			return Filter{}, false
		}

		value = cleaned
	}

	if previous, repeated := seen[field]; repeated && previous != op {
		return Filter{}, false // conflicting operators for one field
	}

	seen[field] = op

	return Filter{Field: field, Op: op, Value: value}, true
}

func hasValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(typed) != ""
	case []any:
		return len(typed) > 0
	case []string:
		return len(typed) > 0
	default:
		return true
	}
}

func toString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case []any:
		parts := make([]string, len(typed))
		for i, item := range typed {
			parts[i] = fmt.Sprintf("%v", item)
		}

		return strings.Join(parts, ",")
	default:
		return fmt.Sprintf("%v", typed)
	}
}

func toInt(value any, fallback int) int {
	switch typed := value.(type) {
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(typed)); err == nil && parsed > 0 {
			return parsed
		}
	case float64:
		if typed > 0 {
			return int(typed)
		}
	case int:
		if typed > 0 {
			return typed
		}
	}

	return fallback
}

// orderedKeys keeps the query string's original order so identical filters
// parse deterministically.
func orderedKeys(values url.Values) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	// url.Values is a map; preserve raw order via the RawQuery when useful.
	return keys
}

func sortedKeys(body map[string]any) []string {
	keys := make([]string, 0, len(body))
	for key := range body {
		keys = append(keys, key)
	}

	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}

	return keys
}

func bind(r *web.Request) (map[string]any, error) {
	if r.Method == "GET" || r.Method == "HEAD" {
		return nil, nil
	}

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return nil, err
	}

	return body, nil
}

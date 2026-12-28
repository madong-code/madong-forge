// Package envelope renders the madong admin API response contract:
// HTTP 200 + {"code":0,"msg":"...","data":...}; failures carry code=-1
// (or 401/403 with their HTTP status); paginated lists wrap
// {"items","total","page","limit"}; JSON numbers longer than 15 digits
// (snowflake IDs) serialize as strings to survive JavaScript's Number
// precision, mirroring Json::convertLongNumbersToString.
package envelope

import (
	"bytes"
	"encoding/json"
	"go.laravel.com/web"
	"net/http"
	"strings"
)

const (
	CodeSuccess      = 0
	CodeFail         = -1
	CodeUnauthorized = 401
	CodeForbidden    = 403

	MsgSuccess = "操作成功"
	MsgFail    = "操作失败"
)

// Success renders {"code":0,"msg":MsgSuccess,"data":data}.
func Success(data any) *web.Response {
	return render(CodeSuccess, MsgSuccess, data)
}

// SuccessMsg renders a success envelope with the message the PHP original
// passed to Json::success ("ok" on most endpoints, custom copy on others).
func SuccessMsg(msg string, data any) *web.Response {
	return render(CodeSuccess, msg, data)
}

// Fail renders {"code":-1,"msg":err} over HTTP 200, like Json::fail.
func Fail(err error) *web.Response {
	msg := MsgFail
	if err != nil {
		msg = err.Error()
	}

	return render(CodeFail, msg, nil)
}

// FailMsg renders a failure with an explicit message over HTTP 200.
func FailMsg(msg string) *web.Response {
	return render(CodeFail, msg, nil)
}

// FailCode renders a failure with a custom business code. 0 (or anything
// non-positive) corrects to -1 like Json::fail, and 401/403 also set the
// HTTP status so the front-end refresh flow recognizes them.
func FailCode(code int, msg string) *web.Response {
	if code <= 0 {
		code = CodeFail
	}

	res := render(code, msg, nil)
	switch code {
	case CodeUnauthorized:
		res = res.WithStatus(http.StatusUnauthorized)
	case CodeForbidden:
		res = res.WithStatus(http.StatusForbidden)
	}

	return res
}

// List renders the paginated payload the Vben vxe-table proxy expects:
// {"items":[...],"total":n,"page":n,"limit":n}.
func List(items any, total int64, page, limit int) *web.Response {
	data := map[string]any{"items": items, "total": total, "page": page, "limit": limit}

	return render(CodeSuccess, MsgSuccess, data)
}

func render(code int, msg string, data any) *web.Response {
	body := map[string]any{"code": code, "msg": msg}
	if data != nil {
		body["data"] = normalize(data)
	}

	return web.JSON(body)
}

// normalize marshals data and rewrites JSON numbers longer than 15 digits
// into strings so 19-digit snowflake IDs survive JavaScript Number
// precision. Keys are untouched, matching the PHP original.
func normalize(data any) any {
	raw, err := json.Marshal(data)
	if err != nil {
		return data
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var tree any
	if dec.Decode(&tree) != nil {
		return data
	}

	return convert(tree)
}

func convert(node any) any {
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			value[key] = convert(child)
		}

		return value
	case []any:
		for i, child := range value {
			value[i] = convert(child)
		}

		return value
	case json.Number:
		text := value.String()
		if len(text) > 15 && !strings.ContainsAny(text, ".eE") {
			return text
		}

		return value
	default:
		return node
	}
}

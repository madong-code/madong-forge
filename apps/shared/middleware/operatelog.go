package middleware

import (
	"encoding/json"
	"go.laravel.com/db"
	"go.laravel.com/web"
	svcadmin "madong/apps/admin/services/admin"
	"madong/core/foundation/jwt"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
	"time"
)

// OperateLog records mutating /adminapi requests into sys_operate_log after
// the handler completes. Logging is best-effort: a storage hiccup never
// changes the API response.
type OperateLog struct{}

// Handle runs the request and writes the log row.
func (OperateLog) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if r.Method != "POST" && r.Method != "PUT" && r.Method != "DELETE" && r.Method != "PATCH" {
		return res
	}

	logOperation(r, res)

	return res
}

func logOperation(r *web.Request, res *web.Response) {
	ctx := r.Context()

	var param any
	var body map[string]any
	if err := r.BindInto(&body); err == nil {
		param = body
	}
	paramJSON := truncate(string(marshal(param)), 4000)

	result := ""
	if res != nil && len(res.Body) > 0 {
		result = truncate(string(res.Body), 4000)
	}

	userName := ""
	if raw := jwt.UserID(r.Context()); raw != "" {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil {
			if admin, err := svcadmin.FindAdminByID(r.Context(), id); err == nil {
				userName = admin.UserName
			}
		}
	}

	now := time.Now().Unix()
	_ = db.Table("sys_operate_log").Insert(ctx, db.Values{
		"id":         snowflake.Next(),
		"name":       truncate(r.URL.Path, 50),
		"app":        "admin",
		"ip":         truncate(r.IP(), 255),
		"browser":    truncate(r.UserAgent(), 255),
		"url":        truncate(r.URL.RequestURI(), 500),
		"class_name": truncate(r.URL.Path, 500),
		"action":     truncate(r.Method+" "+r.URL.Path, 500),
		"method":     r.Method,
		"param":      paramJSON,
		"result":     result,
		"user_name":  truncate(userName, 50),
		"created_at": now,
		"updated_at": now,
	})
}

func marshal(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}

	return raw
}

func truncate(text string, max int) string {
	text = strings.TrimSpace(text)
	if len(text) > max {
		return text[:max]
	}

	return text
}

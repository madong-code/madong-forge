// Package audit implements the admin AI audit log endpoints ported from
// PHP plugin/ai/app/adminapi/controller/AuditController.php.
package audit

import (
	"encoding/json"
	"net/http"
	"strings"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/common"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

func failNotFound(r *web.Request, msg string) *web.Response {
	return common.FailCode(r, msg, 404).WithStatus(http.StatusNotFound)
}

func rowMap(v any) map[string]any {
	raw, _ := json.Marshal(v)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func displayActor(r *web.Request, item map[string]any) string {
	if actor := support.StrOf(item["actor_name"]); actor != "" {
		return actor
	}
	userID := support.Int64Of(item["user_id"])
	if userID <= 0 {
		return ""
	}
	userType := support.StrOf(item["user_type"])
	resolved := (support.AuditLogger{}).ResolveActorName(r.Context(),
		support.StrOf(item["channel"]), userType, userID)
	if resolved != "" {
		return resolved
	}
	if userType == "" {
		userType = "user"
	}
	return userType + "#" + support.StrOf(userID)
}

// Log answers GET /ai/audit/log.
func Log(r *web.Request) *web.Response {
	ctx := r.Context()
	q := aistore.Table("ai_audit_log")
	if action := strings.TrimSpace(r.URL.Query().Get("action")); action != "" {
		q = q.WhereContains("action", action)
	}
	if kw := strings.TrimSpace(r.URL.Query().Get("keyword")); kw != "" {
		q = q.WhereGroup(func(sub *aistore.Query) *aistore.Query {
			return sub.WhereLike("actor_name", "%"+kw+"%", false).
				OrWhereLike("action", "%"+kw+"%", false).
				OrWhereLike("target_id", "%"+kw+"%", false).
				OrWhereLike("ip", "%"+kw+"%", false)
		})
	}
	page, limit := common.Page(r, 20, 100)
	total, err := q.Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	rows, err := q.OrderByDesc("id").ForPage(page, limit).Get[models.AuditLog](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := rowMap(row)
		item["actor_name"] = displayActor(r, item)
		items = append(items, item)
	}
	return common.List(items, int64(total), page, limit)
}

// ActionOptions answers GET /ai/audit/action-options.
func ActionOptions(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", []map[string]string{
		{"value": "tool.", "label": "工具调用"},
		{"value": "command.", "label": "命令执行"},
		{"value": "action.", "label": "确认单操作"},
		{"value": "model.test", "label": "模型测试"},
		{"value": "sandbox.run", "label": "沙盒执行"},
	})
}

// Detail answers GET /ai/audit/detail.
func Detail(r *web.Request) *web.Response {
	ctx := r.Context()
	id := support.Int64Of(r.URL.Query().Get("id"))
	row, err := aistore.Table("ai_audit_log").WhereEq("id", id).First[models.AuditLog](ctx)
	if err != nil || row.ID == 0 {
		return failNotFound(r, "日志不存在")
	}
	item := rowMap(row)
	item["actor_name"] = displayActor(r, item)
	return envelope.SuccessMsg("ok", item)
}

// BatchDelete answers POST /ai/audit/batch-delete.
func BatchDelete(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	var raw []any
	if ids := support.SliceOf(in["ids"]); ids != nil {
		raw = ids
	} else if v, ok := in["ids"]; ok && v != nil {
		raw = []any{v}
	}
	seen := map[string]bool{}
	ids := make([]string, 0, len(raw))
	for _, entry := range raw {
		id := support.StrOf(entry)
		if id == "" || id == "0" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return common.FailCode(r, "请选择要删除的日志", 0)
	}
	deleted, err := aistore.Table("ai_audit_log").WhereIn("id", ids).Delete(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"deleted": deleted})
}

// Purge answers POST /ai/audit/purge.
func Purge(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	days := support.Int64Of(in["days"])
	if days < 1 || days > 3650 {
		return common.FailCode(r, "清理天数需在 1-3650 天之间", 0)
	}
	cutoff := support.NowUnix() - days*86400
	deleted, err := aistore.Table("ai_audit_log").WhereLt("created_at", cutoff).Delete(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"deleted": deleted, "days": days, "before": cutoff,
	})
}

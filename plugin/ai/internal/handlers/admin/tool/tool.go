// Package toolh exposes the admin tool management endpoints (PHP
// app/adminapi/controller/ToolController.php).
package toolh

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/core/foundation/snowflake"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/chat"
	"madong/plugin/ai/internal/service/common"
	aitool "madong/plugin/ai/internal/service/tool"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

// ToolList answers GET /ai/tool/list.
func ToolList(r *web.Request) *web.Response {
	defs := (aitool.Registry{}).All(r.Context())
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	kw := strings.TrimSpace(r.URL.Query().Get("keyword"))
	lowerKw := strings.ToLower(kw)
	items := []map[string]any{}
	for code, d := range defs {
		if kind != "" && d.Str("kind", "tool") != kind {
			continue
		}
		if lowerKw != "" && !strings.Contains(strings.ToLower(code), lowerKw) &&
			!strings.Contains(strings.ToLower(d.Str("name", "")), lowerKw) {
			continue
		}
		schema := any(map[string]any{})
		var decoded map[string]any
		if support.ParseJSON(d.Str("schema_json", "{}"), &decoded) == nil && decoded != nil {
			schema = decoded
		}
		items = append(items, map[string]any{
			"code": code, "name": d.Str("name", code),
			"kind": d.Str("kind", "tool"), "source": d.Str("source", "builtin"),
			"description": d.Str("description", ""), "risk_level": d.Int("risk_level", 0),
			"permission_code":  d.Str("permission_code", ""),
			"requires_confirm": d.Int("requires_confirm", 0),
			"surfaces":         d.Surfaces(), "status": d.Int("status", 1),
			"remark": d.Str("remark", ""), "schema": schema,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return support.StrOf(items[i]["kind"])+support.StrOf(items[i]["code"]) <
			support.StrOf(items[j]["kind"])+support.StrOf(items[j]["code"])
	})
	return envelope.SuccessMsg("ok", map[string]any{"items": items, "total": len(items)})
}

// ToolUpdate answers POST /ai/tool/update.
func ToolUpdate(r *web.Request) *web.Response {
	in := support.InputAll(r)
	code := support.StrOf(in["code"])
	reg := aitool.Registry{}
	def := reg.Get(r.Context(), code)
	if def == nil {
		return common.FailCode(r, "工具不存在", 404)
	}
	ctx := r.Context()
	row, err := aistore.Table("ai_tool").WhereEq("code", code).First[models.Tool](ctx)
	if err != nil || row.ID == 0 {
		now := support.NowUnix()
		row = models.Tool{
			ID: snowflake.Next(), Code: code, Name: def.Str("name", code),
			Kind: def.Str("kind", "tool"), Source: def.Str("source", "builtin"),
			Description:     def.Str("description", ""),
			SchemaJSON:      ptrString(def.Str("schema_json", "{}")),
			RiskLevel:       int64(def.Int("risk_level", 0)),
			PermissionCode:  def.Str("permission_code", ""),
			RequiresConfirm: int64(def.Int("requires_confirm", 0)),
			SurfacesJSON:    def.Str("surfaces_json", "[]"), Status: 1,
		}
		_ = aistore.Table("ai_tool").Insert(ctx, aistore.Values{
			"id": row.ID, "tenant_id": 0, "code": row.Code, "name": row.Name,
			"kind": row.Kind, "source": row.Source, "description": row.Description,
			"schema_json": row.SchemaJSON, "risk_level": row.RiskLevel,
			"permission_code": row.PermissionCode, "requires_confirm": row.RequiresConfirm,
			"surfaces_json": row.SurfacesJSON, "status": 1,
			"created_at": now, "updated_at": now,
		})
	}
	vals := aistore.Values{"updated_at": support.NowUnix()}
	if v, ok := in["status"]; ok && v != nil {
		vals["status"] = support.Int64Of(v)
	}
	if v, ok := in["risk_level"]; ok && v != nil {
		level := support.Int64Of(v)
		if level > row.RiskLevel {
			vals["risk_level"] = level
		}
	}
	if v, ok := in["requires_confirm"]; ok && v != nil {
		confirm := support.Int64Of(v)
		if confirm > row.RequiresConfirm {
			vals["requires_confirm"] = confirm
		}
	}
	if surfaces, ok := in["surfaces"].([]any); ok && len(surfaces) > 0 {
		orig := map[string]bool{}
		for _, s := range def.Surfaces() {
			orig[s] = true
		}
		allowed := []string{}
		for _, s := range surfaces {
			name := support.StrOf(s)
			if orig[name] {
				allowed = append(allowed, name)
			}
		}
		if len(allowed) > 0 {
			raw, _ := json.Marshal(allowed)
			vals["surfaces_json"] = string(raw)
		}
	}
	if v, ok := in["remark"]; ok && v != nil {
		s := support.StrOf(v)
		r := []rune(s)
		if len(r) > 255 {
			s = string(r[:255])
		}
		vals["remark"] = s
	}
	_, err = aistore.Table("ai_tool").WhereEq("id", row.ID).Update(ctx, vals)
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

func ptrString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ToolTest answers POST /ai/tool/test. Execution runs in-process and writes
// the result to support.Store under ai:test:<request_id> (PHP RedisQueue).
func ToolTest(r *web.Request) *web.Response {
	in := support.InputAll(r)
	info := support.NewContext(r, "admin")
	requestID := support.RandomHex(16)
	args := support.MapOf(in["args"])
	payload := map[string]any{
		"code": support.StrOf(in["code"]), "args": args,
		"user_id": info.UserID, "channel": "admin", "surface": "admin",
		"actor_name": (support.AuditLogger{}).ResolveActorName(r.Context(), "admin", "admin", info.UserID),
		"ip":         info.IP, "user_agent": info.UserAgent,
	}
	go runToolTest(context.WithoutCancel(r.Context()), requestID, payload)
	return envelope.SuccessMsg("ok", map[string]any{"request_id": requestID})
}

func runToolTest(ctx context.Context, requestID string, payload map[string]any) {
	var result map[string]any
	started := time.Now()
	defer func() {
		if rec := recover(); rec != nil {
			result = map[string]any{"status": "failed", "error": support.Truncate(support.StrOf(rec), 200)}
		}
		raw, _ := json.Marshal(result)
		_ = support.Store(ctx).Set(ctx, "ai:test:"+requestID, string(raw), 120*time.Second)
	}()
	info := support.AiRequestContext{
		Channel: support.StrOf(payload["channel"]), UserType: "admin",
		UserID: support.Int64Of(payload["user_id"]), RequestID: requestID,
		IP: support.StrOf(payload["ip"]), UserAgent: support.StrOf(payload["user_agent"]),
	}
	tc := aitool.ToolContext{
		Channel: "admin", UserType: "admin", UserID: info.UserID,
		Surface: "admin", RequestID: requestID, ActorName: support.StrOf(payload["actor_name"]),
		Permissions: []string{"*"}, IP: info.IP, UserAgent: info.UserAgent,
	}
	res, err := (aitool.Executor{}).Execute(ctx, support.StrOf(payload["code"]),
		support.MapOf(payload["args"]), tc)
	var confirm *aitool.ConfirmationRequired
	if errors.As(err, &confirm) {
		result = map[string]any{"status": "failed", "error": "ai_tool_confirmation_required"}
		return
	}
	if err != nil {
		result = map[string]any{"status": "failed", "error": support.Truncate(err.Error(), 200)}
		return
	}
	result = map[string]any{
		"status": "done", "output": res, "duration_ms": time.Since(started).Milliseconds(),
	}
	_ = info
}

// ToolTestResult answers GET /ai/tool/test-result.
func ToolTestResult(r *web.Request) *web.Response {
	requestID := strings.TrimSpace(r.URL.Query().Get("request_id"))
	result := map[string]any{"status": "pending"}
	if requestID != "" {
		if raw, ok, _ := support.Store(r.Context()).Get(r.Context(), "ai:test:"+requestID); ok && raw != "" {
			var decoded map[string]any
			if json.Unmarshal([]byte(raw), &decoded) == nil && decoded != nil {
				result = decoded
			}
		}
	}
	return envelope.SuccessMsg("ok", result)
}

// ToolCommands answers GET /ai/tool/commands.
func ToolCommands(r *web.Request) *web.Response {
	items := []map[string]any{}
	for code, d := range (aitool.Registry{}).All(r.Context()) {
		if d.Str("kind", "") != "command" || d.Int("status", 1) != 1 {
			continue
		}
		items = append(items, map[string]any{
			"code": code, "name": d.Str("name", code),
			"description": d.Str("description", ""), "surfaces": d.Surfaces(),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return support.StrOf(items[i]["code"]) < support.StrOf(items[j]["code"])
	})
	return envelope.SuccessMsg("ok", map[string]any{"items": items})
}

// CommandExecute answers POST /ai/command/execute.
func CommandExecute(r *web.Request) *web.Response {
	in := support.InputAll(r)
	info := support.NewContext(r, "admin")
	tc := aitool.ToolContext{
		Channel: "admin", UserType: "admin", UserID: info.UserID, Surface: "admin",
		RequestID: info.RequestID, TenantID: info.TenantID,
		ActorName:   (support.AuditLogger{}).ResolveActorName(r.Context(), "admin", "admin", info.UserID),
		Permissions: []string{"*"}, IP: info.IP, UserAgent: info.UserAgent,
	}
	res, err := (aitool.Executor{}).Execute(r.Context(), support.StrOf(in["command"]),
		support.MapOf(in["args"]), tc)
	if err != nil {
		return chat.Fail(r, err)
	}
	data := res.Data
	if data == nil {
		data = map[string]any{}
	}
	kind := "message"
	if nav, _ := data["navigate"].(string); nav != "" {
		kind = "navigate"
	}
	var pathVal, label any
	if kind == "navigate" {
		pathVal = data["navigate"]
		label = data["navigate_label"]
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"kind": kind, "text": res.Summary,
		"path": pathVal, "label": label, "data": data,
	})
}

// ActionDecide answers POST /ai/action/decide.
func ActionDecide(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	data, err := chat.Decide(r.Context(), info, support.InputAll(r))
	if err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// ChatContinue answers POST /ai/chat/continue.
func ChatContinue(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	in := support.InputAll(r)
	in["permissions"] = []string{"*"}
	data, err := chat.Continue(r.Context(), info, in)
	if err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Package agent implements the admin API endpoints for AI experts, mirroring
// PHP plugin/ai/app/adminapi/controller/AgentController.php.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/core/foundation/snowflake"
	aicfg "madong/plugin/ai/internal/config"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/common"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

var codeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)

func strOf(v any) string {
	if v == nil {
		return ""
	}
	switch v.(type) {
	case map[string]any, []any:
		return ""
	}
	return strings.TrimSpace(support.StrOf(v))
}

func runeCut(s string, max int) string {
	r := []rune(s)
	if max <= 0 || len(r) <= max {
		return s
	}
	return string(r[:max])
}

func notFound(r *web.Request, msg string) *web.Response {
	return common.FailCode(r, msg, 404).WithStatus(404)
}

func present(a models.Agent) map[string]any {
	raw, _ := json.Marshal(a)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	var suggestions, toolCodes, kbIDs []any
	var params map[string]any
	_ = support.ParseJSON(support.StrOf(a.SuggestionsJSON), &suggestions)
	_ = support.ParseJSON(support.StrOf(a.ToolCodesJSON), &toolCodes)
	_ = support.ParseJSON(support.StrOf(a.KBIdsJSON), &kbIDs)
	_ = support.ParseJSON(support.StrOf(a.ParamsJSON), &params)
	if suggestions == nil {
		suggestions = []any{}
	}
	if toolCodes == nil {
		toolCodes = []any{}
	}
	if kbIDs == nil {
		kbIDs = []any{}
	}
	if params == nil {
		params = map[string]any{}
	}
	out["suggestions"] = suggestions
	out["tool_codes"] = toolCodes
	out["kb_ids"] = kbIDs
	out["params"] = params
	delete(out, "suggestions_json")
	delete(out, "tool_codes_json")
	delete(out, "kb_ids_json")
	delete(out, "params_json")
	return out
}

func decodeAnyArray(raw *string) []any {
	var arr []any
	_ = support.ParseJSON(support.StrOf(raw), &arr)
	return arr
}

func decodeAnyMap(raw *string) map[string]any {
	var m map[string]any
	_ = support.ParseJSON(support.StrOf(raw), &m)
	return m
}

func jsonOf(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fallback
	}
	return string(raw)
}

func enumValue(in map[string]any, key, existing, def string, allowed ...string) string {
	raw, ok := in[key]
	if !ok || raw == nil {
		if existing != "" {
			return existing
		}
		return def
	}
	val := support.StrOf(raw)
	for _, a := range allowed {
		if val == a {
			return val
		}
	}
	return def
}

func validateInput(ctx context.Context, in map[string]any, existing *models.Agent) (map[string]any, error) {
	name := strOf(in["name"])
	prompt := strOf(in["system_prompt"])
	if existing != nil {
		if _, ok := in["name"]; !ok {
			name = strings.TrimSpace(existing.Name)
		}
		if _, ok := in["system_prompt"]; !ok {
			prompt = strings.TrimSpace(existing.SystemPrompt)
		}
	}
	if n := utf8.RuneCountInString(name); n < 2 || n > 64 {
		return nil, errors.New("专家名称需 2-64 字")
	}
	if n := utf8.RuneCountInString(prompt); n < 10 || n > 20000 {
		return nil, errors.New("系统提示词需 10-20000 字")
	}
	modelID := support.Int64Of(in["model_id"])
	if modelID == 0 && existing != nil {
		modelID = existing.ModelID
	}
	if modelID > 0 {
		m, err := aistore.Table("ai_model").WhereEq("id", modelID).First[models.Model](ctx)
		if err != nil || m.ID == 0 {
			return nil, errors.New("绑定模型不存在")
		}
		caps := map[string]any{}
		_ = support.ParseJSON(support.StrOf(m.CapabilitiesJSON), &caps)
		if support.Int64Of(caps["embedding"]) == 1 {
			return nil, errors.New("ai_agent_model_invalid")
		}
	}
	getStr := func(key string) string {
		if v, ok := in[key]; ok {
			return strOf(v)
		}
		if existing != nil {
			switch key {
			case "avatar":
				return existing.Avatar
			case "description":
				return existing.Description
			case "greeting":
				return existing.Greeting
			}
		}
		return ""
	}
	suggestions := decodeAnyArray(ptrString(jsonOf(in["suggestions"], "")))
	if _, ok := in["suggestions"]; !ok && existing != nil {
		suggestions = decodeAnyArray(existing.SuggestionsJSON)
	}
	filtered := make([]any, 0, len(suggestions))
	for _, item := range suggestions {
		s := support.StrOf(item)
		if item == nil || s == "" || s == "0" || s == "false" {
			continue
		}
		filtered = append(filtered, item)
	}
	toolCodes := decodeAnyArray(ptrString(jsonOf(in["tool_codes"], "")))
	if _, ok := in["tool_codes"]; !ok && existing != nil {
		toolCodes = decodeAnyArray(existing.ToolCodesJSON)
	}
	kbIDs := decodeAnyArray(ptrString(jsonOf(in["kb_ids"], "")))
	if _, ok := in["kb_ids"]; !ok && existing != nil {
		kbIDs = decodeAnyArray(existing.KBIdsJSON)
	}
	params := decodeAnyMap(ptrString(jsonOf(in["params"], "")))
	if _, ok := in["params"]; !ok && existing != nil {
		params = decodeAnyMap(existing.ParamsJSON)
	}
	sortVal := support.Int64Of(in["sort"])
	if _, ok := in["sort"]; !ok && existing != nil {
		sortVal = existing.Sort
	}
	statusVal := support.Int64Of(in["status"])
	if _, ok := in["status"]; !ok {
		statusVal = 1
		if existing != nil {
			statusVal = existing.Status
		}
	}
	mode := ""
	surface := ""
	visibility := ""
	if existing != nil {
		mode, surface, visibility = existing.Mode, existing.Surface, existing.Visibility
	}
	return map[string]any{
		"name":             name,
		"avatar":           getStr("avatar"),
		"description":      getStr("description"),
		"system_prompt":    prompt,
		"greeting":         getStr("greeting"),
		"suggestions_json": jsonOf(filtered, "[]"),
		"model_id":         modelID,
		"tool_codes_json":  jsonOf(toolCodes, "[]"),
		"kb_ids_json":      jsonOf(kbIDs, "[]"),
		"params_json":      jsonOf(params, "{}"),
		"mode":             enumValue(in, "mode", mode, "chat", "chat", "task", "both"),
		"surface":          enumValue(in, "surface", surface, "both", "web", "admin", "both"),
		"visibility":       enumValue(in, "visibility", visibility, "public", "public", "login", "admin"),
		"sort":             sortVal,
		"status":           statusVal,
	}, nil
}

func ptrString(s string) *string { return &s }

// AgentList answers GET /ai/agent/list (permission ai:agent:list).
func AgentList(r *web.Request) *web.Response {
	ctx := r.Context()
	q := aistore.Table("ai_agent").WhereNull("deleted_at")
	kw := strings.TrimSpace(r.URL.Query().Get("keyword"))
	if kw != "" {
		q = q.WhereGroup(func(g *aistore.Query) *aistore.Query {
			return g.WhereLike("name", "%"+kw+"%", false).OrWhereLike("code", "%"+kw+"%", false)
		})
	}
	if surface := r.URL.Query().Get("surface"); surface != "" {
		q = q.WhereEq("surface", surface)
	}
	page, limit := common.Page(r, 20, 100)
	total, err := q.Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	rows, err := q.OrderBy("sort").OrderByDesc("id").Offset((page - 1) * limit).Limit(limit).
		Get[models.Agent](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, present(row))
	}
	return common.List(items, int64(total), page, limit)
}

// AgentDetail answers GET /ai/agent/detail (permission ai:agent:list).
func AgentDetail(r *web.Request) *web.Response {
	id := r.URL.Query().Get("id")
	row, err := aistore.Table("ai_agent").WhereEq("id", support.Int64Of(id)).WhereNull("deleted_at").
		First[models.Agent](r.Context())
	if err != nil || row.ID == 0 {
		return notFound(r, "专家不存在")
	}
	return envelope.SuccessMsg("ok", present(row))
}

// AgentCreate answers POST /ai/agent/create (permission ai:agent:create).
func AgentCreate(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	data, err := validateInput(ctx, in, nil)
	if err != nil {
		return common.Fail(r, err)
	}
	code := strOf(in["code"])
	if code == "" {
		code = "agent_" + support.RandomHex(4)[:8]
	} else if !codeRe.MatchString(code) {
		return common.FailCode(r, "编码格式不合法", 0)
	}
	exists, _ := aistore.Table("ai_agent").WhereEq("code", code).WhereNull("deleted_at").Exists(ctx)
	if exists {
		return common.FailCode(r, "编码已存在", 0)
	}
	adminID := support.NewContext(r, "admin").UserID
	now := support.NowUnix()
	id := snowflake.Next()
	vals := aistore.Values{
		"id": id, "code": code, "is_system": 0,
		"created_at": now, "updated_at": now, "created_by": adminID,
	}
	for k, v := range data {
		vals[k] = v
	}
	if err := aistore.Table("ai_agent").Insert(ctx, vals); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// AgentUpdate answers POST /ai/agent/update (permission ai:agent:update).
func AgentUpdate(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.Int64Of(in["id"])
	row, err := aistore.Table("ai_agent").WhereEq("id", id).WhereNull("deleted_at").First[models.Agent](ctx)
	if err != nil || row.ID == 0 {
		return notFound(r, "专家不存在")
	}
	data, err := validateInput(ctx, in, &row)
	if err != nil {
		return common.Fail(r, err)
	}
	if code, ok := in["code"]; ok && row.IsSystem != 1 {
		c := strOf(code)
		if !codeRe.MatchString(c) {
			return common.FailCode(r, "编码格式不合法", 0)
		}
		dup, _ := aistore.Table("ai_agent").WhereEq("code", c).WhereNe("id", id).WhereNull("deleted_at").Exists(ctx)
		if dup {
			return common.FailCode(r, "编码已存在", 0)
		}
		data["code"] = c
	}
	data["updated_at"] = support.NowUnix()
	if _, err := aistore.Table("ai_agent").WhereEq("id", id).Update(ctx, aistore.Values(data)); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// AgentToggle answers POST /ai/agent/toggle (permission ai:agent:update).
func AgentToggle(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.Int64Of(in["id"])
	row, err := aistore.Table("ai_agent").WhereEq("id", id).WhereNull("deleted_at").First[models.Agent](ctx)
	if err != nil || row.ID == 0 {
		return notFound(r, "专家不存在")
	}
	status := row.Status
	if _, ok := in["status"]; ok {
		status = support.Int64Of(in["status"])
	} else if status == 1 {
		status = 0
	} else {
		status = 1
	}
	if _, err := aistore.Table("ai_agent").WhereEq("id", id).Update(ctx, aistore.Values{
		"status": status, "updated_at": support.NowUnix(),
	}); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// AgentDelete answers DELETE /ai/agent/delete (permission ai:agent:delete).
func AgentDelete(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.Int64Of(in["id"])
	row, err := aistore.Table("ai_agent").WhereEq("id", id).WhereNull("deleted_at").First[models.Agent](ctx)
	if err != nil || row.ID == 0 {
		return notFound(r, "专家不存在")
	}
	if row.IsSystem == 1 {
		return common.FailCode(r, "系统预置专家不可删除", 0)
	}
	idStr := strconv.FormatInt(id, 10)
	suffix := idStr
	if len(suffix) > 6 {
		suffix = suffix[len(suffix)-6:]
	}
	now := support.NowUnix()
	if _, err := aistore.Table("ai_agent").WhereEq("id", id).Update(ctx, aistore.Values{
		"code": row.Code + "#del" + suffix, "deleted_at": now, "updated_at": now,
	}); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// AgentCopy answers POST /ai/agent/copy (permission ai:agent:create).
func AgentCopy(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	src, err := aistore.Table("ai_agent").WhereEq("id", support.Int64Of(in["id"])).WhereNull("deleted_at").
		First[models.Agent](ctx)
	if err != nil || src.ID == 0 {
		return notFound(r, "专家不存在")
	}
	raw, _ := json.Marshal(src)
	data := map[string]any{}
	_ = json.Unmarshal(raw, &data)
	for _, key := range []string{"id", "created_at", "updated_at", "deleted_at"} {
		delete(data, key)
	}
	now := support.NowUnix()
	id := snowflake.Next()
	data["id"] = id
	data["code"] = src.Code + "_copy_" + support.RandomHex(3)[:6]
	data["name"] = runeCut(src.Name+"（副本）", 64)
	data["is_system"] = 0
	data["created_at"] = now
	data["updated_at"] = now
	if err := aistore.Table("ai_agent").Insert(ctx, aistore.Values(data)); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// AgentPreview answers POST /ai/agent/preview (permission ai:agent:update).
func AgentPreview(r *web.Request) *web.Response {
	in := support.InputAll(r)
	content := strOf(in["content"])
	if content == "" || utf8.RuneCountInString(content) > 4000 {
		return common.FailCode(r, "预览内容需 1-4000 字", 0)
	}
	adminID := support.NewContext(r, "admin").UserID
	streamID := "preview:" + support.RandomHex(8)
	draft := support.MapOf(in["draft"])
	if len(draft) == 0 {
		draft = in
	}
	if strOf(draft["content"]) == "" {
		draft["content"] = content
	}
	queue := aicfg.Static().Queue.Agent
	if queue == "" {
		queue = "ai:agent"
	}
	raw, err := json.Marshal(map[string]any{
		"type": "agent_preview", "stream_id": streamID,
		"admin_id": adminID, "draft": draft,
	})
	if err != nil {
		return common.Fail(r, err)
	}
	if err := support.Store(r.Context()).RPush(r.Context(), queue, string(raw)); err != nil {
		return common.Fail(r, errors.New("ai_base_queue_failed"))
	}
	return envelope.SuccessMsg("ok", map[string]any{"stream_id": streamID})
}

// AgentPreviewResult answers GET /ai/agent/preview/result (permission ai:agent:update).
func AgentPreviewResult(r *web.Request) *web.Response {
	streamID := strings.TrimSpace(r.URL.Query().Get("stream_id"))
	raw, ok, err := support.Store(r.Context()).Get(r.Context(), "ai:preview:"+streamID)
	if err != nil || !ok || raw == "" {
		return envelope.SuccessMsg("ok", map[string]any{"status": "pending"})
	}
	var result map[string]any
	if json.Unmarshal([]byte(raw), &result) != nil || len(result) == 0 {
		result = map[string]any{"status": "pending"}
	}
	return envelope.SuccessMsg("ok", result)
}

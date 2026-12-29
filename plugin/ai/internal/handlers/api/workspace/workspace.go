// Package workspaceh implements the site-facing workspace bootstrap endpoint,
// mirroring PHP plugin/ai/app/api/controller/WorkspaceController.php.
package workspaceh

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	aicfg "madong/plugin/ai/internal/config"
	"madong/plugin/ai/internal/models"
	chatsvc "madong/plugin/ai/internal/service/chat"
	"madong/plugin/ai/internal/service/common"
	mcpsvc "madong/plugin/ai/internal/service/mcp"
	aset "madong/plugin/ai/internal/service/setting"
	aitool "madong/plugin/ai/internal/service/tool"
	"madong/plugin/ai/internal/service/workspace"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

func suggestions(raw *string) []any {
	var out []any
	_ = support.ParseJSON(support.StrOf(raw), &out)
	if out == nil {
		out = []any{}
	}
	return out
}

func decodeObject(raw string) map[string]any {
	out := map[string]any{}
	_ = support.ParseJSON(raw, &out)
	return out
}

func decodeDownloads(raw string) any {
	var list []any
	if json.Unmarshal([]byte(raw), &list) == nil && list != nil {
		return list
	}
	var obj map[string]any
	if json.Unmarshal([]byte(raw), &obj) == nil && obj != nil {
		return obj
	}
	return []any{}
}

func siteBrand(ctx context.Context) (string, string) {
	siteName, siteLogo := "", ""
	row, err := aistore.Table("sys_config").
		WhereEq("code", "site_setting").WhereEq("group_code", "default").
		First[struct {
		Content *string `db:"content"`
	}](ctx)
	if err == nil && row.Content != nil {
		site := map[string]any{}
		if json.Unmarshal([]byte(*row.Content), &site) == nil {
			siteName = support.StrOf(site["site_name"])
			siteLogo = support.StrOf(site["site_logo"])
		}
	}
	return siteName, siteLogo
}

func publicSettings(ctx context.Context, toolCount int) map[string]any {
	cfg := aset.PublicConfig(ctx, toolCount, len(aicfg.Static().Context))
	siteName, siteLogo := siteBrand(ctx)
	workbenchName := aset.Get(ctx, "workbench_name", "")
	workbenchLogo := aset.Get(ctx, "workbench_logo", "")
	if siteName == "" {
		siteName = workbenchName
	}
	if siteLogo == "" {
		siteLogo = workbenchLogo
	}
	cfg["site_name"] = siteName
	cfg["site_logo"] = siteLogo
	cfg["sandbox_enabled"] = aset.Get(ctx, "sandbox_enabled", "0")
	cfg["workbench_name"] = workbenchName
	cfg["workbench_logo"] = workbenchLogo
	cfg["workbench_subtitle"] = aset.Get(ctx, "workbench_subtitle", "AI 工作台")
	cfg["workbench_favicon"] = aset.Get(ctx, "workbench_favicon", "")
	return cfg
}

// Bootstrap answers GET /api/ai/workspace/bootstrap: the first-screen catalog
// for logged-in members or guests when guest_enabled=1. Unlike most API
// handlers, PHP bootstrap only requires guest_enabled for anonymous access
// (no x-visitor-id requirement).
func Bootstrap(r *web.Request) *web.Response {
	ctx := r.Context()
	info := support.NewContext(r, "web")
	guestEnabled := aset.Get(ctx, "guest_enabled", "0") == "1"
	memberID := info.UserID
	if info.UserType != "member" || memberID <= 0 {
		memberID = 0
	}
	if memberID <= 0 && !guestEnabled {
		return common.FailCode(r, "请先登录", 401)
	}
	user := map[string]any{}
	if memberID > 0 {
		type memberRow struct {
			ID       int64   `db:"id"`
			Nickname *string `db:"nickname"`
			Username string  `db:"username"`
			Avatar   *string `db:"avatar"`
		}
		member, err := aistore.Table("member").WhereEq("id", memberID).WhereNull("deleted_at").
			First[memberRow](ctx)
		if err != nil {
			return common.Fail(r, err)
		}
		nickname := support.StrOf(member.Nickname)
		if nickname == "" {
			nickname = member.Username
		}
		if nickname == "" {
			nickname = "会员" + strconv.FormatInt(memberID, 10)
		}
		user = map[string]any{
			"id":       strconv.FormatInt(memberID, 10),
			"nickname": nickname,
			"avatar":   support.StrOf(member.Avatar),
		}
	}
	agents, err := aistore.Table("ai_agent").WhereEq("status", 1).
		WhereIn("surface", []string{"web", "both"}).WhereNull("deleted_at").
		OrderBy("sort").Get[models.Agent](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	agentItems := make([]map[string]any, 0, len(agents))
	for _, a := range agents {
		if a.Visibility == "admin" || (a.Visibility == "login" && memberID <= 0) {
			continue
		}
		agentItems = append(agentItems, map[string]any{
			"id":          strconv.FormatInt(a.ID, 10),
			"code":        a.Code,
			"name":        a.Name,
			"avatar":      a.Avatar,
			"description": a.Description,
			"greeting":    a.Greeting,
			"suggestions": suggestions(a.SuggestionsJSON),
			"mode":        a.Mode,
			"model_id":    a.ModelID,
		})
	}
	modelsRows, err := aistore.Table("ai_model").WhereEq("status", 1).WhereEq("allow_web", 1).
		WhereNull("deleted_at").OrderByDesc("is_default").OrderBy("sort").
		Get[models.Model](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	modelItems := make([]map[string]any, 0, len(modelsRows))
	for _, m := range modelsRows {
		caps := decodeObject(m.CapabilitiesJSON)
		if support.Int64Of(caps["embedding"]) == 1 {
			continue
		}
		modelItems = append(modelItems, map[string]any{
			"id":           strconv.FormatInt(m.ID, 10),
			"name":         m.Name,
			"model_code":   m.ModelCode,
			"capabilities": caps,
		})
	}
	tasksRunning := 0
	if memberID > 0 {
		tasksRunning, err = aistore.Table("ai_task").WhereEq("user_type", "member").
			WhereEq("user_id", memberID).WhereNull("deleted_at").
			WhereIn("status", []string{"queued", "planning", "running"}).Count(ctx)
		if err != nil {
			return common.Fail(r, err)
		}
	}
	userType := "guest"
	if memberID > 0 {
		userType = "member"
	}
	toolCtx := aitool.ToolContext{
		Channel: "web", UserType: userType, UserID: memberID,
		VisitorID: info.VisitorID, Surface: "web", RequestID: info.RequestID,
		TenantID: info.TenantID,
	}
	defs := (aitool.Registry{}).ForSurface(ctx, "web", toolCtx, aitool.Options{})
	codes := make([]string, 0, len(defs))
	for code := range defs {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	tools := make([]map[string]any, 0, len(codes))
	for _, code := range codes {
		def := defs[code]
		name := def.Str("name", code)
		tools = append(tools, map[string]any{
			"code":        code,
			"name":        name,
			"description": def.Str("description", ""),
			"risk_level":  def.Int("risk_level", 0),
			"surfaces":    def.Surfaces(),
			"ui_hints":    map[string]any{},
		})
	}
	connectors := []map[string]any{}
	if memberID > 0 {
		connectors, err = (mcpsvc.Service{}).ListForOwner(ctx, "member", memberID, "")
		if err != nil {
			return common.Fail(r, err)
		}
	}
	catalog := workspace.Service{}
	settings := publicSettings(ctx, len(defs))
	settings["guest_enabled"] = "0"
	if guestEnabled {
		settings["guest_enabled"] = "1"
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"user":             user,
		"settings":         settings,
		"agents":           agentItems,
		"models":           modelItems,
		"tools":            tools,
		"domains":          chatsvc.Domains(),
		"connectors":       connectors,
		"menus":            catalog.Menus(ctx),
		"templates":        catalog.Templates(ctx),
		"teams":            catalog.Teams(ctx),
		"flow_templates":   catalog.FlowTemplates(ctx),
		"commands":         []any{},
		"default_agent_id": aset.Get(ctx, "default_agent_id", "0"),
		"counts":           map[string]any{"tasks_running": tasksRunning},
		"client": map[string]any{
			"min_version": aset.Get(ctx, "client_min_version", "1.0.0"),
			"downloads":   decodeDownloads(aset.Get(ctx, "client_downloads", "[]")),
		},
		"ws_url":    aset.Get(ctx, "ws_public_url", ""),
		"member_id": memberID,
	})
}

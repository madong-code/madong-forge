// Package agent implements the site-facing AI expert endpoints, mirroring PHP
// plugin/ai/app/api/controller/AgentController.php.
package agent

import (
	"strconv"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/common"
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

func agentItem(a models.Agent, withModel bool) map[string]any {
	item := map[string]any{
		"id":          strconv.FormatInt(a.ID, 10),
		"code":        a.Code,
		"name":        a.Name,
		"avatar":      a.Avatar,
		"description": a.Description,
		"greeting":    a.Greeting,
		"suggestions": suggestions(a.SuggestionsJSON),
		"mode":        a.Mode,
	}
	if withModel {
		item["model_id"] = a.ModelID
	}
	return item
}

// AgentList answers GET /api/ai/agent/list: active web agents visible to the
// current member/guest.
func AgentList(r *web.Request) *web.Response {
	memberID := support.NewContext(r, "web").UserID
	rows, err := aistore.Table("ai_agent").WhereEq("status", 1).
		WhereIn("surface", []string{"web", "both"}).WhereNull("deleted_at").
		OrderBy("sort").Get[models.Agent](r.Context())
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(rows))
	for _, a := range rows {
		if a.Visibility == "admin" || (a.Visibility == "login" && memberID <= 0) {
			continue
		}
		items = append(items, agentItem(a, false))
	}
	return envelope.SuccessMsg("ok", items)
}

// AgentTeams answers GET /api/ai/agent/teams.
func AgentTeams(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", map[string]any{"items": workspace.Teams(r.Context())})
}

// AgentDetail answers GET /api/ai/agent/detail.
func AgentDetail(r *web.Request) *web.Response {
	code := r.URL.Query().Get("code")
	a, err := aistore.Table("ai_agent").WhereEq("code", code).WhereEq("status", 1).
		WhereNull("deleted_at").First[models.Agent](r.Context())
	if err != nil || a.ID == 0 {
		return common.FailCode(r, "专家不存在", 404)
	}
	item := agentItem(a, false)
	delete(item, "mode")
	return envelope.SuccessMsg("ok", item)
}

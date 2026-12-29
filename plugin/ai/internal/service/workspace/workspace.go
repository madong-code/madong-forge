// Package workspace implements the site-facing catalog service for menus,
// templates, agent teams and flow templates, mirroring PHP
// plugin/ai/app/service/WorkspaceCatalogService.php.
package workspace

import (
	"context"
	"encoding/json"
	"strings"

	"go.laravel.com/db"
	"madong/plugin/ai/internal/models"
	aset "madong/plugin/ai/internal/service/setting"
	"madong/plugin/ai/internal/support"
)

// Service reads the front-end catalog with setting overrides taking precedence
// over the installed seed catalog.
type Service struct{}

// WorkspaceCatalogService is an alias matching the PHP service name.
type WorkspaceCatalogService = Service

// Menus returns the workspace menu catalog.
func Menus(ctx context.Context) []map[string]any { return (Service{}).Menus(ctx) }

// Templates returns the workspace home/panel template catalog.
func Templates(ctx context.Context) []map[string]any { return (Service{}).Templates(ctx) }

// Teams returns the enabled agent teams with their member details.
func Teams(ctx context.Context) []map[string]any { return (Service{}).Teams(ctx) }

// FlowTemplates returns the published flow templates.
func FlowTemplates(ctx context.Context) []map[string]any { return (Service{}).FlowTemplates(ctx) }

// Menus implements override > seeded menu templates.
func (Service) Menus(ctx context.Context) []map[string]any {
	if override := catalogOverride(ctx, "workspace_menus_json"); override != nil {
		return override
	}
	return fromTemplates(ctx, []string{"menu"})
}

// Templates implements override > seeded home/panel templates.
func (Service) Templates(ctx context.Context) []map[string]any {
	if override := catalogOverride(ctx, "workspace_templates_json"); override != nil {
		return override
	}
	return fromTemplates(ctx, []string{"home", "panel"})
}

// Teams returns active agent teams ordered by priority then ID.
func (Service) Teams(ctx context.Context) []map[string]any {
	rows, err := db.Table("ai_agent_team").WhereEq("status", 1).
		WhereNull("deleted_at").OrderBy("priority").OrderBy("id").
		Get[models.AgentTeam](ctx)
	if err != nil {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(rows))
	for _, team := range rows {
		codes := stringSlice(support.StrOf(team.MemberCodesJSON))
		members := []map[string]any{}
		if len(codes) > 0 {
			agents, err := db.Table("ai_agent").WhereIn("code", codes).
				WhereNull("deleted_at").Get[models.Agent](ctx)
			if err == nil {
				for _, a := range agents {
					members = append(members, map[string]any{"code": a.Code, "name": a.Name})
				}
			}
		}
		out = append(out, map[string]any{
			"id":          support.StrOf(team.ID),
			"code":        team.Code,
			"name":        team.Code,
			"name_i18n":   jsonObject(support.StrOf(team.NameJSON)),
			"description": "",
			"desc_i18n":   jsonObject(support.StrOf(team.DescJSON)),
			"icon":        team.Icon,
			"members":     members,
			"priority":    team.Priority,
		})
	}
	return out
}

// FlowTemplates returns flow rows marked as disabled templates.
func (Service) FlowTemplates(ctx context.Context) []map[string]any {
	rows, err := db.Table("ai_flow").WhereEq("is_template", 1).WhereEq("status", "disabled").
		WhereNull("deleted_at").OrderBy("id").Get[models.Flow](ctx)
	if err != nil {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(rows))
	for _, flow := range rows {
		graph := jsonObject(flow.GraphJSON)
		out = append(out, map[string]any{
			"id":           support.StrOf(flow.ID),
			"template_key": support.StrOf(flow.TemplateKey),
			"name":         flow.Name,
			"description":  flow.Description,
			"nodes_count":  len(sliceOf(graph["nodes"])),
		})
	}
	return out
}

func catalogOverride(ctx context.Context, key string) []map[string]any {
	raw := strings.TrimSpace(aset.Get(ctx, key, ""))
	if raw == "" {
		return nil
	}
	var decoded []map[string]any
	if json.Unmarshal([]byte(raw), &decoded) != nil {
		return nil
	}
	out := make([]map[string]any, 0, len(decoded))
	for _, item := range decoded {
		if support.StrOf(item["key"]) == "" {
			continue
		}
		out = append(out, normalizeItem(item))
	}
	return out
}

func fromTemplates(ctx context.Context, categories []string) []map[string]any {
	rows, err := db.Table("ai_template").WhereIn("category", categories).
		WhereEq("enabled", 1).WhereNull("deleted_at").
		OrderBy("priority").OrderBy("id").Get[models.Template](ctx)
	if err != nil {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		payload := jsonObject(support.StrOf(row.PayloadJSON))
		promptI18n := jsonObject(support.StrOf(row.PromptJSON))
		item := map[string]any{
			"key":         row.Key,
			"label":       row.Key,
			"label_i18n":  jsonObject(support.StrOf(row.NameJSON)),
			"prompt":      support.StrOf(promptI18n["zh-CN"]),
			"prompt_i18n": promptI18n,
			"desc":        "",
			"desc_i18n":   jsonObject(support.StrOf(row.DescJSON)),
			"domain":      row.Domain,
			"icon":        row.Icon,
			"color":       row.Color,
			"priority":    row.Priority,
			"enabled":     1,
		}
		for _, key := range []string{"view", "action", "group"} {
			if v := support.StrOf(payload[key]); v != "" {
				item[key] = v
			}
		}
		out = append(out, item)
	}
	return out
}

func normalizeItem(item map[string]any) map[string]any {
	key := support.StrOf(item["key"])
	label := support.StrOf(item["label"])
	if label == "" {
		label = key
	}
	domain := support.StrOf(item["domain"])
	if domain == "" {
		domain = "general"
	}
	enabled := int64(1)
	if v, ok := item["enabled"]; ok {
		enabled = support.Int64Of(v)
	}
	priority := int64(100)
	if v, ok := item["priority"]; ok {
		priority = support.Int64Of(v)
	}
	return map[string]any{
		"key":         key,
		"label":       label,
		"label_i18n":  objectOrEmpty(item["label_i18n"]),
		"prompt":      support.StrOf(item["prompt"]),
		"prompt_i18n": objectOrEmpty(item["prompt_i18n"]),
		"desc":        support.StrOf(item["desc"]),
		"desc_i18n":   objectOrEmpty(item["desc_i18n"]),
		"domain":      domain,
		"icon":        support.StrOf(item["icon"]),
		"color":       support.StrOf(item["color"]),
		"view":        nullableString(item["view"]),
		"action":      nullableString(item["action"]),
		"group":       nullableString(item["group"]),
		"priority":    priority,
		"enabled":     enabled,
	}
}

func objectOrEmpty(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func nullableString(v any) any {
	if v == nil {
		return nil
	}
	return support.StrOf(v)
}

func jsonObject(raw string) map[string]any {
	out := map[string]any{}
	_ = support.ParseJSON(raw, &out)
	return out
}

func stringSlice(raw string) []string {
	var out []string
	_ = support.ParseJSON(raw, &out)
	return out
}

func sliceOf(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

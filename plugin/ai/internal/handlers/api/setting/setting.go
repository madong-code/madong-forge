// Package settingh implements the site-facing public settings and desktop
// client configuration endpoints, mirroring PHP
// plugin/ai/app/api/controller/SettingController.php.
package settingh

import (
	"context"
	"encoding/json"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	aicfg "madong/plugin/ai/internal/config"
	aset "madong/plugin/ai/internal/service/setting"
	aitool "madong/plugin/ai/internal/service/tool"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

func jsonArray(raw string) []any {
	var out []any
	if json.Unmarshal([]byte(raw), &out) != nil || out == nil {
		return []any{}
	}
	return out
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

// Public answers GET /api/ai/setting/public (no login required).
func Public(r *web.Request) *web.Response {
	ctx := r.Context()
	toolCount := len((aitool.Registry{}).All(ctx))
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
	return envelope.SuccessMsg("ok", cfg)
}

// ClientConfig answers GET /api/ai/client/config (no login required).
func ClientConfig(r *web.Request) *web.Response {
	ctx := r.Context()
	return envelope.SuccessMsg("ok", map[string]any{
		"name":         "AI助手",
		"version":      "1.0.0",
		"min_version":  aset.Get(ctx, "client_min_version", "1.0.0"),
		"downloads":    jsonArray(aset.Get(ctx, "client_downloads", "[]")),
		"ws_url":       aset.Get(ctx, "ws_public_url", ""),
		"start_path":   "/ai/workspace",
		"announcement": "",
	})
}

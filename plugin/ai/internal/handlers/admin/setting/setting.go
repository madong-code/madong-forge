// Package setting implements the admin AI settings endpoints ported from
// PHP plugin/ai/app/adminapi/controller/SettingController.php.
package setting

import (
	"encoding/json"
	"errors"
	"sort"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/ai/internal/service/common"
	aset "madong/plugin/ai/internal/service/setting"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

func failField(r *web.Request, code, field string) *web.Response {
	res := common.Fail(r, errors.New(code))
	var body map[string]any
	if json.Unmarshal(res.Body, &body) == nil {
		body["data"] = map[string]any{"field": field}
		if raw, err := json.Marshal(body); err == nil {
			res.Body = raw
		}
	}
	return res
}

// Read answers GET /ai/setting/read.
func Read(r *web.Request) *web.Response {
	groups := aset.ReadForAdmin(r.Context())
	values := make(map[string]any, len(groups))
	for key, entry := range groups {
		if m, ok := entry.(map[string]any); ok {
			values[key] = m["value"]
		} else {
			values[key] = entry
		}
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"groups": groups,
		"values": values,
	})
}

// Update answers POST /ai/setting/update.
func Update(r *web.Request) *web.Response {
	data := support.InputAll(r)
	if nested, ok := data["values"].(map[string]any); ok {
		data = nested
	}
	operatorID := support.NewContext(r, "admin").UserID
	res := aset.Update(r.Context(), data, operatorID)
	if !support.BoolOf(res["ok"]) {
		return failField(r, support.StrOf(res["error"]), support.StrOf(res["field"]))
	}
	saved := []string{}
	if m, ok := res["saved"].(map[string]any); ok {
		for key := range m {
			saved = append(saved, key)
		}
		sort.Strings(saved)
	}
	return envelope.SuccessMsg("ok", map[string]any{"saved": saved})
}

// Meta answers GET /ai/setting/meta.
func Meta(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", aset.Meta(r.Context()))
}

// Brand answers GET /ai/setting/brand.
func Brand(r *web.Request) *web.Response {
	ctx := r.Context()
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
	return envelope.SuccessMsg("ok", map[string]any{
		"site_name":          siteName,
		"site_logo":          siteLogo,
		"workbench_subtitle": aset.Get(ctx, "workbench_subtitle", "AI 工作台"),
	})
}

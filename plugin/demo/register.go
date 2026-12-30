// Package demo is the demo example Go plugin's compile-time extension
// entry. Windows cannot dlopen Go plugins, so packages are registered through
// core/plugin before bootstrap applies them.
package demo

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	coreplugin "madong/core/plugin"
	"madong/plugin/demo/internal/enum"
	_ "madong/plugin/demo/internal/mcp"
	"madong/plugin/demo/internal/routes"
	svcn "madong/plugin/demo/internal/services/note"
	_ "madong/plugin/demo/resource/database/migrations"
)

//go:embed internal/lang/zh_CN/common.json
var zhCN []byte

//go:embed internal/lang/en/common.json
var en []byte

func init() {
	coreplugin.RegisterAdminRoutes(routes.Admin()...)
	coreplugin.RegisterAPIRoutes(routes.API()...)

	coreplugin.RegisterEnums(coreplugin.EnumRegistration{
		Code:    "plugin.demo.NoteStatus",
		Options: enum.NoteStatusOptions(),
		Aliases: []string{"sys_demo_note_status"},
	})

	coreplugin.RegisterTranslations(
		translation("demo", "zh_CN", "common", zhCN),
		translation("demo", "en", "common", en),
	)

	// 示例：插件声明多态审核关联（对应 PHP plugin/<key>/config/morph_map.php
	// + config/review.php），宿主审核列表/详情会自动识别 demo_note 类型。
	coreplugin.RegisterMorphMaps(coreplugin.MorphRegistration{
		PluginKey:  "demo",
		Alias:      "demo_note",
		Table:      "demo_notes",
		Label:      "便签审核",
		AutoSubmit: true,
		FieldMappings: map[string]coreplugin.MorphFieldMapping{
			"title":     {Type: "attribute", Source: "title", Fallback: "无标题便签"},
			"content":   {Type: "attribute", Source: "content", Fallback: "无内容"},
			"applicant": {Type: "attribute", Fallback: "匿名便签用户"},
		},
	})

	coreplugin.RegisterCommands(coreplugin.CommandRegistration{
		Name:        "demo:notes-count",
		Description: "查看示例插件 demo_notes 记录数",
		Run: func(ctx context.Context, _ []string) error {
			count, err := svcn.Count(ctx)
			if err != nil {
				return err
			}
			fmt.Printf("demo_notes: %d\n", count)
			return nil
		},
	})
}

func translation(key, locale, file string, raw []byte) coreplugin.TranslationRegistration {
	data := map[string]any{}
	_ = json.Unmarshal(raw, &data)
	return coreplugin.TranslationRegistration{
		PluginKey: key,
		Locale:    locale,
		File:      file,
		Data:      data,
	}
}

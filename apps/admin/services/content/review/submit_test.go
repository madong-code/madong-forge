package review_test

import (
	"context"
	"madong/apps/admin/services/content/review"
	"madong/apps/shared/morph"
	"madong/config"
	coreplugin "madong/core/plugin"
	"testing"
)

func TestReviewTypesAndMapReviewRowUseMorphRegistry(t *testing.T) {
	morph.Reset()
	t.Cleanup(morph.Reset)
	morph.Configure(config.LoadFrom(t.TempDir()).Review)
	morph.Register(coreplugin.MorphRegistration{
		PluginKey: "madong_demo",
		Alias:     "demo_note",
		Table:     "demo_notes",
		Label:     "便签审核",
		FieldMappings: map[string]coreplugin.MorphFieldMapping{
			"title":     {Type: "attribute", Source: "title", Fallback: "无标题便签"},
			"content":   {Type: "attribute", Source: "content", Fallback: "无内容"},
			"applicant": {Type: "attribute", Fallback: "匿名便签用户"},
		},
	})

	types := review.ReviewTypes(context.Background())
	foundPlugin := false
	for _, item := range types {
		if item["value"] == "demo_note" && item["label"] == "便签审核" {
			foundPlugin = true
		}
	}
	if !foundPlugin {
		t.Fatalf("plugin morph type missing from ReviewTypes: %+v", types)
	}

	// extra_data snapshot wins; display_name comes from the registered label.
	mapped := review.MapReviewRow(context.Background(), map[string]any{
		"id": int64(1), "reviewable_type": "demo_note", "reviewable_id": int64(2),
		"status":     int64(0),
		"extra_data": `{"title":"便签快照","content":"快照正文","applicant":"张三"}`,
	})
	if mapped["display_name"] != "便签审核" || mapped["morph_alias"] != "demo_note" {
		t.Fatalf("morph display fields = %v / %v", mapped["display_name"], mapped["morph_alias"])
	}
	if mapped["title"] != "便签快照" || mapped["applicant"] != "张三" {
		t.Fatalf("snapshot fields = %v / %v", mapped["title"], mapped["applicant"])
	}

	// Without extra_data, fallback mappings fill the display fields.
	empty := review.MapReviewRow(context.Background(), map[string]any{
		"id": int64(3), "reviewable_type": "demo_note", "reviewable_id": int64(4),
		"status": int64(0),
	})
	if empty["title"] != "无标题便签" || empty["applicant"] != "匿名便签用户" {
		t.Fatalf("fallback fields = %v / %v", empty["title"], empty["applicant"])
	}
}

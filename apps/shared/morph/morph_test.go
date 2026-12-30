package morph_test

import (
	"context"
	"madong/apps/shared/morph"
	"madong/config"
	coreplugin "madong/core/plugin"
	"testing"
)

func TestConfigureAndRegister(t *testing.T) {
	morph.Reset()
	t.Cleanup(morph.Reset)

	morph.Configure(config.LoadFrom(t.TempDir()).Review)
	if table, ok := morph.TableOf("member"); !ok || table != "member" {
		t.Fatalf("built-in member morph = %q, %v", table, ok)
	}
	if table, ok := morph.TableOf("admin"); !ok || table != "sys_admin" {
		t.Fatalf("built-in admin morph = %q, %v", table, ok)
	}
	if label := morph.LabelOf("comment"); label != "评论审核" {
		t.Fatalf("built-in comment label = %q", label)
	}
	if alias, ok := morph.AliasOfTable("sys_admin"); !ok || alias != "admin" {
		t.Fatalf("AliasOfTable(sys_admin) = %q, %v", alias, ok)
	}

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
	if table, ok := morph.TableOf("demo_note"); !ok || table != "demo_notes" {
		t.Fatalf("plugin demo_note morph = %q, %v", table, ok)
	}
	if label := morph.LabelOf("demo_note"); label != "便签审核" {
		t.Fatalf("plugin label = %q", label)
	}
	if alias, ok := morph.AliasOfTable("demo_notes"); !ok || alias != "demo_note" {
		t.Fatalf("AliasOfTable(demo_notes) = %q, %v", alias, ok)
	}

	row := map[string]any{"title": "插件便签", "content": "便签正文"}
	if got := morph.ResolveField(context.Background(), "demo_note", "title", row); got != "插件便签" {
		t.Fatalf("title = %q", got)
	}
	if got := morph.ResolveField(context.Background(), "demo_note", "applicant", row); got != "匿名便签用户" {
		t.Fatalf("applicant = %q", got)
	}

	// Plugin callback mapping overrides attribute lookup.
	morph.Register(coreplugin.MorphRegistration{
		PluginKey: "madong_demo",
		Alias:     "demo_note",
		FieldMappings: map[string]coreplugin.MorphFieldMapping{
			"title": {Fallback: "无标题便签", Resolve: func(_ context.Context, r map[string]any) string {
				return "审核：" + morph.Value(r["title"])
			}},
		},
	})
	if got := morph.ResolveField(context.Background(), "demo_note", "title", row); got != "审核：插件便签" {
		t.Fatalf("callback title = %q", got)
	}
	if got := morph.ResolveField(context.Background(), "demo_note", "title", nil); got != "无标题便签" {
		t.Fatalf("nil row fallback = %q", got)
	}
}

package lang_test

import (
	"go.laravel.com/web"
	"madong/config"
	corelang "madong/core/lang"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestDetectLocale(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"", "zh_CN"},
		{"zh-CN,zh;q=0.9,en;q=0.8", "zh_CN"},
		{"en-US,en;q=0.9", "en"},
		{"fr-FR,en;q=0.7,zh-CN;q=0.8", "fr"},
		{"fr-FR;q=0.5,en;q=0.7,zh-CN;q=0.9", "zh_CN"},
		{"de-DE", "de"},
	}
	for _, tc := range cases {
		r := &web.Request{Request: &http.Request{Header: http.Header{"Accept-Language": []string{tc.header}}}}
		if got := corelang.DetectLocale(r); got != tc.want {
			t.Errorf("DetectLocale(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}

func TestFrameworkTranslate(t *testing.T) {
	text, ok := corelang.Translate("zh_CN", "common.operation.success", nil)
	if !ok || text != "成功" {
		t.Fatalf("framework translate zh_CN = %q, %v", text, ok)
	}
	text, ok = corelang.Translate("en", "common.operation.success", nil)
	if !ok || text == "" {
		t.Fatalf("framework translate en = %q, %v", text, ok)
	}
	if _, ok := corelang.Translate("zh_CN", "common.missing.key", nil); ok {
		t.Fatal("missing key should not resolve")
	}
}

func TestAppTranslations(t *testing.T) {
	files := fstest.MapFS{
		"lang/zh_CN/messages.json": &fstest.MapFile{Data: []byte(`{"title":"安装向导"}`)},
		"lang/en/messages.json":    &fstest.MapFile{Data: []byte(`{"title":"Installer"}`)},
	}
	if err := corelang.RegisterAppTranslations("unit_install", files); err != nil {
		t.Fatal(err)
	}
	if text, ok := corelang.AppTranslate("zh_CN", "title", nil); !ok || text != "安装向导" {
		t.Fatalf("zh_CN app translate = %q, %v", text, ok)
	}
	if text, ok := corelang.AppTranslate("en", "title", nil); !ok || text != "Installer" {
		t.Fatalf("en app translate = %q, %v", text, ok)
	}
	if text, ok := corelang.AppTranslate("en", "messages.title", nil); !ok || text != "Installer" {
		t.Fatalf("en app file translate = %q, %v", text, ok)
	}
}

func TestPluginRuntimeTranslations(t *testing.T) {
	base := t.TempDir()
	t.Setenv("MADONG_PLUGIN_ROOT", "plugin")
	cfg := config.LoadFrom(base)

	pluginDir := filepath.Join(base, "plugin", "unit_demo")
	langDir := filepath.Join(pluginDir, "internal", "lang", "zh_CN")
	if err := os.MkdirAll(langDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pluginDir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "config", "installed.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(langDir, "common.json"), []byte(`{"hello":"插件你好"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	text, ok := corelang.Translate("zh_CN", "plugin.unit_demo.common.hello", nil)
	if !ok || text != "插件你好" {
		t.Fatalf("plugin translate = %q, %v", text, ok)
	}
	sources := corelang.PluginSources("zh_CN")
	if sources["unit_demo"]["plugin.unit_demo.common.hello"] != "插件你好" {
		t.Fatalf("plugin sources = %#v", sources)
	}
	if cfg.Plugin.Root != "plugin" {
		t.Fatalf("config plugin root = %q", cfg.Plugin.Root)
	}
}

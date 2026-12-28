package plugin

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"go.laravel.com/web"
	svcplugin "madong/apps/admin/services/plugin"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	coreplugin "madong/core/plugin"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The develop surface (the PHP PluginDevelopController): scaffold CRUD over
// plugins/{key} packages plus the sys_plugin registry, the zip build, and
// the madong delegation (auth-info) pair. The PHP scaffold generated a PHP
// class tree; the Go packages are declarative, so the scaffold writes
// config/info.json + resource/database/migrations/*.up.sql & *.down.sql
// (for runtime-installed packages; baked plugins may register Go migrations) +
// resource/database/seeders/*.json + resource/data/menu/admin.json + .gitignore.

// tinyPNG is a 1x1 transparent PNG used as the icon/cover placeholder.
const tinyPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

// DevelopIndex answers GET /plugin/develop.
func DevelopIndex(r *web.Request) *web.Response {
	var input struct {
		Page    int    `json:"page"`
		Limit   int    `json:"limit"`
		Keyword string `json:"keyword"`
	}
	if err := r.QueryInto(&input); err != nil {
		return envelope.Fail(err)
	}

	if input.Page <= 0 {
		input.Page = 1
	}

	if input.Limit <= 0 {
		input.Limit = 20
	}

	ctx := r.Context()
	engine := paths(r)
	items, total, err := svcplugin.DevelopList(ctx, engine, input.Page, input.Limit, input.Keyword)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.List(items, total, input.Page, input.Limit)
}

// DevelopShow answers GET /plugin/develop/{id}.
func DevelopShow(r *web.Request) *web.Response {
	row, err := svcplugin.DevelopRow(r.Context(), pathID(r))
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", row)
}

// DevelopStore answers POST /plugin/develop: scaffold the package and
// register the row.
func DevelopStore(r *web.Request) *web.Response {
	var input struct {
		Title   string `json:"title"`
		Key     string `json:"key"`
		Desc    string `json:"desc"`
		Version string `json:"version"`
		Author  string `json:"author"`
		Type    string `json:"type"`
		Icon    string `json:"icon"`
		Cover   string `json:"cover"`
	}
	if err := r.BindInto(&input); err != nil {
		return envelope.Fail(err)
	}

	key := strings.TrimSpace(input.Key)
	if key == "" {
		return envelope.FailMsg("插件标识不能为空")
	}

	if !validPluginKey(key) {
		return envelope.FailMsg("插件标识仅允许字母、数字、下划线和中划线")
	}

	engine := paths(r)
	if engine.Exists(key) {
		return envelope.FailMsg("插件目录已存在")
	}

	if err := scaffoldPackage(engine, input); err != nil {
		return envelope.Fail(err)
	}

	ctx := r.Context()
	now := time.Now().Unix()
	id, err := svcplugin.CreatePlugin(ctx, map[string]any{
		"title":       input.Title,
		"key":         key,
		"desc":        input.Desc,
		"author":      input.Author,
		"version":     defaultVersion(input.Version),
		"type":        defaultType(input.Type),
		"icon":        input.Icon,
		"cover":       input.Cover,
		"status":      1,
		"support_app": "admin",
		"created_at":  now,
		"updated_at":  now,
	})
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": fmt.Sprintf("%d", id)})
}

// DevelopUpdate answers PUT /plugin/develop/{id}: rewrite the manifest and
// refresh the registry row.
func DevelopUpdate(r *web.Request) *web.Response {
	var input struct {
		Title   string `json:"title"`
		Desc    string `json:"desc"`
		Version string `json:"version"`
		Author  string `json:"author"`
		Type    string `json:"type"`
		Icon    string `json:"icon"`
		Cover   string `json:"cover"`
	}
	if err := r.BindInto(&input); err != nil {
		return envelope.Fail(err)
	}

	ctx := r.Context()
	row, err := svcplugin.DevelopRow(ctx, pathID(r))
	if err != nil {
		return envelope.Fail(err)
	}

	engine := paths(r)
	manifest, err := coreplugin.LoadManifest(engine, row.Key)
	if err != nil {
		return envelope.Fail(err)
	}

	if input.Title != "" {
		manifest.Title = input.Title
	}

	if input.Desc != "" {
		manifest.Description = input.Desc
	}

	if input.Version != "" {
		manifest.Version = input.Version
	}

	if input.Author != "" {
		manifest.Author = input.Author
	}

	if input.Type != "" {
		manifest.Type = input.Type
	}

	if input.Icon != "" {
		manifest.Icon = input.Icon
	}

	if input.Cover != "" {
		manifest.Cover = input.Cover
	}

	if err := writeManifest(engine, row.Key, manifest); err != nil {
		return envelope.Fail(err)
	}

	values := crud.Values{"updated_at": time.Now().Unix()}
	for column, value := range map[string]any{
		"title":   input.Title,
		"desc":    input.Desc,
		"version": input.Version,
		"author":  input.Author,
		"type":    input.Type,
		"icon":    input.Icon,
		"cover":   input.Cover,
	} {
		if text, ok := value.(string); ok && text != "" {
			values[column] = text
		}
	}

	if err := svcplugin.UpdateByID(ctx, row.ID, values); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", nil)
}

// DevelopDestroy answers DELETE /plugin/develop/{id} and the batch form
// DELETE /plugin/develop: every id must resolve, installs block the delete
// (coreplugin.Delete enforces), and each failure aborts the run.
func DevelopDestroy(r *web.Request) *web.Response {
	ids := []int64{}
	if id := pathID(r); id > 0 {
		ids = append(ids, id)
	} else {
		var input struct {
			IDs []int64 `json:"ids"`
		}
		if err := r.BindInto(&input); err != nil {
			return envelope.Fail(err)
		}

		ids = input.IDs
	}

	if len(ids) == 0 {
		return envelope.FailMsg("请选择要删除的插件")
	}

	ctx := r.Context()
	engine := paths(r)
	deleted := []string{}
	for _, id := range ids {
		row, err := svcplugin.DevelopRow(ctx, id)
		if err != nil {
			return envelope.Fail(err)
		}

		if err := coreplugin.Delete(ctx, engine, row.Key); err != nil {
			return envelope.Fail(err)
		}

		deleted = append(deleted, row.Key)
	}

	return envelope.SuccessMsg("ok", map[string]any{"deleted_ids": deleted})
}

// DevelopBuild answers POST /plugin/develop/{id}/build (and /publish): pack
// plugin/{key} into storage/plugin/{key}.zip, write the release descriptor,
// and register the sys_plugin row so the package is installable from the
// published artifact.
func DevelopBuild(r *web.Request) *web.Response {
	ctx := r.Context()
	row, err := svcplugin.DevelopRow(ctx, pathID(r))
	if err != nil {
		return envelope.Fail(err)
	}

	engine := paths(r)
	if !engine.Exists(row.Key) {
		return envelope.FailMsg("目录中不存在此项插件")
	}

	release, err := coreplugin.Publish(ctx, engine, row.Key)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{
		"plugin_key":   release.PluginKey,
		"zip_path":     release.ZipPath,
		"has_frontend": release.HasFrontend,
		"release":      release,
	})
}

// AuthInfoShow answers GET /plugin/auth-info (the PHP
// PluginMadongAuthController::index): company/domain/auth_code only.
func AuthInfoShow(r *web.Request) *web.Response {
	cfg := coreplugin.LoadMarketConfig(r.Context())

	return envelope.SuccessMsg("ok", map[string]any{
		"company_name": orDash(cfg.CompanyName),
		"domain":       orDash(cfg.Domain),
		"auth_code":    cfg.AuthCode,
	})
}

// AuthInfoStore answers POST /plugin/auth-info: verify against the market,
// then persist (sys_config, hot-reloaded on every read).
func AuthInfoStore(r *web.Request) *web.Response {
	var input struct {
		AuthCode   string `json:"auth_code"`
		AuthSecret string `json:"auth_secret"`
	}
	if err := r.BindInto(&input); err != nil {
		return envelope.Fail(err)
	}

	if strings.TrimSpace(input.AuthCode) == "" || strings.TrimSpace(input.AuthSecret) == "" {
		return envelope.FailMsg("授权码和授权密钥不能为空")
	}

	ctx := r.Context()
	cfg := coreplugin.LoadMarketConfig(ctx)
	cfg.AuthCode = input.AuthCode
	cfg.AuthSecret = input.AuthSecret

	if err := coreplugin.VerifyAuthorization(ctx, cfg); err != nil {
		return envelope.Fail(err)
	}

	if err := coreplugin.SaveMarketConfig(ctx, cfg); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("授权配置已更新", nil)
}

// scaffoldPackage writes the declarative starter package.
func scaffoldPackage(engine coreplugin.Paths, input struct {
	Title   string `json:"title"`
	Key     string `json:"key"`
	Desc    string `json:"desc"`
	Version string `json:"version"`
	Author  string `json:"author"`
	Type    string `json:"type"`
	Icon    string `json:"icon"`
	Cover   string `json:"cover"`
}) error {
	internalDir := engine.InternalDir(input.Key)
	resourceDir := engine.ResourceDir(input.Key)
	templateAdmin := filepath.Join(resourceDir, "template", "admin")
	dirs := []string{
		engine.PluginDir(input.Key),
		engine.ConfigDir(input.Key),
		filepath.Join(engine.PluginDir(input.Key), "public"),
		filepath.Join(internalDir, "handlers", "admin", input.Key),
		filepath.Join(internalDir, "handlers", "api", input.Key),
		filepath.Join(internalDir, "services"),
		filepath.Join(internalDir, "shared"),
		filepath.Join(internalDir, "models"),
		filepath.Join(resourceDir, "database", "migrations"),
		filepath.Join(resourceDir, "database", "seeders"),
		filepath.Join(internalDir, "middleware"),
		filepath.Join(internalDir, "routes"),
		filepath.Join(internalDir, "commands"),
		filepath.Join(internalDir, "enum"),
		filepath.Join(internalDir, "lang", "zh_CN"),
		filepath.Join(internalDir, "lang", "en"),
		filepath.Join(resourceDir, "data", "menu"),
		filepath.Join(templateAdmin, "views", input.Key),
		filepath.Join(templateAdmin, "api"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	manifest := &coreplugin.Manifest{}
	manifest.Key = input.Key
	manifest.Title = input.Title
	manifest.Description = input.Desc
	manifest.Author = input.Author
	manifest.Version = defaultVersion(input.Version)
	manifest.Type = defaultType(input.Type)
	manifest.Icon = ""
	manifest.Cover = ""
	if err := writeManifest(engine, input.Key, manifest); err != nil {
		return err
	}

	migrationBase := "0000_01_01_000000_create_" + input.Key
	migrationsDir := filepath.Join(resourceDir, "database", "migrations")
	stubs := map[string]string{
		engine.IgnorePath(input.Key):                                         "/config/installed.json\n",
		filepath.Join(migrationsDir, migrationBase+".up.sql"):                "-- " + input.Title + " 迁移：在此编写幂等建表语句（CREATE TABLE IF NOT EXISTS）\n",
		filepath.Join(migrationsDir, migrationBase+".down.sql"):              "-- " + input.Title + " 回滚：在此编写 DROP TABLE IF EXISTS 语句\n",
		filepath.Join(resourceDir, "database", "seeders", input.Key+".json"): "[]\n",
		filepath.Join(resourceDir, "data", "menu", "admin.json"):             "[]\n",
		filepath.Join(internalDir, "lang", "zh_CN", "common.json"):           "{}\n",
		filepath.Join(internalDir, "lang", "en", "common.json"):              "{}\n",
		filepath.Join(templateAdmin, "api", input.Key+".ts"): "" +
			"// " + input.Title + " API stubs\n" +
			"export async function ping() {\n  return [];\n}\n",
		filepath.Join(templateAdmin, "views", input.Key, "index.vue"): "" +
			"<template>\n  <div class=\"p-4\">" + input.Title + "</div>\n</template>\n\n" +
			"<script setup lang=\"ts\">\n// " + input.Title + " 视图入口\n</script>\n",
	}

	for path, content := range stubs {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return err
		}
	}

	for _, image := range []struct{ name, data string }{
		{"icon.png", input.Icon}, {"cover.png", input.Cover},
	} {
		if err := writeBase64Image(filepath.Join(engine.PluginDir(input.Key), "public", image.name), image.data); err != nil {
			return err
		}
	}

	return nil
}

// writeManifest serializes config/info.json with a stable shape.
func writeManifest(engine coreplugin.Paths, key string, manifest *coreplugin.Manifest) error {
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(engine.ManifestPath(key), raw, 0o644)
}

// writeBase64Image strips the data URI prefix; an empty payload writes the
// placeholder PNG.
func writeBase64Image(path, data string) error {
	if data == "" {
		data = tinyPNG
	}

	if prefix, found := cutDataPrefix(data); found {
		data = prefix
	}

	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return fmt.Errorf("图片数据解码失败: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	return os.WriteFile(path, raw, 0o644)
}

func cutDataPrefix(data string) (string, bool) {
	if index := strings.Index(data, "base64,"); index >= 0 {
		return data[index+len("base64,"):], true
	}

	return data, false
}

func validPluginKey(key string) bool {
	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}

	return key != ""
}

func defaultVersion(version string) string {
	if strings.TrimSpace(version) == "" {
		return "1.0.0"
	}

	return version
}

func defaultType(pluginType string) string {
	if strings.TrimSpace(pluginType) == "" {
		return "madong:app"
	}

	return pluginType
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}

	return value
}

// pathID reads the {id} route parameter as an int64 (0 when absent/invalid).
func pathID(r *web.Request) int64 {
	id, err := r.PathInt("id")
	if err != nil {
		return 0
	}

	return id
}

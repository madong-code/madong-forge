package plugin

import (
	"encoding/base64"
	"fmt"
	"go.laravel.com/web"
	svcplugin "madong/apps/admin/services/plugin"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	coreplugin "madong/core/plugin"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The develop surface (the PHP PluginDevelopController): scaffold CRUD over
// plugins/{key} packages plus the sys_plugin registry, the zip build, and
// the madong delegation (auth-info) pair. The PHP scaffold generated a PHP
// class tree; the Go scaffold mirrors plugin/madong_demo and writes
// register.go + install.go + config/info.json + versioned Go migrations under
// resource/database/migrations/*.go (no SQL files) + JSON seeders + menu JSON
// + admin frontend stubs + .gitignore.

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
		_ = os.RemoveAll(engine.PluginDir(key))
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
		_ = os.RemoveAll(engine.PluginDir(key))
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

	if err := svcplugin.WriteManifest(engine, row.Key, manifest); err != nil {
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
		filepath.Join(engine.PluginDir(input.Key), "tests"),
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
	manifest.Template = map[string]string{
		"admin": "template/admin/src/plugin",
		"web":   "template/web/app/plugin",
	}
	manifest.Uninstall.DropTables = true
	manifest.Uninstall.RemoveDeps = true
	if err := svcplugin.WriteManifest(engine, input.Key, manifest); err != nil {
		return err
	}

	pkg := goPackageName(input.Key)
	migrationBase := "0000_01_01_000000_create_" + input.Key + "_tables"
	migrationsDir := filepath.Join(resourceDir, "database", "migrations")
	stubs := map[string]string{
		engine.IgnorePath(input.Key):                                          "/config/installed.json\n",
		filepath.Join(engine.PluginDir(input.Key), "register.go"):             scaffoldRegisterGo(pkg, input.Key),
		filepath.Join(engine.PluginDir(input.Key), "install.go"):              scaffoldInstallGo(pkg, input.Key),
		filepath.Join(engine.PluginDir(input.Key), "tests", "plugin_test.go"): scaffoldTestGo(pkg, input.Key),
		filepath.Join(migrationsDir, migrationBase+".go"):                     scaffoldMigrationGo(input.Key, migrationBase),
		filepath.Join(resourceDir, "database", "seeders", input.Key+".json"):  "[]\n",
		filepath.Join(resourceDir, "data", "menu", "admin.json"):              "[]\n",
		filepath.Join(internalDir, "lang", "zh_CN", "common.json"):            "{}\n",
		filepath.Join(internalDir, "lang", "en", "common.json"):               "{}\n",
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
		if err := writeBase64Image(engine, filepath.Join(engine.PluginDir(input.Key), "public", image.name), image.data); err != nil {
			return err
		}
	}

	return nil
}

// scaffoldRegisterGo mirrors plugin/madong_demo/register.go: the compile-time
// extension entry that blank-imports Go migrations and registers translations.
func scaffoldRegisterGo(pkg, key string) string {
	return fmt.Sprintf(`// Package %s is the compile-time extension entry for plugin %s,
// mirroring plugin/madong_demo/register.go. It blank-imports the versioned Go
// migration package and registers compiled-in translations via core/plugin.
package %s

import (
	_ "embed"
	"encoding/json"

	coreplugin "madong/core/plugin"
	_ "madong/plugin/%s/resource/database/migrations"
)

//go:embed internal/lang/zh_CN/common.json
var zhCN []byte

//go:embed internal/lang/en/common.json
var en []byte

func init() {
	coreplugin.RegisterTranslations(
		translation(%q, "zh_CN", "common", zhCN),
		translation(%q, "en", "common", en),
	)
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
`, pkg, key, pkg, key, key, key)
}

// scaffoldInstallGo mirrors plugin/madong_demo/install.go (PHP Install.php
// counterpart): PHP-style lifecycle hooks with optional step overrides.
func scaffoldInstallGo(pkg, key string) string {
	return fmt.Sprintf(`// Package %s registers PHP-style install/uninstall hooks (the
// plugin/{key}/install.go counterpart) for %s. Every hook is optional; nil
// falls back to the core/plugin default implementation.
package %s

import (
	"context"

	"madong/core/foundation/sse"
	coreplugin "madong/core/plugin"
)

const pluginKey = %q

func init() {
	coreplugin.RegisterInstallHooks(coreplugin.InstallHooks{
		PluginKey: pluginKey,

		BeforeInstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress(pluginKey+": beforeInstall", 45, nil, "", nil, nil))
		},
		// Wrap the engine default instead of replacing it (PHP importPluginMenus).
		InstallMenus: func(ctx context.Context, p coreplugin.Paths, key string, send coreplugin.Sender) (int, error) {
			count, err := coreplugin.DefaultInstallMenus(ctx, p, key, send)
			if err == nil {
				err = send(sse.Progress(pluginKey+": 菜单注入完成", 62, map[string]any{"count": count}, "", nil, nil))
			}
			return count, err
		},
		AfterInstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress(pluginKey+": afterInstall", 96, nil, "", nil, nil))
		},
		BeforeUninstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress(pluginKey+": beforeUninstall", 15, nil, "", nil, nil))
		},
		// Wrap the engine default instead of replacing it (PHP deletePluginTemplates).
		UninstallTemplates: func(ctx context.Context, p coreplugin.Paths, key string, send coreplugin.Sender) error {
			if err := coreplugin.DefaultUninstallTemplates(ctx, p, key, send); err != nil {
				return err
			}
			return send(sse.Progress(pluginKey+": 模板清理完成", 58, nil, "", nil, nil))
		},
		AfterUninstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress(pluginKey+": afterUninstall", 92, nil, "", nil, nil))
		},
	})
}
`, pkg, key, pkg, key)
}

// scaffoldMigrationGo mirrors backend/database/migrations/*.go: a compile-time
// versioned migration registered with core/plugin from the migrations package.
func scaffoldMigrationGo(key, name string) string {
	return fmt.Sprintf(`// Package migrations defines compile-time versioned migrations for %s,
// mirroring backend/database/migrations/*.go and
// plugin/madong_demo/resource/database/migrations. register.go blank-imports
// this package so init() registers the migration with core/plugin.
package migrations

import (
	"context"

	coreplugin "madong/core/plugin"
)

const (
	pluginKey     = %q
	migrationName = %q
)

func init() {
	coreplugin.RegisterMigrations(coreplugin.MigrationRegistration{
		PluginKey: pluginKey,
		Name:      migrationName,
		Up:        up,
		Down:      down,
	})
}

// up applies this version. Implement DDL with go.laravel.com/schema:
//
//	return schema.Create(ctx, "%s_items", func(table *schema.Blueprint) {
//		table.Charset("utf8mb4")
//		table.BigInteger("id").Primary()
//		table.String("title").Length(128)
//	})
func up(_ context.Context) error {
	return nil
}

// down reverts this version, e.g. schema.DropIfExists(ctx, "%s_items").
func down(_ context.Context) error {
	return nil
}
`, key, key, name, key, key)
}

// scaffoldTestGo keeps plugin regression tests in a single tests/ directory
// instead of placing *_test.go files in every internal/ layer.
func scaffoldTestGo(pkg, key string) string {
	return fmt.Sprintf(`// Package %s_test keeps plugin regression tests in one place instead of
// scattering *_test.go files across every internal/ layer.
package %s_test

import (
	"testing"

	coreplugin "madong/core/plugin"
	_ "madong/plugin/%s"
)

func TestPluginRegistration(t *testing.T) {
	// go test runs with the working directory set to this tests/ package.
	engine := coreplugin.ResolvePaths("../../..")

	manifest, err := coreplugin.LoadManifest(engine, %q)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Key != %q {
		t.Fatalf("manifest key mismatch: got %%q, want %%q", manifest.Key, %q)
	}
	if got := coreplugin.MigrationsFor(%q); len(got) == 0 {
		t.Fatal("compiled-in Go migration not registered; check resource/database/migrations")
	}
	if _, ok := coreplugin.InstallHooksFor(%q); !ok {
		t.Fatal("install hooks not registered; check install.go")
	}
}
`, pkg, pkg, key, key, key, key, key, key)
}

// goPackageName derives a valid Go package identifier from a plugin key, which
// may contain hyphens or start with a digit.
func goPackageName(key string) string {
	var b strings.Builder
	for _, r := range key {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}

	name := b.String()
	if name == "" || (name[0] >= '0' && name[0] <= '9') || isGoKeyword(name) {
		name = "plugin_" + name
	}

	return name
}

func isGoKeyword(word string) bool {
	switch word {
	case "break", "case", "chan", "const", "continue", "default", "defer", "else",
		"fallthrough", "for", "func", "go", "goto", "if", "import", "interface",
		"map", "package", "range", "return", "select", "struct", "switch", "type", "var":
		return true
	}

	return false
}

// writeBase64Image writes the plugin icon/cover into public/. The develop
// form's Avatar uploader returns a public path such as
// "/upload/avatar/202612/xxx.png" rather than base64, so accept uploaded
// paths/URLs, data URIs and raw base64. Unreadable or invalid images fall
// back to tinyPNG so a decorative image never blocks plugin creation.
func writeBase64Image(engine coreplugin.Paths, path, data string) error {
	raw := decodeImageBytes(engine.Base, data)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	return os.WriteFile(path, raw, 0o644)
}

func decodeImageBytes(baseDir, data string) []byte {
	data = strings.TrimSpace(data)
	if data == "" {
		return mustTinyPNG()
	}

	if raw := readUploadedImage(baseDir, data); isImage(raw) {
		return raw
	}

	payload := cutDataPrefix(data)
	payload = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		case '-':
			return '+'
		case '_':
			return '/'
		default:
			return r
		}
	}, payload)
	if unescaped, err := url.QueryUnescape(payload); err == nil && unescaped != payload {
		payload = unescaped
	}
	if rem := len(payload) % 4; rem != 0 {
		payload += strings.Repeat("=", 4-rem)
	}

	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || !isImage(raw) {
		return mustTinyPNG()
	}

	return raw
}

// readUploadedImage resolves the /upload/... paths returned by the Avatar
// uploader (PUT /auth/profile/avatar) to files under storage/app/public.
func readUploadedImage(baseDir, data string) []byte {
	rel := data
	if strings.HasPrefix(data, "http://") || strings.HasPrefix(data, "https://") {
		u, err := url.Parse(data)
		if err != nil {
			return nil
		}
		rel = u.Path
	}

	rel = filepath.FromSlash(strings.TrimPrefix(rel, "/"))
	candidates := []string{}
	uploadPrefix := "upload" + string(filepath.Separator)
	switch {
	case strings.HasPrefix(rel, uploadPrefix):
		sub := strings.TrimPrefix(rel, uploadPrefix)
		candidates = append(candidates, filepath.Join(baseDir, "storage", "app", "public", sub))
	case strings.HasPrefix(rel, "storage"+string(filepath.Separator)):
		candidates = append(candidates, filepath.Join(baseDir, rel))
	}
	if filepath.IsAbs(data) {
		candidates = append(candidates, data)
	}

	for _, candidate := range candidates {
		if raw, err := os.ReadFile(candidate); err == nil {
			return raw
		}
	}

	return nil
}

func isImage(raw []byte) bool {
	return len(raw) > 0 && strings.HasPrefix(http.DetectContentType(raw), "image/")
}

func mustTinyPNG() []byte {
	raw, _ := base64.StdEncoding.DecodeString(tinyPNG)
	return raw
}

func cutDataPrefix(data string) string {
	if index := strings.Index(data, "base64,"); index >= 0 {
		return data[index+len("base64,"):]
	}

	return data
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

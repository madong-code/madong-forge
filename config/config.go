// Package config provides project-level defaults and override layering for
// madong-specific paths. Framework configuration (DB/JWT/LOG/CACHE) stays in
// .env and is loaded by go.laravel.com/config.
//
// Priority (lowest to highest):
//  1. config/*.json embedded defaults
//  2. optional config.local.json in the backend root
//  3. MADONG_* environment variables
package config

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed *.json
var defaults embed.FS

type PluginConfig struct {
	Mode          string `json:"mode"`
	Root          string `json:"root"`
	Runtime       string `json:"runtime"`
	AdminTemplate string `json:"admin_template"`
	WebTemplate   string `json:"web_template"`
	// Explicit flags mark local/env overrides so a plugin's manifest template
	// default cannot silently override deployment-level configuration.
	AdminTemplateOverride bool `json:"-"`
	WebTemplateOverride   bool `json:"-"`
}

type LangConfig struct {
	Default       string   `json:"default"`
	Locales       []string `json:"locales"`
	FrameworkRoot string   `json:"framework_root"`
	AdminLocales  []string `json:"admin_locales"`
	WebLocales    []string `json:"web_locales"`
}

type UploadConfig struct {
	Root string `json:"root"`
}

// TemplateDownloadConfig mirrors PHP config/install.php's download section
// and is embedded from config/install.json.
type TemplateDownloadConfig struct {
	DefaultBranch    string                           `json:"default_branch"`
	Method           string                           `json:"method"`
	Mirror           string                           `json:"mirror"`
	FallbackEnabled  bool                             `json:"fallback_enabled"`
	FallbackMirrors  []string                         `json:"fallback_mirrors"`
	ArchiveTemplates map[string]string                `json:"archive_templates"`
	Mirrors          map[string]DownloadMirrorConfig  `json:"mirrors"`
	AdminVariant     string                           `json:"admin_variant"`
	AdminVariants    map[string]DownloadVariantConfig `json:"admin_variants"`
	Templates        map[string]string                `json:"templates"`
	Extra            map[string]string                `json:"extra"`
}

type DownloadMirrorConfig struct {
	Label        string            `json:"label"`
	NoProxy      bool              `json:"no_proxy"`
	Repositories map[string]string `json:"repositories"`
}

type DownloadVariantConfig struct {
	Label string `json:"label"`
	Repo  string `json:"repo"`
}

// InstallEnvConfig controls environment detection and installation guards.
// Defaults keep install/uninstall/update available in deployed environments:
// only the read-only environment check is prevented from creating files/dirs
// outside the real install flow.
type InstallEnvConfig struct {
	Environment       string `json:"environment"`
	BasePath          string `json:"base_path"`
	AutoCreateDirs    *bool  `json:"auto_create_dirs"`
	AllowInProduction *bool  `json:"allow_in_production"`
}

// Mode resolves "development" or "production" from explicit config or APP_ENV.
// An empty/auto environment derives from APP_ENV: local, development, dev,
// testing or test mean development; everything else means production.
func (c InstallEnvConfig) Mode() string {
	switch strings.ToLower(strings.TrimSpace(c.Environment)) {
	case "development", "dev", "local", "testing", "test":
		return "development"
	case "production", "prod":
		return "production"
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))) {
	case "development", "dev", "local", "testing", "test":
		return "development"
	}
	return "production"
}

func (c InstallEnvConfig) IsDevelopment() bool { return c.Mode() == "development" }
func (c InstallEnvConfig) IsProduction() bool  { return c.Mode() == "production" }

// AutoCreateEnabled reports whether GET /install/environment may create
// missing directories and .env. Defaults to false.
func (c InstallEnvConfig) AutoCreateEnabled() bool {
	return c.AutoCreateDirs != nil && *c.AutoCreateDirs
}

// AllowsOperation reports whether install/uninstall/update may run in the
// current environment. Defaults to true so deployed environments never lose
// these capabilities unless explicitly disabled via config.
func (c InstallEnvConfig) AllowsOperation() bool {
	return c.IsDevelopment() || c.AllowInProduction == nil || *c.AllowInProduction
}

type InstallConfig struct {
	Env      InstallEnvConfig       `json:"env"`
	Download TemplateDownloadConfig `json:"download"`
}

// MCPConfig mirrors config/mcp.json and PHP config/mcp.php's MCP section.
// Pointer booleans let config.local.json explicitly turn embedded defaults off.
type MCPConfig struct {
	Enable        *bool            `json:"enable"`
	Endpoint      string           `json:"endpoint"`
	ServerName    string           `json:"server_name"`
	ServerVersion string           `json:"server_version"`
	Stateless     *bool            `json:"stateless"`
	Auth          MCPAuthConfig    `json:"auth"`
	Tools         map[string]bool  `json:"tools"`
	DBQuery       MCPDBQueryConfig `json:"db_query"`
}

type MCPAuthConfig struct {
	APIKey         *bool                        `json:"api_key"`
	JWT            *bool                        `json:"jwt"`
	AllowAnonymous *bool                        `json:"allow_anonymous"`
	APIKeys        map[string]MCPAPIKeyIdentity `json:"api_keys"`
}

type MCPAPIKeyIdentity struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

type MCPDBQueryConfig struct {
	AllowedPrefixes []string `json:"allowed_prefixes"`
}

func (c MCPConfig) Enabled() bool       { return c.Enable == nil || *c.Enable }
func (c MCPConfig) IsStateless() bool   { return c.Stateless != nil && *c.Stateless }
func (c MCPConfig) APIKeyEnabled() bool { return c.Auth.APIKey == nil || *c.Auth.APIKey }
func (c MCPConfig) JWTEnabled() bool    { return c.Auth.JWT == nil || *c.Auth.JWT }
func (c MCPConfig) AllowAnonymous() bool {
	return c.Auth.AllowAnonymous == nil || *c.Auth.AllowAnonymous
}

// ReviewFieldMapping mirrors PHP config/review.php's attribute/relation/callback
// field mapping entries used to render title/content/applicant for a review.
type ReviewFieldMapping struct {
	Type      string `json:"type"`
	Source    string `json:"source"`
	Attribute string `json:"attribute"`
	Fallback  string `json:"fallback"`
}

// ReviewTypeConfig describes one reviewable type in config/review.json.
type ReviewTypeConfig struct {
	Name          string                        `json:"name"`
	Table         string                        `json:"table"`
	AutoSubmit    bool                          `json:"auto_submit"`
	FieldMappings map[string]ReviewFieldMapping `json:"field_mappings"`
}

// ReviewConfig holds the built-in polymorphic map and review type definitions.
// Plugins append to it through core/plugin.RegisterMorphMaps.
type ReviewConfig struct {
	MorphMap             map[string]string             `json:"morph_map"`
	Types                map[string]ReviewTypeConfig   `json:"types"`
	DefaultFieldMappings map[string]ReviewFieldMapping `json:"default_field_mappings"`
	ScanPlugins          *bool                         `json:"scan_plugins"`
	IgnoredPlugins       []string                      `json:"ignored_plugins"`
}

func (c ReviewConfig) ScanPluginsEnabled() bool {
	return c.ScanPlugins == nil || *c.ScanPlugins
}

// PlaygroundConfig mirrors PHP config/playground.php: the demo/sandbox guard
// that blocks mutating requests on sensitive routes when PLAYGROUND_ENABLE is
// true. Disabled by default; an unset env var keeps it off.
type PlaygroundConfig struct {
	Enable       *bool               `json:"enable"`
	BypassUIDs   []int64             `json:"bypass_uids"`
	Methods      []string            `json:"methods"`
	Routes       []string            `json:"routes"`
	RouteMethods map[string][]string `json:"route_methods"`
	Message      string              `json:"message"`
}

func (c PlaygroundConfig) Enabled() bool { return c.Enable != nil && *c.Enable }

// RecycleBinConfig mirrors PHP config/recycle_bin.php: global defaults,
// per-table overrides/relations, and fields excluded from row snapshots.
type RecycleBinRelationConfig struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	RelatedTable string `json:"related_table"`
	ForeignKey   string `json:"foreign_key"`
	LocalKey     string `json:"local_key"`
}

type RecycleBinTableConfig struct {
	Enabled       *bool                      `json:"enabled"`
	ExcludeFields []string                   `json:"exclude_fields"`
	Relations     []RecycleBinRelationConfig `json:"relations"`
}

type RecycleBinDefaultConfig struct {
	Enabled     *bool  `json:"enabled"`
	Strategy    string `json:"strategy"`
	StorageDays int    `json:"storage_days"`
	AutoCleanup *bool  `json:"auto_cleanup"`
}

type RecycleBinConfig struct {
	Default       RecycleBinDefaultConfig          `json:"default"`
	Tables        map[string]RecycleBinTableConfig `json:"tables"`
	ExcludeFields []string                         `json:"exclude_fields"`
}

func (c RecycleBinConfig) EnabledFor(table string) bool {
	if override, ok := c.Tables[table]; ok && override.Enabled != nil {
		return *override.Enabled
	}
	return c.Default.Enabled == nil || *c.Default.Enabled
}

type Config struct {
	Plugin     PluginConfig     `json:"plugin"`
	Lang       LangConfig       `json:"lang"`
	Upload     UploadConfig     `json:"upload"`
	Install    InstallConfig    `json:"install"`
	MCP        MCPConfig        `json:"mcp"`
	Review     ReviewConfig     `json:"review"`
	Playground PlaygroundConfig `json:"playground"`
	RecycleBin RecycleBinConfig `json:"recycle_bin"`
	BasePath   string           `json:"-"`
}

var (
	mu      sync.RWMutex
	current = mustDefault()
)

func mustDefault() *Config {
	cfg, err := loadEmbedded()
	if err != nil {
		panic("config: embedded defaults: " + err.Error())
	}
	return cfg
}

func loadEmbedded() (*Config, error) {
	var cfg Config
	for _, name := range []string{"app.json", "install.json", "mcp.json"} {
		raw, err := defaults.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("config/%s: %w", name, err)
		}
	}
	// review.json is the review/morph config itself (PHP config/review.php),
	// so it unmarshals directly into cfg.Review instead of the root Config.
	if raw, err := defaults.ReadFile("review.json"); err == nil {
		if err := json.Unmarshal(raw, &cfg.Review); err != nil {
			return nil, fmt.Errorf("config/review.json: %w", err)
		}
	}
	// playground.json mirrors config/mcp.json: a wrapper key holding the
	// PHP config/playground.php section.
	if raw, err := defaults.ReadFile("playground.json"); err == nil {
		var wrapper struct {
			Playground PlaygroundConfig `json:"playground"`
		}
		if err := json.Unmarshal(raw, &wrapper); err != nil {
			return nil, fmt.Errorf("config/playground.json: %w", err)
		}
		cfg.Playground = wrapper.Playground
	}
	// recycle_bin.json mirrors PHP config/recycle_bin.php directly.
	if raw, err := defaults.ReadFile("recycle_bin.json"); err == nil {
		if err := json.Unmarshal(raw, &cfg.RecycleBin); err != nil {
			return nil, fmt.Errorf("config/recycle_bin.json: %w", err)
		}
	}
	return &cfg, nil
}

// Load resolves the embedded defaults, optional config.local.json and
// MADONG_* environment overrides, then stores the result for Get().
func Load() *Config {
	return LoadFrom("")
}

// LoadFrom resolves config with an explicit base path (used by tests).
func LoadFrom(base string) *Config {
	if base == "" {
		base, _ = os.Getwd()
	}
	cfg, err := loadEmbedded()
	if err != nil {
		panic("config: embedded defaults: " + err.Error())
	}
	cfg.BasePath = base

	if raw, err := os.ReadFile(filepath.Join(base, "config.local.json")); err == nil {
		var override Config
		if err := json.Unmarshal(raw, &override); err == nil {
			merge(cfg, &override)
		}
	}
	applyEnv(cfg)
	normalize(cfg)

	mu.Lock()
	current = cfg
	mu.Unlock()
	return cfg
}

// Get returns the active configuration without reloading disk.
func Get() *Config {
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// Abs resolves a configured path relative to the backend root.
func (c *Config) Abs(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	base := c.BasePath
	if base == "" {
		base, _ = os.Getwd()
	}
	return filepath.Join(base, filepath.FromSlash(p))
}

// WorkspaceRoot resolves the project root holding template/admin and
// template/web from a backend (or deployed application) root. Detection is
// based on the actual directory layout rather than the folder name, so the
// backend directory can be renamed freely.
//
//   - binary mode: templates, if any, stay inside the application root;
//   - self-contained layout (<base>/template exists): the application root;
//   - standard source layout: the parent of <base>, where template/ is a
//     sibling of the backend directory.
func WorkspaceRoot(base string, binary bool) string {
	if base == "" {
		base, _ = os.Getwd()
	}
	base = filepath.Clean(base)
	if binary {
		return base
	}
	if info, err := os.Stat(filepath.Join(base, "template")); err == nil && info.IsDir() {
		return base
	}
	return filepath.Dir(base)
}

// ProjectPath resolves a configured path relative to the workspace root that
// holds template/admin and template/web. In binary mode there is no sibling
// template/ project, so paths stay anchored inside the backend root instead of
// escaping to its parent.
func (c *Config) ProjectPath(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	root := WorkspaceRoot(c.BasePath, isBinaryMode(c))
	return filepath.Join(root, filepath.FromSlash(p))
}

// IsBinaryMode reports whether the configured plugin mode explicitly disables
// the source frontend projects. Auto detection lives in core/plugin.
func (c *Config) IsBinaryMode() bool {
	return isBinaryMode(c)
}

func isBinaryMode(cfg *Config) bool {
	if cfg == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(cfg.Plugin.Mode), "binary")
}

func merge(dst, src *Config) {
	if src.Plugin.Mode != "" {
		dst.Plugin.Mode = src.Plugin.Mode
	}
	if src.Plugin.Root != "" {
		dst.Plugin.Root = src.Plugin.Root
	}
	if src.Plugin.Runtime != "" {
		dst.Plugin.Runtime = src.Plugin.Runtime
	}
	if src.Plugin.AdminTemplate != "" {
		dst.Plugin.AdminTemplate = src.Plugin.AdminTemplate
		dst.Plugin.AdminTemplateOverride = true
	}
	if src.Plugin.WebTemplate != "" {
		dst.Plugin.WebTemplate = src.Plugin.WebTemplate
		dst.Plugin.WebTemplateOverride = true
	}
	if src.Lang.Default != "" {
		dst.Lang.Default = src.Lang.Default
	}
	if len(src.Lang.Locales) > 0 {
		dst.Lang.Locales = src.Lang.Locales
	}
	if src.Lang.FrameworkRoot != "" {
		dst.Lang.FrameworkRoot = src.Lang.FrameworkRoot
	}
	if len(src.Lang.AdminLocales) > 0 {
		dst.Lang.AdminLocales = src.Lang.AdminLocales
	}
	if len(src.Lang.WebLocales) > 0 {
		dst.Lang.WebLocales = src.Lang.WebLocales
	}
	if src.Upload.Root != "" {
		dst.Upload.Root = src.Upload.Root
	}
	mergeInstallEnv(&dst.Install.Env, &src.Install.Env)
	mergeDownload(&dst.Install.Download, &src.Install.Download)
	mergeMCP(&dst.MCP, &src.MCP)
	mergeReview(&dst.Review, &src.Review)
	mergePlayground(&dst.Playground, &src.Playground)
	mergeRecycleBin(&dst.RecycleBin, &src.RecycleBin)
}

func mergeRecycleBin(dst, src *RecycleBinConfig) {
	if src.Default.Enabled != nil {
		v := *src.Default.Enabled
		dst.Default.Enabled = &v
	}
	if src.Default.Strategy != "" {
		dst.Default.Strategy = src.Default.Strategy
	}
	if src.Default.StorageDays != 0 {
		dst.Default.StorageDays = src.Default.StorageDays
	}
	if src.Default.AutoCleanup != nil {
		v := *src.Default.AutoCleanup
		dst.Default.AutoCleanup = &v
	}
	if len(src.ExcludeFields) > 0 {
		dst.ExcludeFields = src.ExcludeFields
	}
	for table, override := range src.Tables {
		existing := dst.Tables[table]
		if override.Enabled != nil {
			v := *override.Enabled
			existing.Enabled = &v
		}
		if len(override.ExcludeFields) > 0 {
			existing.ExcludeFields = override.ExcludeFields
		}
		if len(override.Relations) > 0 {
			existing.Relations = override.Relations
		}
		if dst.Tables == nil {
			dst.Tables = map[string]RecycleBinTableConfig{}
		}
		dst.Tables[table] = existing
	}
}

func mergePlayground(dst, src *PlaygroundConfig) {
	if src.Enable != nil {
		v := *src.Enable
		dst.Enable = &v
	}
	if len(src.BypassUIDs) > 0 {
		dst.BypassUIDs = src.BypassUIDs
	}
	if len(src.Methods) > 0 {
		dst.Methods = src.Methods
	}
	if len(src.Routes) > 0 {
		dst.Routes = src.Routes
	}
	if len(src.RouteMethods) > 0 {
		if dst.RouteMethods == nil {
			dst.RouteMethods = map[string][]string{}
		}
		for pattern, methods := range src.RouteMethods {
			dst.RouteMethods[pattern] = methods
		}
	}
	if src.Message != "" {
		dst.Message = src.Message
	}
}

func mergeReview(dst, src *ReviewConfig) {
	mergeStringMap(&dst.MorphMap, src.MorphMap)
	for key, typ := range src.Types {
		if dst.Types == nil {
			dst.Types = map[string]ReviewTypeConfig{}
		}
		existing := dst.Types[key]
		if typ.Name != "" {
			existing.Name = typ.Name
		}
		if typ.Table != "" {
			existing.Table = typ.Table
		}
		if typ.AutoSubmit {
			existing.AutoSubmit = true
		}
		for field, mapping := range typ.FieldMappings {
			if existing.FieldMappings == nil {
				existing.FieldMappings = map[string]ReviewFieldMapping{}
			}
			existing.FieldMappings[field] = mapping
		}
		dst.Types[key] = existing
	}
	for field, mapping := range src.DefaultFieldMappings {
		if dst.DefaultFieldMappings == nil {
			dst.DefaultFieldMappings = map[string]ReviewFieldMapping{}
		}
		dst.DefaultFieldMappings[field] = mapping
	}
	if src.ScanPlugins != nil {
		v := *src.ScanPlugins
		dst.ScanPlugins = &v
	}
	for _, ignored := range src.IgnoredPlugins {
		found := false
		for _, cur := range dst.IgnoredPlugins {
			if cur == ignored {
				found = true
				break
			}
		}
		if !found {
			dst.IgnoredPlugins = append(dst.IgnoredPlugins, ignored)
		}
	}
}

func mergeMCP(dst, src *MCPConfig) {
	if src.Enable != nil {
		v := *src.Enable
		dst.Enable = &v
	}
	if src.Endpoint != "" {
		dst.Endpoint = src.Endpoint
	}
	if src.ServerName != "" {
		dst.ServerName = src.ServerName
	}
	if src.ServerVersion != "" {
		dst.ServerVersion = src.ServerVersion
	}
	if src.Stateless != nil {
		v := *src.Stateless
		dst.Stateless = &v
	}
	if src.Auth.APIKey != nil {
		v := *src.Auth.APIKey
		dst.Auth.APIKey = &v
	}
	if src.Auth.JWT != nil {
		v := *src.Auth.JWT
		dst.Auth.JWT = &v
	}
	if src.Auth.AllowAnonymous != nil {
		v := *src.Auth.AllowAnonymous
		dst.Auth.AllowAnonymous = &v
	}
	for key, identity := range src.Auth.APIKeys {
		if dst.Auth.APIKeys == nil {
			dst.Auth.APIKeys = map[string]MCPAPIKeyIdentity{}
		}
		dst.Auth.APIKeys[key] = identity
	}
	for key, enabled := range src.Tools {
		if dst.Tools == nil {
			dst.Tools = map[string]bool{}
		}
		dst.Tools[key] = enabled
	}
	if len(src.DBQuery.AllowedPrefixes) > 0 {
		dst.DBQuery.AllowedPrefixes = src.DBQuery.AllowedPrefixes
	}
}

func mergeInstallEnv(dst, src *InstallEnvConfig) {
	if src.Environment != "" {
		dst.Environment = src.Environment
	}
	if src.BasePath != "" {
		dst.BasePath = src.BasePath
	}
	if src.AutoCreateDirs != nil {
		v := *src.AutoCreateDirs
		dst.AutoCreateDirs = &v
	}
	if src.AllowInProduction != nil {
		v := *src.AllowInProduction
		dst.AllowInProduction = &v
	}
}

func mergeDownload(dst, src *TemplateDownloadConfig) {
	if src.DefaultBranch != "" {
		dst.DefaultBranch = src.DefaultBranch
	}
	if src.Method != "" {
		dst.Method = src.Method
	}
	if src.Mirror != "" {
		dst.Mirror = src.Mirror
	}
	if src.FallbackEnabled {
		dst.FallbackEnabled = true
	}
	if len(src.FallbackMirrors) > 0 {
		dst.FallbackMirrors = src.FallbackMirrors
	}
	if src.AdminVariant != "" {
		dst.AdminVariant = src.AdminVariant
	}
	mergeStringMap(&dst.ArchiveTemplates, src.ArchiveTemplates)
	mergeStringMap(&dst.Templates, src.Templates)
	mergeStringMap(&dst.Extra, src.Extra)
	for key, variant := range src.AdminVariants {
		if dst.AdminVariants == nil {
			dst.AdminVariants = map[string]DownloadVariantConfig{}
		}
		existing := dst.AdminVariants[key]
		if variant.Label != "" {
			existing.Label = variant.Label
		}
		if variant.Repo != "" {
			existing.Repo = variant.Repo
		}
		dst.AdminVariants[key] = existing
	}
	for name, mirror := range src.Mirrors {
		if dst.Mirrors == nil {
			dst.Mirrors = map[string]DownloadMirrorConfig{}
		}
		existing := dst.Mirrors[name]
		if mirror.Label != "" {
			existing.Label = mirror.Label
		}
		if mirror.NoProxy {
			existing.NoProxy = true
		}
		if len(mirror.Repositories) > 0 {
			if existing.Repositories == nil {
				existing.Repositories = map[string]string{}
			}
			for key, repo := range mirror.Repositories {
				existing.Repositories[key] = repo
			}
		}
		dst.Mirrors[name] = existing
	}
}

func mergeStringMap(dst *map[string]string, src map[string]string) {
	if len(src) == 0 {
		return
	}
	if *dst == nil {
		*dst = map[string]string{}
	}
	for key, value := range src {
		(*dst)[key] = value
	}
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("MADONG_PLUGIN_MODE"); v != "" {
		cfg.Plugin.Mode = v
	}
	if v := os.Getenv("MADONG_PLUGIN_ROOT"); v != "" {
		cfg.Plugin.Root = v
	}
	if v := os.Getenv("MADONG_PLUGIN_RUNTIME"); v != "" {
		cfg.Plugin.Runtime = v
	}
	if v := os.Getenv("MADONG_PLUGIN_ADMIN_TEMPLATE"); v != "" {
		cfg.Plugin.AdminTemplate = v
		cfg.Plugin.AdminTemplateOverride = true
	}
	if v := os.Getenv("MADONG_PLUGIN_WEB_TEMPLATE"); v != "" {
		cfg.Plugin.WebTemplate = v
		cfg.Plugin.WebTemplateOverride = true
	}
	if v := os.Getenv("MADONG_LANG_DEFAULT"); v != "" {
		cfg.Lang.Default = v
	}
	if v := os.Getenv("MADONG_LANG_LOCALES"); v != "" {
		cfg.Lang.Locales = splitList(v)
	}
	if v := os.Getenv("MADONG_UPLOAD_ROOT"); v != "" {
		cfg.Upload.Root = v
	}
	if v := os.Getenv("MADONG_INSTALL_ENVIRONMENT"); v != "" {
		cfg.Install.Env.Environment = v
	}
	if v := os.Getenv("MADONG_INSTALL_BASE_PATH"); v != "" {
		cfg.Install.Env.BasePath = v
	}
	if v := os.Getenv("MADONG_INSTALL_AUTO_CREATE_DIRS"); v != "" {
		cfg.Install.Env.AutoCreateDirs = boolPtr(truthy(v))
	}
	if v := os.Getenv("MADONG_INSTALL_ALLOW_IN_PRODUCTION"); v != "" {
		cfg.Install.Env.AllowInProduction = boolPtr(truthy(v))
	}
	if v := os.Getenv("MADONG_INSTALL_DOWNLOAD_BRANCH"); v != "" {
		cfg.Install.Download.DefaultBranch = v
	}
	if v := os.Getenv("MADONG_INSTALL_DOWNLOAD_METHOD"); v != "" {
		cfg.Install.Download.Method = v
	}
	if v := os.Getenv("MADONG_INSTALL_DOWNLOAD_MIRROR"); v != "" {
		cfg.Install.Download.Mirror = v
	}
	if v := os.Getenv("MADONG_INSTALL_ADMIN_VARIANT"); v != "" {
		cfg.Install.Download.AdminVariant = v
	}
	if v := os.Getenv("MADONG_INSTALL_DOWNLOAD_FALLBACK"); v != "" {
		cfg.Install.Download.FallbackEnabled = strings.EqualFold(v, "true") || v == "1"
	}
	if v := os.Getenv("MADONG_MCP_ENABLE"); v != "" {
		cfg.MCP.Enable = boolPtr(truthy(v))
	}
	if v := os.Getenv("MADONG_MCP_ENDPOINT"); v != "" {
		cfg.MCP.Endpoint = v
	}
	if v := os.Getenv("MADONG_MCP_STATELESS"); v != "" {
		cfg.MCP.Stateless = boolPtr(truthy(v))
	}
	if v := os.Getenv("MADONG_MCP_ALLOW_ANONYMOUS"); v != "" {
		cfg.MCP.Auth.AllowAnonymous = boolPtr(truthy(v))
	}
	if v := os.Getenv("MADONG_MCP_API_KEY"); v != "" {
		if cfg.MCP.Auth.APIKeys == nil {
			cfg.MCP.Auth.APIKeys = map[string]MCPAPIKeyIdentity{}
		}
		cfg.MCP.Auth.APIKeys[v] = MCPAPIKeyIdentity{Name: "env", Permissions: []string{"*"}}
	}
	if v := os.Getenv("MADONG_REVIEW_SCAN_PLUGINS"); v != "" {
		cfg.Review.ScanPlugins = boolPtr(truthy(v))
	}
	// PLAYGROUND_ENABLE matches the PHP config key verbatim so existing demo
	// deployments keep working; MADONG_PLAYGROUND_ENABLE is the prefixed alias.
	if v := firstEnv("MADONG_PLAYGROUND_ENABLE", "PLAYGROUND_ENABLE"); v != "" {
		cfg.Playground.Enable = boolPtr(truthy(v))
	}
}

// firstEnv returns the first non-empty value among names, in priority order.
func firstEnv(names ...string) string {
	for _, name := range names {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}

func boolPtr(v bool) *bool { return &v }

func truthy(v string) bool {
	return strings.EqualFold(strings.TrimSpace(v), "true") || strings.TrimSpace(v) == "1"
}

func normalize(cfg *Config) {
	if cfg.Plugin.Mode == "" {
		cfg.Plugin.Mode = "auto"
	}
	if cfg.Plugin.Root == "" {
		cfg.Plugin.Root = "plugin"
	}
	if cfg.Plugin.Runtime == "" {
		cfg.Plugin.Runtime = "storage/plugin"
	}
	if cfg.Lang.Default == "" {
		cfg.Lang.Default = "zh_CN"
	}
	if len(cfg.Lang.Locales) == 0 {
		cfg.Lang.Locales = []string{"zh_CN", "en"}
	}
	if cfg.Upload.Root == "" {
		cfg.Upload.Root = "storage/app/public"
	}
	e := &cfg.Install.Env
	if e.Environment == "" {
		e.Environment = "auto"
	}
	if e.AutoCreateDirs == nil {
		e.AutoCreateDirs = boolPtr(false)
	}
	if e.AllowInProduction == nil {
		e.AllowInProduction = boolPtr(true)
	}
	d := &cfg.Install.Download
	if d.DefaultBranch == "" {
		d.DefaultBranch = "main"
	}
	if d.Method == "" {
		d.Method = "git"
	}
	if d.Mirror == "" {
		d.Mirror = "github"
	}
	if d.AdminVariant == "" {
		d.AdminVariant = "single"
	}
	if d.FallbackMirrors == nil {
		d.FallbackMirrors = []string{"gitee", "gitcode"}
	}
	if d.ArchiveTemplates == nil {
		d.ArchiveTemplates = map[string]string{}
	}
	if d.Mirrors == nil {
		d.Mirrors = map[string]DownloadMirrorConfig{}
	}
	if d.AdminVariants == nil {
		d.AdminVariants = map[string]DownloadVariantConfig{}
	}
	if d.Templates == nil {
		d.Templates = map[string]string{}
	}
	if d.Extra == nil {
		d.Extra = map[string]string{}
	}
	m := &cfg.MCP
	if m.Enable == nil {
		m.Enable = boolPtr(true)
	}
	if m.Endpoint == "" {
		m.Endpoint = "/mcp"
	}
	if m.ServerName == "" {
		m.ServerName = "madong"
	}
	if m.ServerVersion == "" {
		m.ServerVersion = "1.0.0"
	}
	if m.Stateless == nil {
		m.Stateless = boolPtr(false)
	}
	if m.Auth.APIKey == nil {
		m.Auth.APIKey = boolPtr(true)
	}
	if m.Auth.JWT == nil {
		m.Auth.JWT = boolPtr(true)
	}
	if m.Auth.AllowAnonymous == nil {
		m.Auth.AllowAnonymous = boolPtr(true)
	}
	if m.Tools == nil {
		m.Tools = map[string]bool{}
	}
	if len(m.DBQuery.AllowedPrefixes) == 0 {
		m.DBQuery.AllowedPrefixes = []string{"sys_"}
	}
	r := &cfg.Review
	if r.MorphMap == nil {
		r.MorphMap = map[string]string{}
	}
	if r.Types == nil {
		r.Types = map[string]ReviewTypeConfig{}
	}
	if r.DefaultFieldMappings == nil {
		r.DefaultFieldMappings = map[string]ReviewFieldMapping{}
	}
	if r.IgnoredPlugins == nil {
		r.IgnoredPlugins = []string{}
	}
	p := &cfg.Playground
	if p.Enable == nil {
		p.Enable = boolPtr(false)
	}
	if len(p.BypassUIDs) == 0 {
		p.BypassUIDs = []int64{1}
	}
	if len(p.Methods) == 0 {
		p.Methods = []string{"PUT", "POST", "DELETE"}
	}
	if p.Message == "" {
		p.Message = "演示环境,不支持当前操作"
	}
}

func splitList(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Package plugin is the declarative plugin engine: it installs and uninstalls
// madong plugin packages (config/info.json + migrations + menu JSON + frontend
// source trees) and streams the SSE progress contract the PHP
// PluginInstallService / PluginUninstallService / PluginDependencyService
// generators produced.
//
// Standard package layout (new paths take precedence; legacy flat paths are
// still accepted as fallbacks):
//
//	backend/plugin/{key}/           the plugin package (source of truth)
//	  .gitignore                    ignore list used by git and release packing
//	  register.go                   optional compile-time extension registration
//	  config/
//	    config/info.json            plugin info / manifest (PHP config/info.php)
//	    installed.json              install marker (never packed into releases)
//	  resource/
//	    database/migrations/        compile-time Go migrations (preferred) or *.up.sql / *.down.sql
//	    database/seeders/           declarative *.json row seeds
//	    data/menu/admin.json
//	    template/{admin,web}/       -> template/admin/src/plugin/{key}
//	  public/                       static icons (icon.png, cover.png)
//	  internal/                     Go code root; compiler-enforced plugin boundary
//	    handlers/admin/<resource>/  admin presentation layer (/adminapi/*)
//	    handlers/api/<resource>/    site-facing presentation layer (/adminapi/web/*)
//	    services/ shared/           common application/domain layer (queries via models/database)
//	    models/                     data/infrastructure layer
//	    middleware/ routes/         entry layer, compiled into the host application
//	    commands/ jobs/ listeners/  parallel entries directly into services
//	    enum/ lang/{zh_CN,en}/      lang is read at runtime by core/lang (not merged)
//	  No dao/ or schema/ directory: services own queries, handlers own request parsing.
//	backend/storage/plugin/         trash/ backup/ temp/ dependency-usage.json
package plugin

import (
	"madong/config"
	"os"
	"path/filepath"
	"strings"
)

func anchored(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Join(p)
	}
	return filepath.Join(base, filepath.FromSlash(p))
}

// Paths anchors every engine location. Base is the Go backend root; Project is
// the workspace root holding the template/ frontend projects.
type Paths struct {
	Base    string // backend root, absolute
	Project string // template/ parent, absolute
}

// ResolvePaths derives the engine locations from the backend root.
func ResolvePaths(basePath string) Paths {
	if !filepath.IsAbs(basePath) {
		basePath, _ = filepath.Abs(basePath)
	}
	return Paths{Base: basePath, Project: filepath.Dir(basePath)}
}

func (p Paths) pluginDir(key string) string {
	return filepath.Join(anchored(p.Base, config.Get().Plugin.Root), key)
}

// PluginDir returns the package root of the named plugin.
func (p Paths) PluginDir(key string) string { return p.pluginDir(key) }

// InternalDir is the plugin's Go code and lang root. Go's internal visibility
// rule restricts imports of this tree to the plugin package itself; sibling
// plugins and the host must interact through core/plugin registrations.
func (p Paths) InternalDir(key string) string {
	return filepath.Join(p.pluginDir(key), "internal")
}

// legacyAppDir resolves the old PHP plugin layout kept only as a read fallback.
func (p Paths) legacyAppDir(key string) string {
	return filepath.Join(p.pluginDir(key), "app")
}

// ConfigDir holds plugin info (info.json) and runtime install state
// (installed.json), mirroring the PHP config/ directory.
func (p Paths) ConfigDir(key string) string { return filepath.Join(p.pluginDir(key), "config") }

// ResourceDir holds plugin menus and frontend templates at the package root.
func (p Paths) ResourceDir(key string) string {
	return filepath.Join(p.pluginDir(key), "resource")
}

// LangDir is the plugin backend translations directory (runtime read).
func (p Paths) LangDir(key, locale string) string {
	return filepath.Join(p.InternalDir(key), "lang", locale)
}

// DataDir is the plugin structured seed data root.
func (p Paths) DataDir(key string) string {
	return filepath.Join(p.ResourceDir(key), "data")
}

// firstOrPreferred picks the first existing file, falling back to the first
// (preferred/new-layout) candidate when none exists yet, so writes always go
// to config/ for new packages while legacy root-level files keep working.
func firstOrPreferred(candidates ...string) string {
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return candidates[0]
}

// ManifestPath prefers config/info.json (the PHP config/info.php counterpart),
// falling back to legacy config/plugin.json or root plugin.json packages.
func (p Paths) ManifestPath(key string) string {
	return firstOrPreferred(
		filepath.Join(p.ConfigDir(key), "info.json"),
		filepath.Join(p.ConfigDir(key), "plugin.json"),
		filepath.Join(p.pluginDir(key), "plugin.json"),
	)
}

func (p Paths) InstalledPath(key string) string {
	return firstOrPreferred(
		filepath.Join(p.ConfigDir(key), "installed.json"),
		filepath.Join(p.pluginDir(key), "installed.json"),
	)
}

// IgnorePath is the plugin's git/release ignore list.
func (p Paths) IgnorePath(key string) string {
	return filepath.Join(p.pluginDir(key), ".gitignore")
}

// firstExisting prefers the first present file, falling back to the legacy
// last candidate when no file exists yet (preserving legacy default paths).
func firstExisting(candidates ...string) string {
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return candidates[len(candidates)-1]
}

func firstExistingDir(candidates ...string) string {
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return c
		}
	}
	return candidates[len(candidates)-1]
}

// firstOrPreferredDir prefers the first (new-layout) directory when none of
// the candidates exists yet, matching firstOrPreferred for files.
func firstOrPreferredDir(candidates ...string) string {
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return c
		}
	}
	return candidates[0]
}

// DatabaseDir holds versioned plugin migrations and seeders.
func (p Paths) DatabaseDir(key string) string {
	return filepath.Join(p.ResourceDir(key), "database")
}

func (p Paths) MigrationsDir(key string) string {
	return filepath.Join(p.DatabaseDir(key), "migrations")
}

func (p Paths) SeedersDir(key string) string {
	return filepath.Join(p.DatabaseDir(key), "seeders")
}

func (p Paths) MenuPath(key string) string {
	return firstExisting(
		filepath.Join(p.DataDir(key), "menu", "admin.json"),
		filepath.Join(p.legacyAppDir(key), "resource", "data", "menu", "admin.json"),
		filepath.Join(p.pluginDir(key), "menu", "admin.json"),
	)
}

func (p Paths) AdminSourceDir(key string) string {
	return p.TemplateSourceDir(key, "admin", nil)
}

func (p Paths) WebSourceDir(key string) string {
	return p.TemplateSourceDir(key, "web", nil)
}

// TemplateSourceDir resolves the plugin-local frontend source for one endpoint.
// Manifest.Resource.Template overrides the default "resource/template" root.
func (p Paths) TemplateSourceDir(key, endpoint string, m *Manifest) string {
	root := "resource/template"
	if m != nil && strings.TrimSpace(m.Resource.Template) != "" {
		root = strings.Trim(m.Resource.Template, "/")
	}
	return firstOrPreferredDir(
		filepath.Join(p.pluginDir(key), filepath.FromSlash(root), endpoint),
		filepath.Join(p.legacyAppDir(key), "resource", "template", endpoint),
		filepath.Join(p.pluginDir(key), endpoint),
	)
}

// TemplateTargetDir resolves the deployment base for one endpoint. Manifest
// overrides take precedence over config/app.json's plugin.*_template defaults;
// the plugin key directory is always appended to the base.
func (p Paths) TemplateTargetDir(key, endpoint string, m *Manifest) string {
	cfg := config.Get().Plugin
	if endpoint == "web" && cfg.WebTemplateOverride {
		return p.WebTemplateDir(key)
	}
	if endpoint != "web" && cfg.AdminTemplateOverride {
		return p.AdminTemplateDir(key)
	}
	if m != nil {
		if override := strings.TrimSpace(m.Template[endpoint]); override != "" {
			return filepath.Join(anchored(p.Project, override), key)
		}
	}
	if endpoint == "web" {
		return p.WebTemplateDir(key)
	}
	return p.AdminTemplateDir(key)
}

// RuntimeDir is the writable plugin install workspace under storage/plugin.
func (p Paths) RuntimeDir() string { return anchored(p.Base, config.Get().Plugin.Runtime) }

func (p Paths) TrashDir() string { return filepath.Join(p.RuntimeDir(), "trash") }

func (p Paths) BackupDir() string { return filepath.Join(p.RuntimeDir(), "backup") }

func (p Paths) TempDir() string { return filepath.Join(p.RuntimeDir(), "temp") }

func (p Paths) ZipPath(key string) string {
	return filepath.Join(p.RuntimeDir(), key+".zip")
}

// ReleasePath holds the published package descriptor (version, sha256, ...).
func (p Paths) ReleasePath(key string) string {
	return filepath.Join(p.RuntimeDir(), key+".release.json")
}

func (p Paths) RegistryPath() string {
	return filepath.Join(p.RuntimeDir(), "dependency-usage.json")
}

// AdminTemplateDir is where the admin frontend tree lands.
func (p Paths) AdminTemplateDir(key string) string {
	return filepath.Join(anchored(p.Project, config.Get().Plugin.AdminTemplate), key)
}

// WebTemplateDir mirrors packageWeb: template/web/app/plugin/{key}.
func (p Paths) WebTemplateDir(key string) string {
	return filepath.Join(anchored(p.Project, config.Get().Plugin.WebTemplate), key)
}

// AdminPackageJSON is the admin frontend manifest the npm_require merge writes into.
func (p Paths) AdminPackageJSON() string {
	return filepath.Join(p.Project, "template", "admin", "package.json")
}

func (p Paths) WebPackageJSON() string {
	return filepath.Join(p.Project, "template", "web", "package.json")
}

// PublicAdminDir holds the prebuilt admin SPA served at /admin.
func (p Paths) PublicAdminDir() string {
	return filepath.Join(p.Base, "public", "admin")
}

// EnsureDirs creates the runtime workspace the engine writes into.
func (p Paths) EnsureDirs() error {
	for _, dir := range []string{p.RuntimeDir(), p.TrashDir(), p.BackupDir(), p.TempDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// Exists reports whether the plugin package directory is present.
func (p Paths) Exists(key string) bool {
	info, err := os.Stat(p.pluginDir(key))
	return err == nil && info.IsDir()
}

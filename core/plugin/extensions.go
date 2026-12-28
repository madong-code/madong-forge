package plugin

import (
	"context"
	"go.laravel.com/web"
	coreenums "madong/core/foundation/enums"
	"sort"
	"sync"
)

// Route group identifiers. Empty Group means admin for backward compatibility.
const (
	GroupAdmin = "admin"
	GroupAPI   = "api"
)

// RouteRegistration is a compile-time plugin route. Group selects the host
// application that mounts it: admin for /adminapi/* admin endpoints, api for
// /adminapi/web/* site-facing endpoints.
type RouteRegistration struct {
	Method     string
	Path       string
	Handler    web.Handler
	Permission string
	Group      string
}

// CommandRegistration is a compile-time plugin console command.
type CommandRegistration struct {
	Name        string
	Description string
	Run         func(ctx context.Context, args []string) error
}

// EventRegistration is a compile-time plugin event handler.
type EventRegistration struct {
	Name    string
	Handler func(ctx context.Context, payload any) error
}

// EnumRegistration attaches plugin-defined enum options to the registry.
type EnumRegistration struct {
	Code    string
	Options []coreenums.Option
	Aliases []string
}

// TranslationRegistration attaches compiled-in plugin translations under the
// plugin.<key>.* namespace without writing into the root lang/ directory.
type TranslationRegistration struct {
	PluginKey string
	Locale    string
	File      string
	Data      map[string]any
}

// MigrationRegistration is a compile-time plugin database migration. Name is
// the versioned migration base (without .go or legacy .up.sql suffix), recorded
// in the framework migrations table as "plugin:<PluginKey>:<Name>". Up/Down
// mirror db.Migration and schema.Blueprint functions used by database/migrations.
type MigrationRegistration struct {
	PluginKey string
	Name      string
	Up        func(context.Context) error
	Down      func(context.Context) error
}

// Extensions is the compiled-in plugin extension set (gfast boot/register +
// mounter pattern; Windows cannot dlopen Go plugins).
type Extensions struct {
	Routes       []RouteRegistration
	Commands     []CommandRegistration
	Events       []EventRegistration
	Enums        []EnumRegistration
	Translations []TranslationRegistration
	Migrations   []MigrationRegistration
}

var (
	extMu sync.Mutex
	ext   Extensions

	// baked records plugin keys whose Go packages are compiled into the
	// running binary. Kept separate from ext so ResetExtensions (tests) does
	// not erase the build-time baked key list.
	bakedMu sync.RWMutex
	baked   = map[string]bool{}
)

// MarkBaked declares plugin keys compiled into the current binary.
func MarkBaked(keys ...string) {
	bakedMu.Lock()
	defer bakedMu.Unlock()
	for _, key := range keys {
		if key != "" {
			baked[key] = true
		}
	}
}

// IsBaked reports whether the binary contains the plugin's Go extensions.
func IsBaked(key string) bool {
	bakedMu.RLock()
	defer bakedMu.RUnlock()
	return baked[key]
}

// BakedKeys returns the sorted list of plugin keys baked into the binary.
func BakedKeys() []string {
	bakedMu.RLock()
	defer bakedMu.RUnlock()
	out := make([]string, 0, len(baked))
	for key := range baked {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// RegisterRoutes appends compile-time admin plugin routes (kept for existing
// plugins; use RegisterAdminRoutes or RegisterAPIRoutes for explicit groups).
func RegisterRoutes(routes ...RouteRegistration) {
	RegisterAdminRoutes(routes...)
}

// RegisterAdminRoutes appends plugin routes mounted by the admin application.
func RegisterAdminRoutes(routes ...RouteRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	for _, r := range routes {
		if r.Group == "" {
			r.Group = GroupAdmin
		}
		ext.Routes = append(ext.Routes, r)
	}
}

// RegisterAPIRoutes appends plugin routes mounted by the front-end api application.
func RegisterAPIRoutes(routes ...RouteRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	for _, r := range routes {
		r.Group = GroupAPI
		ext.Routes = append(ext.Routes, r)
	}
}

// RoutesFor returns a snapshot of the plugin routes for one host group.
func RoutesFor(group string) []RouteRegistration {
	if group == "" {
		group = GroupAdmin
	}
	all := Collected().Routes
	out := make([]RouteRegistration, 0, len(all))
	for _, r := range all {
		g := r.Group
		if g == "" {
			g = GroupAdmin
		}
		if g == group {
			out = append(out, r)
		}
	}
	return out
}

// RegisterCommands appends compile-time plugin console commands.
func RegisterCommands(commands ...CommandRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	ext.Commands = append(ext.Commands, commands...)
}

// RegisterEvents appends compile-time plugin event handlers.
func RegisterEvents(events ...EventRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	ext.Events = append(ext.Events, events...)
}

// RegisterEnums appends compile-time plugin enum definitions.
func RegisterEnums(enums ...EnumRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	ext.Enums = append(ext.Enums, enums...)
}

// RegisterTranslations appends compile-time plugin translation bundles.
func RegisterTranslations(translations ...TranslationRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	ext.Translations = append(ext.Translations, translations...)
}

// RegisterMigrations appends compile-time plugin migrations.
func RegisterMigrations(migrations ...MigrationRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	ext.Migrations = append(ext.Migrations, migrations...)
}

// MigrationsFor returns one plugin's migrations sorted by version name.
func MigrationsFor(key string) []MigrationRegistration {
	all := Collected().Migrations
	out := make([]MigrationRegistration, 0, len(all))
	for _, m := range all {
		if m.PluginKey == key {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Collected returns a snapshot of all registered extensions.
func Collected() Extensions {
	extMu.Lock()
	defer extMu.Unlock()
	return Extensions{
		Routes:       append([]RouteRegistration(nil), ext.Routes...),
		Commands:     append([]CommandRegistration(nil), ext.Commands...),
		Events:       append([]EventRegistration(nil), ext.Events...),
		Enums:        append([]EnumRegistration(nil), ext.Enums...),
		Translations: append([]TranslationRegistration(nil), ext.Translations...),
		Migrations:   append([]MigrationRegistration(nil), ext.Migrations...),
	}
}

// ResetExtensions clears registrations (intended for tests).
func ResetExtensions() {
	extMu.Lock()
	defer extMu.Unlock()
	ext = Extensions{}
}

package plugin

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"sync"

	"go.laravel.com/web"
	coreenums "madong/core/foundation/enums"
	"madong/core/foundation/routeinfo"
	"reflect"
	"runtime"
)

// Route group identifiers. Empty Group means admin for backward compatibility.
const (
	GroupAdmin     = "admin"
	GroupAPI       = "api"
	GroupPublicAPI = "public_api"
)

// RouteRegistration is a compile-time plugin route. Group selects the host
// application that mounts it: admin for /adminapi/* admin endpoints, api for
// /adminapi/web/* site-facing endpoints, public_api for unprefixed /api/*
// endpoints mounted through Routes.Bare.
type RouteRegistration struct {
	Method     string
	Path       string
	Handler    web.Handler
	Permission string
	Group      string
}

// RawHandlerRegistration is an http.Handler mounted directly on the root HTTP
// server, for protocols web.Handler cannot express (such as WebSocket upgrades
// that need http.ResponseWriter).
type RawHandlerRegistration struct {
	Path    string
	Handler http.Handler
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

// MorphFieldMapping mirrors PHP config/review.php's attribute/relation/callback
// field mapping for title/content/applicant. Resolve is the Go callback form.
type MorphFieldMapping struct {
	Type      string
	Source    string
	Attribute string
	Fallback  string
	Resolve   func(ctx context.Context, row map[string]any) string
}

// MorphRegistration lets a plugin declare a polymorphic reviewable alias
// (reviewable_type stored in sys_review) together with its table, display
// label and optional field mappings. This is the Go equivalent of PHP
// plugin/<key>/config/morph_map.php + plugin/<key>/config/review.php.
type MorphRegistration struct {
	PluginKey     string
	Alias         string
	Table         string
	Label         string
	AutoSubmit    bool
	FieldMappings map[string]MorphFieldMapping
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
	RawHandlers  []RawHandlerRegistration
	CORSRules    []CORSRuleRegistration
	Commands     []CommandRegistration
	Events       []EventRegistration
	Enums        []EnumRegistration
	Translations []TranslationRegistration
	Migrations   []MigrationRegistration
	Morphs       []MorphRegistration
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
		registerRouteInfo(r)
		ext.Routes = append(ext.Routes, r)
	}
}

// RegisterAPIRoutes appends plugin routes mounted by the front-end api application.
func RegisterAPIRoutes(routes ...RouteRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	for _, r := range routes {
		r.Group = GroupAPI
		registerRouteInfo(r)
		ext.Routes = append(ext.Routes, r)
	}
}

// RegisterPublicAPIRoutes appends plugin routes mounted without the
// /adminapi prefix (e.g. /api/ai/* for standalone clients).
func RegisterPublicAPIRoutes(routes ...RouteRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	for _, r := range routes {
		r.Group = GroupPublicAPI
		registerRouteInfo(r)
		ext.Routes = append(ext.Routes, r)
	}
}

// registerRouteInfo publishes the route's full address, HTTP method, permission
// code and owning plugin key to the permission catalog. The plugin key comes
// from the handler's compiled package path (madong/plugin/<key>/...), so plugin
// route declarations need no extra metadata.
func registerRouteInfo(r RouteRegistration) {
	if r.Handler == nil || r.Path == "" {
		return
	}
	group := r.Group
	if group == "" {
		group = GroupAdmin
	}
	path := r.Path
	switch group {
	case GroupAdmin, GroupAPI:
		if !strings.HasPrefix(path, "/adminapi/") {
			path = "/adminapi" + path
		}
	case GroupPublicAPI:
		if !strings.HasPrefix(path, "/api/") {
			path = "/api" + path
		}
	default:
		return
	}
	routeinfo.Register(routeinfo.Entry{
		Method:    strings.ToUpper(r.Method),
		Path:      path,
		Code:      r.Permission,
		PluginKey: handlerPluginKey(r.Handler),
	})
}

func handlerPluginKey(handler web.Handler) string {
	fn := runtime.FuncForPC(reflect.ValueOf(handler).Pointer())
	if fn == nil {
		return ""
	}
	name := fn.Name()
	const prefix = "madong/plugin/"
	idx := strings.Index(name, prefix)
	if idx < 0 {
		return ""
	}
	rest := name[idx+len(prefix):]
	if end := strings.Index(rest, "/"); end > 0 {
		return rest[:end]
	}
	return ""
}

// RegisterRawHandlers appends http.Handler endpoints mounted directly on the
// root HTTP server (for WebSocket upgrades and other hijacked protocols).
func RegisterRawHandlers(handlers ...RawHandlerRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	ext.RawHandlers = append(ext.RawHandlers, handlers...)
}

// RegisterCORS declares a plugin's own CORS policy. The host serves all
// plugin rules through a single generic dispatcher, so adding a plugin never
// requires editing apps/shared/middleware or duplicating header lists there.
func RegisterCORS(rules ...CORSRuleRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	ext.CORSRules = append(ext.CORSRules, rules...)
}

// RegisterCORSPaths declares CORS path patterns with the default plugin CORS
// policy. Prefer RegisterCORS when custom request headers are needed.
func RegisterCORSPaths(paths ...string) {
	RegisterCORS(CORSRuleRegistration{Paths: paths})
}

// CORSRules returns a snapshot of plugin-declared CORS policies.
func CORSRules() []CORSRuleRegistration {
	return append([]CORSRuleRegistration(nil), Collected().CORSRules...)
}

// CORSPaths returns all path patterns declared by plugin CORS rules.
func CORSPaths() []string {
	var out []string
	for _, rule := range CORSRules() {
		out = append(out, rule.Paths...)
	}
	return out
}

// RawHandlersFor returns the raw handler matching path: an exact Path match
// wins, otherwise a Path ending in "/" matches every request under that
// prefix (WebSocket routes such as /app/{app_key} register "/app/").
func RawHandlersFor(path string) http.Handler {
	handlers := Collected().RawHandlers
	for _, h := range handlers {
		if h.Path == path {
			return h.Handler
		}
	}
	for _, h := range handlers {
		if strings.HasSuffix(h.Path, "/") && strings.HasPrefix(path, h.Path) {
			return h.Handler
		}
	}
	return nil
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

// RegisterMorphMaps appends compile-time polymorphic review mappings declared
// by plugins. Host bootstrap merges them on top of config/review.json.
func RegisterMorphMaps(regs ...MorphRegistration) {
	extMu.Lock()
	defer extMu.Unlock()
	ext.Morphs = append(ext.Morphs, regs...)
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
		RawHandlers:  append([]RawHandlerRegistration(nil), ext.RawHandlers...),
		CORSRules:    append([]CORSRuleRegistration(nil), ext.CORSRules...),
		Commands:     append([]CommandRegistration(nil), ext.Commands...),
		Events:       append([]EventRegistration(nil), ext.Events...),
		Enums:        append([]EnumRegistration(nil), ext.Enums...),
		Translations: append([]TranslationRegistration(nil), ext.Translations...),
		Migrations:   append([]MigrationRegistration(nil), ext.Migrations...),
		Morphs:       append([]MorphRegistration(nil), ext.Morphs...),
	}
}

// ResetExtensions clears registrations (intended for tests).
func ResetExtensions() {
	extMu.Lock()
	defer extMu.Unlock()
	ext = Extensions{}
}

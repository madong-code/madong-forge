// Package lang resolves request locales and loads framework plus plugin
// translation bundles. Framework translations come from the embedded root
// lang/{zh_CN,en}/*.json; installed plugin translations are read at runtime
// from plugin/<key>/internal/lang/{locale}/*.json under the plugin.<key>.* namespace
// and are never merged into the root lang/ directory.
package lang

import (
	"context"
	"encoding/json"
	"go.laravel.com/web"
	"madong/config"
	framework "madong/lang"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type contextKey struct{}

// NormalizeLocale maps BCP-47 language tags onto the framework locale codes.
func NormalizeLocale(raw string) string {
	tag := strings.TrimSpace(strings.Split(raw, ",")[0])
	tag = strings.TrimSpace(strings.Split(tag, ";")[0])
	tag = strings.ReplaceAll(tag, "-", "_")
	if tag == "" {
		return ""
	}
	base := strings.ToLower(strings.Split(tag, "_")[0])
	switch base {
	case "zh":
		return "zh_CN"
	case "en":
		return "en"
	default:
		return base
	}
}

// DetectLocale reads Accept-Language (honoring q weights) and falls back to
// the configured default locale.
func DetectLocale(r *web.Request) string {
	best, bestQ := "", -1.0
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		q := 1.0
		if tag, param, ok := strings.Cut(part, ";"); ok {
			tag = strings.TrimSpace(tag)
			for _, p := range strings.Split(param, ";") {
				p = strings.TrimSpace(p)
				if strings.HasPrefix(strings.ToLower(p), "q=") {
					if v, err := strconv.ParseFloat(strings.TrimPrefix(strings.ToLower(p), "q="), 64); err == nil {
						q = v
					}
				}
			}
			part = tag
		}
		locale := NormalizeLocale(part)
		if locale != "" && q > bestQ {
			best, bestQ = locale, q
		}
	}
	if best != "" {
		return best
	}
	return DefaultLocale()
}

// DefaultLocale returns the configured default framework locale.
func DefaultLocale() string {
	locale := config.Get().Lang.Default
	if locale == "" {
		return "zh_CN"
	}
	return locale
}

// WithLocale stores the resolved locale on ctx.
func WithLocale(ctx context.Context, locale string) context.Context {
	return context.WithValue(ctx, contextKey{}, locale)
}

// LocaleFromContext returns the locale stored by the Lang middleware.
func LocaleFromContext(ctx context.Context) string {
	if locale, ok := ctx.Value(contextKey{}).(string); ok && locale != "" {
		return locale
	}
	return DefaultLocale()
}

// SupportedLocales merges embedded framework locales with configured locales.
func SupportedLocales() []string {
	seen := map[string]bool{}
	for _, locale := range framework.Locales() {
		seen[locale] = true
	}
	for _, locale := range config.Get().Lang.Locales {
		seen[locale] = true
	}
	out := make([]string, 0, len(seen))
	for locale := range seen {
		out = append(out, locale)
	}
	sort.Strings(out)
	return out
}

// Translate resolves "file.dot.key" against embedded framework bundles and
// installed plugin bundles (plugin.<key>.<file>.<dot.key>).
func Translate(locale, key string, params map[string]string) (string, bool) {
	file, rest, ok := strings.Cut(key, ".")
	if !ok || file == "" || rest == "" {
		return "", false
	}
	path := strings.Split(rest, ".")

	if data, err := framework.Bundle(locale, file); err == nil {
		if value, ok := ResolveNested(data, path); ok {
			if text, ok := value.(string); ok {
				return applyParams(text, params), true
			}
		}
	}
	if locale != DefaultLocale() {
		if data, err := framework.Bundle(DefaultLocale(), file); err == nil {
			if value, ok := ResolveNested(data, path); ok {
				if text, ok := value.(string); ok {
					return applyParams(text, params), true
				}
			}
		}
	}

	// Application namespace: app.<app>.<file>.<dot.key>
	if file == "app" {
		parts := strings.Split(rest, ".")
		if len(parts) >= 3 {
			appName := parts[0]
			appFile := parts[1]
			if data, ok := AppBundle(appName, locale, appFile); ok {
				if value, ok := ResolveNested(data, parts[2:]); ok {
					if text, ok := value.(string); ok {
						return applyParams(text, params), true
					}
				}
			}
			if locale != DefaultLocale() {
				if data, ok := AppBundle(appName, DefaultLocale(), appFile); ok {
					if value, ok := ResolveNested(data, parts[2:]); ok {
						if text, ok := value.(string); ok {
							return applyParams(text, params), true
						}
					}
				}
			}
		}
	}

	// Plugin namespace: plugin.<key>.<file>.<dot.key>
	if file == "plugin" {
		parts := strings.Split(rest, ".")
		if len(parts) >= 3 {
			pluginKey := parts[0]
			pluginFile := parts[1]
			if data, ok := PluginBundle(pluginKey, locale, pluginFile); ok {
				if value, ok := ResolveNested(data, parts[2:]); ok {
					if text, ok := value.(string); ok {
						return applyParams(text, params), true
					}
				}
			}
		}
	}
	return "", false
}

// PluginBundle reads one translation file from an installed plugin's internal/lang.
func PluginBundle(pluginKey, locale, file string) (map[string]any, bool) {
	if pluginKey == "" || strings.ContainsAny(pluginKey, `/\`) || strings.ContainsAny(file, `/\`) {
		return nil, false
	}
	if data, ok := compiledPluginBundle(pluginKey, locale, file); ok {
		return data, true
	}
	root := config.Get().Abs(config.Get().Plugin.Root)
	if !isInstalled(filepath.Join(root, pluginKey)) {
		return nil, false
	}
	raw, err := os.ReadFile(filepath.Join(root, pluginKey, "internal", "lang", locale, file+".json"))
	if err != nil {
		return nil, false
	}
	var data map[string]any
	if json.Unmarshal(raw, &data) != nil {
		return nil, false
	}
	return data, true
}

// PluginLocales returns the locale codes found in installed plugins' internal/lang.
func PluginLocales() []string {
	seen := map[string]bool{}
	root := config.Get().Abs(config.Get().Plugin.Root)
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if !entry.IsDir() || !isInstalled(filepath.Join(root, entry.Name())) {
			continue
		}
		langDir := filepath.Join(root, entry.Name(), "internal", "lang")
		langs, err := os.ReadDir(langDir)
		if err != nil {
			continue
		}
		for _, lang := range langs {
			if lang.IsDir() {
				seen[NormalizeLocale(lang.Name())] = true
			}
		}
	}
	compiledMu.RLock()
	for key := range compiledBundles {
		seen[NormalizeLocale(key.locale)] = true
	}
	compiledMu.RUnlock()
	out := make([]string, 0, len(seen))
	for locale := range seen {
		out = append(out, locale)
	}
	sort.Strings(out)
	return out
}

// PluginSources returns all installed plugin translation files as flattened
// "plugin.<key>.<file>.<dot.key>" -> value maps for the requested locale.
func PluginSources(locale string) map[string]map[string]any {
	out := map[string]map[string]any{}
	root := config.Get().Abs(config.Get().Plugin.Root)
	entries, err := os.ReadDir(root)
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if !entry.IsDir() || !isInstalled(filepath.Join(root, entry.Name())) {
			continue
		}
		flat := map[string]any{}
		dir := filepath.Join(root, entry.Name(), "internal", "lang", locale)
		files, err := os.ReadDir(dir)
		if err == nil {
			for _, f := range files {
				if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
					continue
				}
				raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
				if err != nil {
					continue
				}
				var data map[string]any
				if json.Unmarshal(raw, &data) != nil {
					continue
				}
				fileKey := strings.TrimSuffix(f.Name(), ".json")
				Flatten(data, "plugin."+entry.Name()+"."+fileKey, flat)
			}
		}
		out[entry.Name()] = flat
	}

	// Compiled-in plugin translations (declared via RegisterTranslations).
	compiledMu.RLock()
	for key, data := range compiledBundles {
		if key.locale != locale {
			continue
		}
		if out[key.pluginKey] == nil {
			out[key.pluginKey] = map[string]any{}
		}
		Flatten(data, "plugin."+key.pluginKey+"."+key.file, out[key.pluginKey])
	}
	compiledMu.RUnlock()
	return out
}

// TranslateApp resolves a key strictly inside one application's own bundles.
func TranslateApp(app, locale, key string, params map[string]string) (string, bool) {
	if text, ok := Translate(locale, "app."+app+"."+key, params); ok {
		return text, true
	}
	return Translate(locale, "app."+app+".messages."+key, params)
}

// AppTranslate resolves a translation key against registered application-owned
// bundles (in application name order), falling back to the framework bundle.
func AppTranslate(locale, key string, params map[string]string) (string, bool) {
	for _, app := range RegisteredApps() {
		if text, ok := TranslateApp(app, locale, key, params); ok {
			return text, true
		}
	}
	return Translate(locale, key, params)
}

// AppSources returns flattened application-owned translation entries by app.
func AppSources(locale string) map[string]map[string]any {
	out := map[string]map[string]any{}
	compiledMu.RLock()
	defer compiledMu.RUnlock()
	for key, data := range compiledBundles {
		if key.app == "" || key.locale != locale {
			continue
		}
		namespace := "app." + key.app + "." + key.file
		if out[key.app] == nil {
			out[key.app] = map[string]any{}
		}
		Flatten(data, namespace, out[key.app])
	}
	return out
}

// FrameworkSources returns flattened framework translation entries by file.
func FrameworkSources(locale string) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, file := range framework.Files(locale) {
		data, err := framework.Bundle(locale, file)
		if err != nil {
			continue
		}
		flat := map[string]any{}
		Flatten(data, file, flat)
		out[file] = flat
	}
	return out
}

// Flatten collapses nested translation maps into dotted keys.
func Flatten(data map[string]any, prefix string, out map[string]any) {
	for key, value := range data {
		full := key
		if prefix != "" {
			full = prefix + "." + key
		}
		if nested, ok := value.(map[string]any); ok {
			Flatten(nested, full, out)
			continue
		}
		out[full] = value
	}
}

// ResolveNested walks a nested translation map by dotted path segments.
func ResolveNested(data map[string]any, path []string) (any, bool) {
	var current any = data
	for _, key := range path {
		nested, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = nested[key]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func isInstalled(dir string) bool {
	for _, path := range []string{
		filepath.Join(dir, "config", "installed.json"),
		filepath.Join(dir, "installed.json"),
	} {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func applyParams(text string, params map[string]string) string {
	for name, value := range params {
		text = strings.ReplaceAll(text, ":"+name, value)
	}
	return text
}

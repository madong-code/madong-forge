package lang

import (
	"encoding/json"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"
)

type translationKey struct {
	app       string
	pluginKey string
	locale    string
	file      string
}

var (
	compiledMu      sync.RWMutex
	compiledBundles = map[translationKey]map[string]any{}
)

// RegisterPluginTranslation attaches a compiled-in plugin translation bundle
// under the plugin.<key>.* namespace without writing to root lang/.
func RegisterPluginTranslation(pluginKey, locale, file string, data map[string]any) {
	compiledMu.Lock()
	defer compiledMu.Unlock()
	compiledBundles[translationKey{pluginKey: pluginKey, locale: locale, file: file}] = data
}

func compiledPluginBundle(pluginKey, locale, file string) (map[string]any, bool) {
	compiledMu.RLock()
	defer compiledMu.RUnlock()
	data, ok := compiledBundles[translationKey{pluginKey: pluginKey, locale: locale, file: file}]
	return data, ok
}

// RegisterAppTranslation attaches an application-owned translation bundle
// under the app.<app>.<file>.* namespace. Each application embeds its own
// lang/ directory and registers it during Package.Register.
func RegisterAppTranslation(app, locale, file string, data map[string]any) {
	compiledMu.Lock()
	defer compiledMu.Unlock()
	compiledBundles[translationKey{app: app, locale: locale, file: file}] = data
}

// RegisterAppTranslations walks an embedded lang/<locale>/*.json tree and
// registers every file under the app.<app>.<file>.* namespace.
func RegisterAppTranslations(app string, files fs.FS) error {
	if files == nil {
		return nil
	}
	return fs.WalkDir(files, "lang", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // no lang tree in this app
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		parts := strings.Split(strings.TrimPrefix(path.Clean(p), "lang/"), "/")
		if len(parts) != 2 {
			return nil
		}
		locale, file := parts[0], strings.TrimSuffix(parts[1], ".json")
		raw, err := fs.ReadFile(files, p)
		if err != nil {
			return err
		}
		var data map[string]any
		if json.Unmarshal(raw, &data) != nil {
			return nil
		}
		RegisterAppTranslation(app, NormalizeLocale(locale), file, data)
		return nil
	})
}

// AppBundle returns one application-owned translation file.
func AppBundle(app, locale, file string) (map[string]any, bool) {
	compiledMu.RLock()
	defer compiledMu.RUnlock()
	data, ok := compiledBundles[translationKey{app: app, locale: locale, file: file}]
	return data, ok
}

// RegisteredApps returns the application names that registered translations.
func RegisteredApps() []string {
	compiledMu.RLock()
	defer compiledMu.RUnlock()
	seen := map[string]bool{}
	for key := range compiledBundles {
		if key.app != "" {
			seen[key.app] = true
		}
	}
	out := make([]string, 0, len(seen))
	for app := range seen {
		out = append(out, app)
	}
	sort.Strings(out)
	return out
}

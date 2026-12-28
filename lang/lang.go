// Package lang embeds the framework translation bundles, following the
// Laravel Go convention of root-level lang/{locale}/*.json.
package lang

import (
	"embed"
	"encoding/json"
	"path"
	"sort"
	"strings"
)

//go:embed */*.json
var FS embed.FS

// Locales returns the framework locale codes embedded in the binary.
func Locales() []string {
	entries, err := FS.ReadDir(".")
	if err != nil {
		return nil
	}
	locales := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			locales = append(locales, e.Name())
		}
	}
	sort.Strings(locales)
	return locales
}

// Files returns the translation file names for a locale (without extension).
func Files(locale string) []string {
	entries, err := FS.ReadDir(locale)
	if err != nil {
		return nil
	}
	files := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			files = append(files, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	sort.Strings(files)
	return files
}

// Bundle loads one embedded framework translation file as a nested map.
func Bundle(locale, file string) (map[string]any, error) {
	raw, err := FS.ReadFile(path.Join(locale, file+".json"))
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	return data, nil
}

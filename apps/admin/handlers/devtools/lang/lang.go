// Package lang serves /devtools/lang/*, mirroring the PHP LangController and
// TranslationService. Translation sources come from config.Get().Lang:
// frontend locale trees, embedded framework lang/{zh_CN,en} bundles, and
// installed plugin internal/lang/{locale} bundles (plugin.<key>.* namespace).
//
// Endpoints and permissions (no #[Permission], no #[AllowAnonymous]):
//   - GET /devtools/lang
//   - GET /devtools/lang/files
//   - GET /devtools/lang/statistics
//   - GET /devtools/lang/supported
//   - GET /devtools/lang/translate
package lang

import (
	"encoding/json"
	"go.laravel.com/web"
	"madong/config"
	"madong/core/foundation/envelope"
	corelang "madong/core/lang"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Index answers GET /devtools/lang: flattened translation entries filtered
// by language/file/keyword and paginated.
func Index(r *web.Request) *web.Response {
	query := r.URL.Query()
	translations, err := loadAll(query.Get("language"), query.Get("file"))
	if err != nil {
		return envelope.Fail(err)
	}

	keyword := strings.ToLower(query.Get("keyword"))
	items := make([]map[string]any, 0, len(translations))
	for _, entry := range translations {
		if keyword == "" {
			items = append(items, entry)
			continue
		}
		if strings.Contains(strings.ToLower(entry["key"].(string)), keyword) ||
			matchesValue(entry["translations"].(map[string]any), keyword) {
			items = append(items, entry)
		}
	}

	page, _ := strconv.Atoi(query.Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(query.Get("limit"))
	if limit < 1 {
		limit = 10
	}
	total := len(items)
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}

	return envelope.SuccessMsg("ok", map[string]any{
		"page":  page,
		"limit": limit,
		"total": total,
		"items": items[start:end],
	})
}

// Files answers GET /devtools/lang/files.
func Files(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", fileList())
}

// Statistics answers GET /devtools/lang/statistics.
func Statistics(r *web.Request) *web.Response {
	languages := supportedLanguages()
	details := make(map[string]any, len(languages))
	total := 0
	for _, language := range languages {
		entries, err := loadAll(language, "")
		if err != nil {
			continue
		}
		files := map[string]bool{}
		count := 0
		for _, entry := range entries {
			files[entry["file"].(string)] = true
			count += len(entry["translations"].(map[string]any))
		}
		details[language] = map[string]any{"files": len(files), "translations": count}
		total += count
	}

	return envelope.SuccessMsg("ok", map[string]any{
		"languages":          len(languages),
		"files":              len(fileList()),
		"total_translations": total,
		"language_details":   details,
	})
}

// Supported answers GET /devtools/lang/supported.
func Supported(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", supportedLanguages())
}

// Translate answers GET /devtools/lang/translate: resolves a "file.dot.key"
// translation from frontend, framework or plugin sources, substitutes :name
// parameters, and reports a business failure when the key is missing.
func Translate(r *web.Request) *web.Response {
	query := r.URL.Query()
	key := strings.TrimSpace(query.Get("key"))
	if key == "" {
		return envelope.FailMsg("Translation key not found")
	}
	language := query.Get("language")
	if language == "" {
		language = corelang.DefaultLocale()
	}

	params := parseParameters(query.Get("parameters"))
	if text, ok := corelang.Translate(language, key, params); ok {
		return envelope.SuccessMsg("common.operation.success", text)
	}
	if text, ok := frontendTranslate(language, key, params); ok {
		return envelope.SuccessMsg("common.operation.success", text)
	}
	return envelope.FailMsg("Translation key not found")
}

// --- config-driven locale sources ----------------------------------------

func adminLocaleRoots() []string {
	roots := make([]string, 0, len(config.Get().Lang.AdminLocales))
	for _, raw := range config.Get().Lang.AdminLocales {
		roots = append(roots, config.Get().ProjectPath(raw))
	}
	return roots
}

func supportedLanguages() []string {
	seen := map[string]bool{}
	for _, root := range adminLocaleRoots() {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || entry.Name() == "loader" {
				continue
			}
			if len(translationFiles(filepath.Join(root, entry.Name()))) > 0 {
				seen[entry.Name()] = true
			}
		}
	}
	for _, locale := range corelang.SupportedLocales() {
		seen[locale] = true
	}
	for _, locale := range corelang.PluginLocales() {
		seen[locale] = true
	}
	out := make([]string, 0, len(seen))
	for locale := range seen {
		out = append(out, locale)
	}
	sort.Strings(out)
	return out
}

func isTranslationFile(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".json")
}

// translationFiles lists relative slash-separated .json paths under dir,
// including nested src/lang/<locale>/<module>/*.json trees.
func translationFiles(dir string) []string {
	files := []string{}
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !isTranslationFile(entry.Name()) {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(files)
	return files
}

func fileList() []string {
	seen := map[string]bool{}
	for _, root := range adminLocaleRoots() {
		for _, lang := range supportedLanguages() {
			for _, file := range translationFiles(filepath.Join(root, lang)) {
				seen[strings.ReplaceAll(strings.TrimSuffix(file, filepath.Ext(file)), "/", ".")] = true
			}
		}
	}
	for _, locale := range corelang.SupportedLocales() {
		for file := range corelang.FrameworkSources(locale) {
			seen[file] = true
		}
	}
	for _, locale := range supportedLanguages() {
		for _, flat := range corelang.PluginSources(locale) {
			for key := range flat {
				parts := strings.Split(key, ".")
				if len(parts) >= 4 {
					seen[strings.Join(parts[:3], ".")] = true
				}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for file := range seen {
		out = append(out, file)
	}
	sort.Strings(out)
	return out
}

type translationEntry struct {
	key          string
	file         string
	translations map[string]any
}

func loadAll(language, file string) ([]map[string]any, error) {
	languages := []string{language}
	if language == "" {
		languages = supportedLanguages()
	}

	translations := make(map[string]*translationEntry)
	add := func(key, fileKey, language string, value any) {
		entry, ok := translations[key]
		if !ok {
			entry = &translationEntry{
				key:          key,
				file:         fileKey,
				translations: map[string]any{},
			}
			translations[key] = entry
		}
		entry.translations[language] = value
	}

	for _, lang := range languages {
		// 1. Frontend locale JSON trees configured in config/app.json.
		for _, root := range adminLocaleRoots() {
			var files []string
			if file != "" {
				name := strings.ReplaceAll(file, ".", "/")
				if filepath.Ext(name) == "" {
					name += ".json"
				}
				files = []string{name}
			} else {
				files = translationFiles(filepath.Join(root, lang))
			}
			for _, fileName := range files {
				data, err := loadFile(filepath.Join(root, lang, fileName))
				if err != nil {
					continue
				}
				fileKey := strings.ReplaceAll(strings.TrimSuffix(fileName, filepath.Ext(fileName)), "/", ".")
				flattenWithLang(data, fileKey, lang, "", translations)
			}
		}

		// 2. Embedded framework lang/{zh_CN,en} bundles.
		if file == "" {
			for fileKey, flat := range corelang.FrameworkSources(lang) {
				for key, value := range flat {
					add(key, fileKey, lang, value)
				}
			}
		} else if flat, ok := corelang.FrameworkSources(lang)[strings.TrimSuffix(file, ".json")]; ok {
			for key, value := range flat {
				add(key, strings.TrimSuffix(file, ".json"), lang, value)
			}
		}

		// 3. Installed plugin internal/lang bundles under plugin.<key>.* namespace.
		for _, flat := range corelang.PluginSources(lang) {
			for key, value := range flat {
				parts := strings.Split(key, ".")
				if len(parts) < 4 {
					continue
				}
				fileKey := strings.Join(parts[:3], ".")
				if file != "" && fileKey != file && fileKey != strings.TrimSuffix(file, ".json") {
					continue
				}
				add(key, fileKey, lang, value)
			}
		}
	}

	keys := make([]string, 0, len(translations))
	for key := range translations {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	items := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		entry := translations[key]
		items = append(items, map[string]any{
			"key":          entry.key,
			"file":         entry.file,
			"translations": entry.translations,
		})
	}
	return items, nil
}

func flattenWithLang(data map[string]any, fileKey, language, prefix string, out map[string]*translationEntry) {
	for key, value := range data {
		fullKey := key
		if prefix != "" {
			fullKey = prefix + "." + key
		}
		translationKey := fileKey + "." + fullKey
		if nested, ok := value.(map[string]any); ok {
			flattenWithLang(nested, fileKey, language, fullKey, out)
			continue
		}
		entry, ok := out[translationKey]
		if !ok {
			entry = &translationEntry{
				key:          translationKey,
				file:         fileKey,
				translations: map[string]any{},
			}
			out[translationKey] = entry
		}
		entry.translations[language] = value
	}
}

func frontendTranslate(language, key string, params map[string]string) (string, bool) {
	file, rest, ok := strings.Cut(key, ".")
	if !ok || file == "" || rest == "" {
		return "", false
	}
	for _, root := range adminLocaleRoots() {
		data, err := loadFile(filepath.Join(root, language, file+".json"))
		if err != nil {
			continue
		}
		value, ok := corelang.ResolveNested(data, strings.Split(rest, "."))
		if !ok {
			continue
		}
		text, ok := value.(string)
		if !ok {
			continue
		}
		for name, param := range params {
			text = strings.ReplaceAll(text, ":"+name, param)
		}
		return text, true
	}
	return "", false
}

func loadFile(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	return data, nil
}

func matchesValue(translations map[string]any, keyword string) bool {
	for _, value := range translations {
		if text, ok := value.(string); ok && strings.Contains(strings.ToLower(text), keyword) {
			return true
		}
	}
	return false
}

func parseParameters(raw string) map[string]string {
	params := make(map[string]string)
	if strings.TrimSpace(raw) == "" {
		return params
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return params
	}
	for key, value := range decoded {
		params[key] = crudString(value)
	}
	return params
}

func crudString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	default:
		raw, err := json.Marshal(typed)
		if err != nil {
			return ""
		}
		return string(raw)
	}
}

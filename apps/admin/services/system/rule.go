// Package system holds business logic for core system domains. It never
// touches web.Request/web.Response; controllers translate its results into
// the /adminapi response envelope.
package system

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"madong/config"
	"madong/core/foundation/routeinfo"
)

// RuleItem is one derived interface/permission rule of the catalog.
type RuleItem struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	Code        string   `json:"code"`
	Controller  string   `json:"controller"`
	Action      string   `json:"action"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Plugin      string   `json:"plugin,omitempty"`
	PluginKey   string   `json:"plugin_key,omitempty"`
	CategoryIDs []string `json:"-"`
}

var (
	ruleMu      sync.RWMutex
	ruleCatalog []RuleItem
)

func hashID(text string) string {
	sum := md5.Sum([]byte(text))

	return hex.EncodeToString(sum[:])
}

// RuleCatalog builds (and caches) the permission catalog from compiled-in
// route metadata (host + plugins), enriched with sys_menu titles/tags and
// sys_plugin display names. Paths are the full HTTP addresses (/adminapi/*,
// /api/*); plugin endpoints carry their owning plugin for the category tree.
func RuleCatalog(ctx context.Context) []RuleItem {
	ruleMu.RLock()
	if ruleCatalog != nil {
		out := ruleCatalog
		ruleMu.RUnlock()

		return out
	}
	ruleMu.RUnlock()

	rows, err := FindRuleMenuRows(ctx)
	if err != nil {
		return []RuleItem{}
	}
	pluginRows, _ := FindPluginTitles(ctx)
	pluginTitles := make(map[string]string, len(pluginRows))
	for _, row := range pluginRows {
		if title := stringOf(row.Title); title != "" {
			pluginTitles[row.Key] = title
		}
	}

	byID := make(map[int64]RuleMenuRow, len(rows))
	byCode := make(map[string]RuleMenuRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
		if code := stringOf(row.Code); code != "" {
			if _, exists := byCode[code]; !exists {
				byCode[code] = row
			}
		}
	}

	items := make([]RuleItem, 0, 256)
	seen := make(map[string]bool)
	for _, entry := range routeinfo.All() {
		code := entry.Code
		row, hasMenu := byCode[code]
		pluginKey := entry.PluginKey
		if pluginKey == "" && hasMenu {
			pluginKey = pluginKeyFromSource(row.Source)
		}
		plugin := ""
		if pluginKey != "" {
			plugin = pluginTitles[pluginKey]
			if plugin == "" {
				plugin = pluginInfoName(pluginKey)
			}
			if plugin == "" {
				plugin = pluginKey
			}
		}
		if code == "" {
			code = normalizeRouteCode(entry.Path)
		}
		method := strings.ToUpper(strings.TrimSpace(entry.Method))
		if method == "" {
			method = "GET"
		}
		path := entry.Path
		dedupKey := method + " " + path + " " + code
		if seen[dedupKey] {
			continue
		}
		seen[dedupKey] = true

		category := ruleCategoryOf(row, byID, code, path, hasMenu)
		name := ""
		if hasMenu {
			name = row.Title
		}
		if name == "" {
			name = routeDisplayName(path, code)
		}
		categoryIDs := []string{hashID(category)}
		if plugin != "" {
			categoryIDs = []string{
				hashID("plugin|" + plugin),
				hashID("plugin|" + plugin + "|" + category),
			}
		}

		items = append(items, RuleItem{
			ID:          hashID(path + "_" + method),
			Name:        name,
			Method:      method,
			Path:        path,
			Code:        code,
			Controller:  category,
			Action:      code,
			Description: "",
			Tags:        []string{category},
			Plugin:      plugin,
			PluginKey:   pluginKey,
			CategoryIDs: categoryIDs,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Path != items[j].Path {
			return items[i].Path < items[j].Path
		}
		return items[i].Method < items[j].Method
	})

	ruleMu.Lock()
	ruleCatalog = items
	ruleMu.Unlock()

	return items
}

func stringOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func pluginKeyFromSource(source string) string {
	const prefix = "plugin:"
	if strings.HasPrefix(source, prefix) {
		return strings.TrimPrefix(source, prefix)
	}
	return ""
}

// pluginInfoName resolves the plugin's display title from
// plugin/<key>/config/info.json, matching PHP's resolvePluginName. It is used
// when sys_plugin has no installed row (e.g. before installation or in tests).
func pluginInfoName(key string) string {
	if key == "" || strings.ContainsAny(key, "/\\") {
		return ""
	}
	var roots []string
	if cfg := config.Get(); cfg != nil && cfg.BasePath != "" {
		roots = append(roots, cfg.BasePath)
	}
	if dir, err := os.Getwd(); err == nil {
		for cur := dir; ; cur = filepath.Dir(cur) {
			roots = append(roots, cur)
			if filepath.Dir(cur) == cur {
				break
			}
		}
	}
	seen := map[string]bool{}
	for _, root := range roots {
		if seen[root] {
			continue
		}
		seen[root] = true
		path := filepath.Join(root, "plugin", key, "config", "info.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var info struct {
			Title string `json:"title"`
			Name  string `json:"name"`
		}
		if err := json.Unmarshal(raw, &info); err != nil {
			continue
		}
		if info.Title != "" {
			return info.Title
		}
		if info.Name != "" {
			return info.Name
		}
	}
	return ""
}

func normalizeRouteCode(path string) string {
	p := path
	p = strings.TrimPrefix(p, "/adminapi/")
	p = strings.TrimPrefix(p, "/api/")
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || strings.HasPrefix(part, "{") {
			continue
		}
		out = append(out, part)
	}
	return strings.Join(out, ":")
}

func routeDisplayName(path, code string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		part := parts[i]
		if part == "" || strings.HasPrefix(part, "{") {
			continue
		}
		return part
	}
	return code
}

func ruleCategoryOf(row RuleMenuRow, byID map[int64]RuleMenuRow, code, path string, hasMenu bool) string {
	if hasMenu {
		// Menus (type 2) are their own module tag; buttons (type 3) inherit
		// the nearest menu ancestor so action titles never become categories.
		if row.Type <= 2 && row.Title != "" {
			return row.Title
		}
		source := pluginKeyFromSource(row.Source)
		seen := map[int64]bool{}
		pid := row.Pid
		for pid > 0 && !seen[pid] {
			seen[pid] = true
			parent, ok := byID[pid]
			if !ok {
				break
			}
			if parent.Type <= 2 && parent.Title != "" &&
				pluginKeyFromSource(parent.Source) == source {
				return parent.Title
			}
			pid = parent.Pid
		}
		if row.Title != "" {
			return row.Title
		}
	}

	// Guest /api/* endpoints have no permission code in sys_menu; group them
	// under a stable "api" tag inside their owning plugin.
	if strings.HasPrefix(path, "/api/") {
		return "api"
	}
	parts := strings.Split(code, ":")
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}

	return "未分类"
}

// RuleCate answers GET /system/rule-cate: core module tags plus plugin nodes
// whose children are the plugin's modules, mirroring PHP RuleService.
func RuleCate(ctx context.Context) []map[string]any {
	items := RuleCatalog(ctx)

	core := map[string]string{}
	plugins := map[string]map[string]string{}
	for _, item := range items {
		tag := item.Tags[0]
		if item.Plugin == "" {
			core[hashID(tag)] = tag
			continue
		}
		if plugins[item.Plugin] == nil {
			plugins[item.Plugin] = map[string]string{}
		}
		plugins[item.Plugin][hashID("plugin|"+item.Plugin+"|"+tag)] = tag
	}

	coreIDs := make([]string, 0, len(core))
	for id := range core {
		coreIDs = append(coreIDs, id)
	}
	sort.Strings(coreIDs)

	categories := make([]map[string]any, 0, len(core)+len(plugins))
	for _, id := range coreIDs {
		name := core[id]
		categories = append(categories, map[string]any{
			"id": id, "pid": "0", "name": name, "value": id, "label": name,
			"children": []any{},
		})
	}

	pluginNames := make([]string, 0, len(plugins))
	for name := range plugins {
		pluginNames = append(pluginNames, name)
	}
	sort.Strings(pluginNames)

	for _, plugin := range pluginNames {
		parentID := hashID("plugin|" + plugin)
		childIDs := make([]string, 0, len(plugins[plugin]))
		for id := range plugins[plugin] {
			childIDs = append(childIDs, id)
		}
		sort.Strings(childIDs)

		children := make([]map[string]any, 0, len(childIDs))
		for _, id := range childIDs {
			tag := plugins[plugin][id]
			children = append(children, map[string]any{
				"id": id, "pid": parentID, "name": tag, "value": id, "label": tag,
				"children": []any{},
			})
		}
		categories = append(categories, map[string]any{
			"id": parentID, "pid": "0", "name": plugin, "value": parentID, "label": plugin,
			"plugin": plugin, "children": children,
		})
	}

	return categories
}

// RuleIndex answers GET /system/rule: filter by cate_id and/or keyword.
func RuleIndex(ctx context.Context, cateID, keyword string) []map[string]any {
	items := RuleCatalog(ctx)
	keyword = strings.ToLower(strings.TrimSpace(keyword))

	routes := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if cateID != "" && !containsString(item.CategoryIDs, cateID) {
			continue
		}
		if keyword != "" {
			hay := strings.ToLower(item.Name + " " + item.Code + " " + item.Path + " " +
				item.Method + " " + item.Plugin + " " + item.Tags[0])
			if !strings.Contains(hay, keyword) {
				continue
			}
		}
		routes = append(routes, map[string]any{
			"id": item.ID, "name": item.Name, "method": item.Method, "path": item.Path,
			"code": item.Code, "controller": item.Controller, "action": item.Action,
			"description": item.Description, "tags": item.Tags,
			"plugin": item.Plugin, "plugin_key": item.PluginKey,
		})
	}

	return routes
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// RuleRefresh invalidates the in-memory catalog and reloads it.
func RuleRefresh(ctx context.Context) {
	ruleMu.Lock()
	ruleCatalog = nil
	ruleMu.Unlock()

	RuleCatalog(ctx)
}

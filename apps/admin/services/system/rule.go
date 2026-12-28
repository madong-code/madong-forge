// Package system holds business logic for core system domains. It never
// touches web.Request/web.Response; controllers translate its results into
// the /adminapi response envelope.
package system

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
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
	CategoryID  string   `json:"-"`
}

var (
	ruleMu      sync.RWMutex
	ruleCatalog []RuleItem
)

func hashID(text string) string {
	sum := md5.Sum([]byte(text))

	return hex.EncodeToString(sum[:])
}

// RuleCatalog builds (and caches) the permission catalog from sys_menu,
// mirroring the PHP RuleService controller scan.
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

	byID := make(map[int64]RuleMenuRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}

	items := make([]RuleItem, 0, len(rows))
	for _, row := range rows {
		if !strings.Contains(row.Code, ":") {
			continue
		}

		category := ruleCategoryOf(row, byID)
		method := strings.ToUpper(strings.TrimSpace(row.Methods))
		if method == "" {
			method = "GET"
		}

		path := row.Path
		if path == "" {
			path = ruleInheritPath(row, byID)
		}

		items = append(items, RuleItem{
			ID:          hashID(row.Code + "_" + method),
			Name:        row.Title,
			Method:      method,
			Path:        path,
			Code:        row.Code,
			Controller:  category,
			Action:      row.Code,
			Description: "",
			Tags:        []string{category},
			CategoryID:  hashID(category),
		})
	}

	ruleMu.Lock()
	ruleCatalog = items
	ruleMu.Unlock()

	return items
}

func ruleCategoryOf(row RuleMenuRow, byID map[int64]RuleMenuRow) string {
	parent, ok := byID[row.Pid]
	if ok && parent.Title != "" && !strings.Contains(parent.Code, ":") {
		return parent.Title
	}

	parts := strings.Split(row.Code, ":")
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}

	return "未分类"
}

func ruleInheritPath(row RuleMenuRow, byID map[int64]RuleMenuRow) string {
	seen := map[int64]bool{}
	pid := row.Pid
	for pid > 0 && !seen[pid] {
		seen[pid] = true
		parent, ok := byID[pid]
		if !ok {
			break
		}
		if parent.Path != "" {
			return parent.Path
		}
		pid = parent.Pid
	}

	return ""
}

// RuleCate answers GET /system/rule-cate: category nodes keyed by md5(tag).
func RuleCate(ctx context.Context) []map[string]any {
	items := RuleCatalog(ctx)

	seen := map[string]string{}
	for _, item := range items {
		cat := item.Tags[0]
		seen[hashID(cat)] = cat
	}

	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	categories := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		name := seen[id]
		categories = append(categories, map[string]any{
			"id": id, "pid": "0", "name": name, "value": id, "label": name,
			"children": []any{},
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
		if cateID != "" && item.CategoryID != cateID {
			continue
		}
		if keyword != "" {
			hay := strings.ToLower(item.Name + " " + item.Code + " " + item.Path + " " + item.Tags[0])
			if !strings.Contains(hay, keyword) {
				continue
			}
		}
		routes = append(routes, map[string]any{
			"id": item.ID, "name": item.Name, "method": item.Method, "path": item.Path,
			"code": item.Code, "controller": item.Controller, "action": item.Action,
			"description": item.Description, "tags": item.Tags,
		})
	}

	return routes
}

// RuleRefresh invalidates the in-memory catalog and reloads it.
func RuleRefresh(ctx context.Context) {
	ruleMu.Lock()
	ruleCatalog = nil
	ruleMu.Unlock()

	RuleCatalog(ctx)
}

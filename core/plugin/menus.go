package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"os"
	"strings"
	"time"
)

// Menu injection mirrors the PHP MenuTrait: the package's menu/admin.json
// tree lands in sys_menu with source='plugin:{key}', snowflake IDs, and
// auto-generated codes. Children attach to their inserted parent; an
// explicit pid_code may pin a top-level entry under a system directory
// (type=1 only). Uninstall hard-deletes every source='plugin:{key}' row.

// MenuNode is one menu/admin.json entry. Name is the display title; every
// other field is optional and normalized like the PHP normalizeMenuItem.
type MenuNode struct {
	Name      string     `json:"name"`
	Code      string     `json:"code"`
	PidCode   string     `json:"pid_code"`
	Path      string     `json:"path"`
	Component string     `json:"component"`
	Icon      string     `json:"icon"`
	Redirect  string     `json:"redirect"`
	Type      *int64     `json:"type"`
	Sort      *int64     `json:"sort"`
	IsShow    *int64     `json:"is_show"`
	IsCache   *int64     `json:"is_cache"`
	Enabled   *int64     `json:"enabled"`
	IsAffix   *int64     `json:"is_affix"`
	IsSync    *int64     `json:"is_sync"`
	Children  []MenuNode `json:"children"`
}

// InsertPluginMenus loads menu/admin.json and inserts the tree. It returns
// the number of rows written; a missing menu file is zero menus, not an
// error.
func InsertPluginMenus(ctx context.Context, p Paths, key string) (int, error) {
	raw, err := os.ReadFile(p.MenuPath(key))
	if err != nil {
		if isNotExist(err) {
			return 0, nil
		}

		return 0, err
	}

	var nodes []MenuNode
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return 0, fmt.Errorf("菜单配置格式错误: %w", err)
	}

	if len(nodes) == 0 {
		return 0, nil
	}

	// The system-menu code index lets pid_code pin entries under system
	// directories; only type=1 directories qualify (the PHP
	// findParentIdByCode guard for the admin app).
	systemMenus, err := db.Table("sys_menu").
		WhereEq("source", "system").
		WhereNull("deleted_at").
		Get[sysMenuRow](ctx)
	if err != nil {
		return 0, err
	}

	systemDirs := map[string]int64{}
	for _, menu := range systemMenus {
		if menu.Code != nil && menu.Type == 1 {
			systemDirs[*menu.Code] = menu.ID
		}
	}

	source := "plugin:" + key
	now := time.Now().Unix()
	count := 0

	var walk func(nodes []MenuNode, level int, parentID int64) error
	walk = func(nodes []MenuNode, level int, parentID int64) error {
		for index, node := range nodes {
			code := node.Code
			if code == "" {
				code = autoMenuCode(node.Path)
			}
			if code == "" {
				code = fmt.Sprintf("plugin:level%d_%d", level, index+1)
			}

			pid := parentID
			if level == 1 && node.PidCode != "" {
				if found, ok := systemDirs[node.PidCode]; ok {
					pid = found
				}
			}

			menuType := int64(2)
			if level == 1 {
				menuType = 1
			}
			if node.Type != nil {
				menuType = *node.Type
			}

			component := node.Component
			if component == "" && level == 1 {
				component = "/layout"
			}

			sort := int64(0)
			if node.Sort != nil {
				sort = *node.Sort
			}
			isShow := int64(1)
			if node.IsShow != nil {
				isShow = *node.IsShow
			}
			enabled := int64(1)
			if node.Enabled != nil {
				enabled = *node.Enabled
			}
			isCache := int64(0)
			if node.IsCache != nil {
				isCache = *node.IsCache
			}
			isAffix := int64(0)
			if node.IsAffix != nil {
				isAffix = *node.IsAffix
			}
			isSync := int64(0)
			if node.IsSync != nil {
				isSync = *node.IsSync
			}

			id := snowflake.Next()
			var pathValue *string
			if node.Path != "" {
				pathValue = &node.Path
			}

			var componentValue *string
			if component != "" {
				componentValue = &component
			}

			var redirectValue *string
			if node.Redirect != "" {
				redirectValue = &node.Redirect
			}

			var iconValue *string
			if node.Icon != "" {
				iconValue = &node.Icon
			}

			codeValue := code
			levelValue := fmt.Sprintf("%d", level)

			if err := db.Table("sys_menu").Insert(ctx, db.Values{
				"id":         id,
				"pid":        pid,
				"app":        "admin",
				"source":     source,
				"title":      node.Name,
				"code":       codeValue,
				"level":      levelValue,
				"type":       menuType,
				"sort":       sort,
				"path":       pathValue,
				"component":  componentValue,
				"redirect":   redirectValue,
				"icon":       iconValue,
				"is_show":    isShow,
				"is_tab":     1,
				"is_link":    0,
				"is_cache":   isCache,
				"enabled":    enabled,
				"is_affix":   isAffix,
				"is_sync":    isSync,
				"created_at": now,
				"updated_at": now,
			}); err != nil {
				return err
			}

			count++

			if len(node.Children) > 0 {
				if err := walk(node.Children, level+1, id); err != nil {
					return err
				}
			}
		}

		return nil
	}

	if err := walk(nodes, 1, 0); err != nil {
		return count, err
	}

	return count, nil
}

// ClearPluginMenus hard-deletes every menu row the plugin injected.
func ClearPluginMenus(ctx context.Context, key string) (int64, error) {
	return db.Table("sys_menu").
		WhereEq("source", "plugin:"+key).
		Delete(ctx)
}

// autoMenuCode derives a menu code from the route path, mirroring the PHP
// normalizeMenuItem: trim slashes, replace the rest with colons.
func autoMenuCode(path string) string {
	trimmed := strings.Trim(strings.TrimSpace(path), "/")

	return strings.ReplaceAll(trimmed, "/", ":")
}

func isNotExist(err error) bool {
	return os.IsNotExist(err)
}

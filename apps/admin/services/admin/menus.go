package admin

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/shared/models"
	"strconv"
	"strings"
)

// MenuChildIDs walks the sys_menu tree downward from menuID, returning the
// id itself plus every descendant id (deduplicated), skipping soft-deleted
// rows the way the Eloquent SoftDeletes trait does inside the PHP
// Menu::getAllChildrenIds recursion.
func MenuChildIDs(ctx context.Context, menuID int64) ([]int64, error) {
	out := []int64{}
	if menuID <= 0 {
		return out, nil
	}

	seen := map[int64]bool{menuID: true}
	out = append(out, menuID)

	frontier := []int64{menuID}
	for len(frontier) > 0 {
		children, err := db.Table("sys_menu").
			WhereIn("pid", frontier).
			WhereNull("deleted_at").
			Pluck[int64](ctx, "id")
		if err != nil {
			return out, err
		}

		next := make([]int64, 0, len(children))
		for _, id := range children {
			if seen[id] {
				continue
			}

			seen[id] = true
			out = append(out, id)
			next = append(next, id)
		}

		frontier = next
	}

	return out, nil
}

// Menu formatters mirroring MenuFormattingListener: vben (the Vben v5 route
// tree, the default), art (the Art UI tree with authList), and tree/default
// (raw rows nested by id/pid). Input rows must already be filtered by role
// and sorted by `sort`, exactly like the PHP event payload.

// FormatMenusVben builds the Vben route tree. Types 3/4 are dropped; top-level
// directories get the BasicLayout sentinel; every node carries the meta block
// the front-end route generator reads.
func FormatMenusVben(menus []models.Menu) []map[string]any {
	rows := make([]map[string]any, 0, len(menus))
	for _, menu := range menus {
		if menu.Type == 3 || menu.Type == 4 {
			continue
		}

		component := sOrNil(menu.Component)
		if menu.Type == 1 && menu.Pid == 0 {
			component = "BasicLayout"
		}

		// Plugin menus announce their module through the component prefix
		// (/plugin/{module}/...); sys_menu has no source column, so the
		// PHP source branch never fires and is omitted here.
		module := pluginModule(menu.Component)
		meta := map[string]any{
			"title":      menu.Title,
			"icon":       sOrNil(menu.Icon),
			"order":      menu.Sort,
			"hideInMenu": menu.IsShow == 0,
			"hideInTab":  hideTab(menu.IsTab),
			"affixTab":   menu.IsAffix == 1,
			"authority":  splitList(menu.Variable),
			"keepAlive":  menu.IsCache == 1,
			// sys_menu.open_type is an integer, so the PHP strict
			// comparison against '_blank' never matches — keep the same
			// behavior instead of "fixing" it.
			"openInNewWindow": false,
		}
		if menu.Type == 6 {
			meta["link"] = sOrNil(menu.LinkURL)
		} else {
			meta["link"] = nil
		}
		if truthy(menu.IsFrame) {
			meta["iframeSrc"] = sOrNil(menu.LinkURL)
		} else {
			meta["iframeSrc"] = nil
		}
		if module != "" {
			meta["module"] = module
		}

		rows = append(rows, map[string]any{
			"id":         strID(menu.ID),
			"pid":        strID(menu.Pid),
			"path":       sOrNil(menu.Path),
			"name":       menuName(menu),
			"component":  component,
			"redirect":   sDefault(menu.Redirect),
			"icon":       sOrNil(menu.Icon),
			"order":      menu.Sort,
			"activeIcon": nil,
			"disabled":   false,
			"query":      nil,
			"meta":       meta,
		})
	}

	return assembleTree(rows)
}

// FormatMenusArt builds the Art UI tree with authList entries for the
// button/interface children. Top-level directories use the /layout component
// and fall back to path '#'.
func FormatMenusArt(menus []models.Menu) []map[string]any {
	grouped := make(map[string][]models.Menu, len(menus))
	seen := make(map[string]bool, len(menus))
	for _, menu := range menus {
		key := strID(menu.Pid)
		grouped[key] = append(grouped[key], menu)
		seen[strID(menu.ID)] = true
	}

	var build func(parentID string, firstLevel bool) []map[string]any
	build = func(parentID string, firstLevel bool) []map[string]any {
		items := make([]map[string]any, 0)
		for _, menu := range grouped[parentID] {
			if menu.Type == 3 || menu.Type == 4 {
				continue
			}

			meta := map[string]any{
				"title":  menu.Title,
				"icon":   sOrNil(menu.Icon),
				"isHide": menu.IsShow == 0,
				// The PHP listener maps isHideTab to is_affix (not
				// is_tab); preserved as-is for front-end compatibility.
				"isHideTab":    menu.IsAffix == 1,
				"link":         nil,
				"isIframe":     isFrameValue(menu.IsFrame),
				"keepAlive":    menu.IsCache == 1,
				"authList":     artAuthList(grouped[strID(menu.ID)]),
				"isFirstLevel": firstLevel,
				"roles":        splitList(menu.Variable),
			}
			if menu.Type == 5 || menu.Type == 6 {
				meta["link"] = sOrNil(menu.LinkURL)
			}

			path := sOrNil(menu.Path)
			component := sOrNil(menu.Component)
			if menu.Type == 1 && parentID == "0" {
				component = "/layout"
				if sDefault(menu.Path) == "" {
					path = "#"
				}
			}

			items = append(items, map[string]any{
				"id":        strID(menu.ID),
				"path":      path,
				"name":      sOrNil(menu.Code),
				"component": component,
				"meta":      meta,
				"children":  build(strID(menu.ID), false),
			})
		}

		return items
	}

	return build("0", true)
}

// FormatMenusTree nests the raw rows (the tree/default format used by the
// permission pickers).
func FormatMenusTree(menus []models.Menu) []map[string]any {
	rows := make([]map[string]any, 0, len(menus))
	for _, menu := range menus {
		rows = append(rows, map[string]any{
			"id":         strID(menu.ID),
			"pid":        strID(menu.Pid),
			"title":      menu.Title,
			"app":        menu.App,
			"code":       sOrNil(menu.Code),
			"level":      sOrNil(menu.Level),
			"type":       menu.Type,
			"sort":       menu.Sort,
			"path":       sOrNil(menu.Path),
			"component":  sOrNil(menu.Component),
			"redirect":   sOrNil(menu.Redirect),
			"icon":       sOrNil(menu.Icon),
			"is_show":    menu.IsShow,
			"is_tab":     menu.IsTab,
			"is_link":    menu.IsLink,
			"link_url":   sOrNil(menu.LinkURL),
			"enabled":    menu.Enabled,
			"open_type":  menu.OpenType,
			"is_cache":   menu.IsCache,
			"is_sync":    menu.IsSync,
			"is_affix":   menu.IsAffix,
			"is_global":  menu.IsGlobal,
			"variable":   sOrNil(menu.Variable),
			"methods":    menu.Methods,
			"is_frame":   isFrameValue(menu.IsFrame),
			"created_at": orNil(menu.CreatedAt),
			"updated_at": orNil(menu.UpdatedAt),
		})
	}

	return assembleTree(rows)
}

// assembleTree nests rows by their string id/pid, keeping input order at
// every level and always materializing children (empty arrays for leaves,
// matching the shape the front-end mock data exposes).
// AssembleTree nests flat rows (id/pid keys as strings) under their
// parents and returns the roots; every node carries a children slice
// (empty arrays included) and orphaned pids surface as roots.
func AssembleTree(rows []map[string]any) []map[string]any {
	return assembleTree(rows)
}

func assembleTree(rows []map[string]any) []map[string]any {
	buckets := make(map[string][]map[string]any, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		id, _ := row["id"].(string)
		seen[id] = true
	}

	for _, row := range rows {
		pid, _ := row["pid"].(string)
		buckets[pid] = append(buckets[pid], row)
	}

	roots := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		id, _ := row["id"].(string)
		pid, _ := row["pid"].(string)

		children := buckets[id]
		if children == nil {
			children = []map[string]any{}
		}
		row["children"] = children

		if pid == "0" || !seen[pid] {
			roots = append(roots, row)
		}
	}

	return roots
}

func artAuthList(children []models.Menu) []map[string]any {
	list := make([]map[string]any, 0, len(children))
	for _, child := range children {
		if child.Type != 3 && child.Type != 4 {
			continue
		}

		authMark := sOrNil(child.Code)
		if authMark == nil {
			authMark = sOrNil(child.Path)
		}

		list = append(list, map[string]any{
			"title":    child.Title,
			"authMark": authMark,
		})
	}

	return list
}

// menuName prefers the menu code, falling back to a route name derived from
// the path ("SystemUser"), and finally "Root".
func menuName(menu models.Menu) string {
	if sDefault(menu.Code) != "" {
		return sDefault(menu.Code)
	}

	path := strings.Trim(sDefault(menu.Path), "/")
	if path == "" {
		return "Root"
	}

	parts := strings.Split(path, "/")
	for i, part := range parts {
		if part == "" {
			continue
		}

		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}

	return strings.Join(parts, "")
}

// pluginModule extracts the plugin key from a "/plugin/{module}/..." component.
func pluginModule(component *string) string {
	if component == nil || !strings.HasPrefix(*component, "/plugin/") {
		return ""
	}

	segments := strings.Split(strings.Trim(*component, "/"), "/")
	if len(segments) > 1 {
		return segments[1]
	}

	return ""
}

func strID(id int64) string { return strconv.FormatInt(id, 10) }

func sOrNil(value *string) any {
	if value == nil {
		return nil
	}

	return *value
}

func sDefault(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func orNil(value *models.Timestamp) any {
	if value == nil {
		return nil
	}

	// The tree format keeps the raw unix column value (Phase 3 contract).
	return int64(*value)
}

func truthy(value *int64) bool {
	return value != nil && *value != 0
}

func hideTab(isTab int64) bool { return isTab == 0 }

func isFrameValue(value *int64) any {
	if value == nil {
		return false
	}

	return *value
}

// splitList turns the comma-separated variable column into the authority
// list; empty stays an empty array.
func splitList(variable *string) []string {
	if variable == nil || *variable == "" {
		return []string{}
	}

	return strings.Split(*variable, ",")
}

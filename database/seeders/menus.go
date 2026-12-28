package seeders

import (
	"context"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"time"
)

// seedMenuNode 对应 menu/admin.json 的一个后台菜单节点
// (字段取值语义与原版 MenuSeeder 一致:null/缺省回落默认值)。
type seedMenuNode struct {
	Title     *string        `json:"title"`
	App       *string        `json:"app"`
	Code      *string        `json:"code"`
	Icon      *string        `json:"icon"`
	Sort      *int64         `json:"sort"`
	Type      *int64         `json:"type"`
	IsShow    *int64         `json:"is_show"`
	IsLink    *int64         `json:"is_link"`
	IsCache   *int64         `json:"is_cache"`
	Path      *string        `json:"path"`
	Component *string        `json:"component"`
	Redirect  *string        `json:"redirect"`
	Enabled   *int64         `json:"enabled"`
	Children  []seedMenuNode `json:"children"`
}

// seedAdminMenus 对齐原版 MenuSeeder:resource/data/menu/admin.php → sys_menu,
// 雪花 ID 主键、pid 逐层递归,未在数据中的列走表默认值。
func seedAdminMenus(ctx context.Context) error {
	if _, err := db.Table("sys_menu").Delete(ctx); err != nil {
		return err
	}

	var menus []seedMenuNode
	if err := decodeSeed("menu/admin.json", &menus); err != nil {
		return err
	}

	rows := make([]db.Values, 0, 256)
	var walk func(node seedMenuNode, pid int64)
	walk = func(node seedMenuNode, pid int64) {
		id := snowflake.Next()
		rows = append(rows, db.Values{
			"id":        id,
			"pid":       pid,
			"title":     str(node.Title, ""),
			"app":       str(node.App, "admin"),
			"code":      str(node.Code, ""),
			"icon":      str(node.Icon, ""),
			"sort":      num(node.Sort, 0),
			"type":      num(node.Type, 1),
			"is_show":   num(node.IsShow, 1),
			"is_link":   num(node.IsLink, 0),
			"is_cache":  num(node.IsCache, 0),
			"path":      str(node.Path, ""),
			"component": str(node.Component, ""),
			"redirect":  str(node.Redirect, ""),
			"enabled":   num(node.Enabled, 1),
		})
		for _, child := range node.Children {
			walk(child, id)
		}
	}
	for _, node := range menus {
		walk(node, 0)
	}

	return db.Table("sys_menu").Insert(ctx, rows...)
}

// seedWebMenuNode 对应 menu/web.json 的一个前台菜单节点。
type seedWebMenuNode struct {
	App       *string           `json:"app"`
	Category  *int64            `json:"category"`
	Source    *string           `json:"source"`
	Code      *string           `json:"code"`
	IsPublic  *int64            `json:"is_public"`
	Name      *string           `json:"name"`
	URL       *string           `json:"url"`
	Icon      *string           `json:"icon"`
	Level     *int64            `json:"level"`
	Type      *int64            `json:"type"`
	Sort      *int64            `json:"sort"`
	Target    *int64            `json:"target"`
	IsShow    *int64            `json:"is_show"`
	Enabled   *int64            `json:"enabled"`
	CreatedAt *int64            `json:"created_at"`
	UpdatedAt *int64            `json:"updated_at"`
	DeletedAt *int64            `json:"deleted_at"`
	Children  []seedWebMenuNode `json:"children"`
}

// seedWebMenus 对齐原版 WebMenuSeeder:resource/data/menu/web.php → web_menu,
// created_at/updated_at 缺省取当前时间,deleted_at 跟随数据(通常为 NULL)。
func seedWebMenus(ctx context.Context) error {
	if _, err := db.Table("web_menu").Delete(ctx); err != nil {
		return err
	}

	var menus []seedWebMenuNode
	if err := decodeSeed("menu/web.json", &menus); err != nil {
		return err
	}

	now := time.Now().Unix()
	rows := make([]db.Values, 0, 16)
	var walk func(node seedWebMenuNode, pid int64)
	walk = func(node seedWebMenuNode, pid int64) {
		id := snowflake.Next()
		row := db.Values{
			"id":        id,
			"pid":       pid,
			"app":       str(node.App, "web"),
			"category":  num(node.Category, 1),
			"source":    str(node.Source, "system"),
			"code":      str(node.Code, ""),
			"is_public": num(node.IsPublic, 0),
			"name":      str(node.Name, ""),
			"url":       str(node.URL, ""),
			"icon":      str(node.Icon, ""),
			"level":     num(node.Level, 1),
			"type":      num(node.Type, 1),
			"sort":      num(node.Sort, 0),
			"target":    num(node.Target, 1),
			"is_show":   num(node.IsShow, 1),
			"enabled":   num(node.Enabled, 1),
		}
		if node.CreatedAt != nil {
			row["created_at"] = *node.CreatedAt
		} else {
			row["created_at"] = now
		}
		if node.UpdatedAt != nil {
			row["updated_at"] = *node.UpdatedAt
		} else {
			row["updated_at"] = now
		}
		if node.DeletedAt != nil {
			row["deleted_at"] = *node.DeletedAt
		}
		rows = append(rows, row)
		for _, child := range node.Children {
			walk(child, id)
		}
	}
	for _, node := range menus {
		walk(node, 0)
	}

	return db.Table("web_menu").Insert(ctx, rows...)
}

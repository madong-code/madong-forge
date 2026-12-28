package seeders

import (
	"context"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"time"
)

// SyncMenus migrates the JSON menu seed into sys_menu (endpoint="admin") or
// web_menu (endpoint="web"). full=true replaces the table from the seed;
// full=false (--sync) upserts rows by their code/name preserving existing ids.
func SyncMenus(ctx context.Context, endpoint string, full bool) (int, error) {
	switch endpoint {
	case "admin":
		return syncAdminMenus(ctx, full)
	case "web":
		return syncWebMenus(ctx, full)
	default:
		return 0, fmt.Errorf("unknown menu endpoint: %s", endpoint)
	}
}

func syncAdminMenus(ctx context.Context, full bool) (int, error) {
	if full {
		if err := seedAdminMenus(ctx); err != nil {
			return 0, err
		}
		n, err := db.Table("sys_menu").Count(ctx)
		return int(n), err
	}

	var menus []seedMenuNode
	if err := decodeSeed("menu/admin.json", &menus); err != nil {
		return 0, err
	}

	count := 0
	var walk func(node seedMenuNode, parentCode string) error
	walk = func(node seedMenuNode, parentCode string) error {
		pid := int64(0)
		if parentCode != "" {
			if existing, err := db.Table("sys_menu").WhereEq("code", parentCode).First[struct {
				ID int64 `db:"id"`
			}](ctx); err == nil {
				pid = existing.ID
			}
		}

		values := db.Values{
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
		}
		if err := upsertMenu(ctx, "sys_menu", str(node.Code, ""), values); err != nil {
			return err
		}
		count++
		for _, child := range node.Children {
			if err := walk(child, str(node.Code, "")); err != nil {
				return err
			}
		}
		return nil
	}
	for _, node := range menus {
		if err := walk(node, ""); err != nil {
			return 0, err
		}
	}
	return count, nil
}

func syncWebMenus(ctx context.Context, full bool) (int, error) {
	if full {
		if err := seedWebMenus(ctx); err != nil {
			return 0, err
		}
		n, err := db.Table("web_menu").Count(ctx)
		return int(n), err
	}

	var menus []seedWebMenuNode
	if err := decodeSeed("menu/web.json", &menus); err != nil {
		return 0, err
	}

	now := time.Now().Unix()
	count := 0
	var walk func(node seedWebMenuNode, parentCode string) error
	walk = func(node seedWebMenuNode, parentCode string) error {
		pid := int64(0)
		if parentCode != "" {
			if existing, err := db.Table("web_menu").WhereEq("code", parentCode).First[struct {
				ID int64 `db:"id"`
			}](ctx); err == nil {
				pid = existing.ID
			}
		}

		values := db.Values{
			"pid":        pid,
			"app":        str(node.App, "web"),
			"category":   num(node.Category, 1),
			"source":     str(node.Source, "system"),
			"code":       str(node.Code, ""),
			"is_public":  num(node.IsPublic, 0),
			"name":       str(node.Name, ""),
			"url":        str(node.URL, ""),
			"icon":       str(node.Icon, ""),
			"level":      num(node.Level, 1),
			"type":       num(node.Type, 1),
			"sort":       num(node.Sort, 0),
			"target":     num(node.Target, 1),
			"is_show":    num(node.IsShow, 1),
			"enabled":    num(node.Enabled, 1),
			"updated_at": now,
		}
		if node.CreatedAt != nil {
			values["created_at"] = *node.CreatedAt
		} else {
			values["created_at"] = now
		}
		if node.DeletedAt != nil {
			values["deleted_at"] = *node.DeletedAt
		}
		if err := upsertMenu(ctx, "web_menu", str(node.Code, ""), values); err != nil {
			return err
		}
		count++
		for _, child := range node.Children {
			if err := walk(child, str(node.Code, "")); err != nil {
				return err
			}
		}
		return nil
	}
	for _, node := range menus {
		if err := walk(node, ""); err != nil {
			return 0, err
		}
	}
	return count, nil
}

func upsertMenu(ctx context.Context, table, code string, values db.Values) error {
	if code == "" {
		values["id"] = snowflake.Next()
		values["created_at"] = time.Now().Unix()
		return db.Table(table).Insert(ctx, values)
	}

	existing, err := db.Table(table).WhereEq("code", code).First[struct {
		ID int64 `db:"id"`
	}](ctx)
	if err == nil && existing.ID > 0 {
		_, err = db.Table(table).WhereEq("id", existing.ID).Update(ctx, values)
		return err
	}
	var missing *db.NotFoundError
	if !errors.As(err, &missing) {
		return err
	}

	values["id"] = snowflake.Next()
	if _, ok := values["created_at"]; !ok {
		values["created_at"] = time.Now().Unix()
	}
	return db.Table(table).Insert(ctx, values)
}

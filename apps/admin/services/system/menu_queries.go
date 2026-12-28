// Package system holds data-access for the core system tables.
package system

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/shared/models"
	"time"
)

const (
	TableMenu   = "sys_menu"
	TablePlugin = "sys_plugin"
)

// MenuColumns is the sys_menu fillable whitelist.
var MenuColumns = []string{
	"id", "pid", "app", "source", "title", "code", "level", "type",
	"sort", "path", "component", "redirect", "icon", "is_show", "is_tab",
	"is_link", "link_url", "enabled", "open_type", "is_cache", "is_sync",
	"is_affix", "is_global", "variable", "created_at", "created_by",
	"updated_at", "updated_by", "deleted_at", "methods", "is_frame",
}

// PluginRow is the title projection of one sys_plugin row.
type PluginRow struct {
	ID    int64   `db:"id"`
	Title *string `db:"title"`
}

// FindLiveMenu returns one non-trashed menu by id.
func FindLiveMenu(ctx context.Context, id int64) (models.Menu, error) {
	return db.Table(TableMenu).WhereNull("deleted_at").Find[models.Menu](ctx, id)
}

// InsertMenu inserts one menu row.
func InsertMenu(ctx context.Context, values db.Values) error {
	return db.Table(TableMenu).Insert(ctx, values)
}

// ExistsLiveMenu reports whether a non-trashed menu with id exists.
func ExistsLiveMenu(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableMenu).WhereNull("deleted_at").WhereEq("id", id).Exists(ctx)
}

// UpdateMenu applies values to the menu with id without bumping updated_at.
func UpdateMenu(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TableMenu).WhereEq("id", id).Update(ctx, values)
	return err
}

// SoftDeleteMenu stamps deleted_at on the menu with id.
func SoftDeleteMenu(ctx context.Context, id int64) error {
	_, err := db.Table(TableMenu).WhereEq("id", id).Update(ctx, db.Values{
		"deleted_at": time.Now().Unix(),
	})
	return err
}

// FindPlugins returns every sys_plugin row for the app selector.
func FindPlugins(ctx context.Context) ([]PluginRow, error) {
	return db.Table(TablePlugin).Get[PluginRow](ctx)
}

// PluckRoleIDsByMenu returns the role ids attached to menuID.
func PluckRoleIDsByMenu(ctx context.Context, menuID int64) ([]int64, error) {
	return db.Table(TableRoleMenu).WhereEq("menu_id", menuID).Pluck[int64](ctx, "role_id")
}

// PluckAdminIDsByRoles returns the admin ids holding any of roleIDs.
func PluckAdminIDsByRoles(ctx context.Context, roleIDs []int64) ([]int64, error) {
	return db.Table(TableAdminRole).WhereIn("role_id", roleIDs).Pluck[int64](ctx, "admin_id")
}

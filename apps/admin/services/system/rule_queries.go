// Package system holds data-access for the core system tables.
package system

import (
	"context"
	"go.laravel.com/db"
)

// RuleMenuRow is the menu projection used to build the permission catalog.
type RuleMenuRow struct {
	ID        int64   `db:"id" json:"id"`
	Pid       int64   `db:"pid" json:"pid"`
	Title     string  `db:"title" json:"title"`
	Code      *string `db:"code" json:"code"`
	Path      *string `db:"path" json:"path"`
	Methods   *string `db:"methods" json:"methods"`
	App       string  `db:"app" json:"app"`
	Type      int64   `db:"type" json:"type"`
	Source    string  `db:"source" json:"source"`
	Enabled   int64   `db:"enabled" json:"enabled"`
	DeletedAt *int64  `db:"deleted_at" json:"deleted_at"`
}

// FindRuleMenuRows returns the enabled, non-trashed menus in id order.
func FindRuleMenuRows(ctx context.Context) ([]RuleMenuRow, error) {
	return db.Table(TableMenu).
		WhereNull("deleted_at").
		WhereEq("enabled", 1).
		OrderBy("id").
		Get[RuleMenuRow](ctx)
}

// PluginTitleRow maps a plugin directory key to its display name.
type PluginTitleRow struct {
	Key   string  `db:"key" json:"key"`
	Title *string `db:"title" json:"title"`
}

// FindPluginTitles returns installed plugin display names for attribution.
func FindPluginTitles(ctx context.Context) ([]PluginTitleRow, error) {
	return db.Table(TablePlugin).Get[PluginTitleRow](ctx)
}

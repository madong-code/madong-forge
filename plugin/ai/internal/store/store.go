// Package store is the AI plugin's data-access seam used by handlers. It
// wraps the framework query builder so presentation code depends on the
// plugin's own persistence boundary rather than on go.laravel.com/db.
package store

import "go.laravel.com/db"

type (
	Values = db.Values
	Query  = db.Query
	Expr   = db.Expr
)

func Table(name string) *Query { return db.Table(name) }

func Raw(sql string, args ...any) Expr { return db.Raw(sql, args...) }

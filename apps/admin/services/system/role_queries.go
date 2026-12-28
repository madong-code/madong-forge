// Package system holds data-access for the core system tables.
package system

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/shared/models"
	"time"
)

const (
	TableRole          = "sys_role"
	TableRoleMenu      = "sys_role_menu"
	TableRoleScopeDept = "sys_role_scope_dept"
)

// RoleColumns is the sys_role fillable whitelist.
var RoleColumns = []string{
	"id", "pid", "name", "code", "is_super_admin", "role_type",
	"data_scope", "enabled", "sort", "remark", "created_by", "updated_by",
	"created_at", "updated_at", "deleted_at",
}

// RoleScopeDeptTreeNode is one row of the slim role-scope dept tree.
type RoleScopeDeptTreeNode struct {
	ID   int64   `db:"id"`
	Pid  *int64  `db:"pid"`
	Name *string `db:"name"`
}

// RoleScopeDeptLink is one sys_role_scope_dept pivot row.
type RoleScopeDeptLink struct {
	RoleID int64 `db:"role_id"`
	DeptID int64 `db:"dept_id"`
}

// FindLiveRole returns one non-trashed role by id.
func FindLiveRole(ctx context.Context, id int64) (models.Role, error) {
	return db.Table(TableRole).WhereNull("deleted_at").Find[models.Role](ctx, id)
}

// FindRoleByID returns the role with id without a soft-delete filter.
func FindRoleByID(ctx context.Context, id int64) (models.Role, error) {
	return db.Table(TableRole).WhereEq("id", id).First[models.Role](ctx)
}

// InsertRole inserts one role row.
func InsertRole(ctx context.Context, values db.Values) error {
	return db.Table(TableRole).Insert(ctx, values)
}

// ExistsLiveRole reports whether a non-trashed role with id exists.
func ExistsLiveRole(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableRole).WhereNull("deleted_at").WhereEq("id", id).Exists(ctx)
}

// UpdateRole applies values to the role with id without bumping updated_at.
func UpdateRole(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TableRole).WhereEq("id", id).Update(ctx, values)
	return err
}

// SoftDeleteRole stamps deleted_at on the role with id.
func SoftDeleteRole(ctx context.Context, id int64) error {
	_, err := db.Table(TableRole).WhereEq("id", id).Update(ctx, db.Values{
		"deleted_at": time.Now().Unix(),
	})
	return err
}

// FindRoleScopeDeptTreeNodes returns the live depts in created_at order for
// the role data-scope tree.
func FindRoleScopeDeptTreeNodes(ctx context.Context) ([]RoleScopeDeptTreeNode, error) {
	return db.Table(TableDept).
		WhereNull("deleted_at").
		OrderBy("created_at").
		Select("id", "pid", "name").
		Get[RoleScopeDeptTreeNode](ctx)
}

// PluckRoleMenuIDs returns the menu ids attached to roleID.
func PluckRoleMenuIDs(ctx context.Context, roleID int64) ([]int64, error) {
	return db.Table(TableRoleMenu).WhereEq("role_id", roleID).Pluck[int64](ctx, "menu_id")
}

// DeleteRoleMenu removes one role-menu pivot row.
func DeleteRoleMenu(ctx context.Context, roleID, menuID int64) error {
	_, err := db.Table(TableRoleMenu).
		WhereEq("role_id", roleID).
		WhereEq("menu_id", menuID).
		Delete(ctx)
	return err
}

// InsertRoleMenu inserts one role-menu pivot row.
func InsertRoleMenu(ctx context.Context, roleID, menuID int64) error {
	return db.Table(TableRoleMenu).Insert(ctx, db.Values{
		"role_id": roleID,
		"menu_id": menuID,
	})
}

// DeleteRoleMenuByMenuIDs removes all role-menu pivot rows for the menus.
func DeleteRoleMenuByMenuIDs(ctx context.Context, menuIDs []int64) error {
	_, err := db.Table(TableRoleMenu).WhereIn("menu_id", menuIDs).Delete(ctx)
	return err
}

// ReplaceRoleScopeDepts replaces the role's custom data-scope depts.
func ReplaceRoleScopeDepts(ctx context.Context, roleID int64, deptIDs []int64) error {
	if _, err := db.Table(TableRoleScopeDept).WhereEq("role_id", roleID).Delete(ctx); err != nil {
		return err
	}

	for _, deptID := range deptIDs {
		if err := db.Table(TableRoleScopeDept).Insert(ctx, db.Values{
			"role_id": roleID,
			"dept_id": deptID,
		}); err != nil {
			return err
		}
	}

	return nil
}

// FindRoleScopeDeptLinks returns the sys_role_scope_dept rows of roleID.
func FindRoleScopeDeptLinks(ctx context.Context, roleID int64) ([]RoleScopeDeptLink, error) {
	return db.Table(TableRoleScopeDept).WhereEq("role_id", roleID).Get[RoleScopeDeptLink](ctx)
}

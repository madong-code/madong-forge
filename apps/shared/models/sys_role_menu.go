package models

// RoleMenu is one row of the sys_role_menu pivot.
type RoleMenu struct {
	RoleID int64 `db:"role_id" json:"role_id"`
	MenuID int64 `db:"menu_id" json:"menu_id"`
}

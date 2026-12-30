package models

// AdminRole is one row of the sys_admin_role pivot.
type AdminRole struct {
	AdminID int64 `db:"admin_id" json:"admin_id"`
	RoleID  int64 `db:"role_id" json:"role_id"`
}

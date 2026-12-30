package models

// RoleScopeDept is one row of the sys_role_scope_dept pivot.
type RoleScopeDept struct {
	RoleID int64 `db:"role_id" json:"role_id"`
	DeptID int64 `db:"dept_id" json:"dept_id"`
}

package models

// AdminMain is one row of sys_admin_main: the per-admin main dept/post pair
// (the PHP AdminMain hasOne relation behind Admin::mainInfo).
type AdminMain struct {
	ID         int64      `db:"id" json:"id"`
	AdminID    int64      `db:"admin_id" json:"admin_id"`
	MainDeptID *int64     `db:"main_dept_id" json:"main_dept_id"`
	MainPostID *int64     `db:"main_post_id" json:"main_post_id"`
	CreatedAt  *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt  *Timestamp `db:"updated_at" json:"updated_at"`
}

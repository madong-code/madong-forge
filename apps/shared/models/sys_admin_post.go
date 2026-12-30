package models

// AdminPost is one row of the sys_admin_post pivot.
type AdminPost struct {
	AdminID int64 `db:"admin_id" json:"admin_id"`
	PostID  int64 `db:"post_id" json:"post_id"`
}

package models

// Role is one row of sys_role.
type Role struct {
	ID           int64      `db:"id" json:"id"`
	Pid          int64      `db:"pid" json:"pid"`
	Name         *string    `db:"name" json:"name"`
	Code         *string    `db:"code" json:"code"`
	IsSuperAdmin int64      `db:"is_super_admin" json:"is_super_admin"`
	RoleType     *int64     `db:"role_type" json:"role_type"`
	DataScope    int64      `db:"data_scope" json:"data_scope"`
	Enabled      int64      `db:"enabled" json:"enabled"`
	Sort         int64      `db:"sort" json:"sort"`
	Remark       *string    `db:"remark" json:"remark"`
	CreatedBy    *int64     `db:"created_by" json:"created_by"`
	UpdatedBy    *int64     `db:"updated_by" json:"updated_by"`
	CreatedAt    *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt    *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt    *Timestamp `db:"deleted_at" json:"deleted_at"`
}

package models

// Dept is one row of sys_dept.
type Dept struct {
	ID           int64      `db:"id" json:"id"`
	Pid          *int64     `db:"pid" json:"pid"`
	Level        *string    `db:"level" json:"level"`
	Code         *string    `db:"code" json:"code"`
	Name         *string    `db:"name" json:"name"`
	MainLeaderID *string    `db:"main_leader_id" json:"main_leader_id"`
	Phone        *string    `db:"phone" json:"phone"`
	Enabled      int64      `db:"enabled" json:"enabled"`
	Sort         int64      `db:"sort" json:"sort"`
	CreatedBy    *int64     `db:"created_by" json:"created_by"`
	UpdatedBy    *int64     `db:"updated_by" json:"updated_by"`
	CreatedAt    *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt    *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt    *Timestamp `db:"deleted_at" json:"deleted_at"`
	Remark       *string    `db:"remark" json:"remark"`
}

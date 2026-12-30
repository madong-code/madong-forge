package models

// Config is one row of sys_config.
type Config struct {
	ID        int64      `db:"id" json:"id"`
	Source    string     `db:"source" json:"source"`
	GroupCode *string    `db:"group_code" json:"group_code"`
	Code      string     `db:"code" json:"code"`
	Name      string     `db:"name" json:"name"`
	Content   *string    `db:"content" json:"content"`
	IsSys     int64      `db:"is_sys" json:"is_sys"`
	Enabled   int64      `db:"enabled" json:"enabled"`
	Sort      int64      `db:"sort" json:"sort"`
	CreatedAt *Timestamp `db:"created_at" json:"created_at"`
	CreatedBy *int64     `db:"created_by" json:"created_by"`
	UpdatedAt *Timestamp `db:"updated_at" json:"updated_at"`
	UpdatedBy *int64     `db:"updated_by" json:"updated_by"`
	DeletedAt *Timestamp `db:"deleted_at" json:"deleted_at"`
	Remark    *string    `db:"remark" json:"remark"`
}

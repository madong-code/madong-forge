package models

// Setting is one row of ai_setting.
type Setting struct {
	ID        int64   `db:"id" json:"id,string"`
	TenantID  int64   `db:"tenant_id" json:"tenant_id,string"`
	Key       string  `db:"key" json:"key"`
	Value     *string `db:"value" json:"value"`
	GroupName string  `db:"group_name" json:"group_name"`
	Remark    string  `db:"remark" json:"remark"`
	UpdatedBy int64   `db:"updated_by" json:"updated_by"`
	CreatedAt *int64  `db:"created_at" json:"created_at"`
	UpdatedAt *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy int64   `db:"created_by" json:"created_by"`
}

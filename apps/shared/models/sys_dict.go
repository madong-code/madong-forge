package models

// Dict is one row of sys_dict.
type Dict struct {
	ID          int64      `db:"id" json:"id"`
	GroupCode   *string    `db:"group_code" json:"group_code"`
	Name        *string    `db:"name" json:"name"`
	Code        *string    `db:"code" json:"code"`
	Sort        int64      `db:"sort" json:"sort"`
	DataType    int64      `db:"data_type" json:"data_type"`
	Description *string    `db:"description" json:"description"`
	Enabled     int64      `db:"enabled" json:"enabled"`
	CreatedBy   *int64     `db:"created_by" json:"created_by"`
	UpdatedBy   *int64     `db:"updated_by" json:"updated_by"`
	CreatedAt   *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt   *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt   *Timestamp `db:"deleted_at" json:"deleted_at"`
}

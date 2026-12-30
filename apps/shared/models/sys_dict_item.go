package models

// DictItem is one row of sys_dict_item.
type DictItem struct {
	ID         int64      `db:"id" json:"id"`
	DictID     *int64     `db:"dict_id" json:"dict_id"`
	Label      *string    `db:"label" json:"label"`
	Value      *string    `db:"value" json:"value"`
	Code       *string    `db:"code" json:"code"`
	Color      *string    `db:"color" json:"color"`
	OtherClass *string    `db:"other_class" json:"other_class"`
	Sort       int64      `db:"sort" json:"sort"`
	Enabled    int64      `db:"enabled" json:"enabled"`
	CreatedBy  *int64     `db:"created_by" json:"created_by"`
	UpdatedBy  *int64     `db:"updated_by" json:"updated_by"`
	CreatedAt  *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt  *Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt  *Timestamp `db:"deleted_at" json:"deleted_at"`
	Remark     *string    `db:"remark" json:"remark"`
}

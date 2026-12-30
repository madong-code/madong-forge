package models

// Space is one row of ai_space.
type Space struct {
	ID          int64  `db:"id" json:"id,string"`
	TenantID    int64  `db:"tenant_id" json:"tenant_id,string"`
	UserType    string `db:"user_type" json:"user_type"`
	UserID      int64  `db:"user_id" json:"user_id,string"`
	VisitorID   string `db:"visitor_id" json:"visitor_id"`
	Name        string `db:"name" json:"name"`
	Description string `db:"description" json:"description"`
	Icon        string `db:"icon" json:"icon"`
	IsDefault   int64  `db:"is_default" json:"is_default"`
	Sort        int64  `db:"sort" json:"sort"`
	CreatedAt   *int64 `db:"created_at" json:"created_at"`
	UpdatedAt   *int64 `db:"updated_at" json:"updated_at"`
	DeletedAt   *int64 `db:"deleted_at" json:"deleted_at"`
	CreatedBy   int64  `db:"created_by" json:"created_by"`
	UpdatedBy   int64  `db:"updated_by" json:"updated_by"`
}

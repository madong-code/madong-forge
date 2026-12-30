package models

// Project is one row of ai_project.
type Project struct {
	ID           int64  `db:"id" json:"id,string"`
	TenantID     int64  `db:"tenant_id" json:"tenant_id,string"`
	SpaceID      int64  `db:"space_id" json:"space_id,string"`
	UserType     string `db:"user_type" json:"user_type"`
	UserID       int64  `db:"user_id" json:"user_id,string"`
	VisitorID    string `db:"visitor_id" json:"visitor_id"`
	Name         string `db:"name" json:"name"`
	Category     string `db:"category" json:"category"`
	Description  string `db:"description" json:"description"`
	Status       int64  `db:"status" json:"status"`
	Sort         int64  `db:"sort" json:"sort"`
	LastActiveAt int64  `db:"last_active_at" json:"last_active_at"`
	CreatedAt    *int64 `db:"created_at" json:"created_at"`
	UpdatedAt    *int64 `db:"updated_at" json:"updated_at"`
	DeletedAt    *int64 `db:"deleted_at" json:"deleted_at"`
	CreatedBy    int64  `db:"created_by" json:"created_by"`
	UpdatedBy    int64  `db:"updated_by" json:"updated_by"`
}

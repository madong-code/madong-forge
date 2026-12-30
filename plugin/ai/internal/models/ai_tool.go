package models

// Tool is one row of ai_tool.
type Tool struct {
	ID              int64   `db:"id" json:"id,string"`
	TenantID        int64   `db:"tenant_id" json:"tenant_id,string"`
	Code            string  `db:"code" json:"code"`
	Name            string  `db:"name" json:"name"`
	Kind            string  `db:"kind" json:"kind"`
	Source          string  `db:"source" json:"source"`
	Description     string  `db:"description" json:"description"`
	SchemaJSON      *string `db:"schema_json" json:"schema_json"`
	RiskLevel       int64   `db:"risk_level" json:"risk_level"`
	PermissionCode  string  `db:"permission_code" json:"permission_code"`
	RequiresConfirm int64   `db:"requires_confirm" json:"requires_confirm"`
	SurfacesJSON    string  `db:"surfaces_json" json:"surfaces_json"`
	Status          int64   `db:"status" json:"status"`
	Sort            int64   `db:"sort" json:"sort"`
	Remark          *string `db:"remark" json:"remark"`
	CreatedAt       *int64  `db:"created_at" json:"created_at"`
	UpdatedAt       *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt       *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy       int64   `db:"created_by" json:"created_by"`
	UpdatedBy       int64   `db:"updated_by" json:"updated_by"`
}

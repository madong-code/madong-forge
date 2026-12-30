package models

// Flow is one row of ai_flow.
type Flow struct {
	ID          int64   `db:"id" json:"id,string"`
	TenantID    int64   `db:"tenant_id" json:"tenant_id,string"`
	Name        string  `db:"name" json:"name"`
	Code        *string `db:"code" json:"code"`
	Description string  `db:"description" json:"description"`
	Category    string  `db:"category" json:"category"`
	IsTemplate  int64   `db:"is_template" json:"is_template"`
	TemplateKey *string `db:"template_key" json:"template_key"`
	Icon        string  `db:"icon" json:"icon"`
	GraphJSON   string  `db:"graph_json" json:"graph_json"`
	Version     int64   `db:"version" json:"version"`
	Status      string  `db:"status" json:"status"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt   *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy   int64   `db:"created_by" json:"created_by"`
	UpdatedBy   int64   `db:"updated_by" json:"updated_by"`
}

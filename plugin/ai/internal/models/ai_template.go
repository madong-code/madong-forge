package models

// Template is one row of ai_template.
type Template struct {
	ID          int64   `db:"id" json:"id,string"`
	TenantID    int64   `db:"tenant_id" json:"tenant_id,string"`
	Key         string  `db:"key" json:"key"`
	Category    string  `db:"category" json:"category"`
	NameJSON    *string `db:"name_json" json:"name_json"`
	PromptJSON  *string `db:"prompt_json" json:"prompt_json"`
	DescJSON    *string `db:"desc_json" json:"desc_json"`
	Domain      string  `db:"domain" json:"domain"`
	Icon        string  `db:"icon" json:"icon"`
	Color       string  `db:"color" json:"color"`
	PayloadJSON *string `db:"payload_json" json:"payload_json"`
	Priority    int64   `db:"priority" json:"priority"`
	Enabled     int64   `db:"enabled" json:"enabled"`
	IsSystem    int64   `db:"is_system" json:"is_system"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt   *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy   int64   `db:"created_by" json:"created_by"`
	UpdatedBy   int64   `db:"updated_by" json:"updated_by"`
}

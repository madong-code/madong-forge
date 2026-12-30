package models

// Model is one row of ai_model.
type Model struct {
	ID               int64   `db:"id" json:"id,string"`
	TenantID         int64   `db:"tenant_id" json:"tenant_id,string"`
	ProviderID       int64   `db:"provider_id" json:"provider_id,string"`
	Name             string  `db:"name" json:"name"`
	ModelCode        string  `db:"model_code" json:"model_code"`
	CapabilitiesJSON string  `db:"capabilities_json" json:"capabilities_json"`
	ContextWindow    int64   `db:"context_window" json:"context_window"`
	MaxOutput        int64   `db:"max_output" json:"max_output"`
	Temperature      float64 `db:"temperature" json:"temperature"`
	TopP             float64 `db:"top_p" json:"top_p"`
	PriceInput       float64 `db:"price_input" json:"price_input"`
	PriceOutput      float64 `db:"price_output" json:"price_output"`
	RpmLimit         int64   `db:"rpm_limit" json:"rpm_limit"`
	AllowWeb         int64   `db:"allow_web" json:"allow_web"`
	Status           int64   `db:"status" json:"status"`
	IsDefault        int64   `db:"is_default" json:"is_default"`
	Sort             int64   `db:"sort" json:"sort"`
	Remark           *string `db:"remark" json:"remark"`
	CreatedAt        *int64  `db:"created_at" json:"created_at"`
	UpdatedAt        *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt        *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy        int64   `db:"created_by" json:"created_by"`
	UpdatedBy        int64   `db:"updated_by" json:"updated_by"`
}

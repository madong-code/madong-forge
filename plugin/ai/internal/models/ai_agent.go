package models

// Agent is one row of ai_agent.
type Agent struct {
	ID              int64   `db:"id" json:"id,string"`
	TenantID        int64   `db:"tenant_id" json:"tenant_id,string"`
	Code            string  `db:"code" json:"code"`
	Name            string  `db:"name" json:"name"`
	Avatar          string  `db:"avatar" json:"avatar"`
	Description     string  `db:"description" json:"description"`
	SystemPrompt    string  `db:"system_prompt" json:"system_prompt"`
	Greeting        string  `db:"greeting" json:"greeting"`
	SuggestionsJSON *string `db:"suggestions_json" json:"suggestions_json"`
	ModelID         int64   `db:"model_id" json:"model_id,string"`
	ToolCodesJSON   *string `db:"tool_codes_json" json:"tool_codes_json"`
	KBIdsJSON       *string `db:"kb_ids_json" json:"kb_ids_json"`
	ParamsJSON      *string `db:"params_json" json:"params_json"`
	Mode            string  `db:"mode" json:"mode"`
	Surface         string  `db:"surface" json:"surface"`
	Visibility      string  `db:"visibility" json:"visibility"`
	IsSystem        int64   `db:"is_system" json:"is_system"`
	Status          int64   `db:"status" json:"status"`
	Sort            int64   `db:"sort" json:"sort"`
	UsageCount      int64   `db:"usage_count" json:"usage_count"`
	CreatedAt       *int64  `db:"created_at" json:"created_at"`
	UpdatedAt       *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt       *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy       int64   `db:"created_by" json:"created_by"`
	UpdatedBy       int64   `db:"updated_by" json:"updated_by"`
}

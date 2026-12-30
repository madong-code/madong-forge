package models

// AgentTeam is one row of ai_agent_team.
type AgentTeam struct {
	ID              int64   `db:"id" json:"id,string"`
	TenantID        int64   `db:"tenant_id" json:"tenant_id,string"`
	Code            string  `db:"code" json:"code"`
	NameJSON        *string `db:"name_json" json:"name_json"`
	DescJSON        *string `db:"desc_json" json:"desc_json"`
	Icon            string  `db:"icon" json:"icon"`
	MemberCodesJSON *string `db:"member_codes_json" json:"member_codes_json"`
	Priority        int64   `db:"priority" json:"priority"`
	Status          int64   `db:"status" json:"status"`
	IsSystem        int64   `db:"is_system" json:"is_system"`
	CreatedAt       *int64  `db:"created_at" json:"created_at"`
	UpdatedAt       *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt       *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy       int64   `db:"created_by" json:"created_by"`
	UpdatedBy       int64   `db:"updated_by" json:"updated_by"`
}

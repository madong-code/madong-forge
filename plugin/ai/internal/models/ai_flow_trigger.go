package models

// FlowTrigger is one row of ai_flow_trigger.
type FlowTrigger struct {
	ID            int64   `db:"id" json:"id,string"`
	TenantID      int64   `db:"tenant_id" json:"tenant_id,string"`
	FlowID        int64   `db:"flow_id" json:"flow_id,string"`
	Type          string  `db:"type" json:"type"`
	ConfigJSON    *string `db:"config_json" json:"config_json"`
	Status        int64   `db:"status" json:"status"`
	NextRunAt     *int64  `db:"next_run_at" json:"next_run_at"`
	LastRunAt     *int64  `db:"last_run_at" json:"last_run_at"`
	LastRunStatus string  `db:"last_run_status" json:"last_run_status"`
	CreatedAt     *int64  `db:"created_at" json:"created_at"`
	UpdatedAt     *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt     *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy     int64   `db:"created_by" json:"created_by"`
	UpdatedBy     int64   `db:"updated_by" json:"updated_by"`
}

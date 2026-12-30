package models

// FlowRun is one row of ai_flow_run.
type FlowRun struct {
	ID            int64   `db:"id" json:"id,string"`
	TenantID      int64   `db:"tenant_id" json:"tenant_id,string"`
	FlowID        int64   `db:"flow_id" json:"flow_id,string"`
	FlowVersion   int64   `db:"flow_version" json:"flow_version"`
	TriggerID     int64   `db:"trigger_id" json:"trigger_id,string"`
	TriggerType   string  `db:"trigger_type" json:"trigger_type"`
	Status        string  `db:"status" json:"status"`
	GraphSnapshot *string `db:"graph_snapshot" json:"graph_snapshot"`
	InputJSON     *string `db:"input_json" json:"input_json"`
	OutputJSON    *string `db:"output_json" json:"output_json"`
	ErrorMsg      string  `db:"error_msg" json:"error_msg"`
	UserType      string  `db:"user_type" json:"user_type"`
	UserID        int64   `db:"user_id" json:"user_id,string"`
	StartedAt     *int64  `db:"started_at" json:"started_at"`
	FinishedAt    *int64  `db:"finished_at" json:"finished_at"`
	DurationMs    int64   `db:"duration_ms" json:"duration_ms"`
	CreatedAt     *int64  `db:"created_at" json:"created_at"`
	UpdatedAt     *int64  `db:"updated_at" json:"updated_at"`
	CreatedBy     int64   `db:"created_by" json:"created_by"`
	UpdatedBy     int64   `db:"updated_by" json:"updated_by"`
}

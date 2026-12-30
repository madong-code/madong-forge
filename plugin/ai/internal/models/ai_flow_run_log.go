package models

// FlowRunLog is one row of ai_flow_run_log.
type FlowRunLog struct {
	ID         int64   `db:"id" json:"id,string"`
	TenantID   int64   `db:"tenant_id" json:"tenant_id,string"`
	RunID      int64   `db:"run_id" json:"run_id,string"`
	NodeID     string  `db:"node_id" json:"node_id"`
	NodeType   string  `db:"node_type" json:"node_type"`
	NodeName   string  `db:"node_name" json:"node_name"`
	Seq        int64   `db:"seq" json:"seq"`
	Status     string  `db:"status" json:"status"`
	InputJSON  *string `db:"input_json" json:"input_json"`
	OutputJSON *string `db:"output_json" json:"output_json"`
	Tokens     int64   `db:"tokens" json:"tokens"`
	LatencyMs  int64   `db:"latency_ms" json:"latency_ms"`
	ErrorMsg   string  `db:"error_msg" json:"error_msg"`
	StartedAt  *int64  `db:"started_at" json:"started_at"`
	FinishedAt *int64  `db:"finished_at" json:"finished_at"`
	CreatedAt  *int64  `db:"created_at" json:"created_at"`
	CreatedBy  int64   `db:"created_by" json:"created_by"`
}

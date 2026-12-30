package models

// SandboxJob is one row of ai_sandbox_job.
type SandboxJob struct {
	ID              int64   `db:"id" json:"id,string"`
	TenantID        int64   `db:"tenant_id" json:"tenant_id,string"`
	Source          string  `db:"source" json:"source"`
	TaskID          int64   `db:"task_id" json:"task_id,string"`
	TaskStepID      int64   `db:"task_step_id" json:"task_step_id,string"`
	FlowRunID       int64   `db:"flow_run_id" json:"flow_run_id,string"`
	FlowNodeID      string  `db:"flow_node_id" json:"flow_node_id"`
	UserType        string  `db:"user_type" json:"user_type"`
	UserID          int64   `db:"user_id" json:"user_id,string"`
	VisitorID       string  `db:"visitor_id" json:"visitor_id"`
	Language        string  `db:"language" json:"language"`
	Code            string  `db:"code" json:"code"`
	FilesJSON       *string `db:"files_json" json:"files_json"`
	PolicyJSON      *string `db:"policy_json" json:"policy_json"`
	Driver          string  `db:"driver" json:"driver"`
	Status          string  `db:"status" json:"status"`
	ExitCode        *int64  `db:"exit_code" json:"exit_code"`
	Stdout          *string `db:"stdout" json:"stdout"`
	Stderr          *string `db:"stderr" json:"stderr"`
	OutputTruncated int64   `db:"output_truncated" json:"output_truncated"`
	ArtifactsJSON   *string `db:"artifacts_json" json:"artifacts_json"`
	ErrorMsg        string  `db:"error_msg" json:"error_msg"`
	RequestID       string  `db:"request_id" json:"request_id"`
	StartedAt       *int64  `db:"started_at" json:"started_at"`
	FinishedAt      *int64  `db:"finished_at" json:"finished_at"`
	DurationMs      int64   `db:"duration_ms" json:"duration_ms"`
	CreatedAt       *int64  `db:"created_at" json:"created_at"`
	UpdatedAt       *int64  `db:"updated_at" json:"updated_at"`
	CreatedBy       int64   `db:"created_by" json:"created_by"`
	UpdatedBy       int64   `db:"updated_by" json:"updated_by"`
}

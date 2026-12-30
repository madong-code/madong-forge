package models

// Task is one row of ai_task.
type Task struct {
	ID                int64   `db:"id" json:"id,string"`
	TenantID          int64   `db:"tenant_id" json:"tenant_id,string"`
	ConversationID    int64   `db:"conversation_id" json:"conversation_id,string"`
	UserType          string  `db:"user_type" json:"user_type"`
	UserID            int64   `db:"user_id" json:"user_id,string"`
	VisitorID         string  `db:"visitor_id" json:"visitor_id"`
	AgentID           int64   `db:"agent_id" json:"agent_id,string"`
	AgentSnapshotJSON *string `db:"agent_snapshot_json" json:"agent_snapshot_json"`
	ModelID           int64   `db:"model_id" json:"model_id,string"`
	Title             string  `db:"title" json:"title"`
	Goal              string  `db:"goal" json:"goal"`
	TaskType          string  `db:"task_type" json:"task_type"`
	Status            string  `db:"status" json:"status"`
	PlanJSON          *string `db:"plan_json" json:"plan_json"`
	StepTotal         int64   `db:"step_total" json:"step_total"`
	StepDone          int64   `db:"step_done" json:"step_done"`
	ResultSummary     *string `db:"result_summary" json:"result_summary"`
	ErrorMsg          string  `db:"error_msg" json:"error_msg"`
	PromptTokens      int64   `db:"prompt_tokens" json:"prompt_tokens"`
	CompletionTokens  int64   `db:"completion_tokens" json:"completion_tokens"`
	CancelRequested   int64   `db:"cancel_requested" json:"cancel_requested"`
	MaxSteps          int64   `db:"max_steps" json:"max_steps"`
	StartedAt         *int64  `db:"started_at" json:"started_at"`
	FinishedAt        *int64  `db:"finished_at" json:"finished_at"`
	DurationMs        int64   `db:"duration_ms" json:"duration_ms"`
	CreatedAt         *int64  `db:"created_at" json:"created_at"`
	UpdatedAt         *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt         *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy         int64   `db:"created_by" json:"created_by"`
	UpdatedBy         int64   `db:"updated_by" json:"updated_by"`
}

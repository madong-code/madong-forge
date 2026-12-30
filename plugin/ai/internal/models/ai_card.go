package models

// Card is one row of ai_card.
type Card struct {
	ID            int64  `db:"id" json:"id,string"`
	TenantID      int64  `db:"tenant_id" json:"tenant_id,string"`
	UserType      string `db:"user_type" json:"user_type"`
	UserID        int64  `db:"user_id" json:"user_id,string"`
	Title         string `db:"title" json:"title"`
	Icon          string `db:"icon" json:"icon"`
	AgentID       int64  `db:"agent_id" json:"agent_id,string"`
	ModelID       int64  `db:"model_id" json:"model_id,string"`
	Prompt        string `db:"prompt" json:"prompt"`
	ScheduleCron  string `db:"schedule_cron" json:"schedule_cron"`
	OutputType    string `db:"output_type" json:"output_type"`
	Status        string `db:"status" json:"status"`
	FailCount     int64  `db:"fail_count" json:"fail_count"`
	NextRunAt     *int64 `db:"next_run_at" json:"next_run_at"`
	LastRunAt     *int64 `db:"last_run_at" json:"last_run_at"`
	LastRunStatus string `db:"last_run_status" json:"last_run_status"`
	LastRunID     int64  `db:"last_run_id" json:"last_run_id,string"`
	CreatedAt     *int64 `db:"created_at" json:"created_at"`
	UpdatedAt     *int64 `db:"updated_at" json:"updated_at"`
	DeletedAt     *int64 `db:"deleted_at" json:"deleted_at"`
	CreatedBy     int64  `db:"created_by" json:"created_by"`
	UpdatedBy     int64  `db:"updated_by" json:"updated_by"`
}

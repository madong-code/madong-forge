package models

// TaskStep is one row of ai_task_step.
type TaskStep struct {
	ID         int64   `db:"id" json:"id,string"`
	TenantID   int64   `db:"tenant_id" json:"tenant_id,string"`
	TaskID     int64   `db:"task_id" json:"task_id,string"`
	Seq        int64   `db:"seq" json:"seq"`
	Title      string  `db:"title" json:"title"`
	Goal       string  `db:"goal" json:"goal"`
	Status     string  `db:"status" json:"status"`
	Summary    *string `db:"summary" json:"summary"`
	DetailJSON *string `db:"detail_json" json:"detail_json"`
	ErrorMsg   string  `db:"error_msg" json:"error_msg"`
	StartedAt  *int64  `db:"started_at" json:"started_at"`
	FinishedAt *int64  `db:"finished_at" json:"finished_at"`
	CreatedAt  *int64  `db:"created_at" json:"created_at"`
	UpdatedAt  *int64  `db:"updated_at" json:"updated_at"`
	CreatedBy  int64   `db:"created_by" json:"created_by"`
	UpdatedBy  int64   `db:"updated_by" json:"updated_by"`
}

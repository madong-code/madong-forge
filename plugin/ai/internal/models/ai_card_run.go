package models

// CardRun is one row of ai_card_run.
type CardRun struct {
	ID               int64   `db:"id" json:"id,string"`
	TenantID         int64   `db:"tenant_id" json:"tenant_id,string"`
	CardID           int64   `db:"card_id" json:"card_id,string"`
	Status           string  `db:"status" json:"status"`
	ScheduledAt      *int64  `db:"scheduled_at" json:"scheduled_at"`
	StartedAt        *int64  `db:"started_at" json:"started_at"`
	FinishedAt       *int64  `db:"finished_at" json:"finished_at"`
	Output           *string `db:"output" json:"output"`
	ErrorMsg         string  `db:"error_msg" json:"error_msg"`
	PromptTokens     int64   `db:"prompt_tokens" json:"prompt_tokens"`
	CompletionTokens int64   `db:"completion_tokens" json:"completion_tokens"`
	CreatedAt        *int64  `db:"created_at" json:"created_at"`
	CreatedBy        int64   `db:"created_by" json:"created_by"`
}

package models

// Action is one row of ai_action.
type Action struct {
	ID             int64   `db:"id" json:"id,string"`
	TenantID       int64   `db:"tenant_id" json:"tenant_id,string"`
	Token          string  `db:"token" json:"token"`
	Channel        string  `db:"channel" json:"channel"`
	UserType       string  `db:"user_type" json:"user_type"`
	UserID         int64   `db:"user_id" json:"user_id,string"`
	ConversationID int64   `db:"conversation_id" json:"conversation_id,string"`
	MessageID      int64   `db:"message_id" json:"message_id,string"`
	TaskID         int64   `db:"task_id" json:"task_id,string"`
	FlowRunID      int64   `db:"flow_run_id" json:"flow_run_id,string"`
	ToolCode       string  `db:"tool_code" json:"tool_code"`
	ArgsJSON       string  `db:"args_json" json:"args_json"`
	RiskLevel      int64   `db:"risk_level" json:"risk_level"`
	Status         string  `db:"status" json:"status"`
	ResultJSON     *string `db:"result_json" json:"result_json"`
	ErrorMsg       *string `db:"error_msg" json:"error_msg"`
	ApprovedBy     int64   `db:"approved_by" json:"approved_by"`
	DecidedAt      *int64  `db:"decided_at" json:"decided_at"`
	ExecutedAt     *int64  `db:"executed_at" json:"executed_at"`
	ExpiresAt      int64   `db:"expires_at" json:"expires_at"`
	CreatedAt      *int64  `db:"created_at" json:"created_at"`
	UpdatedAt      *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt      *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy      int64   `db:"created_by" json:"created_by"`
	UpdatedBy      int64   `db:"updated_by" json:"updated_by"`
}

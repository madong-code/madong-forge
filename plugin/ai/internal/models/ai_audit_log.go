package models

// AuditLog is one row of ai_audit_log.
type AuditLog struct {
	ID           int64   `db:"id" json:"id,string"`
	TenantID     int64   `db:"tenant_id" json:"tenant_id,string"`
	RequestID    string  `db:"request_id" json:"request_id"`
	Channel      string  `db:"channel" json:"channel"`
	UserType     string  `db:"user_type" json:"user_type"`
	UserID       int64   `db:"user_id" json:"user_id,string"`
	ActorName    string  `db:"actor_name" json:"actor_name"`
	Action       string  `db:"action" json:"action"`
	TargetType   string  `db:"target_type" json:"target_type"`
	TargetID     string  `db:"target_id" json:"target_id"`
	ParamsJSON   *string `db:"params_json" json:"params_json"`
	ResultStatus string  `db:"result_status" json:"result_status"`
	ErrorCode    string  `db:"error_code" json:"error_code"`
	DurationMs   int64   `db:"duration_ms" json:"duration_ms"`
	Ip           string  `db:"ip" json:"ip"`
	UserAgent    string  `db:"user_agent" json:"user_agent"`
	CreatedAt    *int64  `db:"created_at" json:"created_at"`
}

package models

// Conversation is one row of ai_conversation.
type Conversation struct {
	ID                int64   `db:"id" json:"id,string"`
	TenantID          int64   `db:"tenant_id" json:"tenant_id,string"`
	Channel           string  `db:"channel" json:"channel"`
	UserType          string  `db:"user_type" json:"user_type"`
	UserID            int64   `db:"user_id" json:"user_id,string"`
	VisitorID         string  `db:"visitor_id" json:"visitor_id"`
	Title             string  `db:"title" json:"title"`
	AgentID           int64   `db:"agent_id" json:"agent_id,string"`
	AgentSnapshotJSON *string `db:"agent_snapshot_json" json:"agent_snapshot_json"`
	ModelID           int64   `db:"model_id" json:"model_id,string"`
	Mode              string  `db:"mode" json:"mode"`
	Source            string  `db:"source" json:"source"`
	SpaceID           int64   `db:"space_id" json:"space_id,string"`
	ProjectID         int64   `db:"project_id" json:"project_id,string"`
	Pinned            int64   `db:"pinned" json:"pinned"`
	MessageCount      int64   `db:"message_count" json:"message_count"`
	LastMessageAt     *int64  `db:"last_message_at" json:"last_message_at"`
	CreatedAt         *int64  `db:"created_at" json:"created_at"`
	UpdatedAt         *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt         *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy         int64   `db:"created_by" json:"created_by"`
	UpdatedBy         int64   `db:"updated_by" json:"updated_by"`
}

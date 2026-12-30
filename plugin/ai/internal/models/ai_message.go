package models

// Message is one row of ai_message.
type Message struct {
	ID               int64   `db:"id" json:"id,string"`
	TenantID         int64   `db:"tenant_id" json:"tenant_id,string"`
	ConversationID   int64   `db:"conversation_id" json:"conversation_id,string"`
	Role             string  `db:"role" json:"role"`
	Content          *string `db:"content" json:"content"`
	ReasoningContent *string `db:"reasoning_content" json:"reasoning_content"`
	AttachmentsJSON  *string `db:"attachments_json" json:"attachments_json"`
	ToolCallsJSON    *string `db:"tool_calls_json" json:"tool_calls_json"`
	ToolCallID       *string `db:"tool_call_id" json:"tool_call_id"`
	CitationsJSON    *string `db:"citations_json" json:"citations_json"`
	ModelID          int64   `db:"model_id" json:"model_id,string"`
	ModelCode        string  `db:"model_code" json:"model_code"`
	PromptTokens     int64   `db:"prompt_tokens" json:"prompt_tokens"`
	CompletionTokens int64   `db:"completion_tokens" json:"completion_tokens"`
	Status           string  `db:"status" json:"status"`
	ErrorMsg         *string `db:"error_msg" json:"error_msg"`
	CreatedAt        *int64  `db:"created_at" json:"created_at"`
	UpdatedAt        *int64  `db:"updated_at" json:"updated_at"`
	CreatedBy        int64   `db:"created_by" json:"created_by"`
	UpdatedBy        int64   `db:"updated_by" json:"updated_by"`
}

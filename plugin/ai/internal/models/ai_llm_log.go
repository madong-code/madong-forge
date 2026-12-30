package models

// LLMLog is one row of ai_llm_log.
type LLMLog struct {
	ID               int64  `db:"id" json:"id,string"`
	TenantID         int64  `db:"tenant_id" json:"tenant_id,string"`
	RequestID        string `db:"request_id" json:"request_id"`
	Channel          string `db:"channel" json:"channel"`
	Scene            string `db:"scene" json:"scene"`
	UserType         string `db:"user_type" json:"user_type"`
	UserID           int64  `db:"user_id" json:"user_id,string"`
	AgentID          int64  `db:"agent_id" json:"agent_id,string"`
	ConversationID   int64  `db:"conversation_id" json:"conversation_id,string"`
	MessageID        int64  `db:"message_id" json:"message_id,string"`
	TaskID           int64  `db:"task_id" json:"task_id,string"`
	FlowRunID        int64  `db:"flow_run_id" json:"flow_run_id,string"`
	CardID           int64  `db:"card_id" json:"card_id,string"`
	CardRunID        int64  `db:"card_run_id" json:"card_run_id,string"`
	ProviderID       int64  `db:"provider_id" json:"provider_id,string"`
	ModelID          int64  `db:"model_id" json:"model_id,string"`
	ModelCode        string `db:"model_code" json:"model_code"`
	PromptTokens     int64  `db:"prompt_tokens" json:"prompt_tokens"`
	CompletionTokens int64  `db:"completion_tokens" json:"completion_tokens"`
	TotalTokens      int64  `db:"total_tokens" json:"total_tokens"`
	LatencyMs        int64  `db:"latency_ms" json:"latency_ms"`
	Status           string `db:"status" json:"status"`
	ErrorMsg         string `db:"error_msg" json:"error_msg"`
	CreatedAt        *int64 `db:"created_at" json:"created_at"`
}

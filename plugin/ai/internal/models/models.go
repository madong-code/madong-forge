// Package models holds row shapes for the 31 ai_* tables converted from
// PHP plugin/ai/resource/database/migrations.
package models

// Provider is one row of ai_provider.
type Provider struct {
	ID               int64   `db:"id" json:"id,string"`
	TenantID         int64   `db:"tenant_id" json:"tenant_id,string"`
	Name             string  `db:"name" json:"name"`
	Protocol         string  `db:"protocol" json:"protocol"`
	BaseURL          string  `db:"base_url" json:"base_url"`
	ApiKeyCipher     *string `db:"api_key_cipher" json:"api_key_cipher"`
	ApiKeyMask       string  `db:"api_key_mask" json:"api_key_mask"`
	ExtraHeadersJSON *string `db:"extra_headers_json" json:"extra_headers_json"`
	TimeoutSeconds   int64   `db:"timeout_seconds" json:"timeout_seconds"`
	Status           int64   `db:"status" json:"status"`
	Sort             int64   `db:"sort" json:"sort"`
	Remark           *string `db:"remark" json:"remark"`
	CreatedAt        *int64  `db:"created_at" json:"created_at"`
	UpdatedAt        *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt        *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy        int64   `db:"created_by" json:"created_by"`
	UpdatedBy        int64   `db:"updated_by" json:"updated_by"`
}

func (Provider) TableName() string { return "ai_provider" }

// Model is one row of ai_model.
type Model struct {
	ID               int64   `db:"id" json:"id,string"`
	TenantID         int64   `db:"tenant_id" json:"tenant_id,string"`
	ProviderID       int64   `db:"provider_id" json:"provider_id,string"`
	Name             string  `db:"name" json:"name"`
	ModelCode        string  `db:"model_code" json:"model_code"`
	CapabilitiesJSON string  `db:"capabilities_json" json:"capabilities_json"`
	ContextWindow    int64   `db:"context_window" json:"context_window"`
	MaxOutput        int64   `db:"max_output" json:"max_output"`
	Temperature      float64 `db:"temperature" json:"temperature"`
	TopP             float64 `db:"top_p" json:"top_p"`
	PriceInput       float64 `db:"price_input" json:"price_input"`
	PriceOutput      float64 `db:"price_output" json:"price_output"`
	RpmLimit         int64   `db:"rpm_limit" json:"rpm_limit"`
	AllowWeb         int64   `db:"allow_web" json:"allow_web"`
	Status           int64   `db:"status" json:"status"`
	IsDefault        int64   `db:"is_default" json:"is_default"`
	Sort             int64   `db:"sort" json:"sort"`
	Remark           *string `db:"remark" json:"remark"`
	CreatedAt        *int64  `db:"created_at" json:"created_at"`
	UpdatedAt        *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt        *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy        int64   `db:"created_by" json:"created_by"`
	UpdatedBy        int64   `db:"updated_by" json:"updated_by"`
}

func (Model) TableName() string { return "ai_model" }

// SceneModel is one row of ai_scene_model.
type SceneModel struct {
	ID        int64  `db:"id" json:"id,string"`
	TenantID  int64  `db:"tenant_id" json:"tenant_id,string"`
	Scene     string `db:"scene" json:"scene"`
	ModelID   int64  `db:"model_id" json:"model_id,string"`
	CreatedAt *int64 `db:"created_at" json:"created_at"`
	UpdatedAt *int64 `db:"updated_at" json:"updated_at"`
	DeletedAt *int64 `db:"deleted_at" json:"deleted_at"`
	CreatedBy int64  `db:"created_by" json:"created_by"`
	UpdatedBy int64  `db:"updated_by" json:"updated_by"`
}

func (SceneModel) TableName() string { return "ai_scene_model" }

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

func (Conversation) TableName() string { return "ai_conversation" }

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

func (Message) TableName() string { return "ai_message" }

// Tool is one row of ai_tool.
type Tool struct {
	ID              int64   `db:"id" json:"id,string"`
	TenantID        int64   `db:"tenant_id" json:"tenant_id,string"`
	Code            string  `db:"code" json:"code"`
	Name            string  `db:"name" json:"name"`
	Kind            string  `db:"kind" json:"kind"`
	Source          string  `db:"source" json:"source"`
	Description     string  `db:"description" json:"description"`
	SchemaJSON      *string `db:"schema_json" json:"schema_json"`
	RiskLevel       int64   `db:"risk_level" json:"risk_level"`
	PermissionCode  string  `db:"permission_code" json:"permission_code"`
	RequiresConfirm int64   `db:"requires_confirm" json:"requires_confirm"`
	SurfacesJSON    string  `db:"surfaces_json" json:"surfaces_json"`
	Status          int64   `db:"status" json:"status"`
	Sort            int64   `db:"sort" json:"sort"`
	Remark          *string `db:"remark" json:"remark"`
	CreatedAt       *int64  `db:"created_at" json:"created_at"`
	UpdatedAt       *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt       *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy       int64   `db:"created_by" json:"created_by"`
	UpdatedBy       int64   `db:"updated_by" json:"updated_by"`
}

func (Tool) TableName() string { return "ai_tool" }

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

func (Action) TableName() string { return "ai_action" }

// Agent is one row of ai_agent.
type Agent struct {
	ID              int64   `db:"id" json:"id,string"`
	TenantID        int64   `db:"tenant_id" json:"tenant_id,string"`
	Code            string  `db:"code" json:"code"`
	Name            string  `db:"name" json:"name"`
	Avatar          string  `db:"avatar" json:"avatar"`
	Description     string  `db:"description" json:"description"`
	SystemPrompt    string  `db:"system_prompt" json:"system_prompt"`
	Greeting        string  `db:"greeting" json:"greeting"`
	SuggestionsJSON *string `db:"suggestions_json" json:"suggestions_json"`
	ModelID         int64   `db:"model_id" json:"model_id,string"`
	ToolCodesJSON   *string `db:"tool_codes_json" json:"tool_codes_json"`
	KBIdsJSON       *string `db:"kb_ids_json" json:"kb_ids_json"`
	ParamsJSON      *string `db:"params_json" json:"params_json"`
	Mode            string  `db:"mode" json:"mode"`
	Surface         string  `db:"surface" json:"surface"`
	Visibility      string  `db:"visibility" json:"visibility"`
	IsSystem        int64   `db:"is_system" json:"is_system"`
	Status          int64   `db:"status" json:"status"`
	Sort            int64   `db:"sort" json:"sort"`
	UsageCount      int64   `db:"usage_count" json:"usage_count"`
	CreatedAt       *int64  `db:"created_at" json:"created_at"`
	UpdatedAt       *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt       *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy       int64   `db:"created_by" json:"created_by"`
	UpdatedBy       int64   `db:"updated_by" json:"updated_by"`
}

func (Agent) TableName() string { return "ai_agent" }

// KnowledgeBase is one row of ai_knowledge_base.
type KnowledgeBase struct {
	ID               int64   `db:"id" json:"id,string"`
	TenantID         int64   `db:"tenant_id" json:"tenant_id,string"`
	Name             string  `db:"name" json:"name"`
	Code             *string `db:"code" json:"code"`
	Description      string  `db:"description" json:"description"`
	OwnerType        string  `db:"owner_type" json:"owner_type"`
	OwnerID          int64   `db:"owner_id" json:"owner_id,string"`
	Scope            string  `db:"scope" json:"scope"`
	ChunkSize        int64   `db:"chunk_size" json:"chunk_size"`
	ChunkOverlap     int64   `db:"chunk_overlap" json:"chunk_overlap"`
	VectorCollection string  `db:"vector_collection" json:"vector_collection"`
	DocCount         int64   `db:"doc_count" json:"doc_count"`
	ChunkCount       int64   `db:"chunk_count" json:"chunk_count"`
	TotalChars       int64   `db:"total_chars" json:"total_chars"`
	Status           int64   `db:"status" json:"status"`
	CreatedAt        *int64  `db:"created_at" json:"created_at"`
	UpdatedAt        *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt        *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy        int64   `db:"created_by" json:"created_by"`
	UpdatedBy        int64   `db:"updated_by" json:"updated_by"`
}

func (KnowledgeBase) TableName() string { return "ai_knowledge_base" }

// KnowledgeDoc is one row of ai_knowledge_doc.
type KnowledgeDoc struct {
	ID           int64  `db:"id" json:"id,string"`
	TenantID     int64  `db:"tenant_id" json:"tenant_id,string"`
	KBID         int64  `db:"kb_id" json:"kb_id,string"`
	Title        string `db:"title" json:"title"`
	SourceType   string `db:"source_type" json:"source_type"`
	FileID       int64  `db:"file_id" json:"file_id,string"`
	SourceURL    string `db:"source_url" json:"source_url"`
	FileName     string `db:"file_name" json:"file_name"`
	FileExt      string `db:"file_ext" json:"file_ext"`
	FileSize     int64  `db:"file_size" json:"file_size"`
	ParseStatus  string `db:"parse_status" json:"parse_status"`
	VectorStatus string `db:"vector_status" json:"vector_status"`
	ChunkCount   int64  `db:"chunk_count" json:"chunk_count"`
	CharCount    int64  `db:"char_count" json:"char_count"`
	ErrorMsg     string `db:"error_msg" json:"error_msg"`
	ParsedAt     *int64 `db:"parsed_at" json:"parsed_at"`
	CreatedAt    *int64 `db:"created_at" json:"created_at"`
	UpdatedAt    *int64 `db:"updated_at" json:"updated_at"`
	DeletedAt    *int64 `db:"deleted_at" json:"deleted_at"`
	CreatedBy    int64  `db:"created_by" json:"created_by"`
	UpdatedBy    int64  `db:"updated_by" json:"updated_by"`
}

func (KnowledgeDoc) TableName() string { return "ai_knowledge_doc" }

// KnowledgeChunk is one row of ai_knowledge_chunk.
type KnowledgeChunk struct {
	ID               int64  `db:"id" json:"id,string"`
	TenantID         int64  `db:"tenant_id" json:"tenant_id,string"`
	KBID             int64  `db:"kb_id" json:"kb_id,string"`
	DocID            int64  `db:"doc_id" json:"doc_id,string"`
	Seq              int64  `db:"seq" json:"seq"`
	Content          string `db:"content" json:"content"`
	CharLen          int64  `db:"char_len" json:"char_len"`
	VectorStatus     string `db:"vector_status" json:"vector_status"`
	VectorID         string `db:"vector_id" json:"vector_id"`
	EmbeddingModelID int64  `db:"embedding_model_id" json:"embedding_model_id,string"`
	CreatedAt        *int64 `db:"created_at" json:"created_at"`
	CreatedBy        int64  `db:"created_by" json:"created_by"`
}

func (KnowledgeChunk) TableName() string { return "ai_knowledge_chunk" }

// Memory is one row of ai_memory.
type Memory struct {
	ID         int64  `db:"id" json:"id,string"`
	TenantID   int64  `db:"tenant_id" json:"tenant_id,string"`
	UserType   string `db:"user_type" json:"user_type"`
	UserID     int64  `db:"user_id" json:"user_id,string"`
	Category   string `db:"category" json:"category"`
	Content    string `db:"content" json:"content"`
	SourceType string `db:"source_type" json:"source_type"`
	SourceRef  string `db:"source_ref" json:"source_ref"`
	Status     int64  `db:"status" json:"status"`
	CreatedAt  *int64 `db:"created_at" json:"created_at"`
	UpdatedAt  *int64 `db:"updated_at" json:"updated_at"`
	DeletedAt  *int64 `db:"deleted_at" json:"deleted_at"`
	CreatedBy  int64  `db:"created_by" json:"created_by"`
	UpdatedBy  int64  `db:"updated_by" json:"updated_by"`
}

func (Memory) TableName() string { return "ai_memory" }

// Flow is one row of ai_flow.
type Flow struct {
	ID          int64   `db:"id" json:"id,string"`
	TenantID    int64   `db:"tenant_id" json:"tenant_id,string"`
	Name        string  `db:"name" json:"name"`
	Code        *string `db:"code" json:"code"`
	Description string  `db:"description" json:"description"`
	Category    string  `db:"category" json:"category"`
	IsTemplate  int64   `db:"is_template" json:"is_template"`
	TemplateKey *string `db:"template_key" json:"template_key"`
	Icon        string  `db:"icon" json:"icon"`
	GraphJSON   string  `db:"graph_json" json:"graph_json"`
	Version     int64   `db:"version" json:"version"`
	Status      string  `db:"status" json:"status"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt   *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy   int64   `db:"created_by" json:"created_by"`
	UpdatedBy   int64   `db:"updated_by" json:"updated_by"`
}

func (Flow) TableName() string { return "ai_flow" }

// FlowTrigger is one row of ai_flow_trigger.
type FlowTrigger struct {
	ID            int64   `db:"id" json:"id,string"`
	TenantID      int64   `db:"tenant_id" json:"tenant_id,string"`
	FlowID        int64   `db:"flow_id" json:"flow_id,string"`
	Type          string  `db:"type" json:"type"`
	ConfigJSON    *string `db:"config_json" json:"config_json"`
	Status        int64   `db:"status" json:"status"`
	NextRunAt     *int64  `db:"next_run_at" json:"next_run_at"`
	LastRunAt     *int64  `db:"last_run_at" json:"last_run_at"`
	LastRunStatus string  `db:"last_run_status" json:"last_run_status"`
	CreatedAt     *int64  `db:"created_at" json:"created_at"`
	UpdatedAt     *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt     *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy     int64   `db:"created_by" json:"created_by"`
	UpdatedBy     int64   `db:"updated_by" json:"updated_by"`
}

func (FlowTrigger) TableName() string { return "ai_flow_trigger" }

// FlowRun is one row of ai_flow_run.
type FlowRun struct {
	ID            int64   `db:"id" json:"id,string"`
	TenantID      int64   `db:"tenant_id" json:"tenant_id,string"`
	FlowID        int64   `db:"flow_id" json:"flow_id,string"`
	FlowVersion   int64   `db:"flow_version" json:"flow_version"`
	TriggerID     int64   `db:"trigger_id" json:"trigger_id,string"`
	TriggerType   string  `db:"trigger_type" json:"trigger_type"`
	Status        string  `db:"status" json:"status"`
	GraphSnapshot *string `db:"graph_snapshot" json:"graph_snapshot"`
	InputJSON     *string `db:"input_json" json:"input_json"`
	OutputJSON    *string `db:"output_json" json:"output_json"`
	ErrorMsg      string  `db:"error_msg" json:"error_msg"`
	UserType      string  `db:"user_type" json:"user_type"`
	UserID        int64   `db:"user_id" json:"user_id,string"`
	StartedAt     *int64  `db:"started_at" json:"started_at"`
	FinishedAt    *int64  `db:"finished_at" json:"finished_at"`
	DurationMs    int64   `db:"duration_ms" json:"duration_ms"`
	CreatedAt     *int64  `db:"created_at" json:"created_at"`
	UpdatedAt     *int64  `db:"updated_at" json:"updated_at"`
	CreatedBy     int64   `db:"created_by" json:"created_by"`
	UpdatedBy     int64   `db:"updated_by" json:"updated_by"`
}

func (FlowRun) TableName() string { return "ai_flow_run" }

// FlowRunLog is one row of ai_flow_run_log.
type FlowRunLog struct {
	ID         int64   `db:"id" json:"id,string"`
	TenantID   int64   `db:"tenant_id" json:"tenant_id,string"`
	RunID      int64   `db:"run_id" json:"run_id,string"`
	NodeID     string  `db:"node_id" json:"node_id"`
	NodeType   string  `db:"node_type" json:"node_type"`
	NodeName   string  `db:"node_name" json:"node_name"`
	Seq        int64   `db:"seq" json:"seq"`
	Status     string  `db:"status" json:"status"`
	InputJSON  *string `db:"input_json" json:"input_json"`
	OutputJSON *string `db:"output_json" json:"output_json"`
	Tokens     int64   `db:"tokens" json:"tokens"`
	LatencyMs  int64   `db:"latency_ms" json:"latency_ms"`
	ErrorMsg   string  `db:"error_msg" json:"error_msg"`
	StartedAt  *int64  `db:"started_at" json:"started_at"`
	FinishedAt *int64  `db:"finished_at" json:"finished_at"`
	CreatedAt  *int64  `db:"created_at" json:"created_at"`
	CreatedBy  int64   `db:"created_by" json:"created_by"`
}

func (FlowRunLog) TableName() string { return "ai_flow_run_log" }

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

func (Task) TableName() string { return "ai_task" }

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

func (TaskStep) TableName() string { return "ai_task_step" }

// File is one row of ai_file.
type File struct {
	ID             int64   `db:"id" json:"id,string"`
	TenantID       int64   `db:"tenant_id" json:"tenant_id,string"`
	UserType       string  `db:"user_type" json:"user_type"`
	UserID         int64   `db:"user_id" json:"user_id,string"`
	VisitorID      string  `db:"visitor_id" json:"visitor_id"`
	Name           string  `db:"name" json:"name"`
	Kind           string  `db:"kind" json:"kind"`
	ArtifactType   string  `db:"artifact_type" json:"artifact_type"`
	Mime           string  `db:"mime" json:"mime"`
	Ext            string  `db:"ext" json:"ext"`
	Size           int64   `db:"size" json:"size"`
	Path           string  `db:"path" json:"path"`
	Sha256         string  `db:"sha256" json:"sha256"`
	ConversationID int64   `db:"conversation_id" json:"conversation_id,string"`
	MessageID      int64   `db:"message_id" json:"message_id,string"`
	TaskID         int64   `db:"task_id" json:"task_id,string"`
	StepID         int64   `db:"step_id" json:"step_id,string"`
	SpaceID        int64   `db:"space_id" json:"space_id,string"`
	ProjectID      int64   `db:"project_id" json:"project_id,string"`
	SourceDomain   string  `db:"source_domain" json:"source_domain"`
	Version        int64   `db:"version" json:"version"`
	LastAccessAt   *int64  `db:"last_access_at" json:"last_access_at"`
	TextExtracted  *string `db:"text_extracted" json:"text_extracted"`
	ParseStatus    string  `db:"parse_status" json:"parse_status"`
	MetaJSON       *string `db:"meta_json" json:"meta_json"`
	Status         int64   `db:"status" json:"status"`
	CreatedAt      *int64  `db:"created_at" json:"created_at"`
	UpdatedAt      *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt      *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy      int64   `db:"created_by" json:"created_by"`
	UpdatedBy      int64   `db:"updated_by" json:"updated_by"`
}

func (File) TableName() string { return "ai_file" }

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

func (Card) TableName() string { return "ai_card" }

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

func (CardRun) TableName() string { return "ai_card_run" }

// Setting is one row of ai_setting.
type Setting struct {
	ID        int64   `db:"id" json:"id,string"`
	TenantID  int64   `db:"tenant_id" json:"tenant_id,string"`
	Key       string  `db:"key" json:"key"`
	Value     *string `db:"value" json:"value"`
	GroupName string  `db:"group_name" json:"group_name"`
	Remark    string  `db:"remark" json:"remark"`
	UpdatedBy int64   `db:"updated_by" json:"updated_by"`
	CreatedAt *int64  `db:"created_at" json:"created_at"`
	UpdatedAt *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy int64   `db:"created_by" json:"created_by"`
}

func (Setting) TableName() string { return "ai_setting" }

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

func (LLMLog) TableName() string { return "ai_llm_log" }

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

func (AuditLog) TableName() string { return "ai_audit_log" }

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

func (SandboxJob) TableName() string { return "ai_sandbox_job" }

// Space is one row of ai_space.
type Space struct {
	ID          int64  `db:"id" json:"id,string"`
	TenantID    int64  `db:"tenant_id" json:"tenant_id,string"`
	UserType    string `db:"user_type" json:"user_type"`
	UserID      int64  `db:"user_id" json:"user_id,string"`
	VisitorID   string `db:"visitor_id" json:"visitor_id"`
	Name        string `db:"name" json:"name"`
	Description string `db:"description" json:"description"`
	Icon        string `db:"icon" json:"icon"`
	IsDefault   int64  `db:"is_default" json:"is_default"`
	Sort        int64  `db:"sort" json:"sort"`
	CreatedAt   *int64 `db:"created_at" json:"created_at"`
	UpdatedAt   *int64 `db:"updated_at" json:"updated_at"`
	DeletedAt   *int64 `db:"deleted_at" json:"deleted_at"`
	CreatedBy   int64  `db:"created_by" json:"created_by"`
	UpdatedBy   int64  `db:"updated_by" json:"updated_by"`
}

func (Space) TableName() string { return "ai_space" }

// Project is one row of ai_project.
type Project struct {
	ID           int64  `db:"id" json:"id,string"`
	TenantID     int64  `db:"tenant_id" json:"tenant_id,string"`
	SpaceID      int64  `db:"space_id" json:"space_id,string"`
	UserType     string `db:"user_type" json:"user_type"`
	UserID       int64  `db:"user_id" json:"user_id,string"`
	VisitorID    string `db:"visitor_id" json:"visitor_id"`
	Name         string `db:"name" json:"name"`
	Category     string `db:"category" json:"category"`
	Description  string `db:"description" json:"description"`
	Status       int64  `db:"status" json:"status"`
	Sort         int64  `db:"sort" json:"sort"`
	LastActiveAt int64  `db:"last_active_at" json:"last_active_at"`
	CreatedAt    *int64 `db:"created_at" json:"created_at"`
	UpdatedAt    *int64 `db:"updated_at" json:"updated_at"`
	DeletedAt    *int64 `db:"deleted_at" json:"deleted_at"`
	CreatedBy    int64  `db:"created_by" json:"created_by"`
	UpdatedBy    int64  `db:"updated_by" json:"updated_by"`
}

func (Project) TableName() string { return "ai_project" }

// ArtifactVersion is one row of ai_artifact_version.
type ArtifactVersion struct {
	ID         int64  `db:"id" json:"id,string"`
	TenantID   int64  `db:"tenant_id" json:"tenant_id,string"`
	FileID     int64  `db:"file_id" json:"file_id,string"`
	Version    int64  `db:"version" json:"version"`
	Path       string `db:"path" json:"path"`
	Size       int64  `db:"size" json:"size"`
	Sha256     string `db:"sha256" json:"sha256"`
	ChangeNote string `db:"change_note" json:"change_note"`
	Source     string `db:"source" json:"source"`
	CreatedAt  *int64 `db:"created_at" json:"created_at"`
	UpdatedAt  *int64 `db:"updated_at" json:"updated_at"`
	CreatedBy  int64  `db:"created_by" json:"created_by"`
}

func (ArtifactVersion) TableName() string { return "ai_artifact_version" }

// Template is one row of ai_template.
type Template struct {
	ID          int64   `db:"id" json:"id,string"`
	TenantID    int64   `db:"tenant_id" json:"tenant_id,string"`
	Key         string  `db:"key" json:"key"`
	Category    string  `db:"category" json:"category"`
	NameJSON    *string `db:"name_json" json:"name_json"`
	PromptJSON  *string `db:"prompt_json" json:"prompt_json"`
	DescJSON    *string `db:"desc_json" json:"desc_json"`
	Domain      string  `db:"domain" json:"domain"`
	Icon        string  `db:"icon" json:"icon"`
	Color       string  `db:"color" json:"color"`
	PayloadJSON *string `db:"payload_json" json:"payload_json"`
	Priority    int64   `db:"priority" json:"priority"`
	Enabled     int64   `db:"enabled" json:"enabled"`
	IsSystem    int64   `db:"is_system" json:"is_system"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt   *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy   int64   `db:"created_by" json:"created_by"`
	UpdatedBy   int64   `db:"updated_by" json:"updated_by"`
}

func (Template) TableName() string { return "ai_template" }

// AgentTeam is one row of ai_agent_team.
type AgentTeam struct {
	ID              int64   `db:"id" json:"id,string"`
	TenantID        int64   `db:"tenant_id" json:"tenant_id,string"`
	Code            string  `db:"code" json:"code"`
	NameJSON        *string `db:"name_json" json:"name_json"`
	DescJSON        *string `db:"desc_json" json:"desc_json"`
	Icon            string  `db:"icon" json:"icon"`
	MemberCodesJSON *string `db:"member_codes_json" json:"member_codes_json"`
	Priority        int64   `db:"priority" json:"priority"`
	Status          int64   `db:"status" json:"status"`
	IsSystem        int64   `db:"is_system" json:"is_system"`
	CreatedAt       *int64  `db:"created_at" json:"created_at"`
	UpdatedAt       *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt       *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy       int64   `db:"created_by" json:"created_by"`
	UpdatedBy       int64   `db:"updated_by" json:"updated_by"`
}

func (AgentTeam) TableName() string { return "ai_agent_team" }

// MCPConnector is one row of ai_mcp_connector.
type MCPConnector struct {
	ID            int64   `db:"id" json:"id,string"`
	TenantID      int64   `db:"tenant_id" json:"tenant_id,string"`
	UserType      string  `db:"user_type" json:"user_type"`
	UserID        int64   `db:"user_id" json:"user_id,string"`
	VisitorID     string  `db:"visitor_id" json:"visitor_id"`
	Name          string  `db:"name" json:"name"`
	URL           string  `db:"url" json:"url"`
	Transport     string  `db:"transport" json:"transport"`
	HeadersJSON   *string `db:"headers_json" json:"headers_json"`
	Status        int64   `db:"status" json:"status"`
	ToolCount     int64   `db:"tool_count" json:"tool_count"`
	ToolsJSON     *string `db:"tools_json" json:"tools_json"`
	LastError     string  `db:"last_error" json:"last_error"`
	LastCheckedAt *int64  `db:"last_checked_at" json:"last_checked_at"`
	CreatedAt     *int64  `db:"created_at" json:"created_at"`
	UpdatedAt     *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt     *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy     int64   `db:"created_by" json:"created_by"`
	UpdatedBy     int64   `db:"updated_by" json:"updated_by"`
}

func (MCPConnector) TableName() string { return "ai_mcp_connector" }

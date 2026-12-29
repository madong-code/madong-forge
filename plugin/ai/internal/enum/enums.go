// Package enum defines the 21 AI plugin enums converted from PHP app/enum.
package enum

import "madong/core/foundation/enums"

type ActionStatusEnum string

const (
	ActionStatusEnumPending  = "pending"
	ActionStatusEnumApproved = "approved"
	ActionStatusEnumRejected = "rejected"
	ActionStatusEnumExecuted = "executed"
	ActionStatusEnumFailed   = "failed"
	ActionStatusEnumExpired  = "expired"
)

func ActionStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Pending", Value: "pending"},
		{Label: "Approved", Value: "approved"},
		{Label: "Rejected", Value: "rejected"},
		{Label: "Executed", Value: "executed"},
		{Label: "Failed", Value: "failed"},
		{Label: "Expired", Value: "expired"},
	}
}

type AgentModeEnum string

const (
	AgentModeEnumChat = "chat"
	AgentModeEnumTask = "task"
	AgentModeEnumBoth = "both"
)

func AgentModeEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Chat", Value: "chat"},
		{Label: "Task", Value: "task"},
		{Label: "Both", Value: "both"},
	}
}

type AgentSurfaceEnum string

const (
	AgentSurfaceEnumWeb   = "web"
	AgentSurfaceEnumAdmin = "admin"
	AgentSurfaceEnumBoth  = "both"
)

func AgentSurfaceEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Web", Value: "web"},
		{Label: "Admin", Value: "admin"},
		{Label: "Both", Value: "both"},
	}
}

type CardRunStatusEnum string

const (
	CardRunStatusEnumQueued  = "queued"
	CardRunStatusEnumRunning = "running"
	CardRunStatusEnumSuccess = "success"
	CardRunStatusEnumFailed  = "failed"
)

func CardRunStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Queued", Value: "queued"},
		{Label: "Running", Value: "running"},
		{Label: "Success", Value: "success"},
		{Label: "Failed", Value: "failed"},
	}
}

type CardStatusEnum string

const (
	CardStatusEnumEnabled  = "enabled"
	CardStatusEnumPaused   = "paused"
	CardStatusEnumDisabled = "disabled"
)

func CardStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Enabled", Value: "enabled"},
		{Label: "Paused", Value: "paused"},
		{Label: "Disabled", Value: "disabled"},
	}
}

type ChannelEnum string

const (
	ChannelEnumAdmin = "admin"
	ChannelEnumWeb   = "web"
)

func ChannelEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Admin", Value: "admin"},
		{Label: "Web", Value: "web"},
	}
}

type FlowRunStatusEnum string

const (
	FlowRunStatusEnumQueued    = "queued"
	FlowRunStatusEnumRunning   = "running"
	FlowRunStatusEnumWaiting   = "waiting"
	FlowRunStatusEnumSuccess   = "success"
	FlowRunStatusEnumFailed    = "failed"
	FlowRunStatusEnumCancelled = "cancelled"
)

func FlowRunStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Queued", Value: "queued"},
		{Label: "Running", Value: "running"},
		{Label: "Waiting", Value: "waiting"},
		{Label: "Success", Value: "success"},
		{Label: "Failed", Value: "failed"},
		{Label: "Cancelled", Value: "cancelled"},
	}
}

type FlowStatusEnum string

const (
	FlowStatusEnumDraft    = "draft"
	FlowStatusEnumEnabled  = "enabled"
	FlowStatusEnumDisabled = "disabled"
)

func FlowStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Draft", Value: "draft"},
		{Label: "Enabled", Value: "enabled"},
		{Label: "Disabled", Value: "disabled"},
	}
}

type MessageStatusEnum string

const (
	MessageStatusEnumStreaming = "streaming"
	MessageStatusEnumCompleted = "completed"
	MessageStatusEnumFailed    = "failed"
	MessageStatusEnumAborted   = "aborted"
)

func MessageStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Streaming", Value: "streaming"},
		{Label: "Completed", Value: "completed"},
		{Label: "Failed", Value: "failed"},
		{Label: "Aborted", Value: "aborted"},
	}
}

type ParseStatusEnum string

const (
	ParseStatusEnumPending     = "pending"
	ParseStatusEnumParsing     = "parsing"
	ParseStatusEnumReady       = "ready"
	ParseStatusEnumFailed      = "failed"
	ParseStatusEnumUnsupported = "unsupported"
)

func ParseStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Pending", Value: "pending"},
		{Label: "Parsing", Value: "parsing"},
		{Label: "Ready", Value: "ready"},
		{Label: "Failed", Value: "failed"},
		{Label: "Unsupported", Value: "unsupported"},
	}
}

type RiskLevelEnum string

const ()

func RiskLevelEnumOptions() []enums.Option {
	return []enums.Option{}
}

type SandboxStatusEnum string

const (
	SandboxStatusEnumQueued    = "queued"
	SandboxStatusEnumRunning   = "running"
	SandboxStatusEnumSuccess   = "success"
	SandboxStatusEnumFailed    = "failed"
	SandboxStatusEnumTimeout   = "timeout"
	SandboxStatusEnumCancelled = "cancelled"
)

func SandboxStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Queued", Value: "queued"},
		{Label: "Running", Value: "running"},
		{Label: "Success", Value: "success"},
		{Label: "Failed", Value: "failed"},
		{Label: "Timeout", Value: "timeout"},
		{Label: "Cancelled", Value: "cancelled"},
	}
}

type SceneEnum string

const (
	SceneEnumChat         = "chat"
	SceneEnumAssistant    = "assistant"
	SceneEnumTaskPlan     = "task_plan"
	SceneEnumTaskExec     = "task_exec"
	SceneEnumFlowLlm      = "flow_llm"
	SceneEnumTitle        = "title"
	SceneEnumAgentPreview = "agent_preview"
	SceneEnumEmbed        = "embed"
	SceneEnumTest         = "test"
)

func SceneEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Chat", Value: "chat"},
		{Label: "Assistant", Value: "assistant"},
		{Label: "TaskPlan", Value: "task_plan"},
		{Label: "TaskExec", Value: "task_exec"},
		{Label: "FlowLlm", Value: "flow_llm"},
		{Label: "Title", Value: "title"},
		{Label: "AgentPreview", Value: "agent_preview"},
		{Label: "Embed", Value: "embed"},
		{Label: "Test", Value: "test"},
	}
}

type StepStatusEnum string

const (
	StepStatusEnumPending   = "pending"
	StepStatusEnumRunning   = "running"
	StepStatusEnumWaiting   = "waiting"
	StepStatusEnumSucceeded = "succeeded"
	StepStatusEnumFailed    = "failed"
	StepStatusEnumSkipped   = "skipped"
)

func StepStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Pending", Value: "pending"},
		{Label: "Running", Value: "running"},
		{Label: "Waiting", Value: "waiting"},
		{Label: "Succeeded", Value: "succeeded"},
		{Label: "Failed", Value: "failed"},
		{Label: "Skipped", Value: "skipped"},
	}
}

type TaskStatusEnum string

const (
	TaskStatusEnumQueued         = "queued"
	TaskStatusEnumPlanning       = "planning"
	TaskStatusEnumRunning        = "running"
	TaskStatusEnumWaitingConfirm = "waiting_confirm"
	TaskStatusEnumSucceeded      = "succeeded"
	TaskStatusEnumFailed         = "failed"
	TaskStatusEnumCancelled      = "cancelled"
)

func TaskStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Queued", Value: "queued"},
		{Label: "Planning", Value: "planning"},
		{Label: "Running", Value: "running"},
		{Label: "WaitingConfirm", Value: "waiting_confirm"},
		{Label: "Succeeded", Value: "succeeded"},
		{Label: "Failed", Value: "failed"},
		{Label: "Cancelled", Value: "cancelled"},
	}
}

type ToolKindEnum string

const (
	ToolKindEnumTool    = "tool"
	ToolKindEnumCommand = "command"
)

func ToolKindEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Tool", Value: "tool"},
		{Label: "Command", Value: "command"},
	}
}

type ToolSourceEnum string

const (
	ToolSourceEnumBuiltin = "builtin"
	ToolSourceEnumPlugin  = "plugin"
	ToolSourceEnumMcp     = "mcp"
)

func ToolSourceEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Builtin", Value: "builtin"},
		{Label: "Plugin", Value: "plugin"},
		{Label: "Mcp", Value: "mcp"},
	}
}

type TriggerTypeEnum string

const (
	TriggerTypeEnumManual   = "manual"
	TriggerTypeEnumSchedule = "schedule"
	TriggerTypeEnumApi      = "api"
)

func TriggerTypeEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Manual", Value: "manual"},
		{Label: "Schedule", Value: "schedule"},
		{Label: "Api", Value: "api"},
	}
}

type UserTypeEnum string

const (
	UserTypeEnumAdmin  = "admin"
	UserTypeEnumMember = "member"
	UserTypeEnumGuest  = "guest"
	UserTypeEnumSystem = "system"
)

func UserTypeEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Admin", Value: "admin"},
		{Label: "Member", Value: "member"},
		{Label: "Guest", Value: "guest"},
		{Label: "System", Value: "system"},
	}
}

type VectorStatusEnum string

const (
	VectorStatusEnumNone     = "none"
	VectorStatusEnumPending  = "pending"
	VectorStatusEnumEmbedded = "embedded"
	VectorStatusEnumFailed   = "failed"
	VectorStatusEnumReady    = "ready"
	VectorStatusEnumPartial  = "partial"
)

func VectorStatusEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "None", Value: "none"},
		{Label: "Pending", Value: "pending"},
		{Label: "Embedded", Value: "embedded"},
		{Label: "Failed", Value: "failed"},
		{Label: "Ready", Value: "ready"},
		{Label: "Partial", Value: "partial"},
	}
}

type VisibilityEnum string

const (
	VisibilityEnumPublic = "public"
	VisibilityEnumLogin  = "login"
	VisibilityEnumAdmin  = "admin"
)

func VisibilityEnumOptions() []enums.Option {
	return []enums.Option{
		{Label: "Public", Value: "public"},
		{Label: "Login", Value: "login"},
		{Label: "Admin", Value: "admin"},
	}
}

// AllOptions returns every enum registered under plugin.ai.<Name>.
func AllOptions() map[string][]enums.Option {
	return map[string][]enums.Option{
		"plugin.ai.ActionStatusEnum":  ActionStatusEnumOptions(),
		"plugin.ai.AgentModeEnum":     AgentModeEnumOptions(),
		"plugin.ai.AgentSurfaceEnum":  AgentSurfaceEnumOptions(),
		"plugin.ai.CardRunStatusEnum": CardRunStatusEnumOptions(),
		"plugin.ai.CardStatusEnum":    CardStatusEnumOptions(),
		"plugin.ai.ChannelEnum":       ChannelEnumOptions(),
		"plugin.ai.FlowRunStatusEnum": FlowRunStatusEnumOptions(),
		"plugin.ai.FlowStatusEnum":    FlowStatusEnumOptions(),
		"plugin.ai.MessageStatusEnum": MessageStatusEnumOptions(),
		"plugin.ai.ParseStatusEnum":   ParseStatusEnumOptions(),
		"plugin.ai.RiskLevelEnum":     RiskLevelEnumOptions(),
		"plugin.ai.SandboxStatusEnum": SandboxStatusEnumOptions(),
		"plugin.ai.SceneEnum":         SceneEnumOptions(),
		"plugin.ai.StepStatusEnum":    StepStatusEnumOptions(),
		"plugin.ai.TaskStatusEnum":    TaskStatusEnumOptions(),
		"plugin.ai.ToolKindEnum":      ToolKindEnumOptions(),
		"plugin.ai.ToolSourceEnum":    ToolSourceEnumOptions(),
		"plugin.ai.TriggerTypeEnum":   TriggerTypeEnumOptions(),
		"plugin.ai.UserTypeEnum":      UserTypeEnumOptions(),
		"plugin.ai.VectorStatusEnum":  VectorStatusEnumOptions(),
		"plugin.ai.VisibilityEnum":    VisibilityEnumOptions(),
	}
}

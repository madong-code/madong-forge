package routes

import (
	coreplugin "madong/core/plugin"
	adminagent "madong/plugin/ai/internal/handlers/admin/agent"
	adminassistant "madong/plugin/ai/internal/handlers/admin/assistant"
	adminaudit "madong/plugin/ai/internal/handlers/admin/audit"
	adminfile "madong/plugin/ai/internal/handlers/admin/file"
	adminflow "madong/plugin/ai/internal/handlers/admin/flow"
	adminknowledge "madong/plugin/ai/internal/handlers/admin/knowledge"
	adminmodel "madong/plugin/ai/internal/handlers/admin/model"
	adminsandbox "madong/plugin/ai/internal/handlers/admin/sandbox"
	adminsetting "madong/plugin/ai/internal/handlers/admin/setting"
	adminspace "madong/plugin/ai/internal/handlers/admin/spaceproject"
	admintask "madong/plugin/ai/internal/handlers/admin/task"
	admintool "madong/plugin/ai/internal/handlers/admin/tool"
	adminusage "madong/plugin/ai/internal/handlers/admin/usage"
	adminwsticket "madong/plugin/ai/internal/handlers/admin/wsticket"
)

// Admin returns all /adminapi/ai/* endpoints guarded by JWT + permissions.
func Admin() []coreplugin.RouteRegistration {
	return []coreplugin.RouteRegistration{
		// ModelController
		{Method: "GET", Path: "/ai/provider/list", Permission: "ai:model:list", Handler: adminmodel.ProviderList},
		{Method: "GET", Path: "/ai/provider/detail", Permission: "ai:model:list", Handler: adminmodel.ProviderDetail},
		{Method: "POST", Path: "/ai/provider/create", Permission: "ai:model:create", Handler: adminmodel.ProviderCreate},
		{Method: "POST", Path: "/ai/provider/update", Permission: "ai:model:update", Handler: adminmodel.ProviderUpdate},
		{Method: "DELETE", Path: "/ai/provider/delete", Permission: "ai:model:delete", Handler: adminmodel.ProviderDelete},
		{Method: "POST", Path: "/ai/provider/test", Permission: "ai:model:test", Handler: adminmodel.ProviderTest},
		{Method: "GET", Path: "/ai/model/list", Permission: "ai:model:list", Handler: adminmodel.ModelList},
		{Method: "GET", Path: "/ai/model/detail", Permission: "ai:model:list", Handler: adminmodel.ModelDetail},
		{Method: "POST", Path: "/ai/model/create", Permission: "ai:model:create", Handler: adminmodel.ModelCreate},
		{Method: "POST", Path: "/ai/model/update", Permission: "ai:model:update", Handler: adminmodel.ModelUpdate},
		{Method: "POST", Path: "/ai/model/delete", Permission: "ai:model:delete", Handler: adminmodel.ModelDelete},
		{Method: "POST", Path: "/ai/model/toggle", Permission: "ai:model:update", Handler: adminmodel.ModelToggle},
		{Method: "POST", Path: "/ai/model/test", Permission: "ai:model:test", Handler: adminmodel.ModelTest},
		{Method: "GET", Path: "/ai/model/test-result", Permission: "ai:model:test", Handler: adminmodel.ModelTestResult},
		{Method: "GET", Path: "/ai/model/scenes", Permission: "ai:model:list", Handler: adminmodel.ModelScenes},
		{Method: "POST", Path: "/ai/model/scene/save", Permission: "ai:model:update", Handler: adminmodel.ModelSceneSave},

		// SettingController
		{Method: "GET", Path: "/ai/setting/brand", Permission: "ai:setting:read", Handler: adminsetting.Brand},
		{Method: "GET", Path: "/ai/setting/meta", Permission: "ai:setting:read", Handler: adminsetting.Meta},
		{Method: "GET", Path: "/ai/setting/read", Permission: "ai:setting:read", Handler: adminsetting.Read},
		{Method: "POST", Path: "/ai/setting/update", Permission: "ai:setting:update", Handler: adminsetting.Update},

		// UsageController
		{Method: "GET", Path: "/ai/usage/health", Permission: "ai:usage:list", Handler: adminusage.Health},
		{Method: "GET", Path: "/ai/usage/log", Permission: "ai:usage:list", Handler: adminusage.Log},
		{Method: "GET", Path: "/ai/usage/summary", Permission: "ai:usage:list", Handler: adminusage.Summary},
		{Method: "GET", Path: "/ai/usage/trend", Permission: "ai:usage:list", Handler: adminusage.Trend},

		// AuditController
		{Method: "GET", Path: "/ai/audit/action-options", Permission: "ai:audit:list", Handler: adminaudit.ActionOptions},
		{Method: "GET", Path: "/ai/audit/detail", Permission: "ai:audit:list", Handler: adminaudit.Detail},
		{Method: "GET", Path: "/ai/audit/log", Permission: "ai:audit:list", Handler: adminaudit.Log},
		{Method: "POST", Path: "/ai/audit/batch-delete", Permission: "ai:audit:delete", Handler: adminaudit.BatchDelete},
		{Method: "POST", Path: "/ai/audit/purge", Permission: "ai:audit:delete", Handler: adminaudit.Purge},

		// AssistantController
		{Method: "GET", Path: "/ai/assistant/bootstrap", Permission: "ai:assistant:use", Handler: adminassistant.Bootstrap},
		{Method: "GET", Path: "/ai/chat/conversations", Permission: "ai:assistant:use", Handler: adminassistant.Conversations},
		{Method: "GET", Path: "/ai/chat/messages", Permission: "ai:assistant:use", Handler: adminassistant.Messages},
		{Method: "POST", Path: "/ai/chat/conversations/batch-delete", Permission: "ai:assistant:delete", Handler: adminassistant.ConversationsBatchDelete},
		{Method: "POST", Path: "/ai/chat/send", Permission: "ai:assistant:use", Handler: adminassistant.Send},
		{Method: "POST", Path: "/ai/chat/stop", Permission: "ai:assistant:use", Handler: adminassistant.Stop},
		{Method: "POST", Path: "/ai/chat/rename", Permission: "ai:assistant:use", Handler: adminassistant.Rename},
		{Method: "POST", Path: "/ai/chat/pin", Permission: "ai:assistant:use", Handler: adminassistant.Pin},
		{Method: "POST", Path: "/ai/chat/upload", Permission: "ai:assistant:use", Handler: adminassistant.Upload},
		{Method: "DELETE", Path: "/ai/chat/conversation/{id}", Permission: "ai:assistant:delete", Handler: adminassistant.ConversationDelete},

		// ToolController
		{Method: "GET", Path: "/ai/tool/list", Permission: "ai:tool:list", Handler: admintool.ToolList},
		{Method: "POST", Path: "/ai/tool/update", Permission: "ai:tool:update", Handler: admintool.ToolUpdate},
		{Method: "POST", Path: "/ai/tool/test", Permission: "ai:tool:test", Handler: admintool.ToolTest},
		{Method: "GET", Path: "/ai/tool/test-result", Permission: "ai:tool:test", Handler: admintool.ToolTestResult},
		{Method: "GET", Path: "/ai/tool/commands", Handler: admintool.ToolCommands},
		{Method: "POST", Path: "/ai/command/execute", Handler: admintool.CommandExecute},
		{Method: "POST", Path: "/ai/action/decide", Handler: admintool.ActionDecide},
		{Method: "POST", Path: "/ai/chat/continue", Handler: admintool.ChatContinue},

		// AgentController
		{Method: "GET", Path: "/ai/agent/detail", Permission: "ai:agent:list", Handler: adminagent.AgentDetail},
		{Method: "GET", Path: "/ai/agent/list", Permission: "ai:agent:list", Handler: adminagent.AgentList},
		{Method: "GET", Path: "/ai/agent/preview/result", Permission: "ai:agent:update", Handler: adminagent.AgentPreviewResult},
		{Method: "POST", Path: "/ai/agent/copy", Permission: "ai:agent:create", Handler: adminagent.AgentCopy},
		{Method: "POST", Path: "/ai/agent/create", Permission: "ai:agent:create", Handler: adminagent.AgentCreate},
		{Method: "POST", Path: "/ai/agent/preview", Permission: "ai:agent:update", Handler: adminagent.AgentPreview},
		{Method: "POST", Path: "/ai/agent/toggle", Permission: "ai:agent:update", Handler: adminagent.AgentToggle},
		{Method: "POST", Path: "/ai/agent/update", Permission: "ai:agent:update", Handler: adminagent.AgentUpdate},
		{Method: "DELETE", Path: "/ai/agent/delete", Permission: "ai:agent:delete", Handler: adminagent.AgentDelete},

		// KnowledgeController
		{Method: "GET", Path: "/ai/knowledge/base/list", Permission: "ai:knowledge:list", Handler: adminknowledge.BaseList},
		{Method: "GET", Path: "/ai/knowledge/doc/chunks", Permission: "ai:knowledge:list", Handler: adminknowledge.DocChunks},
		{Method: "GET", Path: "/ai/knowledge/doc/list", Permission: "ai:knowledge:list", Handler: adminknowledge.DocList},
		{Method: "POST", Path: "/ai/knowledge/base/save", Permission: "ai:knowledge:create", Handler: adminknowledge.BaseSave},
		{Method: "POST", Path: "/ai/knowledge/doc/create", Permission: "ai:knowledge:create", Handler: adminknowledge.DocCreate},
		{Method: "POST", Path: "/ai/knowledge/doc/reparse", Permission: "ai:knowledge:update", Handler: adminknowledge.DocReparse},
		{Method: "POST", Path: "/ai/knowledge/doc/upload", Permission: "ai:knowledge:create", Handler: adminknowledge.DocUpload},
		{Method: "POST", Path: "/ai/knowledge/search", Permission: "ai:knowledge:list", Handler: adminknowledge.Search},
		{Method: "DELETE", Path: "/ai/knowledge/base/delete", Permission: "ai:knowledge:delete", Handler: adminknowledge.BaseDelete},
		{Method: "DELETE", Path: "/ai/knowledge/doc/delete", Permission: "ai:knowledge:delete", Handler: adminknowledge.DocDelete},

		// FileController
		{Method: "GET", Path: "/ai/file/download/{id}", Permission: "ai:assistant:use", Handler: adminfile.FileDownload},
		{Method: "GET", Path: "/ai/file/list", Permission: "ai:assistant:use", Handler: adminfile.FileList},
		{Method: "GET", Path: "/ai/file/preview", Permission: "ai:assistant:use", Handler: adminfile.FilePreview},
		{Method: "GET", Path: "/ai/file/stream/{id}", Permission: "ai:assistant:use", Handler: adminfile.FileStream},
		{Method: "GET", Path: "/ai/file/version/preview", Permission: "ai:assistant:use", Handler: adminfile.FileVersionPreview},
		{Method: "GET", Path: "/ai/file/versions", Permission: "ai:assistant:use", Handler: adminfile.FileVersions},
		{Method: "POST", Path: "/ai/file/update", Permission: "ai:assistant:use", Handler: adminfile.FileUpdate},
		{Method: "POST", Path: "/ai/file/version/rollback", Permission: "ai:assistant:use", Handler: adminfile.FileVersionRollback},

		// SandboxController
		{Method: "GET", Path: "/ai/sandbox/job/detail", Permission: "ai:usage:list", Handler: adminsandbox.JobDetail},
		{Method: "GET", Path: "/ai/sandbox/job/list", Permission: "ai:usage:list", Handler: adminsandbox.JobList},

		// FlowController
		{Method: "GET", Path: "/ai/flow/detail", Permission: "ai:flow:list", Handler: adminflow.FlowDetail},
		{Method: "GET", Path: "/ai/flow/list", Permission: "ai:flow:list", Handler: adminflow.FlowList},
		{Method: "GET", Path: "/ai/flow/run/detail", Permission: "ai:flow:list", Handler: adminflow.FlowRunDetail},
		{Method: "GET", Path: "/ai/flow/runs", Permission: "ai:flow:list", Handler: adminflow.FlowRuns},
		{Method: "GET", Path: "/ai/flow/templates", Permission: "ai:flow:list", Handler: adminflow.FlowTemplates},
		{Method: "POST", Path: "/ai/flow/create", Permission: "ai:flow:create", Handler: adminflow.FlowCreate},
		{Method: "POST", Path: "/ai/flow/create-from-template", Permission: "ai:flow:create", Handler: adminflow.FlowCreateFromTemplate},
		{Method: "POST", Path: "/ai/flow/publish", Permission: "ai:flow:publish", Handler: adminflow.FlowPublish},
		{Method: "POST", Path: "/ai/flow/run", Permission: "ai:flow:run", Handler: adminflow.FlowRun},
		{Method: "POST", Path: "/ai/flow/run/cancel", Permission: "ai:flow:run", Handler: adminflow.FlowRunCancel},
		{Method: "POST", Path: "/ai/flow/run/confirm", Permission: "ai:flow:run", Handler: adminflow.FlowRunConfirm},
		{Method: "POST", Path: "/ai/flow/run/retry", Permission: "ai:flow:run", Handler: adminflow.FlowRunRetry},
		{Method: "POST", Path: "/ai/flow/trigger-by-code", Permission: "ai:flow:run", Handler: adminflow.TriggerByCode},
		{Method: "POST", Path: "/ai/flow/trigger/delete", Permission: "ai:flow:update", Handler: adminflow.TriggerDelete},
		{Method: "POST", Path: "/ai/flow/trigger/save", Permission: "ai:flow:update", Handler: adminflow.TriggerSave},
		{Method: "POST", Path: "/ai/flow/update", Permission: "ai:flow:update", Handler: adminflow.FlowUpdate},
		{Method: "POST", Path: "/ai/flow/validate", Permission: "ai:flow:update", Handler: adminflow.FlowValidate},
		{Method: "DELETE", Path: "/ai/flow/delete", Permission: "ai:flow:delete", Handler: adminflow.FlowDelete},

		// TaskController
		{Method: "GET", Path: "/ai/task/detail", Permission: "ai:assistant:use", Handler: admintask.TaskDetail},
		{Method: "GET", Path: "/ai/task/list", Permission: "ai:assistant:use", Handler: admintask.TaskList},
		{Method: "POST", Path: "/ai/task/cancel", Permission: "ai:assistant:use", Handler: admintask.TaskCancel},
		{Method: "POST", Path: "/ai/task/create", Permission: "ai:assistant:use", Handler: admintask.TaskCreate},
		{Method: "POST", Path: "/ai/task/delete", Permission: "ai:assistant:use", Handler: admintask.TaskDelete},

		// SpaceProjectController
		{Method: "GET", Path: "/ai/project/download/{id}", Permission: "ai:assistant:use", Handler: adminspace.ProjectDownload},
		{Method: "GET", Path: "/ai/project/list", Permission: "ai:assistant:use", Handler: adminspace.ProjectList},
		{Method: "GET", Path: "/ai/space/list", Permission: "ai:assistant:use", Handler: adminspace.SpaceList},
		{Method: "POST", Path: "/ai/project/create", Permission: "ai:assistant:use", Handler: adminspace.ProjectCreate},
		{Method: "POST", Path: "/ai/project/delete", Permission: "ai:assistant:use", Handler: adminspace.ProjectDelete},
		{Method: "POST", Path: "/ai/project/move", Permission: "ai:assistant:use", Handler: adminspace.ProjectMove},
		{Method: "POST", Path: "/ai/project/update", Permission: "ai:assistant:use", Handler: adminspace.ProjectUpdate},
		{Method: "POST", Path: "/ai/space/create", Permission: "ai:assistant:use", Handler: adminspace.SpaceCreate},
		{Method: "POST", Path: "/ai/space/delete", Permission: "ai:assistant:use", Handler: adminspace.SpaceDelete},
		{Method: "POST", Path: "/ai/space/update", Permission: "ai:assistant:use", Handler: adminspace.SpaceUpdate},

		// WsTicketController
		{Method: "POST", Path: "/ai/ws/ticket", Permission: "ai:assistant:use", Handler: adminwsticket.Ticket},
	}
}

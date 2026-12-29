// Package routes declares the AI plugin's compile-time HTTP routes for the
// admin (/adminapi/ai/*), public client (/api/ai/*) and WebSocket (/ws/ai)
// surfaces, mirroring PHP config/route.php + OpenApi controller attributes.
package routes

import (
	"net/http"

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
	apiagent "madong/plugin/ai/internal/handlers/api/agent"
	apichat "madong/plugin/ai/internal/handlers/api/chat"
	apifile "madong/plugin/ai/internal/handlers/api/file"
	apimcp "madong/plugin/ai/internal/handlers/api/mcpconnector"
	apisetting "madong/plugin/ai/internal/handlers/api/setting"
	apispace "madong/plugin/ai/internal/handlers/api/spaceproject"
	apitask "madong/plugin/ai/internal/handlers/api/task"
	apiworkspace "madong/plugin/ai/internal/handlers/api/workspace"
	apiwsticket "madong/plugin/ai/internal/handlers/api/wsticket"
	"madong/plugin/ai/internal/realtime"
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

// PublicAPI returns all /api/ai/* endpoints used by the standalone ai-client.
func PublicAPI() []coreplugin.RouteRegistration {
	return []coreplugin.RouteRegistration{
		// ChatController
		{Method: "GET", Path: "/api/ai/chat/conversations", Handler: apichat.Conversations},
		{Method: "GET", Path: "/api/ai/chat/messages", Handler: apichat.Messages},
		{Method: "POST", Path: "/api/ai/chat/send", Handler: apichat.Send},
		{Method: "POST", Path: "/api/ai/chat/stop", Handler: apichat.Stop},
		{Method: "POST", Path: "/api/ai/chat/continue", Handler: apichat.Continue},
		{Method: "POST", Path: "/api/ai/chat/rename", Handler: apichat.Rename},
		{Method: "POST", Path: "/api/ai/chat/pin", Handler: apichat.Pin},
		{Method: "POST", Path: "/api/ai/action/decide", Handler: apichat.ActionDecide},
		{Method: "DELETE", Path: "/api/ai/chat/conversation/{id}", Handler: apichat.ConversationDelete},

		// AgentController
		{Method: "GET", Path: "/api/ai/agent/detail", Handler: apiagent.AgentDetail},
		{Method: "GET", Path: "/api/ai/agent/list", Handler: apiagent.AgentList},
		{Method: "GET", Path: "/api/ai/agent/teams", Handler: apiagent.AgentTeams},

		// FileController
		{Method: "GET", Path: "/api/ai/file/detail", Handler: apifile.FileDetail},
		{Method: "GET", Path: "/api/ai/file/download/{id}", Handler: apifile.FileDownload},
		{Method: "GET", Path: "/api/ai/file/list", Handler: apifile.FileList},
		{Method: "GET", Path: "/api/ai/file/preview", Handler: apifile.FilePreview},
		{Method: "GET", Path: "/api/ai/file/stream/{id}", Handler: apifile.FileStream},
		{Method: "GET", Path: "/api/ai/file/version/preview", Handler: apifile.FileVersionPreview},
		{Method: "GET", Path: "/api/ai/file/versions", Handler: apifile.FileVersions},
		{Method: "POST", Path: "/api/ai/file/analyze", Handler: apifile.FileAnalyze},
		{Method: "POST", Path: "/api/ai/file/reparse", Handler: apifile.FileReparse},
		{Method: "POST", Path: "/api/ai/file/update", Handler: apifile.FileUpdate},
		{Method: "POST", Path: "/api/ai/file/upload", Handler: apifile.FileUpload},
		{Method: "POST", Path: "/api/ai/file/version/rollback", Handler: apifile.FileVersionRollback},
		{Method: "DELETE", Path: "/api/ai/file/delete", Handler: apifile.FileDelete},

		// McpConnectorController
		{Method: "GET", Path: "/api/ai/mcp/connector/list", Handler: apimcp.ConnectorList},
		{Method: "POST", Path: "/api/ai/mcp/connector/create", Handler: apimcp.ConnectorCreate},
		{Method: "POST", Path: "/api/ai/mcp/connector/delete", Handler: apimcp.ConnectorDelete},
		{Method: "POST", Path: "/api/ai/mcp/connector/test", Handler: apimcp.ConnectorTest},
		{Method: "POST", Path: "/api/ai/mcp/connector/update", Handler: apimcp.ConnectorUpdate},

		// SettingController
		{Method: "GET", Path: "/api/ai/setting/public", Handler: apisetting.Public},
		{Method: "GET", Path: "/api/ai/client/config", Handler: apisetting.ClientConfig},

		// SpaceProjectController
		{Method: "GET", Path: "/api/ai/project/download/{id}", Handler: apispace.ProjectDownload},
		{Method: "GET", Path: "/api/ai/project/list", Handler: apispace.ProjectList},
		{Method: "GET", Path: "/api/ai/space/list", Handler: apispace.SpaceList},
		{Method: "POST", Path: "/api/ai/project/create", Handler: apispace.ProjectCreate},
		{Method: "POST", Path: "/api/ai/project/delete", Handler: apispace.ProjectDelete},
		{Method: "POST", Path: "/api/ai/project/move", Handler: apispace.ProjectMove},
		{Method: "POST", Path: "/api/ai/project/update", Handler: apispace.ProjectUpdate},
		{Method: "POST", Path: "/api/ai/space/create", Handler: apispace.SpaceCreate},
		{Method: "POST", Path: "/api/ai/space/delete", Handler: apispace.SpaceDelete},
		{Method: "POST", Path: "/api/ai/space/update", Handler: apispace.SpaceUpdate},

		// TaskController
		{Method: "GET", Path: "/api/ai/task/detail", Handler: apitask.TaskDetail},
		{Method: "GET", Path: "/api/ai/task/list", Handler: apitask.TaskList},
		{Method: "POST", Path: "/api/ai/task/cancel", Handler: apitask.TaskCancel},
		{Method: "POST", Path: "/api/ai/task/create", Handler: apitask.TaskCreate},
		{Method: "POST", Path: "/api/ai/task/delete", Handler: apitask.TaskDelete},

		// WorkspaceController
		{Method: "GET", Path: "/api/ai/workspace/bootstrap", Handler: apiworkspace.Bootstrap},

		// WsTicketController
		{Method: "POST", Path: "/api/ai/ws/ticket", Handler: apiwsticket.Ticket},
	}
}

// Register mounts all AI plugin routes and the raw WebSocket handler.
func Register() {
	coreplugin.RegisterAdminRoutes(Admin()...)
	coreplugin.RegisterPublicAPIRoutes(PublicAPI()...)
	coreplugin.RegisterRawHandlers(coreplugin.RawHandlerRegistration{
		Path: "/ws/ai", Handler: http.HandlerFunc(realtime.ServeWS),
	})
}

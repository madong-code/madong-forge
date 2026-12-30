package routes

import (
	coreplugin "madong/core/plugin"
	apiagent "madong/plugin/ai/internal/handlers/api/agent"
	apichat "madong/plugin/ai/internal/handlers/api/chat"
	apifile "madong/plugin/ai/internal/handlers/api/file"
	apimcp "madong/plugin/ai/internal/handlers/api/mcpconnector"
	apisetting "madong/plugin/ai/internal/handlers/api/setting"
	apispace "madong/plugin/ai/internal/handlers/api/spaceproject"
	apitask "madong/plugin/ai/internal/handlers/api/task"
	apiworkspace "madong/plugin/ai/internal/handlers/api/workspace"
	apiwsticket "madong/plugin/ai/internal/handlers/api/wsticket"
)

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

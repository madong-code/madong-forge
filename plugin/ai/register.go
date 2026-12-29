// Package ai is the compile-time extension entry for the Go AI assistant
// plugin. Windows cannot dlopen Go plugins, so routes, commands, enums,
// translations, events and raw handlers are registered through core/plugin
// before bootstrap applies them.
package ai

import (
	"context"
	_ "embed"
	"os"
	"time"

	coreplugin "madong/core/plugin"
	"madong/plugin/ai/internal/commands"
	aicfg "madong/plugin/ai/internal/config"
	"madong/plugin/ai/internal/enum"
	"madong/plugin/ai/internal/events"
	ailang "madong/plugin/ai/internal/lang"
	"madong/plugin/ai/internal/realtime"
	"madong/plugin/ai/internal/routes"
	"madong/plugin/ai/internal/workers"
)

//go:embed config/ai.json
var configRaw []byte

//go:embed config/workers.json
var workersRaw []byte

func init() {
	aicfg.Init(configRaw, workersRaw)
	ailang.Register()
	events.Register()
	routes.Register()

	// Unprefixed /api/ai/* endpoints need CORS for standalone clients; declare
	// the full policy here so the host needs no AI-specific middleware edit.
	coreplugin.RegisterCORS(coreplugin.CORSRuleRegistration{
		Paths:          []string{"api/ai/*", "ws/ai"},
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{
			"Authorization", "Content-Type", "Accept-Language",
			"X-Visitor-Id", "X-Tenant-Id", "X-Requested-With",
		},
		ExposedHeaders: []string{"Authorization"},
		MaxAge:         time.Hour,
	})
	coreplugin.RegisterEnums(enumRegistrations()...)
	coreplugin.RegisterCommands(coreplugin.CommandRegistration{
		Name:        "madong:ai:secret",
		Description: "补充或轮换 .env 中的 AI_SECRET_KEY（模型 API Key 加密主密钥）",
		Run:         commands.SecretCommand,
	})

	// Start the realtime pub/sub subscriber and queue consumers. CLI commands
	// also import this package, so start background loops only when serving,
	// detected by the absence of a console command in os.Args.
	if shouldStartWorkers() {
		ctx := context.Background()
		realtime.Start(ctx)
		workers.Start(ctx)
	}
}

func shouldStartWorkers() bool {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "serve" {
		return true
	}
	if os.Getenv("MADONG_AI_WORKERS") == "1" {
		return true
	}
	return false
}

func enumRegistrations() []coreplugin.EnumRegistration {
	return []coreplugin.EnumRegistration{
		{Code: "plugin.ai.ActionStatusEnum", Options: enum.ActionStatusEnumOptions()},
		{Code: "plugin.ai.AgentModeEnum", Options: enum.AgentModeEnumOptions()},
		{Code: "plugin.ai.AgentSurfaceEnum", Options: enum.AgentSurfaceEnumOptions()},
		{Code: "plugin.ai.CardRunStatusEnum", Options: enum.CardRunStatusEnumOptions()},
		{Code: "plugin.ai.CardStatusEnum", Options: enum.CardStatusEnumOptions()},
		{Code: "plugin.ai.ChannelEnum", Options: enum.ChannelEnumOptions()},
		{Code: "plugin.ai.FlowRunStatusEnum", Options: enum.FlowRunStatusEnumOptions()},
		{Code: "plugin.ai.FlowStatusEnum", Options: enum.FlowStatusEnumOptions()},
		{Code: "plugin.ai.MessageStatusEnum", Options: enum.MessageStatusEnumOptions()},
		{Code: "plugin.ai.ParseStatusEnum", Options: enum.ParseStatusEnumOptions()},
		{Code: "plugin.ai.RiskLevelEnum", Options: enum.RiskLevelEnumOptions()},
		{Code: "plugin.ai.SandboxStatusEnum", Options: enum.SandboxStatusEnumOptions()},
		{Code: "plugin.ai.SceneEnum", Options: enum.SceneEnumOptions()},
		{Code: "plugin.ai.StepStatusEnum", Options: enum.StepStatusEnumOptions()},
		{Code: "plugin.ai.TaskStatusEnum", Options: enum.TaskStatusEnumOptions()},
		{Code: "plugin.ai.ToolKindEnum", Options: enum.ToolKindEnumOptions()},
		{Code: "plugin.ai.ToolSourceEnum", Options: enum.ToolSourceEnumOptions()},
		{Code: "plugin.ai.TriggerTypeEnum", Options: enum.TriggerTypeEnumOptions()},
		{Code: "plugin.ai.UserTypeEnum", Options: enum.UserTypeEnumOptions()},
		{Code: "plugin.ai.VectorStatusEnum", Options: enum.VectorStatusEnumOptions()},
		{Code: "plugin.ai.VisibilityEnum", Options: enum.VisibilityEnumOptions()},
	}
}

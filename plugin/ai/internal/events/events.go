// Package events registers the AI plugin's six domain events with the host
// event bus (mirroring PHP app/event/*.php).
package events

import (
	"context"
	"encoding/json"

	coreplugin "madong/core/plugin"
	"madong/plugin/ai/internal/commands"
)

// Event names emitted by the AI plugin.
const (
	ActionExecuted  = "ai.action.executed"
	CardFinished    = "ai.card.finished"
	FlowFinished    = "ai.flow.finished"
	SandboxFinished = "ai.sandbox.finished"
	TaskFinished    = "ai.task.finished"
	UsageRecorded   = "ai.usage.recorded"
)

// Register attaches event handlers to the compile-time extension registry.
func Register() {
	registrations := make([]coreplugin.EventRegistration, 0, len(commands.EventNames))
	for _, name := range commands.EventNames {
		eventName := name
		registrations = append(registrations, coreplugin.EventRegistration{
			Name: eventName,
			Handler: func(ctx context.Context, payload any) error {
				commands.Dispatch(ctx, eventName, normalize(payload))
				return nil
			},
		})
	}
	coreplugin.RegisterEvents(registrations...)
}

func normalize(payload any) commands.EventPayload {
	switch v := payload.(type) {
	case map[string]any:
		return v
	case []byte:
		out := commands.EventPayload{}
		_ = json.Unmarshal(v, &out)
		return out
	case string:
		out := commands.EventPayload{}
		_ = json.Unmarshal([]byte(v), &out)
		return out
	default:
		return commands.EventPayload{"payload": payload}
	}
}

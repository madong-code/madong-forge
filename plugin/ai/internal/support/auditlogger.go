package support

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"madong/plugin/ai/internal/models"
)

// AuditLogger mirrors PHP app/support/AuditLogger.php: redacts sensitive keys
// and records governance events into ai_audit_log.
type AuditLogger struct{}

var (
	actorMu    sync.RWMutex
	actorNames = map[string]string{}
)

func (AuditLogger) Log(ctx context.Context, action, targetType, targetID string, params map[string]any,
	resultStatus string, durationMs int64, info AiRequestContext, actorName, errorCode string) {
	var clean map[string]any
	if params == nil {
		clean = map[string]any{}
	} else {
		clean = redactParams(params)
	}
	if actorName == "" && info.UserID > 0 {
		actorName = (AuditLogger{}).ResolveActorName(ctx, info.Channel, info.UserType, info.UserID)
	}
	if len([]rune(actorName)) > 64 {
		runes := []rune(actorName)
		actorName = string(runes[:64])
	}
	raw, _ := json.Marshal(clean)
	if len(raw) > 2000 {
		runes := []rune(string(raw))
		raw = []byte(`{"_truncated":"` + string(runes[:2000]) + `"}`)
	}
	paramsJSON := string(raw)
	now := NowUnix()
	_ = db.Table("ai_audit_log").Insert(ctx, db.Values{
		"id":            snowflake.Next(),
		"tenant_id":     info.TenantID,
		"request_id":    Truncate(info.RequestID, 64),
		"channel":       valueOr(info.Channel, "admin"),
		"user_type":     valueOr(info.UserType, "admin"),
		"user_id":       info.UserID,
		"actor_name":    actorName,
		"action":        action,
		"target_type":   targetType,
		"target_id":     targetID,
		"params_json":   paramsJSON,
		"result_status": valueOr(resultStatus, "success"),
		"error_code":    Truncate(errorCode, 64),
		"duration_ms":   durationMs,
		"ip":            Truncate(info.IP, 64),
		"user_agent":    Truncate(info.UserAgent, 255),
		"created_at":    now,
	})
}

func (AuditLogger) ResolveActorName(ctx context.Context, channel, userType string, userID int64) string {
	if userID <= 0 {
		return ""
	}
	key := channel + ":" + userType + ":" + StrOf(userID)
	actorMu.RLock()
	name, ok := actorNames[key]
	actorMu.RUnlock()
	if ok {
		return name
	}
	table, column := "sys_admin", "user_name"
	if userType == "member" {
		table, column = "member", "username"
	}
	row, err := db.Table(table).Select(column).WhereEq("id", userID).First[map[string]any](ctx)
	if err == nil {
		name = StrOf(row[column])
	}
	actorMu.Lock()
	actorNames[key] = name
	actorMu.Unlock()
	return name
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

var sensitiveKeys = map[string]bool{
	"api_key": true, "password": true, "token": true, "secret": true, "authorization": true,
}

func redactParams(params map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range params {
		lower := strings.ToLower(key)
		if sensitiveKeys[lower] || strings.Contains(lower, "secret") || strings.Contains(lower, "token") {
			out[key] = "***"
			continue
		}
		switch v := value.(type) {
		case map[string]any:
			out[key] = redactParams(v)
		case string:
			runes := []rune(v)
			if len(runes) > 500 {
				out[key] = string(runes[:500]) + "…"
			} else {
				out[key] = v
			}
		default:
			out[key] = value
		}
	}
	return out
}

// AuditLogRow is a convenient typed alias for the audit log model.
type AuditLogRow = models.AuditLog

// Now returns the current Unix second (used by services for consistent time).
func Now() int64 { return time.Now().Unix() }

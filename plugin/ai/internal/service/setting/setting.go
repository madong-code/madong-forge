// Package setting manages ai_setting runtime configuration and validation,
// mirroring PHP app/service/SettingService.php.
package setting

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	aicfg "madong/plugin/ai/internal/config"
	"madong/plugin/ai/internal/support"
)

var SecretKeys = []string{"search_api_key", "vector_api_key"}

var Groups = map[string][]string{
	"general":   {"workbench_name", "workbench_logo", "workbench_subtitle", "workbench_favicon", "guest_enabled", "admin_float_enabled", "welcome_text", "disclaimer", "rate_limit_per_hour", "conversation_context", "ws_public_url"},
	"task":      {"task_max_steps", "task_max_concurrent", "task_timeout_s", "upload_max_mb", "upload_ext_allow"},
	"knowledge": {"kb_max_per_user", "kb_max_docs", "kb_max_mb", "kb_top_k"},
	"vector":    {"vector_driver", "vector_base_url", "vector_api_key", "vector_index", "vector_top_k", "vector_score_min"},
	"sandbox":   {"sandbox_enabled", "sandbox_python_image", "sandbox_timeout_s", "sandbox_memory_mb", "sandbox_cpus", "sandbox_pids_limit", "sandbox_network", "sandbox_in_task", "sandbox_in_flow", "sandbox_max_output_kb"},
	"search":    {"search_provider", "search_base_url", "search_api_key"},
	"card":      {"card_max_per_user"},
	"storage":   {"upload_video_max_mb", "file_retention_days_guest", "file_retention_days_member", "artifact_version_retention_days"},
	"client":    {"client_min_version", "client_downloads"},
	"realtime":  {"ws_public_url"},
}

var Ranges = map[string][2]int{
	"rate_limit_per_hour": {0, 100000}, "upload_max_mb": {1, 100}, "upload_video_max_mb": {1, 2048},
	"file_retention_days_guest": {0, 3650}, "file_retention_days_member": {0, 3650},
	"artifact_version_retention_days": {0, 3650}, "task_max_steps": {1, 20},
	"task_timeout_s": {30, 3600}, "task_max_concurrent": {1, 10}, "kb_top_k": {1, 10},
	"kb_max_per_user": {0, 100}, "kb_max_docs": {1, 5000}, "kb_max_mb": {1, 10240},
	"card_max_per_user": {0, 100}, "vector_top_k": {1, 20}, "sandbox_timeout_s": {1, 120},
	"sandbox_memory_mb": {64, 2048}, "sandbox_cpus": {1, 4}, "sandbox_pids_limit": {16, 256},
	"sandbox_max_output_kb": {1, 2048}, "log_retention_days": {1, 3650}, "conversation_context": {2, 50},
}

var boolKeys = map[string]bool{
	"guest_enabled": true, "admin_float_enabled": true, "sandbox_enabled": true,
	"sandbox_in_task": true, "sandbox_in_flow": true,
}

var secretSet = map[string]bool{"search_api_key": true, "vector_api_key": true}

var imageURLRe = regexp.MustCompile(`(?i)^(https?://|/|data:image/[a-z0-9.+-]+;base64,|blob:https?://)`)
var badImageCharsRe = regexp.MustCompile(`[\s<>"'` + "`" + `\\]`)
var wsURLRe = regexp.MustCompile(`^wss?://`)
var imageNameRe = regexp.MustCompile(`^[a-zA-Z0-9._/: @-]{1,200}$`)

func Defaults() map[string]string {
	out := map[string]string{}
	for k, v := range aicfg.Static().Defaults {
		out[k] = v
	}
	return out
}

func All(ctx context.Context) map[string]string {
	return aicfg.Settings(ctx)
}

func Get(ctx context.Context, key, fallback string) string {
	if v, ok := All(ctx)[key]; ok {
		return v
	}
	return fallback
}

func GetInt(ctx context.Context, key string, fallback int) int {
	v, err := strconv.Atoi(Get(ctx, key, ""))
	if err != nil {
		return fallback
	}
	return v
}

func Flush() { aicfg.FlushSettings() }

func SetRaw(ctx context.Context, key, value, group string, operatorID int64) {
	now := support.NowUnix()
	_, _ = db.Table("ai_setting").WhereEq("key", key).Update(ctx, db.Values{
		"value": value, "updated_by": operatorID, "updated_at": now,
	})
	// Insert if no row existed: check by select count to avoid a second round trip
	// on the common path.
	count, _ := db.Table("ai_setting").WhereEq("key", key).Count(ctx)
	if count == 0 {
		_ = db.Table("ai_setting").Insert(ctx, db.Values{
			"id": snowflake.Next(), "key": key, "value": value,
			"group_name": group, "updated_by": operatorID,
			"created_at": now, "updated_at": now,
		})
	}
	Flush()
}

func GroupOf(key string) string {
	for group, keys := range Groups {
		for _, k := range keys {
			if k == key {
				return group
			}
		}
	}
	return "general"
}

func ReadForAdmin(ctx context.Context) map[string]any {
	box := support.SecretBox{}
	out := map[string]any{}
	for key, value := range All(ctx) {
		if secretSet[key] {
			plain, _ := box.Decrypt(value)
			out[key] = map[string]any{
				"configured": plain != "",
				"mask":       box.Mask(plain),
				"value":      "",
			}
		} else {
			out[key] = map[string]any{"value": value}
		}
	}
	return out
}

func Meta(ctx context.Context) []map[string]any {
	out := []map[string]any{}
	for key, def := range Defaults() {
		secret := secretSet[key]
		var rng any
		if r, ok := Ranges[key]; ok {
			rng = []int{r[0], r[1]}
		}
		defaultVal := def
		if secret {
			defaultVal = ""
		}
		out = append(out, map[string]any{
			"key": key, "group": GroupOf(key), "default": defaultVal,
			"secret": secret, "range": rng,
		})
	}
	return out
}

// Update validates and persists a whitelist of setting keys.
func Update(ctx context.Context, data map[string]any, operatorID int64) map[string]any {
	defaults := Defaults()
	box := support.SecretBox{}
	saved := map[string]any{}
	for key, raw := range data {
		if _, ok := defaults[key]; !ok {
			continue
		}
		if secretSet[key] {
			if support.StrOf(raw) == "__clear__" {
				SetRaw(ctx, key, "", GroupOf(key), operatorID)
				saved[key] = ""
			} else if s := strings.TrimSpace(support.StrOf(raw)); s != "" {
				if _, err := box.Generate(); err != nil {
					return map[string]any{"ok": false, "error": "ai_base_secret_missing", "field": key}
				}
				cipher, err := box.Encrypt(s)
				if err != nil {
					return map[string]any{"ok": false, "error": "ai_base_secret_missing", "field": key}
				}
				SetRaw(ctx, key, cipher, GroupOf(key), operatorID)
				saved[key] = s
			}
			continue
		}
		value := support.StrOf(raw)
		if b, ok := raw.(bool); ok {
			if b {
				value = "1"
			} else {
				value = "0"
			}
		}
		if key == "sandbox_network" && value != "0" {
			continue
		}
		if r, ok := Ranges[key]; ok {
			n, err := strconv.Atoi(value)
			if err != nil {
				return map[string]any{"ok": false, "error": "ai_setting_invalid_type", "field": key}
			}
			if n < r[0] || n > r[1] {
				return map[string]any{"ok": false, "error": "ai_setting_invalid_range", "field": key}
			}
			value = strconv.Itoa(n)
		}
		if boolKeys[key] && value != "0" && value != "1" {
			return map[string]any{"ok": false, "error": "ai_setting_invalid_boolean", "field": key}
		}
		if key == "vector_score_min" {
			f, err := strconv.ParseFloat(value, 64)
			if err != nil || f < 0 || f > 1 {
				return map[string]any{"ok": false, "error": "ai_setting_invalid_range", "field": key}
			}
		}
		if key == "vector_driver" && value != "none" && value != "chroma" && value != "pinecone" {
			return map[string]any{"ok": false, "error": "ai_setting_invalid_enum", "field": key}
		}
		if key == "search_provider" && value != "bocha" {
			value = "bocha"
		}
		if key == "ws_public_url" && value != "" &&
			(!wsURLRe.MatchString(value) || !strings.Contains(value, "/ws/ai") || strings.Contains(value, "?")) {
			return map[string]any{"ok": false, "error": "ai_setting_invalid_url", "field": key}
		}
		if key == "client_downloads" {
			var decoded any
			if json.Unmarshal([]byte(value), &decoded) != nil {
				return map[string]any{"ok": false, "error": "ai_setting_invalid_json", "field": key}
			}
		}
		if key == "sandbox_python_image" && !imageNameRe.MatchString(value) {
			return map[string]any{"ok": false, "error": "ai_setting_invalid_value", "field": key}
		}
		if (key == "workbench_name" || key == "workbench_subtitle") && utf8.RuneCountInString(value) > 60 {
			return map[string]any{"ok": false, "error": "ai_setting_invalid_value", "field": key}
		}
		if (key == "workbench_logo" || key == "workbench_favicon") && !isValidImageURL(value) {
			return map[string]any{"ok": false, "error": "ai_setting_invalid_url", "field": key}
		}
		SetRaw(ctx, key, value, GroupOf(key), operatorID)
		saved[key] = value
	}
	return map[string]any{"ok": true, "saved": saved}
}

func isValidImageURL(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 2048 || badImageCharsRe.MatchString(value) {
		return false
	}
	return imageURLRe.MatchString(value)
}

func AdminBrand(ctx context.Context) map[string]any {
	return map[string]any{
		"site_name":          Get(ctx, "workbench_name", ""),
		"site_logo":          Get(ctx, "workbench_logo", ""),
		"workbench_subtitle": Get(ctx, "workbench_subtitle", "AI 工作台"),
	}
}

func PublicConfig(ctx context.Context, toolCount, contextProviders int) map[string]any {
	return map[string]any{
		"upload_mode": "local", "cdn_url": "", "static_url": "",
		"cdn_url_params": map[string]any{}, "is_private": false, "storage_prefix": "",
		"site_name": Get(ctx, "workbench_name", ""), "site_logo": Get(ctx, "workbench_logo", ""),
		"guest_enabled":       Get(ctx, "guest_enabled", "0"),
		"welcome_text":        Get(ctx, "welcome_text", "今天需要我做些什么？"),
		"disclaimer":          Get(ctx, "disclaimer", ""),
		"upload_max_mb":       Get(ctx, "upload_max_mb", "20"),
		"upload_video_max_mb": Get(ctx, "upload_video_max_mb", "100"),
		"upload_ext_allow":    Get(ctx, "upload_ext_allow", ""),
		"ws_url":              Get(ctx, "ws_public_url", ""),
		"client_min_version":  Get(ctx, "client_min_version", "1.0.0"),
		"client_downloads":    Get(ctx, "client_downloads", "[]"),
		"capabilities": map[string]any{
			"protocol_version": "1.0", "tools": toolCount,
			"context_providers": contextProviders,
			"events": []string{
				"ai.task.finished", "ai.flow.finished", "ai.card.finished",
				"ai.action.executed", "ai.sandbox.finished", "ai.usage.recorded",
			},
			"contracts": []string{"AiToolInterface", "AiFlowContract", "AiContextProviderInterface"},
		},
	}
}

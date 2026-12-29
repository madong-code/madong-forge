package communication

import (
	"context"
	"encoding/json"
	"go.laravel.com/db"
	"strings"
)

const tableConfig = "sys_config"

// ReadConfigMap reads one sys_config row by code and group_code (the same
// lookup semantics as ConfigService::config: non-trashed, code + group, JSON
// decoded content). A missing row or non-object content yields an empty map.
func ReadConfigMap(ctx context.Context, code, groupCode string) (map[string]any, error) {
	q := db.Table(tableConfig).WhereNull("deleted_at").WhereEq("code", code)
	if groupCode != "" {
		q = q.WhereEq("group_code", groupCode)
	}
	type configRow struct {
		Content *string `db:"content"`
	}
	row, err := q.OrderBy("id").First[configRow](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return map[string]any{}, nil
		}
		return map[string]any{}, err
	}
	if row.Content == nil || strings.TrimSpace(*row.Content) == "" {
		return map[string]any{}, nil
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(*row.Content), &decoded); err != nil {
		return map[string]any{}, nil
	}
	return decoded, nil
}

// EmailConfig returns the email/default config map (empty map when absent).
func EmailConfig(ctx context.Context) map[string]any {
	config, err := ReadConfigMap(ctx, "email", "default")
	if err != nil {
		return map[string]any{}
	}
	return config
}

// SMSConfig returns the sms/default config map, falling back to the
// sms/setting row when the default row carries neither access_key nor app_id
// (mirrors AliSmsService/TencentSmsService's group fallback).
func SMSConfig(ctx context.Context) map[string]any {
	config, err := ReadConfigMap(ctx, "sms", "default")
	if err != nil {
		config = map[string]any{}
	}
	if ConfigText(config, "access_key") == "" && ConfigText(config, "app_id") == "" {
		fallback, err := ReadConfigMap(ctx, "sms", "setting")
		if err == nil && len(fallback) > 0 {
			return fallback
		}
	}
	return config
}

// ConfigText reads a config value as a trimmed string using the PHP ?? fallback
// order over the given keys (first non-empty wins).
func ConfigText(config map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := config[key]; ok && value != nil {
			if text := strings.TrimSpace(Stringify(value)); text != "" {
				return text
			}
		}
	}
	return ""
}

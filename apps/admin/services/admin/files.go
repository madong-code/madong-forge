package admin

import (
	"context"
	"encoding/json"
	"go.laravel.com/db"
	"madong/apps/shared/models"
	"strings"
)

// AppendUploadInfo mirrors ConfigService::appendUploadInfo plus the PHP
// UploadFile::runtimeInfo: the mode reads from the sys_config 'upload' row,
// and the cdn/static URLs plus privacy flags only apply to non-local
// drivers. Callers pass the decoded settings map and receive the six
// runtime keys (upload_mode/cdn_url/static_url/cdn_url_params/is_private/
// storage_prefix) in place.
func AppendUploadInfo(ctx context.Context, settings map[string]any) {
	mode := "local"
	cdnURL := ""
	isPrivate := false
	storagePrefix := ""

	if row, err := db.Table("sys_config").WhereEq("code", "upload").First[models.Config](ctx); err == nil && row.Content != nil {
		upload := map[string]any{}
		if json.Unmarshal([]byte(*row.Content), &upload) == nil {
			if value, ok := upload["mode"].(string); ok && value != "" {
				mode = value
			}
		}
	}

	// Cloud runtime info comes from the active driver's own config row, so
	// switching bucket/domain takes effect immediately (PHP UploadFile::runtimeInfo).
	if mode != "local" {
		if row, err := db.Table("sys_config").WhereEq("code", mode).First[models.Config](ctx); err == nil && row.Content != nil {
			driver := map[string]any{}
			if json.Unmarshal([]byte(*row.Content), &driver) == nil {
				if domain, ok := driver["domain"].(string); ok {
					cdnURL = strings.TrimSuffix(domain, "/")
				}
				switch private := driver["is_private"].(type) {
				case bool:
					isPrivate = private
				case float64:
					isPrivate = private != 0
				case string:
					value := strings.ToLower(strings.TrimSpace(private))
					isPrivate = value == "1" || value == "true" || value == "yes"
				}
				if prefix, ok := driver["dirname"].(string); ok {
					storagePrefix = strings.Trim(prefix, "/")
				}
			}
		}
	}

	settings["upload_mode"] = mode
	settings["cdn_url"] = cdnURL
	settings["static_url"] = cdnURL
	settings["cdn_url_params"] = []any{}
	settings["is_private"] = isPrivate
	settings["storage_prefix"] = storagePrefix
}

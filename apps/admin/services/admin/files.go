package admin

import (
	"context"
	"encoding/json"
	"go.laravel.com/db"
	"madong/apps/shared/models"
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

			if mode != "local" {
				if domain, ok := upload["domain"].(string); ok {
					cdnURL = domain
				}

				if private, ok := upload["is_private"].(bool); ok {
					isPrivate = private
				}

				if prefix, ok := upload["storage_prefix"].(string); ok {
					storagePrefix = prefix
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

// Package plugin holds the business logic for /plugin/develop/*: manifest
// sync, registry CRUD, and config/info.json persistence. Data access lives in
// services/plugin.
package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"go.laravel.com/db"
	"madong/apps/shared/models"
	"madong/core/foundation/snowflake"
	coreplugin "madong/core/plugin"
	"os"
	"time"
)

// SyncPlugins delegates to core/plugin so the command center and the admin
// develop service share the same sys_plugin registry sync.
func SyncPlugins(ctx context.Context, engine coreplugin.Paths) error {
	return coreplugin.SyncPlugins(ctx, engine)
}

// DevelopList synchronizes local manifests and returns the paged registry.
func DevelopList(ctx context.Context, engine coreplugin.Paths, page, limit int, keyword string) ([]*models.Plugin, int64, error) {
	if err := SyncPlugins(ctx, engine); err != nil {
		return nil, 0, err
	}

	rows, total, err := ListPage(ctx, keyword, page, limit)
	if err != nil {
		return nil, 0, err
	}

	items := make([]*models.Plugin, len(rows))
	for i := range rows {
		items[i] = &rows[i]
	}

	return items, int64(total), nil
}

// DevelopRow finds the sys_plugin row by numeric ID.
func DevelopRow(ctx context.Context, id int64) (*models.Plugin, error) {
	row, found, err := FindByID(ctx, id)
	if err != nil || !found {
		return nil, errors.New("插件不存在")
	}

	return row, nil
}

// CreatePlugin inserts a new sys_plugin row with a snowflake id and returns it.
func CreatePlugin(ctx context.Context, values map[string]any) (int64, error) {
	id := snowflake.Next()
	data := make(db.Values, len(values)+1)
	for key, value := range values {
		data[key] = value
	}
	data["id"] = id

	if err := Insert(ctx, data); err != nil {
		return 0, err
	}

	return id, nil
}

// DevelopUpdateInput carries the editable fields for PUT /plugin/develop/{id}.
type DevelopUpdateInput struct {
	Title   string `json:"title"`
	Desc    string `json:"desc"`
	Version string `json:"version"`
	Author  string `json:"author"`
	Type    string `json:"type"`
	Icon    string `json:"icon"`
	Cover   string `json:"cover"`
}

// DevelopUpdate rewrites the manifest and refreshes the registry row.
func DevelopUpdate(ctx context.Context, engine coreplugin.Paths, id int64, input DevelopUpdateInput) error {
	row, err := DevelopRow(ctx, id)
	if err != nil {
		return err
	}

	manifest, err := coreplugin.LoadManifest(engine, row.Key)
	if err != nil {
		return err
	}

	if input.Title != "" {
		manifest.Title = input.Title
	}
	if input.Desc != "" {
		manifest.Description = input.Desc
	}
	if input.Version != "" {
		manifest.Version = input.Version
	}
	if input.Author != "" {
		manifest.Author = input.Author
	}
	if input.Type != "" {
		manifest.Type = input.Type
	}
	if input.Icon != "" {
		manifest.Icon = input.Icon
	}
	if input.Cover != "" {
		manifest.Cover = input.Cover
	}

	if err := WriteManifest(engine, row.Key, manifest); err != nil {
		return err
	}

	values := db.Values{"updated_at": time.Now().Unix()}
	for column, value := range map[string]any{
		"title":   input.Title,
		"desc":    input.Desc,
		"version": input.Version,
		"author":  input.Author,
		"type":    input.Type,
		"icon":    input.Icon,
		"cover":   input.Cover,
	} {
		if text, ok := value.(string); ok && text != "" {
			values[column] = text
		}
	}

	return UpdateByID(ctx, row.ID, values)
}

// WriteManifest serializes config/info.json with a stable shape.
func WriteManifest(engine coreplugin.Paths, key string, manifest *coreplugin.Manifest) error {
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(engine.ManifestPath(key), raw, 0o644)
}

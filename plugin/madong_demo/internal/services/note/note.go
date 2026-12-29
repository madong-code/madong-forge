// Package note owns the demo plugin's business logic and demo_notes queries.
package note

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"madong/plugin/madong_demo/internal/models"
	"strings"
	"time"
)

// List returns notes ordered by creation time.
func List(ctx context.Context) ([]models.Note, error) {
	return db.Table("demo_notes").
		OrderByDesc("created_at").OrderByDesc("id").
		Get[models.Note](ctx)
}

// PublicList returns visible notes for the site-facing API endpoint.
func PublicList(ctx context.Context) ([]models.Note, error) {
	return db.Table("demo_notes").
		WhereEq("status", 1).
		OrderByDesc("created_at").OrderByDesc("id").
		Get[models.Note](ctx)
}

// CreateInput is the validated payload for POST /demo/notes.
type CreateInput struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

// Create inserts one note with a snowflake ID.
func Create(ctx context.Context, input CreateInput) (*models.Note, error) {
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" {
		return nil, errors.New("便签标题不能为空")
	}
	if len([]rune(input.Title)) > 128 {
		return nil, errors.New("便签标题不能超过 128 个字符")
	}

	now := time.Now().Unix()
	id := snowflake.Next()
	values := db.Values{
		"id":         id,
		"title":      input.Title,
		"content":    input.Content,
		"status":     1,
		"created_at": now,
		"updated_at": now,
	}
	if err := db.Table("demo_notes").Insert(ctx, values); err != nil {
		return nil, err
	}

	return &models.Note{
		ID:        id,
		Title:     input.Title,
		Content:   input.Content,
		Status:    1,
		CreatedAt: &now,
		UpdatedAt: &now,
	}, nil
}

// Count returns the number of notes (used by the demo:notes-count command).
func Count(ctx context.Context) (int, error) {
	return db.Table("demo_notes").Count(ctx)
}

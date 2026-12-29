// Package models holds the demo plugin's persisted row shape (demo_notes).
package models

// Note is one row of demo_notes created by the Go migration in resource/database/migrations/.
type Note struct {
	ID        int64  `db:"id" json:"id"`
	Title     string `db:"title" json:"title"`
	Content   string `db:"content" json:"content"`
	Status    int64  `db:"status" json:"status"`
	CreatedAt *int64 `db:"created_at" json:"created_at"`
	UpdatedAt *int64 `db:"updated_at" json:"updated_at"`
}

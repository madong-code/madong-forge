package content

import (
	"context"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"path/filepath"
	"testing"
)

func TestLoadMorphTargetUsesDialectQuoting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "morph.sqlite")
	conn, err := db.Open(db.Config{URL: "sqlite:" + path}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx := conn.Context(context.Background())

	if _, err := db.Exec(ctx, "CREATE TABLE demo_notes (id INTEGER PRIMARY KEY, title TEXT, content TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO demo_notes (id, title, content) VALUES (?, ?, ?)", 1, "便签标题", "便签正文"); err != nil {
		t.Fatal(err)
	}

	row, err := LoadMorphTarget(ctx, "demo_notes", 1)
	if err != nil {
		t.Fatal(err)
	}
	if row == nil || row["title"] != "便签标题" || row["content"] != "便签正文" {
		t.Fatalf("unexpected morph target row: %v", row)
	}
}

package feature_test

import (
	"encoding/json"
	"go.laravel.com/db"
	"golang.org/x/crypto/bcrypt"
	"madong/tests"
	"testing"
)

// TestSeedersPopulateMadongData runs every seeder and pins the row counts and
// key fields against the original PHP seeds (226 admin menus, 12 configs,
// 16 dict groups with 52 items, 9 web menus, 5 member levels, admin/123456).
func TestSeedersPopulateMadongData(t *testing.T) {
	client := tests.New(t)
	client.Seed()

	ctx := client.Context()

	client.AssertDatabaseCount("sys_admin", 1).
		AssertDatabaseHas("sys_admin", db.Values{
			"id":        int64(1),
			"user_name": "admin",
			"is_super":  int64(1),
			"enabled":   int64(1),
		}).
		AssertDatabaseCount("sys_menu", 226).
		AssertDatabaseHas("sys_menu", db.Values{
			"code":      "Dashboard",
			"title":     "首页",
			"component": "BasicLayout",
			"redirect":  "/workspace",
			"pid":       int64(0),
		}).
		AssertDatabaseCount("sys_config", 12).
		AssertDatabaseHas("sys_config", db.Values{
			"code":   "web_login_config",
			"source": "system",
			"is_sys": int64(1),
		}).
		AssertDatabaseCount("sys_dict", 16).
		AssertDatabaseCount("sys_dict_item", 52).
		AssertDatabaseHas("sys_dict_item", db.Values{
			"code":  "default",
			"value": "value1",
		}).
		AssertDatabaseHas("sys_dict_item", db.Values{
			"label": "字符串",
			"value": "1",
		}).
		AssertDatabaseCount("web_menu", 9).
		AssertDatabaseHas("web_menu", db.Values{
			"code": "web:home",
			"url":  "/",
		}).
		AssertDatabaseCount("member_level", 5).
		AssertDatabaseHas("member_level", db.Values{
			"name":       "王者",
			"level":      int64(5),
			"min_points": int64(10000),
			"max_points": int64(9999999),
		})

	// The seeded admin password verifies against "123456".
	password, err := db.SelectOne[string](ctx,
		"SELECT password FROM sys_admin WHERE id = 1")
	if err != nil {
		t.Fatalf("reading the seeded password: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(password), []byte("123456")); err != nil {
		t.Fatalf("seeded password does not verify: %v", err)
	}

	// Config content stays valid JSON after the encode/decode round trip.
	content, err := db.SelectOne[string](ctx,
		"SELECT content FROM sys_config WHERE code = 'web_login_config'")
	if err != nil {
		t.Fatalf("reading web_login_config content: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(content), &decoded); err != nil {
		t.Fatalf("content is not JSON: %v (raw: %s)", err, content)
	}
	if decoded["is_username"] != float64(1) {
		t.Fatalf("is_username = %v, want 1", decoded["is_username"])
	}

	// The menu tree keeps its parent links: every pid points at an existing row.
	orphans, err := db.SelectOne[int](ctx,
		"SELECT COUNT(*) FROM sys_menu child LEFT JOIN sys_menu parent ON child.pid = parent.id "+
			"WHERE child.pid > 0 AND parent.id IS NULL")
	if err != nil {
		t.Fatalf("counting orphan menus: %v", err)
	}
	if orphans != 0 {
		t.Fatalf("orphan menus = %d, want 0", orphans)
	}
}

// TestSeedingTwiceIsIdempotent re-runs every seeder over seeded data: the
// delete-then-insert flow keeps counts stable and pids consistent.
func TestSeedingTwiceIsIdempotent(t *testing.T) {
	client := tests.New(t)
	client.Seed().Seed()

	client.AssertDatabaseCount("sys_menu", 226).
		AssertDatabaseCount("sys_config", 12).
		AssertDatabaseCount("sys_dict", 16).
		AssertDatabaseCount("sys_dict_item", 52).
		AssertDatabaseCount("web_menu", 9).
		AssertDatabaseCount("member_level", 5).
		AssertDatabaseCount("sys_admin", 1)
}

// TestSingleSeederRunsAlone pins that named seeding (db:seed <name>) works
// over a migrated-but-unseeded database.
func TestSingleSeederRunsAlone(t *testing.T) {
	client := tests.NewUnseeded(t)
	client.Seed("member_levels")

	client.AssertDatabaseCount("member_level", 5).
		AssertDatabaseCount("sys_admin", 0).
		AssertDatabaseCount("sys_menu", 0)
}

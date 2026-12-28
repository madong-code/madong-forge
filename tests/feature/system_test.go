package feature_test

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
	"madong/tests"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The /system/admin + /system/role feature suite: the CRUD protocol with
// filters and list formats, the relation pivots around the admin row, the
// guard rails on the built-in super account, and the role permission /
// data-scope syncs. Every request rides the seeded super admin's token, so
// the permission middleware passes through.

// --- system-domain fixtures -------------------------------------------------

func systemNow() int64 { return time.Now().Unix() }

func insertDept(t *testing.T, ctx context.Context, id int64, pid *int64, name string) {
	t.Helper()

	values := db.Values{
		"id": id, "name": name, "enabled": int64(1), "sort": int64(0),
		"created_at": systemNow(), "updated_at": systemNow(),
	}
	if pid != nil {
		values["pid"] = *pid
	}

	if err := db.Table("sys_dept").Insert(ctx, values); err != nil {
		t.Fatalf("seeding dept %d: %v", id, err)
	}
}

func insertPost(t *testing.T, ctx context.Context, id int64, code, name string, deptIDs ...int64) {
	t.Helper()

	values := db.Values{
		"id": id, "code": code, "name": name, "sort": int64(0), "enabled": int64(1),
		"created_at": systemNow(), "updated_at": systemNow(),
	}
	if len(deptIDs) > 0 {
		values["dept_id"] = deptIDs[0]
	}

	if err := db.Table("sys_post").Insert(ctx, values); err != nil {
		t.Fatalf("seeding post %d: %v", id, err)
	}
}

func insertRole(t *testing.T, ctx context.Context, id int64, name, code string) {
	t.Helper()

	if err := db.Table("sys_role").Insert(ctx, db.Values{
		"id": id, "pid": int64(0), "name": name, "code": code, "data_scope": int64(1),
		"enabled": int64(1), "sort": int64(0), "created_at": systemNow(), "updated_at": systemNow(),
	}); err != nil {
		t.Fatalf("seeding role %d: %v", id, err)
	}
}

func insertMenu(t *testing.T, ctx context.Context, id int64, title, code string, menuType int64) {
	t.Helper()

	if err := db.Table("sys_menu").Insert(ctx, db.Values{
		"id": id, "pid": int64(0), "app": "admin", "title": title, "code": code,
		"type": menuType, "enabled": int64(1), "sort": int64(0),
		"created_at": systemNow(), "updated_at": systemNow(),
	}); err != nil {
		t.Fatalf("seeding menu %d: %v", id, err)
	}
}

// loginSuper logs in the seeded built-in super admin and returns the
// token-carrying client.
func loginSuper(t *testing.T, client *laraveltest.Client) *laraveltest.Client {
	t.Helper()

	pair := loginAs(t, client, "admin", "123456")

	return client.WithToken(pair["access_token"].(string))
}

func ptrID(v int64) *int64 { return &v }

func intID(t *testing.T, raw string) int64 {
	t.Helper()

	out, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("parsing id %q: %v", raw, err)
	}

	return out
}

// --- the admin lifecycle ----------------------------------------------------

// TestSystemAdminLifecycle walks list → create with relations → show →
// update → grant-role → lock/unlock → change-password → delete, asserting
// the appends, pivots, and main dept/post names on every shape.
func TestSystemAdminLifecycle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	auth := loginSuper(t, client)

	insertDept(t, ctx, 100, nil, "总部")
	insertDept(t, ctx, 101, ptrID(100), "技术部")
	insertPost(t, ctx, 200, "dev", "开发")
	insertRole(t, ctx, 300, "auditor", "auditor")

	// The list carries the seeded super admin with the date appends.
	list := asMap(t, okData(t, auth.GetJSON("/adminapi/system/admin").AssertOK()))
	items := asSlice(t, list["items"])
	if list["total"].(float64) < 1 || len(items) < 1 {
		t.Fatalf("admin list is empty: total=%v items=%d", list["total"], len(items))
	}

	first := asMap(t, items[0])
	if _, ok := first["created_date"].(string); !ok {
		t.Fatalf("admin list rows miss created_date: %#v", first)
	}

	// Create with the full relation payload; the id comes back as a string.
	created := asMap(t, okData(t, auth.PostJSON("/adminapi/system/admin", map[string]any{
		"user_name": "operator", "password": "123456", "real_name": "操作员",
		"role_id_list": []int64{300}, "post_id_list": []int64{200},
		"dept_id_list": []int64{100, 101}, "main_dept_id": 100, "main_post_id": 200,
	}).AssertOK()))
	newID, _ := created["id"].(string)
	if newID == "" {
		t.Fatalf("store data = %#v, want an id string", created)
	}

	// Show resolves the relations, their pivots, and the main pair names.
	detail := asMap(t, okData(t, auth.GetJSON("/adminapi/system/admin/"+newID).AssertOK()))
	assertIDs(t, detail["role_id_list"], "300")
	assertIDs(t, detail["dept_id_list"], "100", "101")
	assertIDs(t, detail["post_id_list"], "200")
	if detail["main_dept_id"] != "100" || detail["main_dept_name"] != "总部" {
		t.Fatalf("main dept = %v/%v, want 100/总部", detail["main_dept_id"], detail["main_dept_name"])
	}

	if detail["main_post_id"] != "200" || detail["main_post_name"] != "开发" {
		t.Fatalf("main post = %v/%v, want 200/开发", detail["main_post_id"], detail["main_post_name"])
	}

	depts := asSlice(t, detail["depts"])
	if len(depts) != 2 {
		t.Fatalf("depts = %d rows, want 2", len(depts))
	}

	deptOne := asMap(t, depts[0])
	pivot, ok := deptOne["pivot"].(map[string]any)
	if !ok || pivot["admin_id"] != newID {
		t.Fatalf("dept pivot = %#v, want admin_id=%s", deptOne["pivot"], newID)
	}

	if _, ok := deptOne["created_date"].(string); !ok {
		t.Fatalf("dept relation misses created_date: %#v", deptOne)
	}

	roles := asSlice(t, detail["roles"])
	if len(roles) != 1 || asMap(t, roles[0])["name"] != "auditor" {
		t.Fatalf("roles = %#v, want the auditor row", detail["roles"])
	}

	// Update renames the admin; the relation payload stays untouched.
	okData(t, auth.PutJSON("/adminapi/system/admin/"+newID, map[string]any{
		"real_name": "运营专员",
	}).AssertOK())
	after := asMap(t, okData(t, auth.GetJSON("/adminapi/system/admin/"+newID).AssertOK()))
	if after["real_name"] != "运营专员" {
		t.Fatalf("real_name = %v, want 运营专员", after["real_name"])
	}

	// grant-role replaces the role list by diff.
	insertRole(t, ctx, 301, "viewer", "viewer")
	okData(t, auth.PostJSON("/adminapi/system/admin/grant-role", map[string]any{
		"id": newID, "role_id_list": []int64{301},
	}).AssertOK())
	granted := asMap(t, okData(t, auth.GetJSON("/adminapi/system/admin/"+newID).AssertOK()))
	assertIDs(t, granted["role_id_list"], "301")

	// locked/unlocked flip is_locked without touching the timestamps.
	okData(t, auth.PutJSON("/adminapi/system/admin/"+newID+"/locked", map[string]any{
		"id": newID,
	}).AssertOK())
	flag := mustInt(t, ctx, "SELECT is_locked FROM sys_admin WHERE id = "+newID)
	if flag != 1 {
		t.Fatalf("is_locked = %d, want 1", flag)
	}

	okData(t, auth.PutJSON("/adminapi/system/admin/"+newID+"/unlocked", map[string]any{
		"id": newID,
	}).AssertOK())
	if flag = mustInt(t, ctx, "SELECT is_locked FROM sys_admin WHERE id = "+newID); flag != 0 {
		t.Fatalf("is_locked = %d, want 0 after unlock", flag)
	}

	// change-password rotates the hash; the old password then fails login.
	okData(t, auth.PutJSON("/adminapi/system/admin/"+newID+"/change-password", map[string]any{
		"ids": []int64{intID(t, newID)}, "password": "654321",
	}).AssertOK())
	failEnvelope(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"user_name": "operator", "password": "123456",
	}).AssertOK(), "账号或密码错误，请重新输入!")
	okData(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"user_name": "operator", "password": "654321",
	}).AssertOK())

	// Single delete soft-deletes the row; the AdminService::batchDelete
	// override answers an empty payload (unlike the shared Crud::destroy).
	okData(t, auth.DeleteJSON("/adminapi/system/admin/"+newID).AssertOK())

	missing := body(t, auth.GetJSON("/adminapi/system/admin/"+newID).AssertOK())
	if missing["code"] != float64(-1) || missing["msg"] != "数据未找到" {
		t.Fatalf("deleted show = %v/%v, want -1/数据未找到", missing["code"], missing["msg"])
	}

	// Batch delete reports every removed id.
	second := asMap(t, okData(t, auth.PostJSON("/adminapi/system/admin", map[string]any{
		"user_name": "operator2", "password": "123456", "real_name": "操作员2",
	}).AssertOK()))
	third := asMap(t, okData(t, auth.PostJSON("/adminapi/system/admin", map[string]any{
		"user_name": "operator3", "password": "123456", "real_name": "操作员3",
	}).AssertOK()))
	batched := okData(t, auth.DeleteJSON("/adminapi/system/admin", map[string]any{
		"ids": []any{second["id"], third["id"]},
	}).AssertOK())
	if removed, ok := batched.([]any); !ok || len(removed) != 0 {
		t.Fatalf("batch delete data = %#v, want an empty list", batched)
	}
}

// assertIDs checks an id list payload against the expected string forms.
func assertIDs(t *testing.T, raw any, want ...string) {
	t.Helper()

	list, ok := raw.([]any)
	if !ok {
		t.Fatalf("id list = %#v, want an array", raw)
	}

	if len(list) != len(want) {
		t.Fatalf("id list = %v, want %v", list, want)
	}

	for i, item := range list {
		if item != want[i] {
			t.Fatalf("id list = %v, want %v", list, want)
		}
	}
}

func mustInt(t *testing.T, ctx context.Context, sql string) int {
	t.Helper()

	value, err := db.SelectOne[int](ctx, sql)
	if err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}

	return value
}

func mustString(t *testing.T, ctx context.Context, sql string) string {
	t.Helper()

	value, err := db.SelectOne[string](ctx, sql)
	if err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}

	return value
}

// TestSystemAdminGuardrails pins the built-in account protections and the
// empty-payload errors.
func TestSystemAdminGuardrails(t *testing.T) {
	client := tests.New(t)
	auth := loginSuper(t, client)

	failEnvelope(t, auth.DeleteJSON("/adminapi/system/admin", map[string]any{
		"ids": []int64{1},
	}).AssertOK(), "系统内置用户不允许删除")

	failEnvelope(t, auth.PutJSON("/adminapi/system/admin/1/locked", map[string]any{
		"id": 1,
	}).AssertOK(), "系统内置用户，不允许冻结")

	failEnvelope(t, auth.PutJSON("/adminapi/system/admin/1/locked", map[string]any{}).
		AssertOK(), "Either id or data must be provided.")

	failEnvelope(t, auth.DeleteJSON("/adminapi/system/admin", map[string]any{
		"ids": []int64{888888},
	}).AssertOK(), "删除失败，未找到有效用户")
}

// TestSystemAdminOptions exercises the selector: the label fallback, the
// keyword search, the dept subtree narrowing, and the ids pinning.
func TestSystemAdminOptions(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	auth := loginSuper(t, client)

	insertDept(t, ctx, 100, nil, "总部")
	insertDept(t, ctx, 101, ptrID(100), "技术部")

	created := asMap(t, okData(t, auth.PostJSON("/adminapi/system/admin", map[string]any{
		"user_name": "operator", "password": "123456", "real_name": "操作员",
		"dept_id_list": []int64{100},
	}).AssertOK()))
	newID, _ := created["id"].(string)

	opts := asMap(t, okData(t, auth.GetJSON("/adminapi/system/admin/options").AssertOK()))
	found := false
	for _, item := range asSlice(t, opts["items"]) {
		row := asMap(t, item)
		if row["user_name"] == "operator" {
			found = true
			if row["label"] != "操作员" {
				t.Fatalf("label = %v, want 操作员", row["label"])
			}
		}
	}

	if !found {
		t.Fatal("operator missing from the options list")
	}

	// The keyword search matches the user name.
	byKeyword := asMap(t, okData(t, auth.GetJSON("/adminapi/system/admin/options?keywords=oper").AssertOK()))
	if byKeyword["total"].(float64) != 1 {
		t.Fatalf("keyword total = %v, want 1", byKeyword["total"])
	}

	// dept_id uses the subtree: 总部 covers both, 技术部 covers none.
	byParent := asMap(t, okData(t, auth.GetJSON("/adminapi/system/admin/options?dept_id=100").AssertOK()))
	if byParent["total"].(float64) != 1 {
		t.Fatalf("parent dept total = %v, want 1", byParent["total"])
	}

	byLeaf := asMap(t, okData(t, auth.GetJSON("/adminapi/system/admin/options?dept_id=101").AssertOK()))
	if byLeaf["total"].(float64) != 0 {
		t.Fatalf("leaf dept total = %v, want 0", byLeaf["total"])
	}

	// ids pinning narrows to the created row only.
	byIDs := asMap(t, okData(t, auth.GetJSON("/adminapi/system/admin/options?ids="+newID).AssertOK()))
	if byIDs["total"].(float64) != 1 {
		t.Fatalf("ids total = %v, want 1", byIDs["total"])
	}
}

// --- the role lifecycle -----------------------------------------------------

// TestSystemRoleLifecycle walks create → pivot sync → show → update →
// data-scope → scope-dept tree → change-status → destroy.
func TestSystemRoleLifecycle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	auth := loginSuper(t, client)

	insertDept(t, ctx, 100, nil, "总部")
	insertDept(t, ctx, 101, ptrID(100), "技术部")
	insertMenu(t, ctx, 10, "用户列表", "system:admin:list", 4)
	insertMenu(t, ctx, 11, "新增用户", "system:admin:create", 4)
	insertMenu(t, ctx, 12, "编辑用户", "system:admin:update", 4)

	created := asMap(t, okData(t, auth.PostJSON("/adminapi/system/role", map[string]any{
		"name": "auditor", "code": "auditor", "permissions": []int64{10, 11},
	}).AssertOK()))
	roleID, _ := created["id"].(string)
	if roleID == "" {
		t.Fatalf("role store data = %#v", created)
	}

	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_role_menu WHERE role_id = "+roleID); n != 2 {
		t.Fatalf("role_menu rows = %d, want 2", n)
	}

	detail := asMap(t, okData(t, auth.GetJSON("/adminapi/system/role/"+roleID).AssertOK()))
	if detail["name"] != "auditor" {
		t.Fatalf("role name = %v, want auditor", detail["name"])
	}

	if _, ok := detail["created_date"].(string); !ok {
		t.Fatalf("role detail misses created_date: %#v", detail)
	}

	if scopes, ok := detail["scopes"].([]any); !ok || len(scopes) != 0 {
		t.Fatalf("scopes = %#v, want an empty array", detail["scopes"])
	}

	// Update renames and extends the permission set.
	okData(t, auth.PutJSON("/adminapi/system/role/"+roleID, map[string]any{
		"name": "auditor2", "permissions": []int64{10, 11, 12},
	}).AssertOK())
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_role_menu WHERE role_id = "+roleID); n != 3 {
		t.Fatalf("role_menu rows = %d, want 3 after the update", n)
	}

	// Updating a missing role silently succeeds (RoleService::update).
	okData(t, auth.PutJSON("/adminapi/system/role/999999", map[string]any{
		"name": "ghost",
	}).AssertOK())

	// data-scope: the custom scope keeps the pivot; any other value clears it.
	okData(t, auth.PutJSON("/adminapi/system/role/"+roleID+"/data-scope", map[string]any{
		"data_scope": 2, "scopes": []int64{100, 101},
	}).AssertOK())
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_role_scope_dept WHERE role_id = "+roleID); n != 2 {
		t.Fatalf("scope rows = %d, want 2", n)
	}

	okData(t, auth.PutJSON("/adminapi/system/role/"+roleID+"/data-scope", map[string]any{
		"data_scope": 1, "scopes": []int64{100},
	}).AssertOK())
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_role_scope_dept WHERE role_id = "+roleID); n != 0 {
		t.Fatalf("scope rows = %d, want 0 after the non-custom scope", n)
	}

	// The scope-dept endpoint returns the slim nested tree.
	tree := asSlice(t, okData(t, auth.GetJSON("/adminapi/system/role/scope/dept").AssertOK()))
	var root map[string]any
	for _, item := range tree {
		if node, _ := item.(map[string]any); node != nil && node["name"] == "总部" {
			root = node
		}
	}
	if root == nil {
		t.Fatalf("scope tree misses 总部: %v", tree)
	}

	kids := asSlice(t, root["children"])
	if len(kids) != 1 || asMap(t, kids[0])["name"] != "技术部" {
		t.Fatalf("scope tree children = %v, want 技术部", root["children"])
	}

	// change-status flips enabled off through the body primary key.
	okData(t, auth.PutJSON("/adminapi/system/role/"+roleID+"/change-status", map[string]any{
		"id": roleID, "enabled": 0,
	}).AssertOK())
	if flag := mustInt(t, ctx, "SELECT enabled FROM sys_role WHERE id = "+roleID); flag != 0 {
		t.Fatalf("role enabled = %d, want 0", flag)
	}

	// Destroy returns the deleted id; a repeat reads back an empty list.
	deleted := asSlice(t, okData(t, auth.DeleteJSON("/adminapi/system/role/"+roleID).AssertOK()))
	if len(deleted) != 1 || deleted[0] != roleID {
		t.Fatalf("role delete data = %v, want [%s]", deleted, roleID)
	}

	again := asSlice(t, okData(t, auth.DeleteJSON("/adminapi/system/role/"+roleID).AssertOK()))
	if len(again) != 0 {
		t.Fatalf("repeat role delete = %v, want []", again)
	}

	missing := body(t, auth.GetJSON("/adminapi/system/role/"+roleID).AssertOK())
	if missing["code"] != float64(-1) || missing["msg"] != "数据未找到" {
		t.Fatalf("deleted role show = %v/%v, want -1/数据未找到", missing["code"], missing["msg"])
	}
}

// --- the menu lifecycle ------------------------------------------------------

// TestSystemMenuLifecycle walks the menu surface: the sort-ordered list,
// create with the string id and created_by stamp, the show/update round
// trip (更新成功 answers with the fresh row), the recursive subtree delete
// with pivot cleanup, the permission-free template delete, batch-store,
// and the app selector list.
func TestSystemMenuLifecycle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	auth := loginSuper(t, client)

	insertRole(t, ctx, 300, "auditor", "auditor")
	insertMenu(t, ctx, 10, "Zoo Parent", "zoo", 1)

	// Attach the seeded menu to the role so the delete proves pivot cleanup.
	if err := db.Table("sys_role_menu").Insert(ctx, db.Values{
		"role_id": int64(300), "menu_id": int64(10),
	}); err != nil {
		t.Fatalf("seeding role_menu: %v", err)
	}

	// Create mints a snowflake id and stamps created_by from the token.
	created := asMap(t, okData(t, auth.PostJSON("/adminapi/system/menu", map[string]any{
		"title": "Zoo Child", "type": 2, "pid": 10, "path": "/zoo/child", "sort": 1,
	}).AssertOK()))
	childID, _ := created["id"].(string)
	if childID == "" {
		t.Fatalf("store data = %#v, want an id string", created)
	}
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_menu WHERE id = "+childID+" AND created_by = 1"); n != 1 {
		t.Fatalf("created_by rows = %d, want 1", n)
	}

	// The list orders by sort ascending regardless of the requested order.
	list := asMap(t, okData(t, auth.GetJSON("/adminapi/system/menu?LIKE_title=Zoo&order=desc").AssertOK()))
	items := asSlice(t, list["items"])
	if len(items) != 2 {
		t.Fatalf("filtered menu list = %d items, want 2", len(items))
	}
	if asMap(t, items[0])["id"] != "10" || asMap(t, items[1])["id"] != childID {
		t.Fatalf("menu order = %v/%v, want sort asc (10 first)", items[0], items[1])
	}

	// Show stringifies the id/pid casts and carries the date appends.
	detail := asMap(t, okData(t, auth.GetJSON("/adminapi/system/menu/"+childID).AssertOK()))
	if detail["id"] != childID || detail["pid"] != "10" {
		t.Fatalf("show = %v/%v, want %v/10", detail["id"], detail["pid"], childID)
	}
	if _, ok := detail["created_date"].(string); !ok {
		t.Fatalf("show misses created_date: %#v", detail)
	}

	// Update answers 更新成功 with the fresh row as data.
	res := body(t, auth.PutJSON("/adminapi/system/menu/"+childID, map[string]any{
		"title": "Zoo Child 2",
	}).AssertOK())
	if res["code"] != float64(0) || res["msg"] != "更新成功" {
		t.Fatalf("update = %v/%v, want 0/更新成功", res["code"], res["msg"])
	}
	if asMap(t, res["data"])["title"] != "Zoo Child 2" {
		t.Fatalf("update data = %#v, want the fresh row", res["data"])
	}

	// Updating a missing menu fails with the findOrFail copy.
	missingRes := body(t, auth.PutJSON("/adminapi/system/menu/999999", map[string]any{
		"title": "ghost",
	}).AssertOK())
	if missingRes["code"] != float64(-1) || missingRes["msg"] != "菜单ID:999999不存在" {
		t.Fatalf("missing update = %v/%v, want -1/菜单ID:999999不存在", missingRes["code"], missingRes["msg"])
	}

	// The batch delete takes the whole subtree and cleans the pivots: the
	// seeded parent 10 cascades into the created child.
	deleted := asSlice(t, okData(t, auth.DeleteJSON("/adminapi/system/menu", map[string]any{
		"ids": []string{"10"},
	}).AssertOK()))
	if len(deleted) != 2 || deleted[0] != "10" || deleted[1] != childID {
		t.Fatalf("menu delete data = %v, want [10 %s]", deleted, childID)
	}
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_role_menu WHERE role_id = 300"); n != 0 {
		t.Fatalf("role_menu rows = %d, want 0 after the delete", n)
	}

	// The template delete reports 删除成功 with no data.
	again := asMap(t, okData(t, auth.PostJSON("/adminapi/system/menu", map[string]any{
		"title": "Zoo Solo", "type": 2, "pid": 0,
	}).AssertOK()))
	soloID, _ := again["id"].(string)
	delRes := body(t, auth.DeleteJSON("/adminapi/system/menu/"+soloID).AssertOK())
	if delRes["msg"] != "删除成功" || len(asSlice(t, delRes["data"])) != 0 {
		t.Fatalf("template delete = %#v, want 删除成功 with no data", delRes)
	}

	// batch-store inserts every entry with created_by stamped.
	okData(t, auth.PostJSON("/adminapi/system/menu/batch-store", map[string]any{
		"menus": []map[string]any{
			{"title": "Batch One", "type": 2, "pid": 0},
			{"title": "Batch Two", "type": 2, "pid": 0, "remark": "not-a-column"},
		},
	}).AssertOK())
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_menu WHERE title LIKE 'Batch%' AND created_by = 1"); n != 2 {
		t.Fatalf("batch-stored menus = %d, want 2 (whitelist filters remark)", n)
	}

	// The app selector lists the fixed admin app (sys_plugin seeds empty).
	apps := asSlice(t, okData(t, auth.GetJSON("/adminapi/system/menu/app/list").AssertOK()))
	if len(apps) != 1 {
		t.Fatalf("app list = %d items, want 1", len(apps))
	}
	app := asMap(t, apps[0])
	if app["label"] != "系统应用" || app["value"] != "admin" {
		t.Fatalf("app list item = %#v, want 系统应用/admin", app)
	}
}

// --- the dept lifecycle ------------------------------------------------------

// TestSystemDeptLifecycle walks the dept surface: the selector tree with
// orphan dropping, create with the leader pivot, the show casts, the
// unconditional leader resync on update, and the generic deletes.
func TestSystemDeptLifecycle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	auth := loginSuper(t, client)

	insertDept(t, ctx, 100, nil, "总部")
	insertDept(t, ctx, 101, ptrID(100), "技术部")
	insertDept(t, ctx, 102, ptrID(999), "孤儿部门")

	// The tree nests under pid "0" with string ids; orphans drop.
	tree := asSlice(t, okData(t, auth.GetJSON("/adminapi/system/dept/tree").AssertOK()))
	if len(tree) != 1 {
		t.Fatalf("dept tree roots = %d, want 1 (orphans drop)", len(tree))
	}
	root := asMap(t, tree[0])
	if root["id"] != "100" || root["pid"] != "0" || root["name"] != "总部" {
		t.Fatalf("dept tree root = %#v, want 100/0/总部", root)
	}
	kids := asSlice(t, root["children"])
	if len(kids) != 1 || asMap(t, kids[0])["name"] != "技术部" {
		t.Fatalf("dept tree children = %v, want 技术部", root["children"])
	}

	// Create with leaders; the id comes back as a string and the pivot lands.
	created := asMap(t, okData(t, auth.PostJSON("/adminapi/system/dept", map[string]any{
		"name": "市场部", "pid": 100, "leader_id_list": []int64{1},
	}).AssertOK()))
	newID, _ := created["id"].(string)
	if newID == "" {
		t.Fatalf("store data = %#v, want an id string", created)
	}
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_dept_leader WHERE dept_id = "+newID+" AND admin_id = 1"); n != 1 {
		t.Fatalf("leader rows = %d, want 1", n)
	}

	// Show stringifies the casts.
	detail := asMap(t, okData(t, auth.GetJSON("/adminapi/system/dept/"+newID).AssertOK()))
	if detail["id"] != newID || detail["pid"] != "100" {
		t.Fatalf("show = %v/%v, want %v/100", detail["id"], detail["pid"], newID)
	}

	// Update always resyncs the leader pivot — an empty list clears it.
	okData(t, auth.PutJSON("/adminapi/system/dept/"+newID, map[string]any{
		"name": "市场部2", "leader_id_list": []int64{},
	}).AssertOK())
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_dept_leader WHERE dept_id = "+newID); n != 0 {
		t.Fatalf("leader rows = %d, want 0 after the empty resync", n)
	}
	if name := mustString(t, ctx, "SELECT name FROM sys_dept WHERE id = "+newID); name != "市场部2" {
		t.Fatalf("dept name = %q, want 市场部2", name)
	}

	// Destroy reports the deleted id; a repeat is empty; show reads -1.
	deleted := asSlice(t, okData(t, auth.DeleteJSON("/adminapi/system/dept/"+newID).AssertOK()))
	if len(deleted) != 1 || deleted[0] != newID {
		t.Fatalf("dept delete data = %v, want [%s]", deleted, newID)
	}

	again := asSlice(t, okData(t, auth.DeleteJSON("/adminapi/system/dept", map[string]any{
		"ids": []string{newID},
	}).AssertOK()))
	if len(again) != 0 {
		t.Fatalf("repeat dept delete = %v, want []", again)
	}

	missing := body(t, auth.GetJSON("/adminapi/system/dept/"+newID).AssertOK())
	if missing["code"] != float64(-1) || missing["msg"] != "数据未找到" {
		t.Fatalf("deleted dept show = %v/%v, want -1/数据未找到", missing["code"], missing["msg"])
	}
}

// --- the post lifecycle ------------------------------------------------------

// TestSystemPostLifecycle walks the post surface: the list and show attach
// the belongsTo dept relation, the create mints a snowflake id, and the
// generic update/destroy loop rides unchanged.
func TestSystemPostLifecycle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	auth := loginSuper(t, client)

	insertDept(t, ctx, 100, nil, "总部")
	insertPost(t, ctx, 200, "dev", "开发", 100)

	// The list attaches the dept relation and stringifies the casts.
	list := asMap(t, okData(t, auth.GetJSON("/adminapi/system/post").AssertOK()))
	items := asSlice(t, list["items"])
	if len(items) != 1 {
		t.Fatalf("post list = %d items, want 1", len(items))
	}
	row := asMap(t, items[0])
	if row["id"] != "200" || row["dept_id"] != "100" {
		t.Fatalf("post row = %v/%v, want 200/100", row["id"], row["dept_id"])
	}
	dept, ok := row["dept"].(map[string]any)
	if !ok || dept["name"] != "总部" || dept["id"] != "100" {
		t.Fatalf("post dept = %#v, want 总部/100", row["dept"])
	}

	// Create mints a snowflake id with created_by stamped.
	created := asMap(t, okData(t, auth.PostJSON("/adminapi/system/post", map[string]any{
		"code": "ops", "name": "运维", "dept_id": 100,
	}).AssertOK()))
	newID, _ := created["id"].(string)
	if newID == "" {
		t.Fatalf("store data = %#v, want an id string", created)
	}
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_post WHERE id = "+newID+" AND created_by = 1"); n != 1 {
		t.Fatalf("created_by rows = %d, want 1", n)
	}

	// Show resolves the dept relation too.
	detail := asMap(t, okData(t, auth.GetJSON("/adminapi/system/post/"+newID).AssertOK()))
	if detail["id"] != newID || detail["dept_id"] != "100" {
		t.Fatalf("show = %v/%v, want %v/100", detail["id"], detail["dept_id"], newID)
	}
	if dept := asMap(t, detail["dept"])["name"]; dept != "总部" {
		t.Fatalf("show dept = %v, want 总部", detail["dept"])
	}

	// Update rides the generic loop.
	okData(t, auth.PutJSON("/adminapi/system/post/"+newID, map[string]any{
		"name": "运维2",
	}).AssertOK())
	if name := mustString(t, ctx, "SELECT name FROM sys_post WHERE id = "+newID); name != "运维2" {
		t.Fatalf("post name = %q, want 运维2", name)
	}

	// Destroy and batch delete report the deleted ids.
	deleted := asSlice(t, okData(t, auth.DeleteJSON("/adminapi/system/post/"+newID).AssertOK()))
	if len(deleted) != 1 || deleted[0] != newID {
		t.Fatalf("post delete data = %v, want [%s]", deleted, newID)
	}

	second := asMap(t, okData(t, auth.PostJSON("/adminapi/system/post", map[string]any{
		"code": "qa", "name": "测试",
	}).AssertOK()))
	secondID, _ := second["id"].(string)

	batch := asSlice(t, okData(t, auth.DeleteJSON("/adminapi/system/post", map[string]any{
		"ids": []string{secondID},
	}).AssertOK()))
	if len(batch) != 1 || batch[0] != secondID {
		t.Fatalf("batch post delete = %v, want [%s]", batch, secondID)
	}

	missing := body(t, auth.GetJSON("/adminapi/system/post/"+secondID).AssertOK())
	if missing["code"] != float64(-1) || missing["msg"] != "数据未找到" {
		t.Fatalf("deleted post show = %v/%v, want -1/数据未找到", missing["code"], missing["msg"])
	}
}

// --- the dict + dict-item lifecycle ------------------------------------------

// TestSystemDictLifecycle walks the dictionary surface: the create with the
// snowflake id and created_by stamp, the item pivot, the options/by-type
// reader with the PHP output keys, the enum registry entry, and the
// cascading soft delete the Dict model fires on destroy.
func TestSystemDictLifecycle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	auth := loginSuper(t, client)

	// Store mints a snowflake id and stamps created_by.
	created := asMap(t, okData(t, auth.PostJSON("/adminapi/system/dict", map[string]any{
		"group_code": "common", "name": "测试状态", "code": "test_status",
		"data_type": 1, "enabled": 1, "sort": 0,
	}).AssertOK()))
	newID, _ := created["id"].(string)
	if newID == "" {
		t.Fatalf("dict store data = %#v, want an id string", created)
	}
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_dict WHERE id = "+newID+" AND created_by = 1"); n != 1 {
		t.Fatalf("dict created_by rows = %d, want 1", n)
	}

	// Show carries the date appends the PHP model attaches to every
	// serialization.
	detail := asMap(t, okData(t, auth.GetJSON("/adminapi/system/dict/"+newID).AssertOK()))
	if detail["id"] != newID || detail["created_date"] == "" {
		t.Fatalf("dict show = %#v, want the id and the created_date append", detail)
	}

	// An item rides the dict id as a string, like the front end sends it.
	item := asMap(t, okData(t, auth.PostJSON("/adminapi/system/dict-item", map[string]any{
		"dict_id": newID, "label": "启用", "value": "1", "code": "on", "enabled": 1, "sort": 0,
	}).AssertOK()))
	itemID, _ := item["id"].(string)
	if itemID == "" {
		t.Fatalf("item store data = %#v, want an id string", item)
	}

	// options/by-type returns the enabled items with the PHP output keys:
	// the string dict_id cast, the null is_default append, and the raw
	// string value for a data_type=1 dict.
	opts := asSlice(t, okData(t, auth.GetJSON("/adminapi/system/dict/options/by-type?dict_type=test_status").AssertOK()))
	if len(opts) != 1 {
		t.Fatalf("options = %d items, want 1", len(opts))
	}
	opt := asMap(t, opts[0])
	if opt["dict_id"] != newID || opt["value"] != "1" || opt["label"] != "启用" {
		t.Fatalf("option = %#v, want dict_id %s with the string value 1", opt, newID)
	}
	if value, present := opt["is_default"]; present && value != nil {
		t.Fatalf("option is_default = %v, want null", value)
	}

	// enum/list mirrors PHP EnumService: it lists the generated enum classes
	// (custom sys_dict rows remain available through options/by-type fallback).
	enums := asMap(t, okData(t, auth.GetJSON("/adminapi/system/dict/enum/list").AssertOK()))
	var entry map[string]any
	for _, raw := range asSlice(t, enums["items"]) {
		if asMap(t, raw)["code"] == "common.EnabledStatus" {
			entry = asMap(t, raw)
		}
	}
	if entry == nil || entry["category"] != "common" || entry["category_label"] != "通用枚举" {
		t.Fatalf("enum entry = %#v, want common.EnabledStatus with the common category", entry)
	}

	// Destroying the dict cascades a soft delete onto its items (the PHP
	// Dict::deleting hook).
	deleted := asSlice(t, okData(t, auth.DeleteJSON("/adminapi/system/dict/"+newID).AssertOK()))
	if len(deleted) != 1 || deleted[0] != newID {
		t.Fatalf("dict delete data = %v, want [%s]", deleted, newID)
	}
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_dict_item WHERE dict_id = "+itemID+" AND deleted_at IS NULL"); n != 0 {
		t.Fatalf("live item rows = %d, want 0 after the cascade", n)
	}
}

// --- the config lifecycle ----------------------------------------------------

// TestSystemConfigLifecycle walks the key-value surface: the upsert store,
// the anonymous group/code readers, the dot-path value get/set, the paged
// items with the decoded value key, the item row lifecycle, and the is_sys
// guard rails.
func TestSystemConfigLifecycle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	auth := loginSuper(t, client)

	// Store upserts the code with the JSON content.
	okData(t, auth.PostJSON("/adminapi/system/config", map[string]any{
		"group_code": "testgroup", "code": "lifecycle_setting", "name": "生命周期配置",
		"content": map[string]any{"host": "127.0.0.1", "nested": map[string]any{"port": 3306}},
		"enabled": 1,
	}).AssertOK())

	// The group reader answers without a token (the PHP AllowAnonymous) and
	// the JSON content comes back decoded under the code key; the seed
	// transaction stays open for the whole test, so the anonymous caller
	// reuses this client (a second tests.New would deadlock on its own seed)
	// whose tokenless copy loginSuper left behind.
	anon := client
	group := asMap(t, okData(t, anon.GetJSON("/adminapi/system/config/group/testgroup").AssertOK()))
	setting := asMap(t, group["lifecycle_setting"])
	if setting["host"] != "127.0.0.1" {
		t.Fatalf("group setting = %#v, want host 127.0.0.1", setting)
	}
	if port := asMap(t, setting["nested"])["port"]; port != float64(3306) {
		t.Fatalf("group nested port = %v, want 3306", port)
	}

	// The code reader rides the same anonymous surface.
	codeRow := asMap(t, okData(t, anon.GetJSON("/adminapi/system/config/code/lifecycle_setting?group_code=testgroup").AssertOK()))
	if codeRow["host"] != "127.0.0.1" {
		t.Fatalf("code row host = %v, want 127.0.0.1", codeRow["host"])
	}

	// PUT {code} rewrites the row; the Eloquent-save semantics stamp
	// updated_by.
	okData(t, auth.PutJSON("/adminapi/system/config/lifecycle_setting", map[string]any{
		"name": "生命周期配置2", "group_code": "testgroup", "enabled": 1,
		"content": map[string]any{"host": "0.0.0.0", "nested": map[string]any{"port": 3307}},
	}).AssertOK())
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_config WHERE code = 'lifecycle_setting' AND updated_by = 1"); n != 1 {
		t.Fatalf("updated_by rows = %d, want 1", n)
	}

	// getValue walks the dot path and setValue writes it back.
	value := okData(t, auth.GetJSON("/adminapi/system/config/lifecycle_setting/value?group_code=testgroup&key=nested.port").AssertOK())
	if value != float64(3307) {
		t.Fatalf("nested port = %v, want 3307", value)
	}

	okData(t, auth.PutJSON("/adminapi/system/config/lifecycle_setting/value", map[string]any{
		"group_code": "testgroup", "key": "nested.port", "value": 3308,
	}).AssertOK())
	if content := mustString(t, ctx, "SELECT content FROM sys_config WHERE code = 'lifecycle_setting'"); !strings.Contains(content, "3308") {
		t.Fatalf("content = %q, want the 3308 dot-path write", content)
	}

	// A missing dot path answers data:null (the PHP fallback_to_all chain).
	if value := okData(t, auth.GetJSON("/adminapi/system/config/lifecycle_setting/value?group_code=testgroup&key=nested.missing").AssertOK()); value != nil {
		t.Fatalf("missing path value = %v, want null", value)
	}

	// items lists the non-system rows with the decoded value key; the
	// groupCode argument only gets the emptiness check, like the PHP
	// ConfigService::getItems.
	items := asMap(t, okData(t, auth.GetJSON("/adminapi/system/config/items?groupCode=testgroup").AssertOK()))
	var listed map[string]any
	for _, raw := range asSlice(t, items["items"]) {
		if asMap(t, raw)["code"] == "lifecycle_setting" {
			listed = asMap(t, raw)
		}
	}
	if listed == nil || asMap(t, listed["value"])["host"] != "0.0.0.0" {
		t.Fatalf("items row = %#v, want the decoded value key", listed)
	}

	// createItem inserts with is_sys=0 and rejects a duplicate code.
	okData(t, auth.PostJSON("/adminapi/system/config/item", map[string]any{
		"group_code": "testgroup", "code": "item_setting", "name": "条目配置",
		"value": "plain", "type": "string",
	}).AssertOK())
	failEnvelope(t, auth.PostJSON("/adminapi/system/config/item", map[string]any{
		"group_code": "testgroup", "code": "item_setting", "name": "条目配置",
		"value": "plain",
	}).AssertOK(), "配置代码已存在")
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_config WHERE code = 'item_setting' AND is_sys = 0 AND content = 'plain'"); n != 1 {
		t.Fatalf("item rows = %d, want 1 with the raw content", n)
	}

	itemID := strconv.FormatInt(int64(mustInt(t, ctx, "SELECT id FROM sys_config WHERE code = 'item_setting'")), 10)

	// The item row write rides the {kind}/{id} dispatch.
	okData(t, auth.PutJSON("/adminapi/system/config/item/"+itemID, map[string]any{
		"name": "条目配置2",
	}).AssertOK())
	if name := mustString(t, ctx, "SELECT name FROM sys_config WHERE id = "+itemID); name != "条目配置2" {
		t.Fatalf("item name = %q, want 条目配置2", name)
	}

	// Toggle flips the enabled flag.
	okData(t, auth.PutJSON("/adminapi/system/config/item/"+itemID+"/toggle", map[string]any{
		"enabled": false,
	}).AssertOK())
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_config WHERE id = "+itemID+" AND enabled = 0"); n != 1 {
		t.Fatalf("toggled rows = %d, want enabled 0", n)
	}

	// The is_sys guard rails: seed a system row and try both writes.
	if err := db.Table("sys_config").Insert(ctx, db.Values{
		"id": int64(900001), "group_code": "testgroup", "code": "sys_locked",
		"name": "系统配置", "content": "{}", "is_sys": int64(1), "enabled": int64(1),
		"created_at": systemNow(), "updated_at": systemNow(),
	}); err != nil {
		t.Fatalf("seeding the system config: %v", err)
	}

	failEnvelope(t, auth.PutJSON("/adminapi/system/config/item/900001", map[string]any{
		"name": "x",
	}).AssertOK(), "系统配置不允许修改")
	failEnvelope(t, auth.DeleteJSON("/adminapi/system/config/sys_locked?group_code=testgroup").AssertOK(), "系统配置不允许删除")

	// Delete answers the guarded soft delete of the regular row.
	okData(t, auth.DeleteJSON("/adminapi/system/config/item_setting?group_code=testgroup").AssertOK())
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_config WHERE code = 'item_setting' AND deleted_at IS NULL"); n != 0 {
		t.Fatalf("live rows = %d, want 0 after the delete", n)
	}
}

// --- the attachment (files) lifecycle ----------------------------------------

// testPNG carries the PNG magic number plus an IHDR stub: enough for the
// sniffers to accept it as image/png without a real decoder.
var testPNG = []byte{
	0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 'I', 'H', 'D', 'R',
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00,
}

// TestSystemFilesLifecycle walks upload → dedupe → list → show → download →
// the password-guarded delete with physical storage cleanup, plus the
// anonymous access-urls reader, the base64 preview, and the wangeditor
// envelope.
func TestSystemFilesLifecycle(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	auth := loginSuper(t, client)

	// uploads land under the test package's storage tree; clean it up after.
	storage := filepath.Join("storage", "app", "public")
	t.Cleanup(func() { _ = os.RemoveAll("storage") })

	sum := fmt.Sprintf("%x", md5.Sum(testPNG))
	wantName := sum + ".png"
	yearMonth := time.Now().Format("200601")

	// The multipart upload lands the file and records the row.
	uploaded := asMap(t, okData(t, auth.Upload("/adminapi/system/files/upload-image",
		url.Values{"sub_dir": {"image/" + yearMonth}},
		webtest.File{Field: "file", Name: "demo.png", Content: testPNG},
	).AssertOK()))

	id, err := strconv.ParseInt(uploaded["id"].(string), 10, 64)
	if err != nil || id == 0 {
		t.Fatalf("upload id = %v, want a snowflake string", uploaded["id"])
	}
	if uploaded["hash"] != sum {
		t.Fatalf("hash = %v, want %s", uploaded["hash"], sum)
	}
	if uploaded["filename"] != wantName {
		t.Fatalf("filename = %v, want %s", uploaded["filename"], wantName)
	}
	if uploaded["base_path"] != "/upload/image/"+yearMonth+"/"+wantName {
		t.Fatalf("base_path = %v, want /upload/image/%s/%s", uploaded["base_path"], yearMonth, wantName)
	}
	if uploaded["platform"] != "local" || uploaded["space"] != "default" || uploaded["source"] != "default" {
		t.Fatalf("storage scope = %v/%v/%v, want local/default/default",
			uploaded["platform"], uploaded["space"], uploaded["source"])
	}
	if uploaded["content_type"] != "image/png" {
		t.Fatalf("content_type = %v, want image/png", uploaded["content_type"])
	}
	if urlText, ok := uploaded["url"].(string); !ok ||
		!strings.HasPrefix(urlText, "http://127.0.0.1:8500/upload/image/"+yearMonth+"/") {
		t.Fatalf("url = %v, want the seeded local domain prefix", uploaded["url"])
	}
	if _, ok := uploaded["created_date"]; !ok {
		t.Fatalf("created_date is missing from the payload: %v", uploaded)
	}

	stored := filepath.Join(storage, "upload", "image", yearMonth, wantName)
	if _, err := os.Stat(stored); err != nil {
		t.Fatalf("the stored file is missing: %v", err)
	}

	// The same bytes dedupe onto the existing row (id stays stable).
	replay := asMap(t, okData(t, auth.Upload("/adminapi/system/files/upload-image",
		url.Values{},
		webtest.File{Field: "file", Name: "copy.png", Content: testPNG},
	).AssertOK()))
	if replay["id"] != uploaded["id"] {
		t.Fatalf("dedupe id = %v, want %v", replay["id"], uploaded["id"])
	}

	// List and show ride the generic CRUD.
	list := asMap(t, okData(t, auth.GetJSON("/adminapi/system/files?limit=10").AssertOK()))
	if total, ok := list["total"].(float64); !ok || total < 1 {
		t.Fatalf("total = %v, want >= 1", list["total"])
	}

	shown := asMap(t, okData(t, auth.GetJSON("/adminapi/system/files/"+uploaded["id"].(string)).AssertOK()))
	if shown["hash"] != sum {
		t.Fatalf("show hash = %v, want %s", shown["hash"], sum)
	}

	// The base64 preview mirrors the inline data URI shape (no row lands).
	preview := asMap(t, okData(t, auth.Upload("/adminapi/system/files/upload-image-base64", nil,
		webtest.File{Field: "file", Name: "demo.png", Content: testPNG},
	).AssertOK()))
	if preview["base64"] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(testPNG) ||
		preview["mime"] != "image/png" {
		t.Fatalf("preview = %v, want the data URI", preview)
	}

	// The wangeditor adapter answers with its own errno envelope and the
	// url field pointing at base_path; the identical bytes hit the dedupe
	// scope (hash+platform+space+source), so the first record's base_path
	// rides back even though this upload asked for editor/.
	editorBody := body(t, auth.Upload("/adminapi/system/files/common/wangeditor",
		url.Values{"sub_dir": {"editor/" + yearMonth}},
		webtest.File{Field: "file", Name: "demo.png", Content: testPNG},
	).AssertOK())
	if editorBody["errno"] != float64(0) {
		t.Fatalf("editor errno = %v, want 0", editorBody["errno"])
	}
	editorData := asMap(t, editorBody["data"])
	if editorData["url"] != "/upload/image/"+yearMonth+"/"+wantName {
		t.Fatalf("editor url = %v, want the deduped base_path /upload/image/%s/%s", editorData["url"], yearMonth, wantName)
	}

	// download-by-id and download-by-hash stream the stored file back.
	download := auth.Get("/adminapi/system/files/download-by-id/" + uploaded["id"].(string)).AssertOK()
	if disposition := download.Header.Get("Content-Disposition"); !strings.Contains(disposition, wantName) {
		t.Fatalf("download disposition = %q, want %s", disposition, wantName)
	}
	byHash := auth.Get("/adminapi/system/files/download-by-hash/" + sum).AssertOK()
	if disposition := byHash.Header.Get("Content-Disposition"); !strings.Contains(disposition, wantName) {
		t.Fatalf("hash download disposition = %q, want %s", disposition, wantName)
	}

	// access-urls answers without a token (local mode resolves nothing).
	anonData := okData(t, client.PostJSON("/adminapi/system/files/access-urls", map[string]any{
		"keys": []string{"/upload/image/" + yearMonth + "/" + wantName},
	}).AssertOK())
	if items := asSlice(t, anonData); len(items) != 0 {
		t.Fatalf("access urls = %v, want [] in local mode", items)
	}
	failEnvelope(t, client.PostJSON("/adminapi/system/files/access-urls", map[string]any{
		"keys": 7,
	}).AssertOK(), "参数 keys 必须是数组")

	// The delete guards: missing and wrong passwords fail before anything is
	// removed.
	failEnvelope(t, auth.DeleteJSON("/adminapi/system/files/"+uploaded["id"].(string), map[string]any{}).AssertOK(), "请输入管理员密码")
	failEnvelope(t, auth.DeleteJSON("/adminapi/system/files/"+uploaded["id"].(string), map[string]any{
		"password": "wrong",
	}).AssertOK(), "管理员密码错误")
	if n := mustInt(t, ctx, "SELECT COUNT(*) FROM sys_upload WHERE id = "+uploaded["id"].(string)); n != 1 {
		t.Fatalf("rows = %d, want 1 before the guarded delete", n)
	}

	// The correct password removes the row and the physical file.
	deleted := asSlice(t, okData(t, auth.DeleteJSON("/adminapi/system/files/"+uploaded["id"].(string), map[string]any{
		"password": "123456",
	}).AssertOK()))
	if len(deleted) != 1 || deleted[0] != uploaded["id"] {
		t.Fatalf("deleted = %v, want [%v]", deleted, uploaded["id"])
	}

	client.AssertDatabaseMissing("sys_upload", db.Values{"id": id})
	if _, err := os.Stat(stored); !os.IsNotExist(err) {
		t.Fatalf("the stored file survived the delete: %v", err)
	}
}

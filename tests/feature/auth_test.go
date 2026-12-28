package feature_test

import (
	"context"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
	"golang.org/x/crypto/bcrypt"
	"madong/apps/admin/services"
	"madong/apps/shared/models"
	"madong/tests"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The /auth/* + /system/auth/* feature suite: the login pipeline, the
// profile center, the menu formats, and the role management endpoints,
// each asserted against the JSON contract the front-end reads.

// --- envelope helpers -------------------------------------------------------

func body(t *testing.T, res *webtest.Response) map[string]any {
	t.Helper()

	out := res.JSON[map[string]any]()
	if out == nil {
		t.Fatal("the envelope is not an object")
	}

	return out
}

// okData asserts code=0 and returns the data field.
func okData(t *testing.T, res *webtest.Response) any {
	t.Helper()

	out := body(t, res)
	if out["code"] != float64(0) {
		t.Fatalf("code = %v, want 0 (msg = %v)", out["code"], out["msg"])
	}

	return out["data"]
}

// failEnvelope asserts code=-1 (and the message when wantMsg is set).
func failEnvelope(t *testing.T, res *webtest.Response, wantMsg string) {
	t.Helper()

	out := body(t, res)
	if out["code"] != float64(-1) {
		t.Fatalf("code = %v, want -1 (msg = %v)", out["code"], out["msg"])
	}

	if wantMsg != "" && out["msg"] != wantMsg {
		t.Fatalf("msg = %v, want %q", out["msg"], wantMsg)
	}
}

func asMap(t *testing.T, data any) map[string]any {
	t.Helper()

	m, ok := data.(map[string]any)
	if !ok {
		t.Fatalf("data is %#v, want an object", data)
	}

	return m
}

func asSlice(t *testing.T, data any) []any {
	t.Helper()

	items, ok := data.([]any)
	if !ok {
		t.Fatalf("data is %#v, want an array", data)
	}

	return items
}

// --- fixture helpers --------------------------------------------------------

// insertAdmin seeds a non-super admin row with the standard test password.
func insertAdmin(t *testing.T, ctx context.Context, id int64, name string, extra db.Values) {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hashing the password: %v", err)
	}

	values := db.Values{
		"id":         id,
		"user_name":  name,
		"password":   string(hash),
		"is_super":   int64(0),
		"enabled":    int64(1),
		"created_at": time.Now().Unix(),
		"updated_at": time.Now().Unix(),
	}
	for key, value := range extra {
		values[key] = value
	}

	if err := db.Table("sys_admin").Insert(ctx, values); err != nil {
		t.Fatalf("seeding admin %s: %v", name, err)
	}
}

// loginAs posts the credentials and returns the token pair fields.
func loginAs(t *testing.T, client *laraveltest.Client, name, password string) map[string]any {
	t.Helper()

	res := client.PostJSON("/adminapi/auth/login", map[string]any{
		"user_name": name,
		"password":  password,
	}).AssertOK()

	pair := asMap(t, okData(t, res))
	for _, key := range []string{"access_token", "refresh_token", "client_id"} {
		if value, _ := pair[key].(string); value == "" {
			t.Fatalf("login data is missing %s: %v", key, pair)
		}
	}

	if pair["expires_in"] != float64(7200) {
		t.Fatalf("expires_in = %v, want 7200", pair["expires_in"])
	}

	if pair["expires_time"] == float64(0) {
		t.Fatalf("expires_time = %v, want a future timestamp", pair["expires_time"])
	}

	return pair
}

// --- the login chain --------------------------------------------------------

// TestAuthLoginChain walks the whole front-end path: key exchange, login,
// user-info, the three menu formats, perm-code, refresh, and logout.
func TestAuthLoginChain(t *testing.T) {
	client := tests.New(t)

	// The captcha switch answers with the RSA key exchange material.
	flag := asMap(t, okData(t, client.GetJSON("/adminapi/auth/get-captcha-open-flag").AssertOK()))
	if flag["flag"] != false {
		t.Fatalf("flag = %v, want false (the captcha switch is off in tests)", flag["flag"])
	}

	if keyID, _ := flag["key_id"].(string); len(keyID) != 32 {
		t.Fatalf("key_id = %q, want a 32-character md5 hex", keyID)
	}

	if publicKey, _ := flag["public_key"].(string); !strings.Contains(publicKey, "BEGIN PUBLIC KEY") {
		t.Fatalf("public_key = %q, want a PEM block", publicKey)
	}

	// Login issues the full token pair.
	pair := loginAs(t, client, "admin", "123456")
	auth := client.WithToken(pair["access_token"].(string))

	// user-info: the cached payload plus the platform-super flag.
	info := asMap(t, okData(t, auth.GetJSON("/adminapi/system/auth/user-info").AssertOK()))
	if info["user_name"] != "admin" || info["is_super"] != float64(1) {
		t.Fatalf("user-info identity fields: user_name=%v is_super=%v", info["user_name"], info["is_super"])
	}

	if info["is_platform_super"] != false {
		t.Fatalf("is_platform_super = %v, want false", info["is_platform_super"])
	}

	if _, ok := info["roles"].([]any); !ok {
		t.Fatalf("roles = %#v, want an array", info["roles"])
	}

	if info["dept_id"] != "" {
		t.Fatalf("dept_id = %v, want the empty string (no dept seeded)", info["dept_id"])
	}

	if info["backend_setting"] != nil {
		t.Fatalf("backend_setting = %v, want null", info["backend_setting"])
	}

	// user-menus: vben is the default format with the BasicLayout sentinel.
	vben := asSlice(t, okData(t, auth.GetJSON("/adminapi/system/auth/user-menus").AssertOK()))
	if len(vben) == 0 {
		t.Fatal("the vben menu tree is empty")
	}

	top := asMap(t, vben[0])
	if id, _ := top["id"].(string); id == "" {
		t.Fatalf("vben top id = %#v, want a string", top["id"])
	}

	if meta, ok := top["meta"].(map[string]any); !ok {
		t.Fatalf("vben top meta = %#v, want an object", top["meta"])
	} else if title, _ := meta["title"].(string); title == "" {
		t.Fatalf("vben meta.title = %#v, want the menu title", meta["title"])
	}

	hasLayout := false
	for _, item := range vben {
		if node, _ := item.(map[string]any); node != nil && node["component"] == "BasicLayout" {
			hasLayout = true
		}
	}
	if !hasLayout {
		t.Fatal("no BasicLayout top-level directory in the vben tree")
	}

	// art format: the /layout sentinel plus the isHide meta switch.
	art := asSlice(t, okData(t, auth.GetJSON("/adminapi/system/auth/user-menus?format=art").AssertOK()))
	if len(art) == 0 {
		t.Fatal("the art menu tree is empty")
	}

	artMeta := asMap(t, asMap(t, art[0])["meta"])
	if _, ok := artMeta["isHide"]; !ok {
		t.Fatalf("art meta missing isHide: %v", artMeta)
	}

	hasArtLayout := false
	for _, item := range art {
		if node, _ := item.(map[string]any); node != nil && node["component"] == "/layout" {
			hasArtLayout = true
		}
	}
	if !hasArtLayout {
		t.Fatal("no /layout top-level directory in the art tree")
	}

	// tree format: raw rows nested with materialized children.
	tree := asSlice(t, okData(t, auth.GetJSON("/adminapi/system/auth/user-menus?format=tree").AssertOK()))
	if len(tree) == 0 {
		t.Fatal("the tree menu is empty")
	}

	treeTop := asMap(t, tree[0])
	if title, _ := treeTop["title"].(string); title == "" {
		t.Fatalf("tree top title = %#v", treeTop["title"])
	}

	if _, ok := treeTop["children"].([]any); !ok {
		t.Fatal("tree nodes must carry a children array")
	}

	// unknown formats read back as an empty list (the PHP listener default).
	bogus := asSlice(t, okData(t, auth.GetJSON("/adminapi/system/auth/user-menus?format=bogus").AssertOK()))
	if len(bogus) != 0 {
		t.Fatalf("bogus format returned %d items, want 0", len(bogus))
	}

	// user-permissions defaults to the tree format.
	perms := asSlice(t, okData(t, auth.GetJSON("/adminapi/system/auth/user-permissions").AssertOK()))
	if len(perms) == 0 {
		t.Fatal("the permission tree is empty")
	}

	// the super admin's permission codes are the wildcard.
	codes := asSlice(t, okData(t, auth.GetJSON("/adminapi/system/auth/perm-code").AssertOK()))
	if len(codes) != 1 || codes[0] != "*" {
		t.Fatalf("perm-code = %v, want [\"*\"]", codes)
	}

	// refresh-token answers without a Bearer header (the front-end posts the
	// refresh token in the body alone), rotates the pair, and blacklists the
	// old access token.
	fresh := asMap(t, okData(t, client.PostJSON("/adminapi/system/auth/refresh-token", map[string]any{
		"refresh_token": pair["refresh_token"],
	}).AssertOK()))

	newAccess, _ := fresh["access_token"].(string)
	if newAccess == "" {
		t.Fatalf("the refreshed pair is missing access_token: %v", fresh)
	}

	if fresh["expires_at"] == float64(0) {
		t.Fatalf("expires_at = %v, want a timestamp", fresh["expires_at"])
	}

	client.WithToken(pair["access_token"].(string)).
		GetJSON("/adminapi/system/auth/user-info").AssertUnauthorized().AssertJSONPath("code", 401)
	client.WithToken(newAccess).
		GetJSON("/adminapi/system/auth/user-info").AssertOK().AssertJSONPath("code", 0)

	// logout blacklists the whole pair.
	client.WithToken(newAccess).
		PostJSON("/adminapi/auth/logout", map[string]any{}).AssertOK().AssertJSONPath("code", 0)
	client.WithToken(newAccess).
		GetJSON("/adminapi/system/auth/user-info").AssertUnauthorized().AssertJSONPath("code", 401)
}

// TestAuthLoginFailures covers the bad-credential paths and their login log
// rows, plus the account status gates.
func TestAuthLoginFailures(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	failEnvelope(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"user_name": "admin",
		"password":  "wrong",
	}).AssertOK(), "账号或密码错误，请重新输入!")

	failed, err := db.SelectOne[int](ctx,
		"SELECT COUNT(*) FROM sys_login_log WHERE user_id = 1 AND status = -1 AND message = '登录失败'")
	if err != nil {
		t.Fatalf("counting the failed login rows: %v", err)
	}
	if failed != 1 {
		t.Fatalf("failed login log rows = %d, want 1", failed)
	}

	succeeded, err := db.SelectOne[int](ctx, "SELECT COUNT(*) FROM sys_login_log WHERE status = 0")
	if err != nil {
		t.Fatalf("counting the success rows: %v", err)
	}
	if succeeded != 0 {
		t.Fatalf("success login log rows = %d, want 0", succeeded)
	}

	// A disabled account is rejected before the password check.
	insertAdmin(t, ctx, 50, "disabled", db.Values{"enabled": int64(0)})
	failEnvelope(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"user_name": "disabled",
		"password":  "123456",
	}).AssertOK(), "您已被禁止登录!")

	// A locked account fails with its own message.
	insertAdmin(t, ctx, 51, "locked", db.Values{"is_locked": int64(1)})
	failEnvelope(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"user_name": "locked",
		"password":  "123456",
	}).AssertOK(), "您的账号已被锁定，禁止登录!")

	// Unknown accounts answer with the bad-credentials message too.
	failEnvelope(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"user_name": "ghost",
		"password":  "123456",
	}).AssertOK(), "账号或密码错误，请重新输入!")
}

// TestAuthSmsLoginFlow walks the sms grant type plus the captcha endpoint.
func TestAuthSmsLoginFlow(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	failEnvelope(t, client.PostJSON("/adminapi/auth/send-sms", map[string]any{}).AssertOK(), "手机号不能为空")

	// A wrong code fails even though one was sent.
	sent := asMap(t, okData(t, client.PostJSON("/adminapi/auth/send-sms", map[string]any{
		"mobile_phone": "13900000000",
	}).AssertOK().AssertJSONPath("msg", "验证码发送成功")))
	if sent["uid"] != "13900000000" {
		t.Fatalf("uid = %v, want the phone number", sent["uid"])
	}

	failEnvelope(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"grant_type":   "sms",
		"mobile_phone": "13900000000",
		"code":         "000000",
	}).AssertOK(), "手机验证码错误！")

	// An unbound phone answers with the fixed message.
	unbound := asMap(t, okData(t, client.PostJSON("/adminapi/auth/send-sms", map[string]any{
		"mobile_phone": "13899999999",
	}).AssertOK()))
	failEnvelope(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"grant_type":   "sms",
		"mobile_phone": "13899999999",
		"code":         unbound["code"],
	}).AssertOK(), "当前手机未绑定用户！")

	// The bound phone logs in without a password.
	insertAdmin(t, ctx, 60, "phoneuser", db.Values{"mobile_phone": "13800000001"})
	bound := asMap(t, okData(t, client.PostJSON("/adminapi/auth/send-sms", map[string]any{
		"mobile_phone": "13800000001",
	}).AssertOK()))
	pair := asMap(t, okData(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"grant_type":   "sms",
		"mobile_phone": "13800000001",
		"code":         bound["code"],
	}).AssertOK()))
	if pair["access_token"] == "" {
		t.Fatal("the sms login issued no token")
	}

	// The image captcha endpoint hands out uuid + base64.
	captcha := asMap(t, okData(t, client.GetJSON("/adminapi/auth/captcha").AssertOK()))
	if captcha["uuid"] == "" {
		t.Fatalf("captcha uuid = %#v", captcha["uuid"])
	}

	if b64, _ := captcha["base64"].(string); !strings.HasPrefix(b64, "data:image/png;base64,") {
		t.Fatalf("captcha base64 = %q", b64)
	}
}

// TestAuthThirdPartyLogin checks the three-credential gate against the
// (unset) environment defaults.
func TestAuthThirdPartyLogin(t *testing.T) {
	client := tests.New(t)

	failEnvelope(t, client.PostJSON("/adminapi/auth/third-party/login?acct_id=bad", map[string]any{}).AssertOK(),
		"第三方应用不存在或已删除")

	// Empty credentials match the unset config like PHP's null === null, then
	// fail at the account lookup.
	failEnvelope(t, client.PostJSON("/adminapi/auth/third-party/login?acct_id=&app_id=&app_secret=", map[string]any{}).AssertOK(),
		"账号或密码错误，请重新输入!")

	res := client.PostJSON("/adminapi/auth/third-party/login?user_name=admin", map[string]any{}).AssertOK()
	out := body(t, res)
	if out["msg"] != "登录成功" {
		t.Fatalf("msg = %v, want 登录成功", out["msg"])
	}

	if pair := asMap(t, out["data"]); pair["access_token"] == "" {
		t.Fatalf("third-party login issued no token: %v", pair)
	}
}

// TestAuthSiteInfoAndMode pins the site endpoints (no site_setting row is
// seeded, so the info reads back as an empty list).
func TestAuthSiteInfoAndMode(t *testing.T) {
	client := tests.New(t)

	siteInfo := asSlice(t, okData(t, client.GetJSON("/adminapi/auth/site-info").AssertOK()))
	if len(siteInfo) != 0 {
		t.Fatalf("site-info = %v, want []", siteInfo)
	}

	mode := asMap(t, okData(t, client.GetJSON("/adminapi/site/mode").AssertOK()))
	if mode["mode"] != "standalone" {
		t.Fatalf("mode = %v, want standalone", mode["mode"])
	}
}

// --- the profile center -----------------------------------------------------

// TestAuthProfileEndpoints covers show/update/sessions/kickout/preferences
// and the password rotation.
func TestAuthProfileEndpoints(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	pair := loginAs(t, client, "admin", "123456")
	auth := client.WithToken(pair["access_token"].(string))

	// GET /auth/profile
	profile := asMap(t, okData(t, auth.GetJSON("/adminapi/auth/profile").AssertOK()))
	if profile["user_name"] != "admin" || profile["real_name"] != "超级管理员" {
		t.Fatalf("profile identity fields: user_name=%v real_name=%v", profile["user_name"], profile["real_name"])
	}
	if profile["is_platform_super"] != false {
		t.Fatalf("is_platform_super = %v, want false", profile["is_platform_super"])
	}

	// PUT /auth/profile
	if out := body(t, auth.PutJSON("/adminapi/auth/profile", map[string]any{
		"real_name": "管理员甲",
		"email":     "ops@madong.local",
	}).AssertOK()); out["msg"] != "个人信息更新成功" {
		t.Fatalf("msg = %v, want 个人信息更新成功", out["msg"])
	}

	profile = asMap(t, okData(t, auth.GetJSON("/adminapi/auth/profile").AssertOK()))
	if profile["real_name"] != "管理员甲" {
		t.Fatalf("real_name = %v, want 管理员甲 (the profile cache must be cleared)", profile["real_name"])
	}

	// GET /auth/profile/sessions: one live session for the fresh login.
	sessions := asMap(t, okData(t, auth.GetJSON("/adminapi/auth/profile/sessions").AssertOK()))
	if sessions["total"] != float64(1) {
		t.Fatalf("sessions total = %v, want 1", sessions["total"])
	}

	items := asSlice(t, sessions["items"])
	first := asMap(t, items[0])
	if first["status"] != float64(1) || first["client_type"] != "admin" {
		t.Fatalf("session row: status=%v client_type=%v", first["status"], first["client_type"])
	}
	if first["real_name"] != "超级管理员" {
		t.Fatalf("session real_name = %v, want the token payload value", first["real_name"])
	}
	if jti, _ := first["jti"].(string); jti == "" {
		t.Fatalf("session jti = %#v", first["jti"])
	}

	// A second session shows up; kicking it drops the token.
	pair2 := loginAs(t, client, "admin", "123456")
	sessions = asMap(t, okData(t, auth.GetJSON("/adminapi/auth/profile/sessions").AssertOK()))
	if sessions["total"] != float64(2) {
		t.Fatalf("sessions total = %v, want 2", sessions["total"])
	}

	claims, err := services.From(ctx).JWT.Verify(ctx, pair2["access_token"].(string))
	if err != nil {
		t.Fatalf("verifying the second token: %v", err)
	}

	auth.Delete("/adminapi/auth/profile/sessions/"+claims.JTI).AssertOK().AssertJSONPath("code", 0)
	client.WithToken(pair2["access_token"].(string)).
		GetJSON("/adminapi/system/auth/user-info").AssertUnauthorized()

	failEnvelope(t, auth.Delete("/adminapi/auth/profile/sessions/"+claims.JTI).AssertOK(), "会话不存在或已失效")

	// PUT /auth/profile/{id}/update-preferences: the body becomes
	// backend_setting wholesale, like AdminService::updateUserPreferences.
	auth.PutJSON("/adminapi/auth/profile/1/update-preferences", map[string]any{
		"preferences": map[string]any{"theme": "dark", "sidebar": true},
	}).AssertOK().AssertJSONPath("code", 0)

	profile = asMap(t, okData(t, auth.GetJSON("/adminapi/auth/profile").AssertOK()))
	setting := asMap(t, profile["backend_setting"])
	prefs := asMap(t, setting["preferences"])
	if prefs["theme"] != "dark" || prefs["sidebar"] != true {
		t.Fatalf("backend_setting.preferences = %v", setting)
	}

	// PUT /auth/profile/password: the three failure paths, then success.
	failEnvelope(t, auth.PutJSON("/adminapi/auth/profile/password", map[string]any{
		"old_password": "", "new_password": "x", "confirm_password": "x",
	}).AssertOK(), "请输入当前密码")

	failEnvelope(t, auth.PutJSON("/adminapi/auth/profile/password", map[string]any{
		"old_password": "123456", "new_password": "abc123", "confirm_password": "nope",
	}).AssertOK(), "两次输入的密码不一致")

	failEnvelope(t, auth.PutJSON("/adminapi/auth/profile/password", map[string]any{
		"old_password": "bad", "new_password": "abc123", "confirm_password": "abc123",
	}).AssertOK(), "旧密码错误，请重新输入!")

	auth.PutJSON("/adminapi/auth/profile/password", map[string]any{
		"old_password": "123456", "new_password": "abc123", "confirm_password": "abc123",
	}).AssertOK().AssertJSONPath("msg", "密码修改成功")

	// The old password is dead, the new one logs in.
	failEnvelope(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"user_name": "admin", "password": "123456",
	}).AssertOK(), "账号或密码错误，请重新输入!")

	okData(t, client.PostJSON("/adminapi/auth/login", map[string]any{
		"user_name": "admin", "password": "abc123",
	}).AssertOK())
}

// --- role management --------------------------------------------------------

// TestAuthRoleManagement walks save-role-menu / role-menu-ids /
// role-scope-ids / save-user-role / remove-user-role and the two role user
// listings, including the exact-match filter semantics of filter_format
// simple (operator prefixes are dropped, so LIKE_ compares for equality).
func TestAuthRoleManagement(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	insertAdmin(t, ctx, 100, "operator", nil)
	insertAdmin(t, ctx, 101, "bystander", nil)

	if err := db.Table("sys_role").Insert(ctx, db.Values{
		"id": int64(200), "name": "测试角色", "code": "tester", "enabled": int64(1),
	}); err != nil {
		t.Fatalf("seeding the role: %v", err)
	}

	menus, err := db.Table("sys_menu").WhereEq("type", 1).OrderBy("sort").Get[models.Menu](ctx)
	if err != nil || len(menus) < 2 {
		t.Fatalf("loading the menu rows: %v (len = %d)", err, len(menus))
	}

	m1, m2 := menus[0].ID, menus[1].ID

	// Every /system/auth endpoint requires the token; the super admin passes
	// the permission middleware on the wildcard code.
	super := client.WithToken(loginAs(t, client, "admin", "123456")["access_token"].(string))

	// save-role-menu {role_id, menu_id} + role-menu-ids round-trip. The
	// snowflake menu IDs read back as strings (>15 digits).
	super.PostJSON("/adminapi/system/auth/save-role-menu", map[string]any{
		"role_id": 200,
		"menu_id": []int64{m1, m2},
	}).AssertOK().AssertJSONPath("msg", "success")

	ids := asSlice(t, okData(t, super.GetJSON("/adminapi/system/auth/role-menu-ids?role_id=200").AssertOK()))
	if len(ids) != 2 {
		t.Fatalf("role-menu-ids = %v, want 2 items", ids)
	}

	want := map[string]bool{
		strconv.FormatInt(m1, 10): true,
		strconv.FormatInt(m2, 10): true,
	}
	for _, id := range ids {
		text, _ := id.(string)
		if !want[text] {
			t.Fatalf("role-menu-ids contains %q, want only %v/%v", text, m1, m2)
		}
	}

	// A missing or unknown role reads back as an empty list.
	if ids := asSlice(t, okData(t, super.GetJSON("/adminapi/system/auth/role-menu-ids").AssertOK())); len(ids) != 0 {
		t.Fatalf("role-menu-ids without role_id = %v, want []", ids)
	}
	if ids := asSlice(t, okData(t, super.GetJSON("/adminapi/system/auth/role-menu-ids?role_id=999999").AssertOK())); len(ids) != 0 {
		t.Fatalf("role-menu-ids for an unknown role = %v, want []", ids)
	}

	// scope depts read back as plain numbers.
	if err := db.Table("sys_role_scope_dept").Insert(ctx, db.Values{
		"role_id": int64(200), "dept_id": int64(5),
	}); err != nil {
		t.Fatalf("seeding the scope row: %v", err)
	}

	scope := asSlice(t, okData(t, super.GetJSON("/adminapi/system/auth/role-scope-ids?role_id=200").AssertOK()))
	if len(scope) != 1 || scope[0] != float64(5) {
		t.Fatalf("role-scope-ids = %v, want [5]", scope)
	}

	// save-user-role takes an array body.
	super.PostJSON("/adminapi/system/auth/save-user-role", []map[string]any{
		{"admin_id": 100, "role_id": 200},
	}).AssertOK().AssertJSONPath("msg", "success")

	page := asMap(t, okData(t, super.GetJSON("/adminapi/system/auth/user-list-by-role-id?role_id=200").AssertOK()))
	if page["total"] != float64(1) {
		t.Fatalf("user-list-by-role-id total = %v, want 1", page["total"])
	}

	rows := asSlice(t, page["items"])
	row := asMap(t, rows[0])
	if row["user_name"] != "operator" {
		t.Fatalf("user-list-by-role-id user_name = %v, want operator", row["user_name"])
	}

	roles := asSlice(t, row["roles"])
	if len(roles) != 1 || asMap(t, roles[0])["id"] != float64(200) {
		t.Fatalf("user-list-by-role-id roles = %v, want role 200", row["roles"])
	}

	// filter_format simple: LIKE_ prefixed keys compare for equality too.
	page = asMap(t, okData(t, super.GetJSON("/adminapi/system/auth/user-list-by-role-id?role_id=200&LIKE_user_name=operator").AssertOK()))
	if page["total"] != float64(1) {
		t.Fatalf("LIKE_ filter must compare for equality in simple mode: total = %v", page["total"])
	}

	page = asMap(t, okData(t, super.GetJSON("/adminapi/system/auth/user-list-by-role-id?role_id=200&user_name=oper").AssertOK()))
	if page["total"] != float64(0) {
		t.Fatalf("the name filter must be exact-match: total = %v", page["total"])
	}

	// user-list-exclude-role-id drops both the role holders and super admins.
	excluded := asMap(t, okData(t, super.GetJSON("/adminapi/system/auth/user-list-exclude-role-id?role_id=200").AssertOK()))
	if excluded["total"] != float64(1) {
		t.Fatalf("exclude total = %v, want 1 (operator holds the role, admin is super)", excluded["total"])
	}

	rows = asSlice(t, excluded["items"])
	if asMap(t, rows[0])["user_name"] != "bystander" {
		t.Fatalf("exclude items = %v, want bystander", rows)
	}

	// remove-user-role takes the same array body.
	super.PostJSON("/adminapi/system/auth/remove-user-role", []map[string]any{
		{"admin_id": 100, "role_id": 200},
	}).AssertOK().AssertJSONPath("msg", "ok")

	if page := asMap(t, okData(t, super.GetJSON("/adminapi/system/auth/user-list-by-role-id?role_id=200").AssertOK())); page["total"] != float64(0) {
		t.Fatalf("after remove-user-role the role holds %v users, want 0", page["total"])
	}

	page = asMap(t, okData(t, super.GetJSON("/adminapi/system/auth/user-list-exclude-role-id?role_id=200&user_name=operator").AssertOK()))
	if page["total"] != float64(1) {
		t.Fatalf("operator must be listed after removal: total = %v", page["total"])
	}

	// missing role_id answers the PHP exception message.
	failEnvelope(t, super.GetJSON("/adminapi/system/auth/user-list-by-role-id").AssertOK(), "Role ID is required.")
	failEnvelope(t, super.GetJSON("/adminapi/system/auth/user-list-exclude-role-id").AssertOK(), "Role ID is required.")
	failEnvelope(t, super.PostJSON("/adminapi/system/auth/save-role-menu", map[string]any{
		"menu_id": []int64{},
	}).AssertOK(), "参数错误缺少role_id")
}

// TestAuthPermissionMiddleware proves the RBAC gate: a role-less admin is
// 403 on guarded endpoints, and granting a role whose menu carries the
// permission code unlocks exactly that endpoint.
func TestAuthPermissionMiddleware(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	insertAdmin(t, ctx, 110, "limited", nil)
	limited := client.WithToken(loginAs(t, client, "limited", "123456")["access_token"].(string))

	limited.GetJSON("/adminapi/system/auth/user-permissions").AssertForbidden().AssertJSONPath("code", 403)
	limited.GetJSON("/adminapi/system/auth/user-info").AssertOK().AssertJSONPath("code", 0)

	// Grant the role a menu carrying the permission code, then bind it; the
	// save endpoints clear the admin caches so the change is immediate.
	menuID, err := db.SelectOne[int64](ctx,
		"SELECT id FROM sys_menu WHERE code = 'system:auth:user_permissions' LIMIT 1")
	if err != nil {
		t.Fatalf("loading the permission menu: %v", err)
	}

	if err := db.Table("sys_role").Insert(ctx, db.Values{
		"id": int64(201), "name": "访客", "code": "guest", "enabled": int64(1),
	}); err != nil {
		t.Fatalf("seeding the role: %v", err)
	}

	super := client.WithToken(loginAs(t, client, "admin", "123456")["access_token"].(string))
	super.PostJSON("/adminapi/system/auth/save-role-menu", map[string]any{
		"role_id": 201,
		"menu_id": []int64{menuID},
	}).AssertOK().AssertJSONPath("msg", "success")
	super.PostJSON("/adminapi/system/auth/save-user-role", []map[string]any{
		{"admin_id": 110, "role_id": 201},
	}).AssertOK().AssertJSONPath("msg", "success")

	perms := asSlice(t, okData(t, limited.GetJSON("/adminapi/system/auth/user-permissions").AssertOK()))
	if len(perms) == 0 {
		t.Fatal("the granted permission tree is empty")
	}

	codes := asSlice(t, okData(t, limited.GetJSON("/adminapi/system/auth/perm-code").AssertOK()))
	if len(codes) != 1 || codes[0] != "system:auth:user_permissions" {
		t.Fatalf("perm-code = %v, want the granted code", codes)
	}

	// Endpoints outside the granted code stay forbidden.
	limited.GetJSON("/adminapi/system/auth/user-list-by-role-id?role_id=201").AssertForbidden()

}

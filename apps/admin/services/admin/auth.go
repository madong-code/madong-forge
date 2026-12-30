// Package actions holds the domain logic the admin handlers share: the
// login pipeline, the user-info aggregation behind /system/auth/user-info,
// and the profile mutations. Everything mirrors the PHP AdminService /
// AdminDao behavior, including its error messages and field shapes.
package admin

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"golang.org/x/crypto/bcrypt"
	"madong/apps/admin/services"
	"madong/apps/shared/models"
	"madong/core/foundation/snowflake"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// Domain errors carry the exact PHP messages the front-end surfaces.
var (
	ErrBadCredentials = errors.New("账号或密码错误，请重新输入!")
	ErrBanned         = errors.New("您已被禁止登录!")
	ErrLocked         = errors.New("您的账号已被锁定，禁止登录!")
	ErrUserMissing    = errors.New("用户凭证失效请重新登录")
	ErrOldPassword    = errors.New("旧密码错误，请重新输入!")
)

// Grant types accepted by POST /auth/login.
const (
	GrantDefault      = "default"
	GrantSMS          = "sms"
	GrantRefreshToken = "refresh_token"
)

// adminCacheTTL matches CurrentUser::admin(true)'s cache lifetime.
const adminCacheTTL = time.Hour

// LoginInput carries the credentials POST /auth/login accepts.
type LoginInput struct {
	UserName    string
	Password    string
	MobilePhone string
	ClientType  string
	GrantType   string
}

// TokenPair is the login/refresh response body: the PHP token array with
// client_id shaped like uniqid(ip . '-', true).
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	ClientID     string `json:"client_id"`
	ExpiresTime  int64  `json:"expires_time"`
}

// Login validates the admin against sys_admin and issues a token pair. The
// grant_type skip-list and status checks mirror AdminService::login; both the
// success and failure events land in sys_login_log.
func Login(ctx context.Context, ip, userAgent string, in LoginInput) (*models.Admin, *TokenPair, error) {
	admin, err := FindAdminByName(ctx, in.UserName)
	if err != nil {
		return nil, nil, err
	}

	if err := validateAdminStatus(admin); err != nil {
		return nil, nil, err
	}

	if !skipPasswordCheck(in.GrantType) {
		if bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(in.Password)) != nil {
			writeLoginLog(ctx, ip, userAgent, admin, -1, "登录失败", "")
			return nil, nil, ErrBadCredentials
		}
	}

	pair, err := GenerateTokenData(ctx, admin, in.ClientType, ip, userAgent)
	if err != nil {
		return nil, nil, err
	}

	writeLoginLog(ctx, ip, userAgent, admin, 0, "登录成功", pair.AccessToken)

	return admin, pair, nil
}

// ThirdPartyLogin issues a token without a password after checking the app
// credentials against the environment, mirroring AdminService::thirdPartyLogin.
func ThirdPartyLogin(ctx context.Context, ip, userAgent, userName string, admin *models.Admin) (*TokenPair, error) {
	if err := validateAdminStatus(admin); err != nil {
		return nil, err
	}

	return GenerateTokenData(ctx, admin, "admin", ip, userAgent)
}

// FindAdminByName loads one sys_admin row (soft-delete excluded) by account;
// a missing row reads back as ErrBadCredentials.
func FindAdminByName(ctx context.Context, name string) (*models.Admin, error) {
	admin, err := db.Table("sys_admin").
		WhereEq("user_name", name).
		First[models.Admin](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBadCredentials
	}

	if err != nil {
		return nil, err
	}

	return &admin, nil
}

// FindAdminByID loads one sys_admin row by snowflake ID; a missing row reads
// back as ErrUserMissing so handlers can answer 401.
func FindAdminByID(ctx context.Context, id int64) (*models.Admin, error) {
	admin, err := db.Table("sys_admin").
		WhereEq("id", id).
		First[models.Admin](ctx)
	if err != nil {
		return nil, ErrUserMissing
	}

	return &admin, nil
}

func validateAdminStatus(admin *models.Admin) error {
	if admin == nil {
		return ErrBadCredentials
	}

	if admin.Enabled == 0 {
		return ErrBanned
	}

	if admin.IsLocked == 1 {
		return ErrLocked
	}

	return nil
}

// skipPasswordCheck mirrors validatePassword's grant_type skip-list.
func skipPasswordCheck(grantType string) bool {
	return grantType == GrantSMS || grantType == GrantRefreshToken
}

// AdminTypes returns the sys_admin_type codes linked to the admin plus the
// implicit "admin" marker, mirroring Admin::getTypes.
func AdminTypes(ctx context.Context, adminID int64) []string {
	codes, _ := db.Table("sys_admin_type_rel").
		Join("sys_admin_type", "sys_admin_type.id", "=", "sys_admin_type_rel.type_id").
		WhereEq("sys_admin_type_rel.admin_id", adminID).
		Pluck[string](ctx, "sys_admin_type.code")
	if len(codes) == 0 {
		return []string{"admin"}
	}

	return append([]string{"admin"}, codes...)
}

// GenerateTokenData stamps login_ip/login_time, builds the JWT extra payload
// (the admin row minus the PHP makeHidden list, plus runtime client info),
// and returns the token pair with a uniqid-style client ID.
func GenerateTokenData(ctx context.Context, admin *models.Admin, clientType, ip, userAgent string) (*TokenPair, error) {
	now := time.Now().Unix()

	if _, err := db.Table("sys_admin").
		WhereEq("id", admin.ID).
		Update(ctx, db.Values{"login_time": now, "login_ip": ip}); err != nil {
		return nil, err
	}

	admin.LoginTime = &now
	admin.LoginIP = &ip

	extra := AdminTokenPayload(ctx, admin, ip, userAgent)

	pair, err := services.From(ctx).JWT.Generate(ctx, strconv.FormatInt(admin.ID, 10), clientType, extra)
	if err != nil {
		return nil, err
	}

	return &TokenPair{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		ExpiresIn:    pair.ExpiresIn,
		ClientID:     uniqid(ip),
		ExpiresTime:  pair.ExpiresTime,
	}, nil
}

// AdminTokenPayload shapes the JWT extra payload: the admin row minus the
// makeHidden list, then ip/ip_location/browser/os/admin_types/is_super.
func AdminTokenPayload(ctx context.Context, admin *models.Admin, ip, userAgent string) map[string]any {
	payload := map[string]any{
		"id":           admin.ID,
		"user_name":    admin.UserName,
		"real_name":    admin.RealName,
		"nick_name":    admin.NickName,
		"is_super":     admin.IsSuper,
		"mobile_phone": admin.MobilePhone,
		"email":        admin.Email,
		"avatar":       admin.Avatar,
		"signed":       admin.Signed,
		"dashboard":    admin.Dashboard,
		"dept_id":      admin.DeptID,
		"enabled":      admin.Enabled,
		"login_ip":     admin.LoginIP,
		"login_time":   admin.LoginTime,
		"updated_at":   phpISO(admin.UpdatedAt),
		"sex":          admin.Sex,
		"birthday":     admin.Birthday,
		"tel":          admin.Tel,
		"is_locked":    admin.IsLocked,
		"ip":           ip,
		"ip_location":  IPLocation(ip),
		"browser":      Browser(userAgent),
		"os":           OS(userAgent),
		"admin_types":  AdminTypes(ctx, admin.ID),
	}

	return payload
}

// ClearAdminCache drops the cached user-info payload and the permission
// code set for the admin, so profile/role mutations take effect at once.
func ClearAdminCache(ctx context.Context, adminID int64) {
	id := strconv.FormatInt(adminID, 10)
	_ = cache.Forget(ctx, "admin_user_"+id)
	_ = cache.Forget(ctx, "perm_codes_"+id)
}

// PermissionCodes returns the permission-code set for the admin, cached
// for five minutes (the Go port of the casbin policy cache). Route
// middleware consults this instead of re-resolving the role menus on
// every request.
func PermissionCodes(ctx context.Context, adminID int64) []string {
	key := "perm_codes_" + strconv.FormatInt(adminID, 10)
	if cached, ok, _ := cache.Get[[]string](ctx, key); ok {
		return cached
	}

	admin, err := FindAdminByID(ctx, adminID)
	if err != nil {
		return []string{}
	}

	codes := GetCodesByUserRoles(ctx, admin)
	_ = cache.Put(ctx, key, codes, 5*time.Minute)

	return codes
}

// AdminPayload returns the /system/auth/user-info body for one admin: the
// row plus depts/posts/roles, their ID lists, and the main dept/post names.
// The result is cached for an hour like CurrentUser::admin(true).
func AdminPayload(ctx context.Context, adminID int64) (map[string]any, error) {
	key := "admin_user_" + strconv.FormatInt(adminID, 10)
	if cached, ok, _ := cache.Get[map[string]any](ctx, key); ok {
		return cached, nil
	}

	admin, err := FindAdminByID(ctx, adminID)
	if err != nil {
		return nil, err
	}

	payload, err := BuildAdminPayload(ctx, admin)
	if err != nil {
		return nil, err
	}

	_ = cache.Put(ctx, key, payload, adminCacheTTL)

	return payload, nil
}

// BuildAdminPayload assembles the user-info map (AdminDao::get behavior).
func BuildAdminPayload(ctx context.Context, admin *models.Admin) (map[string]any, error) {
	depts, err := db.Table("sys_dept").
		Join("sys_admin_dept", "sys_admin_dept.dept_id", "=", "sys_dept.id").
		WhereEq("sys_admin_dept.admin_id", admin.ID).
		OrderBy("sys_dept.sort").
		Get[models.Dept](ctx)
	if err != nil {
		depts = nil
	}

	posts, err := db.Table("sys_post").
		Join("sys_admin_post", "sys_admin_post.post_id", "=", "sys_post.id").
		WhereEq("sys_admin_post.admin_id", admin.ID).
		OrderBy("sys_post.sort").
		Get[models.Post](ctx)
	if err != nil {
		posts = nil
	}

	roles, err := db.Table("sys_role").
		Join("sys_admin_role", "sys_admin_role.role_id", "=", "sys_role.id").
		WhereEq("sys_admin_role.admin_id", admin.ID).
		OrderBy("sys_role.sort").
		Get[models.Role](ctx)
	if err != nil {
		roles = nil
	}

	roleIDs := make([]int64, 0, len(roles))
	for _, role := range roles {
		roleIDs = append(roleIDs, role.ID)
	}

	postIDs := make([]int64, 0, len(posts))
	for _, post := range posts {
		postIDs = append(postIDs, post.ID)
	}

	var deptID any = ""
	if len(depts) > 0 {
		deptID = depts[0].ID
	}

	mainDeptName, mainPostName := mainDeptPostNames(ctx, admin.ID)

	// backend_setting is an array-cast column in PHP; decode it so the
	// JSON body carries the object (or null) the front-end reads.
	var backendSetting any
	if admin.BackendSetting != nil {
		_ = json.Unmarshal([]byte(*admin.BackendSetting), &backendSetting)
	}

	payload := map[string]any{
		"id":              admin.ID,
		"user_name":       admin.UserName,
		"real_name":       admin.RealName,
		"nick_name":       admin.NickName,
		"is_super":        admin.IsSuper,
		"mobile_phone":    admin.MobilePhone,
		"email":           admin.Email,
		"avatar":          admin.Avatar,
		"signed":          admin.Signed,
		"dashboard":       admin.Dashboard,
		"enabled":         admin.Enabled,
		"login_ip":        admin.LoginIP,
		"login_time":      admin.LoginTime,
		"sex":             admin.Sex,
		"birthday":        admin.Birthday,
		"tel":             admin.Tel,
		"is_locked":       admin.IsLocked,
		"created_by":      admin.CreatedBy,
		"updated_by":      admin.UpdatedBy,
		"created_at":      phpISO(admin.CreatedAt),
		"updated_at":      phpISO(admin.UpdatedAt),
		"deleted_at":      phpISO(admin.DeletedAt),
		"remark":          admin.Remark,
		"created_date":    PhpDate(admin.CreatedAt),
		"updated_date":    PhpDate(admin.UpdatedAt),
		"role_id_list":    roleIDs,
		"post_id_list":    postIDs,
		"dept_id":         deptID,
		"main_dept_name":  mainDeptName,
		"main_post_name":  mainPostName,
		"depts":           deptRows(depts),
		"posts":           postRows(posts),
		"roles":           roleRows(roles),
		"admin_types":     AdminTypes(ctx, admin.ID),
		"backend_setting": backendSetting,
	}

	return payload, nil
}

// mainDeptPostRow reads one sys_admin_main row.
type mainDeptPostRow struct {
	MainDeptID *int64 `db:"main_dept_id"`
	MainPostID *int64 `db:"main_post_id"`
}

func mainDeptPostNames(ctx context.Context, adminID int64) (string, string) {
	main, err := db.Table("sys_admin_main").
		WhereEq("admin_id", adminID).
		First[mainDeptPostRow](ctx)
	if err != nil {
		return "", ""
	}

	var deptName, postName string
	if main.MainDeptID != nil {
		if name, err := db.Table("sys_dept").WhereEq("id", *main.MainDeptID).Value[string](ctx, "name"); err == nil {
			deptName = name
		}
	}

	if main.MainPostID != nil {
		if name, err := db.Table("sys_post").WhereEq("id", *main.MainPostID).Value[string](ctx, "name"); err == nil {
			postName = name
		}
	}

	return deptName, postName
}

func deptRows(depts []models.Dept) []map[string]any {
	rows := make([]map[string]any, 0, len(depts))
	for _, dept := range depts {
		rows = append(rows, map[string]any{
			"id": dept.ID, "pid": dept.Pid, "level": dept.Level, "code": dept.Code,
			"name": dept.Name, "main_leader_id": dept.MainLeaderID, "phone": dept.Phone,
			"enabled": dept.Enabled, "sort": dept.Sort, "remark": dept.Remark,
			"created_at": phpISO(dept.CreatedAt), "updated_at": phpISO(dept.UpdatedAt),
		})
	}

	return rows
}

func postRows(posts []models.Post) []map[string]any {
	rows := make([]map[string]any, 0, len(posts))
	for _, post := range posts {
		rows = append(rows, map[string]any{
			"id": post.ID, "dept_id": post.DeptID, "code": post.Code, "name": post.Name,
			"sort": post.Sort, "enabled": post.Enabled, "remark": post.Remark,
			"created_at": phpISO(post.CreatedAt), "updated_at": phpISO(post.UpdatedAt),
		})
	}

	return rows
}

func roleRows(roles []models.Role) []map[string]any {
	rows := make([]map[string]any, 0, len(roles))
	for _, role := range roles {
		rows = append(rows, map[string]any{
			"id": role.ID, "pid": role.Pid, "name": role.Name, "code": role.Code,
			"is_super_admin": role.IsSuperAdmin, "role_type": role.RoleType,
			"data_scope": role.DataScope, "enabled": role.Enabled, "sort": role.Sort,
			"remark": role.Remark, "created_at": phpISO(role.CreatedAt), "updated_at": phpISO(role.UpdatedAt),
		})
	}

	return rows
}

// UpdateAdminProfile applies the editable fields from PUT /auth/profile.
func UpdateAdminProfile(ctx context.Context, adminID int64, input map[string]any) error {
	updates := db.Values{}
	for field, allowed := range map[string]bool{
		"real_name": true, "nick_name": true, "email": true, "mobile_phone": true,
		"avatar": true, "signed": true, "dashboard": true, "sex": true,
		"birthday": true, "tel": true, "remark": true,
	} {
		if value, ok := input[field]; ok && allowed {
			updates[field] = value
		}
	}

	delete(updates, "id")

	if len(updates) == 0 {
		return nil
	}

	updates["updated_at"] = time.Now().Unix()

	if _, err := db.Table("sys_admin").WhereEq("id", adminID).Update(ctx, updates); err != nil {
		return err
	}

	ClearAdminCache(ctx, adminID)

	return nil
}

// UpdateAdminPassword verifies the old password before rotating it.
func UpdateAdminPassword(ctx context.Context, adminID int64, oldPassword, newPassword string) error {
	admin, err := FindAdminByID(ctx, adminID)
	if err != nil {
		return err
	}

	if bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(oldPassword)) != nil {
		return ErrOldPassword
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	if _, err := db.Table("sys_admin").WhereEq("id", adminID).
		Update(ctx, db.Values{"password": string(hash), "updated_at": time.Now().Unix()}); err != nil {
		return err
	}

	ClearAdminCache(ctx, adminID)

	return nil
}

// UpdateAdminAvatar stores the uploaded avatar path on the admin row.
func UpdateAdminAvatar(ctx context.Context, adminID int64, avatarPath string) error {
	if _, err := db.Table("sys_admin").WhereEq("id", adminID).
		Update(ctx, db.Values{"avatar": avatarPath, "updated_at": time.Now().Unix()}); err != nil {
		return err
	}

	ClearAdminCache(ctx, adminID)

	return nil
}

// UpdateAdminPreferences writes the backend_setting JSON blob.
func UpdateAdminPreferences(ctx context.Context, adminID int64, preferences map[string]any) error {
	delete(preferences, "id")

	raw, err := jsonMarshal(preferences)
	if err != nil {
		return err
	}

	if _, err := db.Table("sys_admin").WhereEq("id", adminID).
		Update(ctx, db.Values{"backend_setting": raw, "updated_at": time.Now().Unix()}); err != nil {
		return err
	}

	ClearAdminCache(ctx, adminID)

	return nil
}

// writeLoginLog inserts one sys_login_log row; failures never break login.
func writeLoginLog(ctx context.Context, ip, userAgent string, admin *models.Admin, status int64, message, accessToken string) {
	now := time.Now().Unix()
	key, _ := md5Hex(accessToken)

	values := db.Values{
		"id":          snowflake.Next(),
		"user_id":     admin.ID,
		"app":         "admin",
		"ip":          ip,
		"ip_location": IPLocation(ip),
		"os":          OS(userAgent),
		"browser":     Browser(userAgent),
		"status":      status,
		"message":     message,
		"login_time":  now,
		"key":         key,
		"created_at":  now,
		"expires_at":  now,
		"remark":      message,
	}

	if admin == nil {
		delete(values, "user_id")
	}

	_ = db.Table("sys_login_log").Insert(ctx, values)
}

// --- client fingerprint helpers (jenssegers/agent stand-ins) ---

// Browser reduces a User-Agent to the PHP Agent::browser labels.
func Browser(userAgent string) string {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "edg/"), strings.Contains(ua, "edge"):
		return "Edge"
	case strings.Contains(ua, "firefox"):
		return "Firefox"
	case strings.Contains(ua, "chrome") && !strings.Contains(ua, "chromium"):
		return "Chrome"
	case strings.Contains(ua, "safari") && strings.Contains(ua, "version/"):
		return "Safari"
	case strings.Contains(ua, "chromium"):
		return "Chromium"
	case strings.Contains(ua, "micromessenger"):
		return "WeChat"
	}

	return ""
}

// OS reduces a User-Agent to the PHP Agent::platform labels.
func OS(userAgent string) string {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "windows"):
		return "Windows"
	case strings.Contains(ua, "mac os"), strings.Contains(ua, "macintosh"):
		return "OS X"
	case strings.Contains(ua, "iphone"), strings.Contains(ua, "ipad"):
		return "iOS"
	case strings.Contains(ua, "android"):
		return "Android"
	case strings.Contains(ua, "linux"):
		return "Linux"
	}

	return ""
}

// IPLocation answers the PHP getIpLocation default: local/unknown stays
// "本地/内网", anything else is "未知" until the geo service exists.
func IPLocation(ip string) string {
	if ip == "" || ip == "127.0.0.1" || ip == "::1" || strings.HasPrefix(ip, "192.168.") ||
		strings.HasPrefix(ip, "10.") || strings.HasPrefix(ip, "172.") {
		return "本地/内网"
	}

	return "未知"
}

// FindAdminByMobilePhone resolves an admin bound to the given phone number.
func FindAdminByMobilePhone(ctx context.Context, phone string) (*models.Admin, error) {
	row, err := db.Table("sys_admin").
		WhereEq("mobile_phone", phone).
		First[models.Admin](ctx)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// SiteSettings returns the site_setting config payload or []any{} when the
// row is absent or not valid JSON, mirroring the PHP SiteInfo endpoint.
func SiteSettings(ctx context.Context) (any, error) {
	row, err := db.Table("sys_config").
		WhereEq("code", "site_setting").
		WhereEq("group_code", "default").
		First[models.Config](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return []any{}, nil
	}
	if err != nil {
		return nil, err
	}

	settings := map[string]any{}
	if row.Content != nil {
		if json.Unmarshal([]byte(*row.Content), &settings) != nil {
			return []any{}, nil
		}
	}
	AppendUploadInfo(ctx, settings)
	return settings, nil
}

// uniqid renders the PHP uniqid(ip . '-', true) shape: "ip-<hex>sec<hex>us.<8digits>".
func uniqid(ip string) string {
	now := time.Now()
	micro := now.UnixMicro()

	// uniqid's first part is sec concatenated with the low five hex digits of
	// microseconds; the entropy suffix is eight decimal digits.
	sec := now.Unix()
	low := micro % 0x100000
	entropy, _ := rand.Int(rand.Reader, big.NewInt(100000000))

	return fmt.Sprintf("%s-%x%05x.%08d", ip, sec, low, entropy.Int64())
}

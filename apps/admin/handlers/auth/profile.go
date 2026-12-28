package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"go.laravel.com/web"
	"io"
	"madong/apps/admin/services"
	svcadmin "madong/apps/admin/services/admin"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ProfileShow answers GET /auth/profile: the cached user payload plus the
// platform-super flag derived from the token payload's admin_types.
func ProfileShow(r *web.Request) *web.Response {
	ctx := r.Context()

	uid, ok := currentAdminID(r)
	if !ok {
		return envelope.FailCode(envelope.CodeUnauthorized, "用户凭证失效请重新登录")
	}

	payload, err := svcadmin.AdminPayload(ctx, uid)
	if err != nil {
		return envelope.Fail(err)
	}

	payload["is_platform_super"] = isPlatformSuper(jwt.FromContext(ctx))

	return envelope.SuccessMsg("ok", payload)
}

// UpdateProfile answers PUT /auth/profile.
func UpdateProfile(r *web.Request) *web.Response {
	ctx := r.Context()

	uid, ok := currentAdminID(r)
	if !ok {
		return envelope.FailCode(envelope.CodeUnauthorized, "用户凭证失效请重新登录")
	}

	input := map[string]any{}
	if err := r.BindInto(&input); err != nil {
		return envelope.Fail(err)
	}

	if err := svcadmin.UpdateAdminProfile(ctx, uid, input); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("个人信息更新成功", nil)
}

// UpdatePassword answers PUT /auth/profile/password.
func UpdatePassword(r *web.Request) *web.Response {
	ctx := r.Context()

	uid, ok := currentAdminID(r)
	if !ok {
		return envelope.FailCode(envelope.CodeUnauthorized, "用户凭证失效请重新登录")
	}

	var in struct {
		OldPassword     string `json:"old_password"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := r.BindInto(&in); err != nil {
		return envelope.Fail(err)
	}

	// The required/same messages mirror ProfileValidate::message for the
	// update-password scene, checked in field order.
	switch {
	case in.OldPassword == "":
		return envelope.FailMsg("请输入当前密码")
	case in.NewPassword == "":
		return envelope.FailMsg("请输入新密码")
	case in.ConfirmPassword == "":
		return envelope.FailMsg("请确认新密码")
	}

	if in.NewPassword != in.ConfirmPassword {
		return envelope.FailMsg("两次输入的密码不一致")
	}

	if err := svcadmin.UpdateAdminPassword(ctx, uid, in.OldPassword, in.NewPassword); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("密码修改成功", nil)
}

// UpdateAvatar answers PUT /auth/profile/avatar: the multipart file lands
// in storage under avatar/YYYYMM and the public path goes onto the row.
func UpdateAvatar(r *web.Request) *web.Response {
	ctx := r.Context()

	uid, ok := currentAdminID(r)
	if !ok {
		return envelope.FailCode(envelope.CodeUnauthorized, "用户凭证失效请重新登录")
	}

	var in struct {
		File *web.Upload `json:"file"`
	}
	if err := r.BindInto(&in); err != nil || in.File == nil {
		return envelope.FailMsg("请选择要上传的头像文件")
	}

	path, err := storeAvatar(in.File)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcadmin.UpdateAdminAvatar(ctx, uid, path); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("头像更新成功", map[string]string{"avatar": path})
}

// Sessions answers GET /auth/profile/sessions: the live token registry
// sorted newest first and sliced to the page, formatted like the PHP
// getSessions with the admin row as the fallback identity source.
func Sessions(r *web.Request) *web.Response {
	ctx := r.Context()

	uid, ok := currentAdminID(r)
	if !ok {
		return envelope.FailCode(envelope.CodeUnauthorized, "用户凭证失效请重新登录")
	}

	admin, err := svcadmin.AdminPayload(ctx, uid)
	if err != nil {
		return envelope.Fail(err)
	}

	defaultUserName, _ := admin["user_name"].(string)
	defaultRealName, _ := admin["real_name"].(string)
	defaultAvatar, _ := admin["avatar"].(string)

	sessions, err := services.From(ctx).JWT.Sessions(ctx, strconv.FormatInt(uid, 10))
	if err != nil {
		return envelope.Fail(err)
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].CreatedAt > sessions[j].CreatedAt
	})

	total := len(sessions)
	page := intParam(r, "page", 1)
	limit := intParam(r, "limit", 10)
	offset := (page - 1) * limit
	if offset > total {
		offset = total
	}

	end := offset + limit
	if end > total {
		end = total
	}

	items := make([]map[string]any, 0, end-offset)
	for _, session := range sessions[offset:end] {
		items = append(items, formatSession(session, defaultUserName, defaultRealName, defaultAvatar))
	}

	return envelope.SuccessMsg("ok", map[string]any{"total": total, "items": items})
}

// KickoutSession answers DELETE /auth/profile/sessions/{jti}.
func KickoutSession(r *web.Request) *web.Response {
	jti := r.PathValue("jti")
	if jti == "" {
		return envelope.FailMsg("会话不存在或已失效")
	}

	if !services.From(r.Context()).JWT.Kickout(r.Context(), jti) {
		return envelope.FailMsg("会话不存在或已失效")
	}

	return envelope.SuccessMsg("ok", nil)
}

// UpdatePreferences answers PUT /auth/profile/{id}/update-preferences: the
// whole body (minus the id) becomes the backend_setting JSON blob, exactly
// like AdminService::updateUserPreferences.
func UpdatePreferences(r *web.Request) *web.Response {
	ctx := r.Context()

	uid, ok := currentAdminID(r)
	if !ok {
		return envelope.FailCode(envelope.CodeUnauthorized, "用户凭证失效请重新登录")
	}

	input := map[string]any{}
	if err := r.BindInto(&input); err != nil {
		return envelope.Fail(err)
	}

	if err := svcadmin.UpdateAdminPreferences(ctx, uid, input); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", nil)
}

// formatSession shapes one session row like ProfileController::getSessions.
func formatSession(session jwt.SessionInfo, defaultUserName, defaultRealName, defaultAvatar string) map[string]any {
	extra := session.Extra

	loginTime := session.CreatedAt
	if loginTime == 0 {
		loginTime = time.Now().Unix()
	}

	return map[string]any{
		"jti":         session.JTI,
		"client_type": defaultValue(session.ClientType, "admin"),
		"login_time":  loginTime,
		"ip":          extraValue(extra, "ip", ""),
		"ip_location": extraValue(extra, "ip_location", ""),
		"os":          extraValue(extra, "os", ""),
		"browser":     extraValue(extra, "browser", ""),
		"status":      1,
		"user_name":   extraValue(extra, "user_name", defaultUserName),
		"real_name":   extraValue(extra, "real_name", defaultRealName),
		"avatar":      extraValue(extra, "avatar", defaultAvatar),
	}
}

func extraValue(extra map[string]any, key, fallback string) string {
	if value, ok := extra[key].(string); ok && value != "" {
		return value
	}

	return fallback
}

func defaultValue(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}

// currentAdminID parses the verified user ID out of the claims.
func currentAdminID(r *web.Request) (int64, bool) {
	uid, err := strconv.ParseInt(jwt.UserID(r.Context()), 10, 64)
	if err != nil || uid == 0 {
		return 0, false
	}

	return uid, true
}

// isPlatformSuper mirrors CurrentUser::isPlatformSuper: the token payload's
// admin_types must carry both 'platform' and 'root'.
func isPlatformSuper(claims *jwt.Claims) bool {
	if claims == nil {
		return false
	}

	types, _ := claims.Extra["admin_types"].([]any)
	has := func(code string) bool {
		for _, item := range types {
			switch value := item.(type) {
			case string:
				if value == code {
					return true
				}
			case map[string]any:
				if typed, _ := value["code"].(string); typed == code {
					return true
				}
			}
		}

		return false
	}

	return has("platform") && has("root")
}

// storeAvatar writes the upload into storage/app/public/avatar/YYYYMM and
// returns the public path (storage/app/public maps onto /upload).
func storeAvatar(file *web.Upload) (string, error) {
	now := time.Now()
	subDir := now.Format("200601")

	dir := filepath.Join("storage", "app", "public", "avatar", subDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	ext := strings.TrimPrefix(file.Extension(), ".")
	if ext == "" {
		ext = "png"
	}

	name, err := randomHex(16)
	if err != nil {
		return "", err
	}

	reader, err := file.Open()
	if err != nil {
		return "", err
	}
	defer reader.Close()

	full := filepath.Join(dir, name+"."+ext)
	out, err := os.Create(full)
	if err != nil {
		return "", err
	}
	defer out.Close()

	if _, err := io.Copy(out, reader); err != nil {
		return "", err
	}

	return "/upload/avatar/" + subDir + "/" + name + "." + ext, nil
}

func randomHex(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generating the file name: %w", err)
	}

	return hex.EncodeToString(buf), nil
}

// intParam reads an integer query parameter with a fallback.
func intParam(r *web.Request, key string, fallback int) int {
	if raw := r.URL.Query().Get(key); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			return parsed
		}
	}

	return fallback
}

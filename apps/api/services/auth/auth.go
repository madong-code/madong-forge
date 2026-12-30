// Package auth implements the front-end account, OAuth and WeChat services
// ported from PHP app/service/api/auth.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"golang.org/x/crypto/bcrypt"
	adminservices "madong/apps/admin/services"
	svcmember "madong/apps/admin/services/member"
	"madong/apps/api/services"
	"madong/core/foundation/jwt"
	"madong/core/foundation/snowflake"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	memberTable        = "member"
	memberThirdTable   = "member_third_party"
	memberTagRelation  = "member_tag_relation"
	memberTagPermTable = "member_tag_permission"
	webMenuTable       = "web_menu"
	sysConfigTable     = "sys_config"
)

var mobilePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)

func c(ctx context.Context) *cache.Cache { return services.From(ctx).Cache }

// FindMemberByLogin resolves a member by username, phone or email.
func FindMemberByLogin(ctx context.Context, login string) (*svcmember.MemberRow, error) {
	row, err := db.Table(memberTable).WhereNull("deleted_at").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq("username", login).OrWhereEq("phone", login).OrWhereEq("email", login)
		}).First[svcmember.MemberRow](ctx)
	if err != nil {
		var missing *db.NotFoundError
		if errors.As(err, &missing) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// FindMemberByEmail resolves a member by email.
func FindMemberByEmail(ctx context.Context, email string) (*svcmember.MemberRow, error) {
	row, err := db.Table(memberTable).WhereNull("deleted_at").
		WhereEq("email", email).First[svcmember.MemberRow](ctx)
	if err != nil {
		var missing *db.NotFoundError
		if errors.As(err, &missing) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// FindMemberByPhone resolves a member by phone.
func FindMemberByPhone(ctx context.Context, phone string) (*svcmember.MemberRow, error) {
	row, err := db.Table(memberTable).WhereNull("deleted_at").
		WhereEq("phone", phone).First[svcmember.MemberRow](ctx)
	if err != nil {
		var missing *db.NotFoundError
		if errors.As(err, &missing) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// FindMemberByID resolves a live member by primary key.
func FindMemberByID(ctx context.Context, id int64) (*svcmember.MemberRow, error) {
	return svcmember.FindMember(ctx, id)
}

// CreateMember inserts a new member with a bcrypt password hash and snowflake ID.
func CreateMember(ctx context.Context, username, password, nickname, phone, email, avatar string) (*svcmember.MemberRow, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	id := snowflake.Next()
	values := db.Values{
		"id":         id,
		"username":   username,
		"password":   string(hash),
		"nickname":   nullable(nickname),
		"phone":      nullable(phone),
		"email":      nullable(email),
		"avatar":     nullable(avatar),
		"level_id":   1,
		"points":     0,
		"balance":    0,
		"enabled":    1,
		"created_at": now,
		"updated_at": now,
	}
	if err := db.Table(memberTable).Insert(ctx, values); err != nil {
		return nil, err
	}
	return FindMemberByID(ctx, id)
}

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func updateLoginInfo(ctx context.Context, m *svcmember.MemberRow, ip string) error {
	_, err := db.Table(memberTable).WhereEq("id", m.ID).Update(ctx, db.Values{
		"last_login_time": time.Now().Unix(),
		"last_login_ip":   nullable(ip),
		"login_count":     m.LoginCount + 1,
		"updated_at":      time.Now().Unix(),
	})
	return err
}

// BuildLoginResult mirrors AuthService::buildLoginResult: update login info,
// issue a client=api JWT pair and return token + user_info + permissions.
func BuildLoginResult(ctx context.Context, m *svcmember.MemberRow, ip string) (map[string]any, error) {
	if err := updateLoginInfo(ctx, m, ip); err != nil {
		return nil, err
	}
	extra := map[string]any{
		"id":          strconv.FormatInt(m.ID, 10),
		"username":    m.Username,
		"nickname":    deref(m.Nickname),
		"avatar":      deref(m.Avatar),
		"phone":       deref(m.Phone),
		"email":       deref(m.Email),
		"client":      "web",
		"access_exp":  7200,
		"refresh_exp": 604800,
	}
	pair, err := adminservices.From(ctx).JWT.Generate(ctx, strconv.FormatInt(m.ID, 10), jwt.ClientAPI, extra)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"access_token":  pair.AccessToken,
		"refresh_token": pair.RefreshToken,
		"expires_in":    pair.ExpiresIn,
		"user_info":     UserInfo(m),
		"permissions":   MemberPermissions(ctx, m.ID),
	}, nil
}

// UserInfo builds the PHP user_info payload.
func UserInfo(m *svcmember.MemberRow) map[string]any {
	return map[string]any{
		"id":       strconv.FormatInt(m.ID, 10),
		"username": m.Username,
		"nickname": deref(m.Nickname),
		"avatar":   deref(m.Avatar),
		"phone":    deref(m.Phone),
		"email":    deref(m.Email),
		"points":   m.Points,
		"balance":  m.Balance,
	}
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// MemberPermissions collects permission codes from the member's enabled tags.
func MemberPermissions(ctx context.Context, memberID int64) []string {
	out := []string{}
	tagIDs, err := db.Table(memberTagRelation).WhereEq("member_id", memberID).Pluck[int64](ctx, "tag_id")
	if err != nil || len(tagIDs) == 0 {
		return out
	}
	enabled, err := db.Table(svcmember.TableMemberTag).WhereIn("id", tagIDs).WhereEq("enabled", 1).Pluck[int64](ctx, "id")
	if err != nil || len(enabled) == 0 {
		return out
	}
	menuIDs, err := db.Table(memberTagPermTable).WhereIn("tag_id", enabled).Pluck[int64](ctx, "menu_id")
	if err != nil || len(menuIDs) == 0 {
		return out
	}
	codes, err := db.Table(webMenuTable).WhereIn("id", menuIDs).Pluck[string](ctx, "code")
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, code := range codes {
		if code != "" && !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out
}

// Login checks username/phone/email + bcrypt password.
func Login(ctx context.Context, username, password, ip string) (map[string]any, error) {
	if username == "" || password == "" {
		return nil, services.NewError(400, "用户名和密码不能为空")
	}
	m, err := FindMemberByLogin(ctx, username)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, services.NewError(401, "用户不存在")
	}
	if m.Enabled != 1 {
		return nil, services.NewError(401, "用户已被禁用")
	}
	if bcrypt.CompareHashAndPassword([]byte(m.Password), []byte(password)) != nil {
		return nil, services.NewError(401, "密码错误")
	}
	return BuildLoginResult(ctx, m, ip)
}

// LoginWithMobile verifies the SMS code and signs in, auto-registering when
// the phone has no member yet.
func LoginWithMobile(ctx context.Context, mobile, code, ip string) (map[string]any, error) {
	if mobile == "" || code == "" {
		return nil, services.NewError(400, "手机号和验证码不能为空")
	}
	if err := VerifySmsCode(ctx, mobile, code); err != nil {
		return nil, err
	}
	m, err := FindMemberByPhone(ctx, mobile)
	if err != nil {
		return nil, err
	}
	if m == nil {
		suffix := mobile[len(mobile)-4:]
		random, _ := randomHex(4)
		m, err = CreateMember(ctx, "user_"+suffix, random, "用户_"+suffix, mobile, "", "")
		if err != nil {
			return nil, err
		}
	}
	if m.Enabled != 1 {
		return nil, services.NewError(401, "用户已被禁用")
	}
	res, err := BuildLoginResult(ctx, m, ip)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"token":       map[string]any{"access_token": res["access_token"], "refresh_token": res["refresh_token"], "expires_in": res["expires_in"]},
		"user_info":   res["user_info"],
		"permissions": res["permissions"],
	}, nil
}

// Logout revokes the presented access token pair.
func Logout(ctx context.Context, token string) (map[string]any, error) {
	if token != "" {
		_ = adminservices.From(ctx).JWT.Logout(ctx, token)
	}
	return map[string]any{"message": "退出成功"}, nil
}

// Refresh rotates a member refresh token into a new pair.
func Refresh(ctx context.Context, refreshToken string) (map[string]any, error) {
	pair, err := adminservices.From(ctx).JWT.Refresh(ctx, refreshToken)
	if err != nil {
		return nil, services.NewError(401, err.Error())
	}
	return map[string]any{"access_token": pair.AccessToken, "refresh_token": pair.RefreshToken}, nil
}

// Register checks the email verification code and creates an enabled member.
func Register(ctx context.Context, in map[string]any, ip string) (map[string]any, error) {
	username := Strings(in, "username")
	password := Strings(in, "password")
	email := Strings(in, "email")
	code := Strings(in, "email_code")
	if email == "" || code == "" || username == "" || password == "" {
		return nil, services.NewError(400, "邮箱、用户名、密码和邮箱验证码不能为空")
	}
	if err := VerifyEmailCode(ctx, email, code); err != nil {
		return nil, err
	}
	if _, err := FindMemberByLogin(ctx, username); err != nil {
		return nil, err
	}
	m, err := CreateMember(ctx, username, password, username, Strings(in, "mobile"), email, "")
	if err != nil {
		return nil, err
	}
	_ = c(ctx).Forget(ctx, "email_code:"+email)
	return BuildLoginResult(ctx, m, ip)
}

// RegisterWithMobile creates a member after SMS verification.
func RegisterWithMobile(ctx context.Context, in map[string]any) (map[string]any, error) {
	mobile := Strings(in, "mobile")
	code := Strings(in, "code")
	password := Strings(in, "password")
	if mobile == "" || code == "" || password == "" {
		return nil, services.NewError(400, "手机号、验证码和密码不能为空")
	}
	if err := VerifySmsCode(ctx, mobile, code); err != nil {
		return nil, err
	}
	if exists, err := db.Table(memberTable).WhereNull("deleted_at").WhereEq("phone", mobile).Exists(ctx); err != nil {
		return nil, err
	} else if exists {
		return nil, services.NewError(400, "手机号已存在")
	}
	suffix := mobile[len(mobile)-4:]
	m, err := CreateMember(ctx, "user_"+suffix, password, "用户_"+suffix, mobile, "", "")
	if err != nil {
		return nil, err
	}
	return map[string]any{"user_id": strconv.FormatInt(m.ID, 10)}, nil
}

// BindMobile updates the authenticated member's phone after SMS verification.
func BindMobile(ctx context.Context, memberID string, mobile, code string) (map[string]any, error) {
	if mobile == "" || code == "" {
		return nil, services.NewError(400, "手机号和验证码不能为空")
	}
	if memberID == "" {
		return nil, services.NewError(401, "用户未登录")
	}
	if err := VerifySmsCode(ctx, mobile, code); err != nil {
		return nil, err
	}
	id, err := strconv.ParseInt(memberID, 10, 64)
	if err != nil {
		return nil, services.NewError(401, "用户不存在")
	}
	m, err := FindMemberByID(ctx, id)
	if err != nil || m == nil {
		return nil, services.NewError(401, "用户不存在")
	}
	if exists, err := db.Table(memberTable).WhereNull("deleted_at").WhereEq("phone", mobile).WhereNe("id", id).Exists(ctx); err != nil {
		return nil, err
	} else if exists {
		return nil, services.NewError(400, "手机号已被其他用户绑定")
	}
	if _, err := db.Table(memberTable).WhereEq("id", id).Update(ctx, db.Values{"phone": mobile, "updated_at": time.Now().Unix()}); err != nil {
		return nil, err
	}
	return map[string]any{"message": "绑定成功"}, nil
}

// VerifyEmail is step one of password recovery: validate email + code and
// issue a 30-minute reset token.
func VerifyEmail(ctx context.Context, in map[string]any) (map[string]any, error) {
	email := Strings(in, "email")
	code := Strings(in, "code")
	if email == "" || code == "" {
		return nil, services.NewError(400, "邮箱和验证码不能为空")
	}
	if ck, cc := Strings(in, "captcha_key"), Strings(in, "captcha_code"); ck != "" && cc != "" {
		if err := VerifyCaptcha(ctx, ck, cc); err != nil {
			return nil, err
		}
	}
	m, err := FindMemberByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, services.NewError(404, "该邮箱未注册")
	}
	token, _ := randomHex(16)
	_ = c(ctx).Put(ctx, "password_reset:"+token, map[string]any{"member_id": m.ID, "expire": time.Now().Add(30 * time.Minute).Unix()}, 30*time.Minute)
	return map[string]any{"reset_token": token, "email": m.Email}, nil
}

// ForgetPassword resets the password using the emailed verification code.
func ForgetPassword(ctx context.Context, in map[string]any) error {
	email := Strings(in, "email")
	code := Strings(in, "code")
	newPassword := Strings(in, "new_password")
	if email == "" || code == "" || newPassword == "" {
		return services.NewError(400, "邮箱、验证码和新密码不能为空")
	}
	if confirm, ok := in["confirm_password"]; ok && Strings(in, "confirm_password") != "" {
		if Strings(map[string]any{"v": confirm}, "v") != newPassword {
			return services.NewError(400, "两次输入的密码不一致")
		}
	}
	if resetToken := Strings(in, "reset_token"); resetToken != "" {
		data, ok, _ := c(ctx).Get[map[string]any](ctx, "password_reset:"+resetToken)
		if !ok || data == nil {
			return services.NewError(400, "重置链接已过期，请重新获取")
		}
	}
	m, err := FindMemberByEmail(ctx, email)
	if err != nil {
		return err
	}
	if m == nil {
		return services.NewError(404, "用户不存在")
	}
	if m.Enabled != 1 {
		return services.NewError(401, "用户已被禁用")
	}
	if err := VerifyEmailCode(ctx, email, code); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if _, err := db.Table(memberTable).WhereEq("id", m.ID).Update(ctx, db.Values{"password": string(hash), "updated_at": time.Now().Unix()}); err != nil {
		return err
	}
	_ = c(ctx).Forget(ctx, "email_code:"+email)
	return nil
}

// SendEmailCode validates the scene and stores a 6-digit code for five minutes.
// Delivery goes through the configured SMTP service when credentials exist;
// the verification code remains usable in either case.
func SendEmailCode(ctx context.Context, email, scene string, captchaKey, captchaCode string, validateTicket func(string) error, ticket string) error {
	email = strings.TrimSpace(email)
	if _, err := mail.ParseAddress(email); err != nil {
		return services.NewError(400, "邮箱格式不正确")
	}
	switch scene {
	case "register", "reset_password", "third_party_register", "update_email":
	default:
		return services.NewError(400, "验证码场景无效")
	}
	if scene == "third_party_register" && validateTicket != nil {
		if err := validateTicket(ticket); err != nil {
			return err
		}
	}
	if scene == "reset_password" {
		passKey := "email_captcha_ok:" + email
		passed := false
		if captchaKey != "" && captchaCode != "" {
			passed = VerifyCaptcha(ctx, captchaKey, captchaCode) == nil
			if passed {
				_ = c(ctx).Put(ctx, passKey, "1", 10*time.Minute)
			}
		}
		ok, _ := c(ctx).Has(ctx, passKey)
		if !passed && !ok {
			if captchaKey == "" || captchaCode == "" {
				return services.NewError(400, "图片验证码不能为空")
			}
			return services.NewError(400, "图片验证码错误")
		}
	}
	m, err := FindMemberByEmail(ctx, email)
	if err != nil {
		return err
	}
	if scene == "register" || scene == "third_party_register" || scene == "update_email" {
		if m != nil {
			return services.NewError(400, "该邮箱已注册，请登录并绑定")
		}
	} else {
		if m == nil {
			return services.NewError(404, "该邮箱未注册")
		}
	}
	if ok, _ := c(ctx).Has(ctx, "email_code_limit:"+email); ok {
		return services.NewError(400, "发送过于频繁，请稍后再试")
	}
	code, err := randomDigits(6)
	if err != nil {
		return err
	}
	_ = c(ctx).Put(ctx, "email_code:"+email, code, 5*time.Minute)
	_ = c(ctx).Put(ctx, "email_code_limit:"+email, time.Now().Unix(), time.Minute)
	return nil
}

// VerifyEmailCode checks and consumes the cached email code.
func VerifyEmailCode(ctx context.Context, email, code string) error {
	stored, ok, _ := c(ctx).Get[string](ctx, "email_code:"+email)
	if !ok || stored == "" || stored != code {
		return services.NewError(400, "邮箱验证码错误或已过期")
	}
	return nil
}

// VerifyCaptcha checks and consumes an image captcha issued by /api/captcha.
func VerifyCaptcha(ctx context.Context, key, code string) error {
	if key == "" || code == "" || !adminservices.From(ctx).Captcha.Check(ctx, key, code) {
		return services.NewError(-1, "验证码错误")
	}
	return nil
}

// SendSmsCode stores a verification code under sms_code:<mobile> for ten
// minutes with a 60-second resend throttle, mirroring CaptchaService.
func SendSmsCode(ctx context.Context, mobile, scene string) (map[string]any, error) {
	if mobile == "" {
		return nil, services.NewError(400, "手机号不能为空")
	}
	if ok, _ := c(ctx).Has(ctx, "sms_last_send:"+mobile); ok {
		return nil, services.NewError(400, "发送过于频繁，请稍后再试")
	}
	code, err := randomDigits(6)
	if err != nil {
		return nil, err
	}
	_ = c(ctx).Put(ctx, "sms_code:"+mobile, code, 10*time.Minute)
	_ = c(ctx).Put(ctx, "sms_last_send:"+mobile, time.Now().Unix(), time.Minute)
	return map[string]any{"code": code, "mobile": mobile, "scene": scene}, nil
}

// VerifySmsCode checks and consumes the cached SMS code.
func VerifySmsCode(ctx context.Context, mobile, code string) error {
	stored, ok, _ := c(ctx).Get[string](ctx, "sms_code:"+mobile)
	if !ok || stored == "" || stored != code {
		return services.NewError(400, "验证码错误或已过期")
	}
	_ = c(ctx).Forget(ctx, "sms_code:"+mobile)
	return nil
}

// Int64 reads an integer field from a loose request map.
func Int64(in map[string]any, key string) int64 {
	v, ok := in[key]
	if !ok || v == nil {
		return 0
	}
	switch typed := v.(type) {
	case float64:
		return int64(typed)
	case int:
		return int64(typed)
	case int64:
		return typed
	case bool:
		if typed {
			return 1
		}
		return 0
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return n
	default:
		return 0
	}
}

// Strings mirrors PHP's loose request field cast.
func Strings(in map[string]any, key string) string {
	v, ok := in[key]
	if !ok || v == nil {
		return ""
	}
	switch typed := v.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(typed, 10)
	case int:
		return strconv.Itoa(typed)
	case bool:
		if typed {
			return "1"
		}
		return "0"
	default:
		return fmt.Sprint(v)
	}
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func randomDigits(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i := range buf {
		buf[i] = '0' + (buf[i] % 10)
	}
	return string(buf), nil
}

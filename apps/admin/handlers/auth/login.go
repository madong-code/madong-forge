// Package auth serves the /auth/* endpoints: the login pipeline, captcha
// delivery, RSA key exchange, logout, site info, and the profile center.
// Handlers stay thin — the login pipeline lives in svcadmin.Login, and the
// response messages mirror the PHP controllers' Json::success strings.
package auth

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"go.laravel.com/cache"
	"go.laravel.com/web"
	"madong/apps/admin/services"
	svcadmin "madong/apps/admin/services/admin"
	"madong/core/foundation/envelope"
	"madong/core/foundation/rsa"
	"strings"
	"time"
)

// GetCaptchaOpenFlag answers GET /auth/get-captcha-open-flag: the captcha
// switch plus a fresh RSA key pair whose private half sits in the cache for
// 60 seconds (the login window).
func GetCaptchaOpenFlag(r *web.Request) *web.Response {
	publicKey, keyID, err := issueRSAKeyPair(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{
		"flag":       services.From(r.Context()).CaptchaEnabled,
		"key_id":     keyID,
		"public_key": publicKey,
	})
}

// PublicKey answers GET /auth/auth/public-key with the same key exchange,
// fields ordered the way the PHP original returns them.
func PublicKey(r *web.Request) *web.Response {
	publicKey, keyID, err := issueRSAKeyPair(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{
		"public_key": publicKey,
		"key_id":     keyID,
	})
}

// issueRSAKeyPair generates a 2048-bit pair and caches the private PEM
// under rsa_private_key_{key_id} for one minute.
func issueRSAKeyPair(ctx context.Context) (string, string, error) {
	privatePEM, publicPEM, err := rsa.GenerateKeys(2048)
	if err != nil {
		return "", "", err
	}

	id, err := newUUID()
	if err != nil {
		return "", "", err
	}

	keyID := md5hex(id)
	_ = cache.Put(ctx, "rsa_private_key_"+keyID, privatePEM, time.Minute)

	return publicPEM, keyID, nil
}

// Captcha answers GET /auth/captcha with {uuid, base64}.
func Captcha(r *web.Request) *web.Response {
	id, b64, err := services.From(r.Context()).Captcha.Generate(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]string{"uuid": id, "base64": b64})
}

// SendSms answers POST /auth/send-sms with {code, uid}; the code lands in
// the cache under the SMS prefix and rides in the response for dev
// convenience, like the PHP build.
func SendSms(r *web.Request) *web.Response {
	phone := inputString(r, "mobile_phone")
	if phone == "" {
		return envelope.FailMsg("手机号不能为空")
	}

	code, err := services.From(r.Context()).Captcha.GenerateSms(r.Context(), phone)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("验证码发送成功", map[string]string{"code": code, "uid": phone})
}

// Login answers POST /auth/login. The image captcha is only enforced when
// the switch is on AND grant_type is exactly 'default' (the PHP default
// spells it 'deafult', so the check is skipped without an explicit value —
// parity with the original). grant_type=sms validates the SMS code and
// resolves the account by phone.
func Login(r *web.Request) *web.Response {
	ctx := r.Context()
	svc := services.From(ctx)

	var in LoginInput
	if err := r.BindInto(&in); err != nil {
		return envelope.Fail(err)
	}
	NormalizeLogin(&in)
	if err := ValidateLogin(ctx, &in); err != nil {
		return envelope.Fail(err)
	}

	grantType := in.GrantType

	if svc.CaptchaEnabled && grantType == "default" {
		if !svc.Captcha.Check(ctx, in.UUID, in.Code) {
			return envelope.FailMsg("图片验证码错误！")
		}
	}

	userName := in.UserName
	if grantType == "sms" && in.MobilePhone != "" {
		if !svc.Captcha.CheckSms(ctx, in.MobilePhone, in.Code) {
			return envelope.FailMsg("手机验证码错误！")
		}

		admin, err := svcadmin.FindAdminByMobilePhone(ctx, in.MobilePhone)
		if err != nil {
			return envelope.FailMsg("当前手机未绑定用户！")
		}

		userName = admin.UserName
	}

	_, pair, err := svcadmin.Login(ctx, r.IP(), r.Header.Get("User-Agent"), svcadmin.LoginInput{
		UserName:    userName,
		Password:    in.Password,
		MobilePhone: in.MobilePhone,
		ClientType:  in.Type,
		GrantType:   grantType,
	})
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", pair)
}

// Logout answers POST /auth/logout: an absent or 'undefined' token still
// reads as success, a Bearer-prefixed token gets stripped, and the whole
// pair lands in the blacklist.
func Logout(r *web.Request) *web.Response {
	token := r.BearerToken()
	if token == "" {
		token = inputString(r, "token")
	}

	if token == "" || token == "undefined" {
		return envelope.SuccessMsg("ok", []any{})
	}

	if trimmed, ok := strings.CutPrefix(token, "Bearer "); ok {
		token = trimmed
		if token == "" || token == "undefined" {
			return envelope.SuccessMsg("ok", []any{})
		}
	}

	if err := services.From(r.Context()).JWT.Logout(r.Context(), token); err != nil {
		return envelope.FailMsg("退出登录失败，请重试")
	}

	return envelope.SuccessMsg("ok", []any{})
}

// ThirdPartyLogin answers POST /auth/third-party/login. The credentials
// arrive on the query string ($request->get in PHP) and are checked against
// the configured app secrets before a passwordless token is issued.
func ThirdPartyLogin(r *web.Request) *web.Response {
	ctx := r.Context()
	svc := services.From(ctx)

	query := r.URL.Query()
	acctID := query.Get("acct_id")
	appID := query.Get("app_id")
	appSecret := query.Get("app_secret")
	userName := query.Get("user_name")

	switch {
	case acctID != svc.ThirdPartyAcctID:
		return envelope.FailMsg("第三方应用不存在或已删除")
	case appID != svc.ThirdPartyAppID:
		return envelope.FailMsg("第三方应用ID错误")
	case appSecret != svc.ThirdPartyAppSecret:
		return envelope.FailMsg("第三方应用ID或密钥错误")
	}

	admin, err := svcadmin.FindAdminByName(ctx, userName)
	if err != nil {
		return envelope.Fail(err)
	}

	pair, err := svcadmin.ThirdPartyLogin(ctx, r.IP(), r.Header.Get("User-Agent"), userName, admin)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("登录成功", pair)
}

// SiteInfo answers GET /auth/site-info with the site_setting config row
// (group_code=default) plus the upload runtime info. A missing or
// undecodable row reads back as an empty list, like the PHP default.
func SiteInfo(r *web.Request) *web.Response {
	settings, err := svcadmin.SiteSettings(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", settings)
}

// SiteMode answers GET /site/mode; the Go port ships standalone only.
func SiteMode(*web.Request) *web.Response {
	return envelope.SuccessMsg("ok", map[string]string{"mode": "standalone"})
}

// --- small helpers shared by the auth handlers ---

// inputString reads a request value from the query string first, then the
// JSON body, matching the PHP input() helper.
func inputString(r *web.Request, key string) string {
	if value := r.URL.Query().Get(key); value != "" {
		return value
	}

	if r.Method == "GET" || r.Method == "HEAD" {
		return ""
	}

	var body map[string]any
	if err := r.BindInto(&body); err == nil {
		if value, ok := body[key].(string); ok {
			return value
		}
	}

	return ""
}

// md5hex renders the lowercase hex MD5 of text.
func md5hex(text string) string {
	sum := md5.Sum([]byte(text))
	return hex.EncodeToString(sum[:])
}

// newUUID renders an RFC 4122 v4 UUID string.
func newUUID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generating the uuid: %w", err)
	}

	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16]), nil
}

// Package auth serves the front-end /api/auth/* endpoints.
package auth

import (
	"go.laravel.com/web"
	"madong/apps/api/handlers"
	svcauth "madong/apps/api/services/auth"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
	"strings"
)

func respond(result map[string]any, err error) *web.Response {
	if err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.Success(result)
}

func respondMsg(msg string, result map[string]any, err error) *web.Response {
	if err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg(msg, result)
}

func respondResult(msg string, result any, err error) *web.Response {
	if err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg(msg, result)
}

// Login answers POST /api/auth/login.
func Login(r *web.Request) *web.Response {
	in := handlers.Input(r)
	username, password := handlers.Str(in, "username"), handlers.Str(in, "password")
	if username == "" {
		return envelope.FailMsg("用户名不能为空")
	}
	if len([]rune(username)) < 3 {
		return envelope.FailMsg("用户名长度不能少于3个字符")
	}
	if password == "" {
		return envelope.FailMsg("密码不能为空")
	}
	if len([]rune(password)) < 6 {
		return envelope.FailMsg("密码长度不能少于6个字符")
	}
	return respond(svcauth.Login(r.Context(), username, password, handlers.ClientIP(r)))
}

// LoginWithMobile answers POST /api/auth/login/mobile.
func LoginWithMobile(r *web.Request) *web.Response {
	in := handlers.Input(r)
	return respond(svcauth.LoginWithMobile(r.Context(), handlers.Str(in, "mobile"), handlers.Str(in, "code"), handlers.ClientIP(r)))
}

// Logout answers POST /api/auth/logout.
func Logout(r *web.Request) *web.Response {
	token := r.BearerToken()
	if token == "" {
		token = strings.TrimPrefix(r.URL.Query().Get("token"), "Bearer ")
	}
	return respond(svcauth.Logout(r.Context(), token))
}

// Refresh answers POST /api/auth/refresh.
func Refresh(r *web.Request) *web.Response {
	in := handlers.Input(r)
	token := handlers.Str(in, "refresh_token")
	if token == "" {
		token = r.Header.Get("X-Refresh-Token")
	}
	return respond(svcauth.Refresh(r.Context(), token))
}

// Register answers POST /api/auth/register.
func Register(r *web.Request) *web.Response {
	in := handlers.Input(r)
	username, password := handlers.Str(in, "username"), handlers.Str(in, "password")
	email, code := handlers.Str(in, "email"), handlers.Str(in, "email_code")
	if username == "" || len([]rune(username)) < 3 {
		return envelope.FailMsg("用户名不能为空或长度不能少于3个字符")
	}
	if password == "" || len([]rune(password)) < 6 {
		return envelope.FailMsg("密码不能为空或长度不能少于6个字符")
	}
	if email == "" || code == "" {
		return envelope.FailMsg("邮箱和邮箱验证码不能为空")
	}
	if ck, cc := handlers.Str(in, "captcha_key"), handlers.Str(in, "captcha_code"); ck != "" || cc != "" {
		if err := svcauth.VerifyCaptcha(r.Context(), ck, cc); err != nil {
			return envelope.FailMsg("验证码错误")
		}
	}
	return respond(svcauth.Register(r.Context(), in, handlers.ClientIP(r)))
}

// RegisterWithMobile answers POST /api/auth/register/mobile.
func RegisterWithMobile(r *web.Request) *web.Response {
	return respond(svcauth.RegisterWithMobile(r.Context(), handlers.Input(r)))
}

// BindMobile answers POST /api/auth/bind.
func BindMobile(r *web.Request) *web.Response {
	in := handlers.Input(r)
	return respond(svcauth.BindMobile(r.Context(), memberID(r), handlers.Str(in, "mobile"), handlers.Str(in, "code")))
}

// VerifyEmail answers POST /api/auth/verify-email.
func VerifyEmail(r *web.Request) *web.Response {
	return respond(svcauth.VerifyEmail(r.Context(), handlers.Input(r)))
}

// SendEmailCode answers POST /api/auth/send-email-code.
func SendEmailCode(r *web.Request) *web.Response {
	in := handlers.Input(r)
	purpose := handlers.Str(in, "purpose")
	if purpose == "" {
		purpose = "reset_password"
	}
	err := svcauth.SendEmailCode(r.Context(), handlers.Str(in, "email"), purpose,
		handlers.Str(in, "captcha_key"), handlers.Str(in, "captcha_code"),
		func(ticket string) error {
			return svcauth.ValidateRegisterTicket(r.Context(), ticket, r.Header.Get("X-Tenant-Id"))
		},
		handlers.Str(in, "ticket"))
	if err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("success", []any{})
}

// ForgetPassword answers POST /api/auth/forget-password.
func ForgetPassword(r *web.Request) *web.Response {
	if err := svcauth.ForgetPassword(r.Context(), handlers.Input(r)); err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("操作成功", []any{})
}

func memberID(r *web.Request) string { return jwt.UserID(r.Context()) }

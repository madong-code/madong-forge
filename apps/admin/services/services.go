// Package services wires the application-wide services: the JWT manager
// and the captcha service. Handlers and middleware read them with From.
package services

import (
	"context"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"madong/core/foundation/captcha"
	"madong/core/foundation/jwt"
	"time"
)

// Services holds the shared application services.
type Services struct {
	JWT     *jwt.Manager
	Captcha *captcha.Service

	// CaptchaEnabled mirrors config('core.captcha.app.enable'): the PHP
	// core tree has no captcha module, so the flag always reads false
	// there; the Go port keeps the switch on the environment instead.
	CaptchaEnabled bool

	// Third-party app credentials POST /auth/third-party/login validates
	// (config('app.acct_id'/'app_id'/'app_secret')).
	ThirdPartyAcctID    string
	ThirdPartyAppID     string
	ThirdPartyAppSecret string
}

// New builds the services from the environment.
func New(env *config.Env, app *laravel.App) Services {
	manager := jwt.NewManager(
		env.String("JWT_SECRET", ""),
		env.String("JWT_ISSUER", "webman"),
		time.Duration(env.Int("JWT_ACCESS_TTL", 7200))*time.Second,
		time.Duration(env.Int("JWT_REFRESH_TTL", 604800))*time.Second,
		jwt.NewStore(env.String("JWT_REDIS_PREFIX", "jwt:")),
	)

	expire := time.Duration(env.Int("CAPTCHA_EXPIRE", 300)) * time.Second

	return Services{
		JWT:                 manager,
		Captcha:             captcha.NewService(captcha.NewStore(expire)),
		CaptchaEnabled:      env.Bool("CAPTCHA_ENABLED", false),
		ThirdPartyAcctID:    env.String("APP_ACCT_ID", ""),
		ThirdPartyAppID:     env.String("APP_APP_ID", ""),
		ThirdPartyAppSecret: env.String("APP_APP_SECRET", ""),
	}
}

// Build returns the pointer value registered with laravel.Registrar.Services.
func Build(env *config.Env) *Services {
	built := New(env, nil)
	return &built
}

// From returns the services attached to the request context.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// Package services holds the front-end /api/* application services.
package services

import (
	"context"
	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
)

// Services carries the process-local cache backing verification codes,
// OAuth scenes and bind tickets (PHP Redis keys).
type Services struct {
	Cache *cache.Cache
}

var defaultCache = cache.New(cache.NewMemoryStore(), "api:")

// Error carries a PHP-style business error code (400 / 401 / 403 / 404 / 500).
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Code() int     { return e.Status }

// NewError builds a business error with an HTTP-style status code.
func NewError(status int, message string) error {
	return &Error{Status: status, Message: message}
}

// Build constructs the front-end services from the environment.
func Build(env *config.Env) *Services {
	prefix := "api:" + env.String("CACHE_PREFIX", "")
	return &Services{Cache: cache.New(cache.NewMemoryStore(), prefix)}
}

// From returns the services attached to the request context, falling back
// to a shared default cache when called outside the HTTP application.
func From(ctx context.Context) (s *Services) {
	defer func() {
		if recover() != nil {
			s = &Services{Cache: defaultCache}
		}
	}()
	return laravel.ServicesOf[*Services](ctx)
}

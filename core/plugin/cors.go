package plugin

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/rs/cors"
	"go.laravel.com/web"
)

// CORSRuleRegistration declares a plugin's CORS policy for its URL patterns.
// Paths use the same wildcard syntax as web.Request.Is (e.g. "api/ai/*").
// Requests matching a rule get that rule's own CORS headers; the host does not
// need to know the plugin's paths or headers in advance.
type CORSRuleRegistration struct {
	Paths            []string
	AllowedOrigins   []string
	AllowedMethods   []string
	AllowedHeaders   []string
	ExposedHeaders   []string
	AllowCredentials bool
	MaxAge           time.Duration
}

// CORSMiddleware wraps the root HTTP handler with the compiled-in plugin CORS
// rules. It is mounted once by bootstrap.WrapHandler ahead of the Laravel
// application and raw plugin handlers.
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := &web.Request{Request: r}
		for _, rule := range CORSRules() {
			if len(rule.Paths) == 0 || !req.Is(rule.Paths...) {
				continue
			}
			handler := corsFor(rule)
			preflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
			handler.HandlerFunc(w, r)
			if preflight {
				return
			}
			break
		}
		next.ServeHTTP(w, r)
	})
}

var pluginCORSHandlers sync.Map

func corsFor(rule CORSRuleRegistration) *cors.Cors {
	key := fmt.Sprintf("%v|%v|%v|%v|%v|%t|%d",
		rule.Paths, rule.AllowedOrigins, rule.AllowedMethods, rule.AllowedHeaders,
		rule.ExposedHeaders, rule.AllowCredentials, rule.MaxAge)
	if cached, ok := pluginCORSHandlers.Load(key); ok {
		return cached.(*cors.Cors)
	}

	opts := cors.Options{
		AllowedOrigins:   rule.AllowedOrigins,
		AllowedMethods:   rule.AllowedMethods,
		AllowedHeaders:   rule.AllowedHeaders,
		ExposedHeaders:   rule.ExposedHeaders,
		AllowCredentials: rule.AllowCredentials,
		MaxAge:           int(rule.MaxAge / time.Second),
	}
	if len(opts.AllowedOrigins) == 0 {
		opts.AllowedOrigins = []string{"*"}
	}
	if len(opts.AllowedMethods) == 0 {
		opts.AllowedMethods = []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions}
	}
	if len(opts.AllowedHeaders) == 0 {
		opts.AllowedHeaders = []string{"*"}
	}

	built := cors.New(opts)
	if cached, _ := pluginCORSHandlers.LoadOrStore(key, built); cached != nil {
		return cached.(*cors.Cors)
	}
	return built
}

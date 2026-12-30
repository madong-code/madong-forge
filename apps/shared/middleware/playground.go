package middleware

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"go.laravel.com/web"
	"madong/apps/admin/services"
	appconfig "madong/config"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
	"madong/core/foundation/sse"
)

// Playground is the demo/sandbox guard ported from the PHP PlaygroundTrait:
// when PLAYGROUND_ENABLE is true, mutating requests on sensitive routes are
// rejected unless the caller is in playground.bypass_uids. It is disabled by
// default: an unset environment variable keeps it off.
type Playground struct{}

type playgroundMatcher struct {
	mu       sync.Mutex
	source   *appconfig.PlaygroundConfig
	compiled map[string]*regexp.Regexp
}

var playgroundRegex = &playgroundMatcher{compiled: map[string]*regexp.Regexp{}}

func (m *playgroundMatcher) match(cfg *appconfig.PlaygroundConfig, pattern, path string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.source != cfg {
		m.source = cfg
		m.compiled = map[string]*regexp.Regexp{}
	}
	re, ok := m.compiled[pattern]
	if !ok {
		compiled, err := regexp.Compile("^" + pattern + "$")
		if err != nil {
			compiled = nil
		}
		re = compiled
		m.compiled[pattern] = re
	}
	return re != nil && re.MatchString(path)
}

// playgroundRestricted reports whether path+method hits a restricted rule.
// Global methods apply to playground.routes; playground.route_methods carry
// their own per-route method lists (covering GET actions such as the SSE
// terminal and plugin install/uninstall).
func playgroundRestricted(cfg *appconfig.PlaygroundConfig, path, method string) bool {
	if cfg == nil {
		return false
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	for _, pattern := range cfg.Routes {
		if !playgroundRegex.match(cfg, pattern, path) {
			continue
		}
		for _, m := range cfg.Methods {
			if strings.EqualFold(strings.TrimSpace(m), method) {
				return true
			}
		}
	}
	for pattern, methods := range cfg.RouteMethods {
		if !playgroundRegex.match(cfg, pattern, path) {
			continue
		}
		for _, m := range methods {
			if strings.EqualFold(strings.TrimSpace(m), method) {
				return true
			}
		}
	}
	return false
}

// playgroundBypass reports whether uid may bypass playground restrictions.
func playgroundBypass(cfg *appconfig.PlaygroundConfig, uid int64) bool {
	for _, allowed := range cfg.BypassUIDs {
		if allowed == uid {
			return true
		}
	}
	return false
}

// playgroundToken extracts the access token the way JWTAuth does.
func playgroundToken(r *web.Request) string {
	if token := r.BearerToken(); token != "" {
		return token
	}
	if r.URL == nil {
		return ""
	}
	return strings.TrimPrefix(r.URL.Query().Get("token"), "Bearer ")
}

// playgroundUserID resolves the verified user id from the request. It returns
// 0 when the token is missing or invalid: such requests fall through so
// JWTAuth keeps returning 401 instead of the demo message.
func playgroundUserID(r *web.Request) int64 {
	if uid := jwt.UserID(r.Context()); uid != "" {
		if id, err := strconv.ParseInt(uid, 10, 64); err == nil && id != 0 {
			return id
		}
	}
	token := playgroundToken(r)
	if token == "" {
		return 0
	}
	svc := safeAdminServices(r)
	if svc == nil {
		return 0
	}
	claims, err := svc.JWT.Verify(r.Context(), token)
	if err != nil {
		return 0
	}
	id, err := strconv.ParseInt(claims.ID, 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func safeAdminServices(r *web.Request) (svc *services.Services) {
	defer func() {
		if recover() != nil {
			svc = nil
		}
	}()
	return services.From(r.Context())
}

// isPlaygroundSSE mirrors the PHP SseHelper::isSseRequest detection: the
// Accept header, known stream paths, or sse/stream query flags.
func isPlaygroundSSE(r *web.Request) bool {
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		return true
	}
	if r.URL != nil {
		path := strings.TrimSuffix(r.URL.Path, "/")
		if path == "/adminapi/terminal" || strings.HasPrefix(path, "/adminapi/terminal/") {
			return true
		}
		if q := r.URL.Query(); q.Get("sse") == "1" || q.Get("sse") == "true" ||
			q.Get("stream") == "1" || q.Get("stream") == "true" {
			return true
		}
	}
	return false
}

// playgroundBlockResponse renders the rejection: an SSE error frame for stream
// requests (so EventSource closes cleanly), otherwise the standard envelope.
func playgroundBlockResponse(r *web.Request, message string) *web.Response {
	if isPlaygroundSSE(r) {
		uuid := ""
		if r.URL != nil {
			uuid = r.URL.Query().Get("uuid")
		}
		frame, err := sse.Error(message, nil, uuid, nil, nil).Frame()
		if err != nil {
			frame = []byte("event: error\ndata: {\"error\":\"JSON encode error\"}\n\n")
		}
		header := http.Header{}
		header.Set("Content-Type", "text/event-stream; charset=utf-8")
		header.Set("Cache-Control", "no-cache")
		header.Set("X-Accel-Buffering", "no")
		return &web.Response{Status: http.StatusOK, Header: header, Body: frame}
	}
	return envelope.FailMsg(message)
}

// Handle implements web.Middleware. It runs globally and only inspects the
// request path, method and bearer token; anonymous or invalid tokens fall
// through so JWTAuth keeps returning 401 on protected routes, mirroring the
// PHP order (playground check after AccessTokenMiddleware verification).
func (Playground) Handle(r *web.Request, next web.Next) *web.Response {
	cfg := appconfig.Get().Playground
	if !cfg.Enabled() || r == nil || r.Request == nil || r.URL == nil {
		return next(r)
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "" {
		path = "/"
	}
	if !playgroundRestricted(&cfg, path, r.Method) {
		return next(r)
	}
	uid := playgroundUserID(r)
	if uid == 0 || playgroundBypass(&cfg, uid) {
		return next(r)
	}
	return playgroundBlockResponse(r, cfg.Message)
}

package middleware

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
)

// rateRestrictionRow mirrors sys_rate_restrictions (no match_type column).
type rateRestrictionRow struct {
	ID        int64   `db:"id"`
	Name      *string `db:"name"`
	Enabled   int64   `db:"enabled"`
	Priority  *int64  `db:"priority"`
	IP        *string `db:"ip"`
	Methods   *string `db:"methods"`
	Path      *string `db:"path"`
	Message   *string `db:"message"`
	StartTime *int64  `db:"start_time"`
	EndTime   *int64  `db:"end_time"`
}

// rateLimiterRow mirrors sys_rate_limiter (includes match_type and limits).
type rateLimiterRow struct {
	ID         int64   `db:"id"`
	Name       *string `db:"name"`
	Enabled    int64   `db:"enabled"`
	Priority   *int64  `db:"priority"`
	MatchType  *string `db:"match_type"`
	IP         *string `db:"ip"`
	Methods    *string `db:"methods"`
	Path       *string `db:"path"`
	LimitType  *string `db:"limit_type"`
	LimitValue *int64  `db:"limit_value"`
	TTL        *int64  `db:"ttl"`
	Message    *string `db:"message"`
}

// gatewayRule is the normalized rule used by the matching logic.
type gatewayRule struct {
	name      string
	ip        string
	methods   string
	path      string
	matchType string
	limitType string
	limit     int64
	ttl       int64
	message   string
	startTime int64
	endTime   int64
}

type gatewayState struct {
	mu           sync.Mutex
	restrictions []gatewayRule
	limiters     []gatewayRule
	loadedAt     time.Time
	hits         map[string]gatewayHit
}

type gatewayHit struct {
	count   int64
	expires time.Time
}

var gateway = &gatewayState{hits: make(map[string]gatewayHit)}

// InvalidateGatewayRules forces the next request to reload gateway rules from
// the database (for example after a rule is created, edited, or deleted).
func InvalidateGatewayRules() {
	gateway.mu.Lock()
	defer gateway.mu.Unlock()
	gateway.loadedAt = time.Time{}
}

// RateLimiter enforces sys_rate_restrictions (IP/path blacklist) and
// sys_rate_limiter (per-IP request throttling) on every non-static request,
// matching PHP's RateLimiterMiddleware.
type RateLimiter struct{}

func (RateLimiter) Handle(r *web.Request, next web.Next) *web.Response {
	if r.URL == nil || r.Method == http.MethodOptions {
		return next(r)
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "" || path == "/" ||
		strings.HasPrefix(path, "/upload/") || strings.HasPrefix(path, "/install/") {
		return next(r)
	}

	ctx := r.Context()
	restrictions, limiters, err := loadGatewayRules(ctx)
	if err != nil || (len(restrictions) == 0 && len(limiters) == 0) {
		return next(r)
	}

	ip := r.IP()
	method := r.Method
	now := time.Now().Unix()

	for _, rule := range restrictions {
		if !gatewayRuleMatches(rule, path, method, ip, now) {
			continue
		}
		msg := rule.message
		if msg == "" {
			msg = "拒绝访问"
		}
		return envelope.FailCode(envelope.CodeForbidden, msg)
	}

	for _, rule := range limiters {
		if !gatewayRuleMatches(rule, path, method, ip, now) {
			continue
		}
		if rule.limit <= 0 {
			continue
		}
		ttl := rule.ttl
		if ttl <= 0 {
			ttl = 1
		}
		key := ip + "|" + method + "|" + path + "|" + rule.name
		count := gateway.increment(key, time.Duration(ttl)*time.Second)
		if count > rule.limit {
			msg := rule.message
			if msg == "" {
				msg = "请求过于频繁，请稍后再试"
			}
			return envelope.FailCode(envelope.CodeForbidden, msg)
		}
		break
	}

	return next(r)
}

func loadGatewayRules(ctx context.Context) ([]gatewayRule, []gatewayRule, error) {
	gateway.mu.Lock()
	defer gateway.mu.Unlock()

	if !gateway.loadedAt.IsZero() && time.Since(gateway.loadedAt) < 2*time.Second {
		return gateway.restrictions, gateway.limiters, nil
	}

	restrictionRows, err := db.Table("sys_rate_restrictions").WhereEq("enabled", 1).
		OrderByDesc("priority").OrderByDesc("id").Get[rateRestrictionRow](ctx)
	if err != nil {
		return nil, nil, err
	}
	limiterRows, err := db.Table("sys_rate_limiter").WhereEq("enabled", 1).
		OrderByDesc("priority").OrderByDesc("id").Get[rateLimiterRow](ctx)
	if err != nil {
		return nil, nil, err
	}

	restrictions := make([]gatewayRule, 0, len(restrictionRows))
	for _, row := range restrictionRows {
		restrictions = append(restrictions, gatewayRule{
			name:      strPtr(row.Name),
			ip:        strPtr(row.IP),
			methods:   strPtr(row.Methods),
			path:      strPtr(row.Path),
			message:   strPtr(row.Message),
			startTime: int64Value(row.StartTime),
			endTime:   int64Value(row.EndTime),
		})
	}
	limiters := make([]gatewayRule, 0, len(limiterRows))
	for _, row := range limiterRows {
		name := strPtr(row.Name)
		limitType := strPtr(row.LimitType)
		if limitType == "user" {
			name += ":user"
		}
		limiters = append(limiters, gatewayRule{
			name:      name,
			ip:        strPtr(row.IP),
			methods:   strPtr(row.Methods),
			path:      strPtr(row.Path),
			matchType: strPtr(row.MatchType),
			limitType: limitType,
			limit:     int64Value(row.LimitValue),
			ttl:       int64Value(row.TTL),
			message:   strPtr(row.Message),
		})
	}

	gateway.restrictions = restrictions
	gateway.limiters = limiters
	gateway.loadedAt = time.Now()
	gateway.pruneHits(time.Now())
	return restrictions, limiters, nil
}

func (s *gatewayState) increment(key string, ttl time.Duration) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	hit, ok := s.hits[key]
	if !ok || !now.Before(hit.expires) {
		hit = gatewayHit{count: 1, expires: now.Add(ttl)}
	} else {
		hit.count++
	}
	s.hits[key] = hit
	return hit.count
}

func (s *gatewayState) pruneHits(now time.Time) {
	for key, hit := range s.hits {
		if !now.Before(hit.expires) {
			delete(s.hits, key)
		}
	}
}

func gatewayRuleMatches(rule gatewayRule, path, method, ip string, now int64) bool {
	if rule.ip != "" && rule.ip != ip {
		return false
	}
	if rule.methods != "" && rule.methods != "*" && rule.methods != method {
		return false
	}
	if !gatewayMatchPath(rule.path, path, rule.matchType) {
		return false
	}
	if rule.startTime > 0 && now < rule.startTime {
		return false
	}
	if rule.endTime > 0 && now > rule.endTime {
		return false
	}
	return true
}

func gatewayMatchPath(rulePath, requestPath, matchType string) bool {
	rulePath = strings.TrimSuffix(strings.TrimSpace(rulePath), "/")
	requestPath = strings.TrimSuffix(strings.TrimSpace(requestPath), "/")
	if rulePath == "" {
		return false
	}

	if matchType == "regex" {
		matched, _ := regexp.MatchString("^"+rulePath+"$", requestPath)
		return matched
	}

	// Accept both "/adminapi/..." and "adminapi/..." in rule definitions.
	rulePath = strings.TrimPrefix(rulePath, "/")
	requestPath = strings.TrimPrefix(requestPath, "/")

	if matchType == "wildcard" {
		pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(rulePath), `\*`, ".*") + "$"
		matched, _ := regexp.MatchString(pattern, requestPath)
		return matched
	}

	return rulePath == requestPath
}

func strPtr(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func int64Value(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

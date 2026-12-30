// Package routes archives the front-end /api/* route table by domain and
// provides the dispatcher mounted by apps/api.
package routes

import (
	"strings"

	"go.laravel.com/web"
)

type routeTarget struct {
	method   string
	path     string
	segments []string
	anon     bool
	handler  web.Handler
}

// FrontendRoute describes one registered /api/* endpoint for route-contract
// checks against PHP app/api/controller.
type FrontendRoute struct {
	Method string
	Path   string
	Anon   bool
}

var domainTargets []routeTarget

// addRoute registers one /api/* endpoint ported from PHP app/api/controller.
func addRoute(method, path string, anon bool, handler web.Handler) {
	segments := strings.Split(strings.Trim(strings.TrimPrefix(path, "/api/"), "/"), "/")
	domainTargets = append(domainTargets, routeTarget{
		method: method, path: path, segments: segments, anon: anon, handler: handler,
	})
}

// FrontendRoutes returns every registered /api/* endpoint.
func FrontendRoutes() []FrontendRoute {
	out := make([]FrontendRoute, 0, len(domainTargets))
	for _, t := range domainTargets {
		out = append(out, FrontendRoute{Method: t.method, Path: t.path, Anon: t.anon})
	}
	return out
}

// MatchFrontendRoute resolves a concrete /api/* request to its registered
// route template. Path parameters lose to static segments by score.
func MatchFrontendRoute(method, path string) (string, bool) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(path, "/api/"), "/"), "/")
	best, _ := matchParts(method, parts)
	if best == nil {
		return "", false
	}
	return best.path, true
}

func matchParts(method string, parts []string) (*routeTarget, map[string]string) {
	var best *routeTarget
	bestScore := -1
	var bestParams map[string]string

	for i := range domainTargets {
		target := &domainTargets[i]
		if target.method != method || len(target.segments) != len(parts) {
			continue
		}
		params := map[string]string{}
		score := 0
		matched := true
		for j, segment := range target.segments {
			if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
				params[strings.Trim(segment, "{}")] = parts[j]
				continue
			}
			if segment != parts[j] {
				matched = false
				break
			}
			score++
		}
		if matched && score > bestScore {
			best = target
			bestScore = score
			bestParams = params
		}
	}
	return best, bestParams
}

func init() {
	registerAuthRoutes()
	registerMemberRoutes()
	registerSiteRoutes()
	registerSystemRoutes()
	registerUploadRoutes()
}

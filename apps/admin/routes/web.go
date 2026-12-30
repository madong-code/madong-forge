package routes

import (
	"go.laravel.com/web"
	webdomain "madong/apps/admin/handlers/web"
	"madong/apps/shared/middleware"
	"madong/core/foundation/envelope"
	"strings"
)

type webRouteTarget struct {
	method   string
	segments []string
	perm     string
	handler  web.Handler
}

var webTargets = []webRouteTarget{
	{"GET", []string{"web", "site-config", "third-party"}, "web:site:read", webdomain.ThirdPartyConfig},
	{"POST", []string{"web", "site-config", "third-party"}, "web:site:update", webdomain.ThirdPartyConfigSave},
	{"GET", []string{"web", "link"}, "web:link:list", webdomain.LinkIndex},
	{"POST", []string{"web", "link"}, "web:link:create", webdomain.LinkStore},
	{"GET", []string{"web", "link", "{id}"}, "web:link:read", webdomain.LinkShow},
	{"PUT", []string{"web", "link", "{id}"}, "web:link:update", webdomain.LinkUpdate},
	{"DELETE", []string{"web", "link", "{id}"}, "web:link:delete", webdomain.LinkDestroy},
	{"GET", []string{"web", "menu"}, "web:menu:list", webdomain.MenuIndex},
	{"POST", []string{"web", "menu"}, "web:menu:create", webdomain.MenuStore},
	{"DELETE", []string{"web", "menu"}, "web:menu:delete", webdomain.MenuDestroy},
	{"GET", []string{"web", "menu", "{id}"}, "web:menu:read", webdomain.MenuShow},
	{"PUT", []string{"web", "menu", "{id}"}, "web:menu:update", webdomain.MenuUpdate},
	{"GET", []string{"web", "site-config"}, "web:site:read", webdomain.SiteConfig},
	{"POST", []string{"web", "site-config"}, "web:site:update", webdomain.SiteConfigSave},
}

// WebDispatch resolves the /web/{rest...} catch-all against the site
// configuration table, setting path parameters before applying permissions.
func WebDispatch(r *web.Request) *web.Response {
	parts := []string{"web"}
	if rest := strings.Trim(r.PathValue("rest"), "/"); rest != "" {
		parts = append(parts, strings.Split(rest, "/")...)
	}
	for _, target := range webTargets {
		if target.method != r.Method || len(target.segments) != len(parts) {
			continue
		}
		params := map[string]string{}
		matched := true
		for i, segment := range target.segments {
			if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
				params[strings.Trim(segment, "{}")] = parts[i]
				continue
			}
			if segment != parts[i] {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		for name, value := range params {
			r.SetPathValue(name, value)
		}
		if target.perm != "" {
			return (middleware.Permission{Codes: []string{target.perm}}).Handle(r, func(*web.Request) *web.Response {
				return target.handler(r)
			})
		}
		return target.handler(r)
	}

	return envelope.FailMsg("接口不存在")
}

package routes

import handlersite "madong/apps/api/handlers/site"

// registerSiteRoutes registers the 8 /api/site/* endpoints.
func registerSiteRoutes() {
	addRoute("GET", "/api/site/ads", true, handlersite.Ads)
	addRoute("GET", "/api/site/ads/info", true, handlersite.AdsInfo)
	addRoute("GET", "/api/site/link", true, handlersite.Links)
	addRoute("GET", "/api/site/link/all", true, handlersite.AllLinks)
	addRoute("POST", "/api/site/link/apply", true, handlersite.ApplyLink)
	addRoute("GET", "/api/site/nav-config", true, handlersite.NavConfig)
	addRoute("GET", "/api/site/site-config", true, handlersite.SiteConfig)
	addRoute("GET", "/api/site/site-data", true, handlersite.SiteData)
}

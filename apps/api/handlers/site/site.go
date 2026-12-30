// Package site serves the front-end /api/site/* endpoints.
package site

import (
	"go.laravel.com/web"
	"madong/apps/api/handlers"
	svcsite "madong/apps/api/services/site"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
)

func respond(msg string, data any, err error) *web.Response {
	if err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg(msg, data)
}

// Ads answers GET /api/site/ads.
func Ads(r *web.Request) *web.Response {
	data, err := svcsite.Ads(r.Context())
	return respond("获取成功", data, err)
}

// AdsInfo answers GET /api/site/ads/info (deprecated alias of Ads).
func AdsInfo(r *web.Request) *web.Response {
	return Ads(r)
}

// Links answers GET /api/site/link.
func Links(r *web.Request) *web.Response {
	in := handlers.Input(r)
	typ := handlers.Str(in, "type")
	if typ == "" {
		typ = "footer"
	}
	data, err := svcsite.Links(r.Context(), typ)
	return respond("获取成功", data, err)
}

// AllLinks answers GET /api/site/link/all.
func AllLinks(r *web.Request) *web.Response {
	data, err := svcsite.Links(r.Context(), "")
	return respond("获取成功", data, err)
}

// ApplyLink answers POST /api/site/link/apply.
func ApplyLink(r *web.Request) *web.Response {
	if err := svcsite.ApplyLink(r.Context(), handlers.Input(r)); err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("申请成功，等待审核", nil)
}

// SiteConfig answers GET /api/site/site-config.
func SiteConfig(r *web.Request) *web.Response {
	return envelope.SuccessMsg("获取成功", svcsite.SiteConfig(r.Context()))
}

// SiteData answers GET /api/site/site-data.
func SiteData(r *web.Request) *web.Response {
	data, err := svcsite.SiteData(r.Context(), jwt.UserID(r.Context()))
	return respond("获取成功", data, err)
}

// NavConfig answers GET /api/site/nav-config.
func NavConfig(r *web.Request) *web.Response {
	data, err := svcsite.NavConfig(r.Context())
	return respond("获取成功", data, err)
}

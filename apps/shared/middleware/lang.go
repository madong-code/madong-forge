package middleware

import (
	"encoding/json"
	"go.laravel.com/web"
	corelang "madong/core/lang"
	"strings"
)

// Lang resolves the request locale from Accept-Language and stores it on the
// request context before authentication and permission checks run. It also
// localizes known envelope messages on JSON responses when a non-default locale
// is requested, leaving default-locale replies byte-for-byte unchanged.
type Lang struct{}

// Handle implements web.Middleware.
func (Lang) Handle(r *web.Request, next web.Next) *web.Response {
	locale := corelang.DetectLocale(r)
	res := next(r.WithContext(corelang.WithLocale(r.Context(), locale)))
	localizeResponse(res, locale)

	return res
}

func localizeResponse(res *web.Response, locale string) {
	if res == nil || locale == "" || locale == corelang.DefaultLocale() || len(res.Body) == 0 {
		return
	}
	if contentType := res.Header.Get("Content-Type"); contentType != "" &&
		!strings.HasPrefix(contentType, "application/json") {
		return
	}

	var envelope map[string]json.RawMessage
	if json.Unmarshal(res.Body, &envelope) != nil {
		return
	}
	rawMsg, ok := envelope["msg"]
	if !ok {
		return
	}
	var msg string
	if json.Unmarshal(rawMsg, &msg) != nil {
		return
	}
	localized := corelang.LocalizeMessage(locale, msg)
	if localized == msg {
		return
	}
	replacement, err := json.Marshal(localized)
	if err != nil {
		return
	}
	envelope["msg"] = replacement
	if body, err := json.Marshal(envelope); err == nil {
		res.Body = body
	}
}

package message

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svcmsg "madong/apps/admin/services/content/message"
	"madong/core/foundation/envelope"
	"strings"
)

// SubscribeMine answers GET /content/message/subscribe: definitions grouped
// with their category, preferred template content, and the user's subscription
// flag. sys_message_subscribe is an opt-out table, so a missing row means
// is_subscribed=true.
func SubscribeMine(r *web.Request) *web.Response {
	page, limit := content.PageLimit(r, 15)
	keyword := strings.TrimSpace(content.ParamString(r, "keyword"))
	data, err := svcmsg.SubscribeMine(r.Context(), content.UserID(r), page, limit, keyword)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.Success(data)
}

// SubscribeBatchSet answers POST /content/message/subscribe/batch-set:
// is_subscribed=true removes the opt-out row; false creates one.
func SubscribeBatchSet(r *web.Request) *web.Response {
	settings, _ := content.Param(r, "settings").([]any)
	if err := svcmsg.SubscribeBatchSet(r.Context(), content.UserID(r), settings); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", nil)
}

// SubscribeInit answers POST /content/message/subscribe/init (the PHP
// initUserSubscriptions is a no-op: subscriptions default to enabled).
func SubscribeInit(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", nil)
}

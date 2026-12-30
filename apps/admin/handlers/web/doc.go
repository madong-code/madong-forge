// Package web serves the adminapi /web/* domain: friend links, front-end
// menus, site settings and third-party login settings. It mirrors the PHP
// handlers/web/{LinkController,MenuController,SiteConfigController}
// and their service layer.
//
// Endpoint -> required permission codes (all endpoints require JWT access
// token + permission; none carries #[AllowAnonymous]):
//
//	GET    /web/link                     web:link:list
//	POST   /web/link                     web:link:create
//	GET    /web/link/{id}                web:link:read
//	PUT    /web/link/{id}                web:link:update
//	DELETE /web/link/{id}                web:link:delete
//	GET    /web/menu                     web:menu:list
//	POST   /web/menu                     web:menu:create
//	DELETE /web/menu                     web:menu:delete
//	GET    /web/menu/{id}                web:menu:read
//	PUT    /web/menu/{id}                web:menu:update
//	GET    /web/site-config              web:site:read
//	POST   /web/site-config              web:site:update
//	GET    /web/site-config/third-party  web:site:read
//	POST   /web/site-config/third-party  web:site:update
package web

import (
	"context"
	"encoding/json"
	"go.laravel.com/web"
	svcweb "madong/apps/admin/services/web"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
	"strconv"
	"strings"
)

// jsonValue carries a JSON column (web_menu.extra) so it scans from the
// database as text and serializes back as decoded JSON, like Eloquent's
// 'json' cast.
type jsonValue struct {
	raw string
}

func (v *jsonValue) Scan(src any) error {
	switch typed := src.(type) {
	case nil:
		v.raw = ""
	case []byte:
		v.raw = string(typed)
	case string:
		v.raw = typed
	default:
		v.raw = toString(typed)
	}

	return nil
}

func (v jsonValue) MarshalJSON() ([]byte, error) {
	trimmed := strings.TrimSpace(v.raw)
	if trimmed == "" {
		return []byte("null"), nil
	}
	if json.Valid([]byte(trimmed)) {
		return []byte(trimmed), nil
	}

	return json.Marshal(v.raw)
}

// fetchConfigMap reads one enabled sys_config row by code (+group) with its
// JSON content decoded, mirroring ConfigService::config.
func fetchConfigMap(ctx context.Context, code, groupCode string) (map[string]any, bool) {
	return svcweb.FetchConfigMap(ctx, code, groupCode)
}

// saveConfigMap upserts one sys_config row by code (+group), mirroring
// ConfigService::update (whole content rewrite).
func saveConfigMap(ctx context.Context, r *web.Request, code, groupCode, name string, content map[string]any) error {
	uid, ok := currentUserID(r)
	return svcweb.SaveConfigMap(ctx, uid, ok, code, groupCode, name, content)
}

// currentUserID parses the verified user ID out of the claims.
func currentUserID(r *web.Request) (int64, bool) {
	uid, err := strconv.ParseInt(jwt.UserID(r.Context()), 10, 64)
	if err != nil || uid == 0 {
		return 0, false
	}

	return uid, true
}

// asBool mirrors the PHP truthiness table used by the config services.
func asBool(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != "" && v != "0"
	case float64:
		return v != 0
	case int:
		return v != 0
	case int64:
		return v != 0
	case json.Number:
		s := v.String()
		return s != "" && s != "0"
	default:
		return true
	}
}

// asBoolLoose mirrors the PHP in_array strict set [1,'1','true','on','yes'].
func asBoolLoose(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "1" || v == "true" || v == "on" || v == "yes"
	case float64:
		return v == 1
	case int:
		return v == 1
	case int64:
		return v == 1
	case json.Number:
		return v.String() == "1"
	default:
		return false
	}
}

// asInt mirrors the PHP (int) cast over decoded JSON values.
func asInt(value any) int64 {
	switch v := value.(type) {
	case nil:
		return 0
	case bool:
		if v {
			return 1
		}
		return 0
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0
		}
		return int64(number)
	case float64:
		return int64(v)
	case int:
		return int64(v)
	case int64:
		return v
	case json.Number:
		number, err := v.Float64()
		if err != nil {
			return 0
		}
		return int64(number)
	default:
		return 0
	}
}

// asString mirrors the PHP (string) cast over decoded JSON values.
func asString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "1"
		}
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(v, 10)
	case json.Number:
		return v.String()
	default:
		buf, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(buf)
	}
}

func toString(value any) string { return asString(value) }

// truncateRunes trims and caps a string by rune count, like mb_substr(trim()).
func truncateRunes(value string, max int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > max {
		return string(runes[:max])
	}

	return value
}

// failMsg renders a user-facing validation failure.
func failMsg(msg string) *web.Response {
	return envelope.FailMsg(msg)
}

// isUniqueName reports whether name is unused on the table, ignoring id.
func isUniqueName(ctx context.Context, table, name string, ignoreID int64) (bool, error) {
	return svcweb.IsUniqueName(ctx, table, name, ignoreID)
}

// enum label maps (PHP app/enum/common and app/enum/web).
func enabledLabel(v int64) string {
	if v == 1 {
		return "启用"
	}
	if v == 0 {
		return "禁用"
	}
	return "未知"
}

func yesNoLabel(v int64) string {
	if v == 1 {
		return "是"
	}
	if v == 0 {
		return "否"
	}
	return "未知"
}

func targetLabel(v int64) string {
	switch v {
	case 1:
		return "当前窗口"
	case 2:
		return "新窗口"
	default:
		return "未知"
	}
}

func menuTypeLabel(v int64) string {
	switch v {
	case 1:
		return "目录"
	case 2:
		return "导航菜单"
	case 3:
		return "外部链接"
	case 4:
		return "单页面"
	default:
		return "未知"
	}
}

func menuCategoryLabel(v int64) string {
	switch v {
	case 1:
		return "导航菜单"
	case 2:
		return "会员菜单"
	case 3:
		return "头部动作菜单"
	case 4:
		return "底部菜单"
	default:
		return "未知"
	}
}

// stampID serializes an int64 id as a string like the PHP model 'id' cast.
func stampID(id int64) string { return strconv.FormatInt(id, 10) }

func ptrID(value *int64) any {
	if value == nil {
		return nil
	}
	return stampID(*value)
}

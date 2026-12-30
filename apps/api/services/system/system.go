// Package system implements the front-end system services ported from
// PHP app/service/api/system.
package system

import (
	"context"
	"encoding/json"
	"go.laravel.com/db"
	adminservices "madong/apps/admin/services"
	"madong/apps/api/services"
	svcauth "madong/apps/api/services/auth"
	"regexp"
	"strconv"
	"strings"
)

const tableConfig = "sys_config"

var mobilePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)

var agreements = map[string]struct{ Title, Content string }{
	"privacy": {"隐私政策", "# 隐私政策\n\n## 1. 信息收集\n我们收集您在使用服务时主动提供的信息，包括但不限于姓名、联系方式等。\n\n## 2. 信息使用\n我们使用收集的信息来提供和改进服务，保护用户安全，并遵守法律法规。\n\n## 3. 信息共享\n除非获得您的明确同意，否则我们不会与第三方分享您的个人信息。\n\n## 4. 信息安全\n我们采取合理的安全措施保护您的个人信息安全。\n\n## 5. 政策变更\n我们可能会适时更新本隐私政策，请定期查看最新版本。"},
	"user":    {"用户协议", "# 用户协议\n\n## 1. 接受条款\n通过使用我们的服务，您同意遵守本协议的所有条款和条件。\n\n## 2. 用户注册\n您需要提供真实、准确、完整的注册信息，并保持信息的及时更新。\n\n## 3. 使用规则\n您承诺遵守法律法规，不得利用服务从事任何违法或不正当的活动。\n\n## 4. 服务变更\n我们保留随时修改、暂停或终止服务的权利，恕不另行通知。\n\n## 5. 责任限制\n在法律允许的范围内，我们对服务的适用性、可靠性不作任何保证。"},
	"service": {"服务条款", "# 服务条款\n\n## 1. 服务内容\n我们提供在线服务，包括但不限于信息展示、用户交互等功能。\n\n## 2. 服务费用\n基础服务免费提供，部分增值服务可能需要支付相应费用。\n\n## 3. 服务中断\n因系统维护、升级等原因，服务可能会暂时中断，我们将尽力减少影响。\n\n## 4. 用户责任\n用户应妥善保管账户信息，对其账户下的所有活动承担全部责任。\n\n## 5. 终止服务\n如用户违反协议条款，我们有权终止提供服务。"},
}

// Agreement returns the built-in agreement payload for the given key.
func Agreement(key string) (map[string]any, error) {
	entry, ok := agreements[key]
	if !ok {
		return nil, services.NewError(404, "协议不存在")
	}
	return map[string]any{"code": 200, "msg": "获取成功", "data": map[string]any{
		"title": entry.Title, "content": entry.Content,
	}}, nil
}

// Captcha issues a fresh image captcha and returns {uuid, base64}.
func Captcha(ctx context.Context) (map[string]any, error) {
	id, b64, err := adminservices.From(ctx).Captcha.Generate(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"uuid": id, "base64": b64}, nil
}

// SendSms sends a verification code for /api/sms/{type}.
func SendSms(ctx context.Context, typ, mobile string) (map[string]any, error) {
	mobile = strings.TrimSpace(mobile)
	if mobile == "" {
		return map[string]any{"code": 400, "msg": "手机号不能为空"}, nil
	}
	if !mobilePattern.MatchString(mobile) {
		return map[string]any{"code": 400, "msg": "手机号格式不正确"}, nil
	}
	if _, err := svcauth.SendSmsCode(ctx, mobile, typ); err != nil {
		if e, ok := err.(*services.Error); ok {
			status := e.Status
			if status == 400 {
				status = 429
			}
			return map[string]any{"code": status, "msg": e.Message}, nil
		}
		return map[string]any{"code": 400, "msg": err.Error()}, nil
	}
	return map[string]any{"code": 0, "msg": "验证码发送成功"}, nil
}

// ConfigRow is one sys_config row used by the configuration readers.
type ConfigRow struct {
	ID        int64   `db:"id"`
	Source    string  `db:"source"`
	GroupCode *string `db:"group_code"`
	Code      string  `db:"code"`
	Name      *string `db:"name"`
	Content   *string `db:"content"`
	IsSys     int64   `db:"is_sys"`
	Enabled   int64   `db:"enabled"`
	Sort      int64   `db:"sort"`
	CreatedAt *int64  `db:"created_at"`
	CreatedBy *int64  `db:"created_by"`
	UpdatedAt *int64  `db:"updated_at"`
	UpdatedBy *int64  `db:"updated_by"`
	DeletedAt *int64  `db:"deleted_at"`
	Remark    *string `db:"remark"`
}

func groupCodeOf(row ConfigRow) string {
	if row.GroupCode == nil {
		return ""
	}
	return *row.GroupCode
}

func decodeContent(raw *string) any {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	var decoded any
	if json.Unmarshal([]byte(*raw), &decoded) == nil {
		return decoded
	}
	return *raw
}

func configRows(ctx context.Context, groupCode, code string) ([]ConfigRow, error) {
	q := db.Table(tableConfig).WhereNull("deleted_at")
	if groupCode != "" {
		q = q.WhereEq("group_code", groupCode)
	}
	if code != "" {
		q = q.WhereEq("code", code)
	}
	rows, err := q.OrderBy("id").Get[ConfigRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ConfigRow, 0, len(rows))
	for _, row := range rows {
		if row.Enabled == 1 {
			out = append(out, row)
		}
	}
	return out, nil
}

func uploadInfo(ctx context.Context) map[string]any {
	cfg, _ := db.Table(tableConfig).WhereNull("deleted_at").WhereEq("code", "upload").
		OrderBy("id").First[ConfigRow](ctx)
	mode := "local"
	values := map[string]any{}
	if cfg.Content != nil {
		_ = json.Unmarshal([]byte(*cfg.Content), &values)
	}
	if v := strings.TrimSpace(svcauth.Strings(values, "mode")); v != "" {
		mode = v
	}
	info := map[string]any{"upload_mode": mode, "cdn_url": "", "static_url": "", "cdn_url_params": "",
		"is_private": 0, "storage_prefix": ""}
	if drivers, ok := values["drivers"].(map[string]any); ok {
		if d, ok := drivers[mode].(map[string]any); ok {
			info["cdn_url"] = svcauth.Strings(d, "domain")
			info["static_url"] = info["cdn_url"]
			info["is_private"] = svcauth.Int64(d, "is_private")
			info["storage_prefix"] = svcauth.Strings(d, "dirname")
		}
	}
	return info
}

// ConfigByCode answers GET /api/system/config/code/{code}.
func ConfigByCode(ctx context.Context, code, groupCode string) (any, error) {
	if code == "" {
		return nil, services.NewError(400, "配置编码不能为空")
	}
	rows, err := configRows(ctx, groupCode, code)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 && groupCode != "" {
		rows, err = configRows(ctx, "default", code)
		if err != nil {
			return nil, err
		}
	}
	if len(rows) == 0 {
		return map[string]any{}, nil
	}
	result := decodeContent(rows[0].Content)
	if result == nil {
		result = map[string]any{}
	}
	if m, ok := result.(map[string]any); ok && (code == "site_setting" || code == "web_site_setting") {
		for k, v := range uploadInfo(ctx) {
			m[k] = v
		}
	}
	return result, nil
}

// ConfigValue answers GET /api/system/config/{code}/value.
func ConfigValue(ctx context.Context, code, key, groupCode string) (any, error) {
	if code == "" {
		return nil, services.NewError(400, "配置项编码不能为空")
	}
	if key == "" {
		return nil, services.NewError(400, "配置键不能为空")
	}
	groups := []string{"default"}
	if groupCode != "" {
		groups = append([]string{groupCode}, groups...)
	}
	for _, group := range groups {
		rows, err := configRows(ctx, group, code)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			continue
		}
		content := decodeContent(rows[0].Content)
		if m, ok := content.(map[string]any); ok {
			var cur any = m
			for _, part := range strings.Split(key, ".") {
				inner, ok := cur.(map[string]any)
				if !ok {
					cur = nil
					break
				}
				cur = inner[part]
			}
			if cur != nil {
				return cur, nil
			}
		}
	}
	return nil, nil
}

// ConfigByGroup answers GET /api/system/config/group/{groupCode}.
func ConfigByGroup(ctx context.Context, groupCode string, in map[string]any) (any, error) {
	if groupCode == "" {
		return nil, services.NewError(400, "配置分组编码不能为空")
	}
	rows, err := configRows(ctx, groupCode, "")
	if err != nil {
		return nil, err
	}
	if withMetadata(in) {
		return metadataRows(rows, in), nil
	}
	out := map[string]any{}
	for _, row := range rows {
		out[row.Code] = decodeContent(row.Content)
	}
	return out, nil
}

// ConfigAllGrouped answers GET /api/system/config/all-grouped.
func ConfigAllGrouped(ctx context.Context, in map[string]any) (any, error) {
	rows, err := configRows(ctx, "", "")
	if err != nil {
		return nil, err
	}
	filter := map[string]bool{}
	if raw := strings.TrimSpace(svcauth.Strings(in, "group_filter")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			filter[strings.TrimSpace(part)] = true
		}
	}
	grouped := map[string][]ConfigRow{}
	for _, row := range rows {
		group := groupCodeOf(row)
		if len(filter) > 0 && !filter[group] {
			continue
		}
		grouped[group] = append(grouped[group], row)
	}
	if withMetadata(in) {
		out := map[string]any{}
		for group, items := range grouped {
			out[group] = metadataRows(items, in)
		}
		return out, nil
	}
	out := map[string]any{}
	for group, items := range grouped {
		m := map[string]any{}
		for _, row := range items {
			m[row.Code] = decodeContent(row.Content)
		}
		out[group] = m
	}
	return out, nil
}

func withMetadata(in map[string]any) bool {
	v, ok := in["with_metadata"]
	if !ok || v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "1" || x == "true" || x == "on"
	default:
		return svcauth.Int64(in, "with_metadata") != 0
	}
}

func metadataRows(rows []ConfigRow, in map[string]any) any {
	keyBy := svcauth.Strings(in, "key_by")
	if keyBy == "" {
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			out = append(out, rowMap(row))
		}
		return out
	}
	out := map[string]any{}
	for _, row := range rows {
		key := row.Code
		if keyBy == "id" {
			key = strconv.FormatInt(row.ID, 10)
		}
		out[key] = rowMap(row)
	}
	return out
}

func rowMap(row ConfigRow) map[string]any {
	return map[string]any{
		"id": strconv.FormatInt(row.ID, 10), "group_code": groupCodeOf(row),
		"code": row.Code, "name": row.Name, "content": decodeContent(row.Content),
		"remark": row.Remark, "enabled": row.Enabled,
		"sort": row.Sort, "created_at": row.CreatedAt, "updated_at": row.UpdatedAt,
	}
}

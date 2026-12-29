// Package config holds the business logic for /system/config/*: the
// code(+group) upsert, JSON-decoded contents, nested get/set dot paths, the
// is_sys guards, group aggregation, and the PHP compatibility casts. All
// database access goes through services/config.
package config

import (
	"context"
	"crypto/md5"
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"madong/apps/admin/services/admin"
	"madong/apps/admin/services/communication"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"madong/apps/shared/models"
	"madong/core/foundation/snowflake"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// groupCodePattern guards the group_code inputs (ConfigService's SQL
// injection check).
var groupCodePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// BusinessError wraps the user-facing failure copy an internal helper wants
// the response envelope to carry (the PHP service throws and the
// controller catches).
type BusinessError struct {
	Message string
}

func (err *BusinessError) Error() string {
	return err.Message
}

// GetByGroup mirrors ConfigService::getByGroup: the metadata mode returns
// full rows, the plain mode returns {code: decoded content}.
func GetByGroup(ctx context.Context, groupCode string, enabledOnly, withMetadata bool) (any, error) {
	rows, err := FindByGroup(ctx, groupCode, enabledOnly)
	if err != nil {
		return nil, err
	}

	if withMetadata {
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			out = append(out, configEntry(row, decodeOrRaw(row.Content)))
		}

		return out, nil
	}

	out := make(map[string]any, len(rows))
	for _, row := range rows {
		out[row.Code] = decodeOrRaw(row.Content)
	}

	return out, nil
}

// GetByCode mirrors ConfigService::config for the /group/code reader, adding
// the site_setting upload runtime info.
func GetByCode(ctx context.Context, code, groupCode string) (any, error) {
	result, err := fetchConfig(ctx, code, groupCode)
	if err != nil {
		return nil, err
	}

	if code == "site_setting" {
		if settings, ok := result.(map[string]any); ok {
			admin.AppendUploadInfo(ctx, settings)
		}
	}

	return result, nil
}

// TestEmail answers POST /system/config/test/email, mirroring the PHP
// ConfigTestService::testEmail contract: normalize + validate the address,
// enforce the 60s rate limit, require the saved SMTP parameters, then try the
// selected template, the first system email template, the email_notice default
// and the built-in fallback body in order until one sends.
func TestEmail(ctx context.Context, email, templateKey string) (map[string]any, error) {
	email = normalizeEmail(email)
	if email == "" {
		return nil, &BusinessError{Message: "请输入测试邮箱"}
	}

	if !mustEmailPattern.MatchString(email) {
		return nil, &BusinessError{Message: "邮箱格式不正确"}
	}

	templateKey = strings.TrimSpace(templateKey)
	if err := checkRateLimit(ctx, "email", email+"|"+templateKey); err != nil {
		return nil, err
	}

	config := communication.EmailConfig(ctx)
	mailConfig := communication.MailConfigFromMap(config)
	if mailConfig.Host == "" || mailConfig.Username == "" {
		return nil, &BusinessError{Message: "邮件服务未配置，请先保存 SMTP 参数"}
	}

	vars := map[string]any{
		"email":         email,
		"code":          "123456",
		"site_name":     "",
		"scene_subject": "系统配置测试邮件",
	}

	candidates := emailTestCandidates(ctx, templateKey)
	lastError := ""
	var used *emailTestCandidate
	for index := range candidates {
		candidate := candidates[index]
		subject := ""
		content := ""
		if candidate.code == nil {
			subject = "系统配置测试邮件"
			content = "<p>这是一封系统配置测试邮件，收到即表示邮件服务配置可用。</p>"
		} else {
			rendered, err := communication.Render(ctx, communication.ChannelEmail, candidate.code, vars, map[string]any{})
			if err != nil || rendered == nil || strings.TrimSpace(communication.Stringify(rendered["content"])) == "" {
				lastError = "邮件模板未找到或内容为空"
				continue
			}
			subject = communication.Stringify(rendered["subject"])
			if subject == "" {
				subject = "系统配置测试邮件"
			}
			content = communication.Stringify(rendered["content"])
		}

		sendErr := communication.SendSMTP(ctx, mailConfig, email, subject, content, mailConfig.FromName)
		if sendErr != nil {
			lastError = sendErr.Error()
			continue
		}
		candidateCopy := candidate
		used = &candidateCopy
		break
	}

	if used == nil {
		return nil, &BusinessError{Message: "邮件发送失败：" + lastError}
	}

	codeValue := ""
	if used.code != nil {
		codeValue = *used.code
	}
	return map[string]any{
		"channel":         "email",
		"target":          maskEmail(email),
		"template":        codeValue,
		"template_source": used.from,
		"message":         "测试邮件已提交发送",
	}, nil
}

type emailTestCandidate struct {
	code *string
	from string
}

func emailTestCandidates(ctx context.Context, templateKey string) []emailTestCandidate {
	candidates := make([]emailTestCandidate, 0, 4)
	if templateKey != "" {
		key := templateKey
		candidates = append(candidates, emailTestCandidate{code: &key, from: "selected"})
	}

	if row, err := content.FindFirstSystemTemplate(ctx, communication.ChannelEmail); err == nil && row != nil {
		if code := strings.TrimSpace(svccontent.ValStr(row.Key)); code != "" {
			key := code
			candidates = append(candidates, emailTestCandidate{code: &key, from: "system"})
		}
	}
	if defaultCode := strings.TrimSpace(communication.DefaultTemplateCodes[communication.ChannelEmail]); defaultCode != "" {
		key := defaultCode
		candidates = append(candidates, emailTestCandidate{code: &key, from: "system"})
	}
	candidates = append(candidates, emailTestCandidate{code: nil, from: "fallback"})

	seen := map[string]bool{}
	result := make([]emailTestCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		decisionKey := "__fallback__"
		if candidate.code != nil {
			decisionKey = *candidate.code
		}
		if seen[decisionKey] {
			continue
		}
		seen[decisionKey] = true
		result = append(result, candidate)
	}
	return result
}

// TestSms answers POST /system/config/test/sms, mirroring the PHP
// ConfigTestService::testSms contract: validate the mobile, enforce the 60s
// rate limit, pick the route from the saved sms/default config, build the
// template candidate chain and retry each candidate until one sends.
func TestSms(ctx context.Context, mobile, templateKey string) (map[string]any, error) {
	mobile = strings.TrimSpace(mobile)
	if !mustMobilePattern.MatchString(mobile) {
		return nil, &BusinessError{Message: "手机号格式不正确"}
	}

	templateKey = strings.TrimSpace(templateKey)
	if err := checkRateLimit(ctx, "sms", mobile+"|"+templateKey); err != nil {
		return nil, err
	}

	config := communication.SMSConfig(ctx)
	platform := strings.ToLower(strings.TrimSpace(communication.ConfigText(config, "platform")))
	if platform == "" {
		platform = "aliyun"
	}
	mode := strings.ToLower(strings.TrimSpace(communication.ConfigText(config, "mode")))
	isDypns := platform != "tencent" && (mode == "dypns" || mode == "dypns_test")
	code := randomSixDigits()
	route := "dysms"
	if isDypns {
		route = "dypns"
	} else if platform == "tencent" {
		route = "tencent"
	}

	candidates := smsTestCandidates(ctx, templateKey, config, platform, isDypns)
	if len(candidates) == 0 {
		return nil, &BusinessError{Message: "未找到可用的短信模板，请先配置短信模板或运营商模板编码"}
	}

	lastError := ""
	var used *smsTestCandidate
	for index := range candidates {
		candidate := candidates[index]
		var err error
		switch {
		case isDypns:
			_, err = communication.SendDypns(ctx, config, mobile, code, 10, candidate.code)
		case platform == "tencent":
			_, err = communication.SendTencent(ctx, config, mobile, candidate.code, code)
		default:
			_, err = communication.SendDysms(ctx, config, mobile, candidate.code, map[string]any{"code": code})
		}
		if err != nil {
			lastError = err.Error()
			continue
		}
		candidateCopy := candidate
		used = &candidateCopy
		break
	}

	if used == nil {
		return nil, &BusinessError{Message: "短信发送失败：" + communication.FriendlySMSError(lastError)}
	}

	return map[string]any{
		"channel":         "sms",
		"target":          maskMobile(mobile),
		"route":           route,
		"template":        used.code,
		"template_source": used.from,
		"message":         "测试短信已提交发送",
	}, nil
}

type smsTestCandidate struct {
	code string
	from string
}

func smsTestCandidates(ctx context.Context, templateKey string, config map[string]any, platform string, isDypns bool) []smsTestCandidate {
	candidates := make([]smsTestCandidate, 0, 3)
	var dypnsCodes []string
	if isDypns {
		dypnsCodes = communication.OperatorTemplateCodes()
	}

	if templateKey != "" {
		if selected, err := content.FindEnabledTemplateByTypeKey(ctx, communication.ChannelSMS, templateKey); err == nil && selected != nil {
			code := strings.TrimSpace(svccontent.ValStr(selected.TemplateID))
			if code != "" && (!isDypns || containsString(dypnsCodes, code)) {
				candidates = append(candidates, smsTestCandidate{code: code, from: "selected"})
			}
		}
	}

	if isDypns {
		configured := strings.TrimSpace(communication.ConfigText(config, "dypns_template_code"))
		if configured != "" && (len(dypnsCodes) == 0 || containsString(dypnsCodes, configured)) {
			candidates = append(candidates, smsTestCandidate{code: configured, from: "operator"})
		} else if len(dypnsCodes) > 0 {
			candidates = append(candidates, smsTestCandidate{code: dypnsCodes[0], from: "operator"})
		}
	} else {
		if row, err := content.FindFirstSystemTemplate(ctx, communication.ChannelSMS); err == nil && row != nil {
			if code := strings.TrimSpace(svccontent.ValStr(row.TemplateID)); code != "" {
				candidates = append(candidates, smsTestCandidate{code: code, from: "system"})
			}
		}

		operatorCode := strings.TrimSpace(communication.ConfigText(config, "template_code"))
		if operatorCode == "" {
			gateway := "aliyun"
			if platform == "tencent" {
				gateway = "tencent"
			}
			operatorCode = communication.GatewayFirstTemplateID(gateway)
		}
		if operatorCode != "" {
			candidates = append(candidates, smsTestCandidate{code: operatorCode, from: "operator"})
		}
	}

	seen := map[string]bool{}
	result := make([]smsTestCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if seen[candidate.code] {
			continue
		}
		seen[candidate.code] = true
		result = append(result, candidate)
	}
	return result
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// randomSixDigits mirrors sprintf('%06d', mt_rand(0, 999999)).
func randomSixDigits() string {
	var buffer [3]byte
	if _, err := crand.Read(buffer[:]); err != nil {
		now := time.Now().UnixNano()
		number := int(now % 1000000)
		return padSixDigits(number)
	}
	number := (int(buffer[0])<<16 | int(buffer[1])<<8 | int(buffer[2])) % 1000000
	return padSixDigits(number)
}

func padSixDigits(number int) string {
	text := strconv.Itoa(number)
	if len(text) >= 6 {
		return text
	}
	return strings.Repeat("0", 6-len(text)) + text
}

// Store mirrors POST /system/config's ConfigService::update pair.
func Store(ctx context.Context, body map[string]any, uid int64) error {
	groupCode := text(body["group_code"])
	code := text(body["code"])
	name := text(body["name"])
	if groupCode == "" || code == "" || name == "" {
		return &BusinessError{Message: "参数不能为空"}
	}

	options := map[string]any{"group_code": groupCode, "name": name}
	if enabled, ok := body["enabled"]; ok {
		options["enabled"] = PhpToNumber(enabled)
	}

	return configUpdate(ctx, code, body["content"], options, uid)
}

// Update mirrors PUT /system/config/{code}: name and group_code default as
// before, while enabled only overrides the stored flag when the caller
// actually sends it (the dedicated email/sms/site forms omit enabled and
// rely on the row keeping its current state; new rows default to enabled).
func Update(ctx context.Context, code string, body map[string]any, uid int64) error {
	options := map[string]any{
		"name":       body["name"],
		"group_code": text(body["group_code"]),
	}
	if enabled, ok := body["enabled"]; ok && enabled != nil {
		options["enabled"] = PhpToNumber(enabled)
	}

	return configUpdate(ctx, code, body["content"], options, uid)
}

// GetValue answers the dot-path lookup inside the decoded content, preferring
// the requested group and falling back to the code alone.
func GetValue(ctx context.Context, code, groupCode, key string) (any, error) {
	current, err := fetchConfig(ctx, code, groupCode)
	if err != nil {
		return nil, err
	}

	if value, ok := nestedGet(current, key); ok {
		return value, nil
	}

	current, err = fetchConfig(ctx, code, "")
	if err != nil {
		return nil, err
	}

	if value, ok := nestedGet(current, key); ok {
		return value, nil
	}

	// the PHP answer carries data:null; the Go envelope omits the key,
	// which stays falsy for the front end.
	return nil, nil
}

// SetValue mirrors PUT /system/config/{code}/value: decode, set the dot-path,
// and persist through the upsert.
func SetValue(ctx context.Context, code, groupCode, key string, value any, uid int64) error {
	if groupCode != "" && !groupCodePattern.MatchString(groupCode) {
		return &BusinessError{Message: "Invalid group_code format"}
	}

	return configSetValue(ctx, code, key, value, groupCode, uid)
}

// GetAllGrouped mirrors ConfigService::getAllGrouped.
func GetAllGrouped(ctx context.Context, enabledOnly bool, groupFilter []string, withMetadata bool, keyBy string) (map[string]any, error) {
	rows, err := FindAll(ctx, enabledOnly, groupFilter)
	if err != nil {
		return nil, err
	}

	grouped := map[string]any{}
	for _, row := range rows {
		group := ""
		if row.GroupCode != nil {
			group = *row.GroupCode
		}
		if group == "" {
			group = "default"
		}

		decoded := decodeOrRaw(row.Content)

		bucket, ok := grouped[group]
		if !ok {
			if withMetadata && keyBy == "" {
				bucket = []map[string]any{}
			} else {
				bucket = map[string]any{}
			}
			grouped[group] = bucket
		}

		if withMetadata {
			entry := configEntry(row, decoded)
			if keyBy == "code" || keyBy == "id" {
				key := row.Code
				if keyBy == "id" {
					key = strconv.FormatInt(row.ID, 10)
				}

				bucket.(map[string]any)[key] = entry
			} else {
				bucket = append(bucket.([]map[string]any), entry)
				grouped[group] = bucket
			}
		} else {
			key := row.Code
			if keyBy == "code" || keyBy == "id" {
				if keyBy == "id" {
					key = strconv.FormatInt(row.ID, 10)
				}
			}

			bucket.(map[string]any)[key] = decodeOrRaw(row.Content)
		}
	}

	return grouped, nil
}

// GetItems answers GET /system/config/items: the paged non-system rows
// ordered by code, each carrying the decoded content as the extra value key.
func GetItems(ctx context.Context, page, pageSize int, keyword string) (map[string]any, error) {
	rows, total, err := ListItems(ctx, keyword, page, pageSize)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		entry := configEntry(row, decodeOrRaw(row.Content))
		entry["value"] = decodeOrRaw(row.Content)
		items = append(items, entry)
	}

	return map[string]any{"items": items, "total": total}, nil
}

// CreateItem answers POST /system/config/item: the checked insert with the
// is_sys=0 stamp (the description body key is dropped — the table has no
// such column).
func CreateItem(ctx context.Context, body map[string]any, uid int64) error {
	groupCode := text(body["group_code"])
	code := text(body["code"])
	name := text(body["name"])
	_, hasValue := body["value"]
	if groupCode == "" || code == "" || name == "" || !hasValue {
		return &BusinessError{Message: "参数不能为空"}
	}

	itemType := "string"
	if raw, ok := body["type"]; ok && text(raw) != "" {
		itemType = text(raw)
	}

	exists, err := ExistsByCodeGroup(ctx, code, groupCode)
	if err != nil {
		return err
	}
	if exists {
		return &BusinessError{Message: "配置代码已存在"}
	}

	// sys_config has no type column, so the payload drops it like the PHP
	// fillable filter does.
	now := time.Now().Unix()
	data := db.Values{
		"group_code": groupCode,
		"code":       code,
		"content":    convertValue(body["value"], itemType),
		"name":       name,
		"enabled":    PhpToNumber(OrDefault(body["enabled"], float64(1))),
		"is_sys":     int64(0),
		"remark":     "",
		"created_at": now,
		"updated_at": now,
	}

	id := snowflake.Next()
	data["id"] = id
	if uid != 0 {
		data["created_by"] = uid
	}

	return Insert(ctx, data)
}

// UpdateItem answers PUT /system/config/item/{id}: the guarded row update.
// bindBody is invoked after the row and is_sys guards so malformed bodies
// cannot shadow the "配置不存在" / "系统配置不允许修改" errors.
func UpdateItem(ctx context.Context, id, uid int64, bindBody func() (map[string]any, error)) error {
	row, found, err := FindLiveByID(ctx, id)
	if err != nil || !found {
		return &BusinessError{Message: "配置不存在"}
	}

	if row.IsSys == 1 {
		return &BusinessError{Message: "系统配置不允许修改"}
	}

	body, err := bindBody()
	if err != nil {
		return err
	}

	data := db.Values{}
	if name, ok := body["name"]; ok {
		data["name"] = text(name)
	}
	if content, ok := body["content"]; ok {
		data["content"] = text(content)
	}
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}
	if uid != 0 {
		data["updated_by"] = uid
	}

	return UpdateByID(ctx, id, data)
}

// ToggleItem answers PUT /system/config/item/{id}/toggle.
func ToggleItem(ctx context.Context, id, uid int64, bindBody func() (map[string]any, error)) error {
	_, found, err := FindLiveByID(ctx, id)
	if err != nil || !found {
		return &BusinessError{Message: "配置不存在"}
	}

	body, err := bindBody()
	if err != nil {
		return err
	}

	enabled := int64(0)
	if PhpBool(OrDefault(body["enabled"], float64(0))) {
		enabled = 1
	}

	data := db.Values{"enabled": enabled, "updated_at": time.Now().Unix()}
	if uid != 0 {
		data["updated_by"] = uid
	}

	return UpdateByID(ctx, id, data)
}

// Delete answers DELETE /system/config/{code}: the guarded soft delete by
// code (+group_code).
func Delete(ctx context.Context, code, groupCode string) error {
	if groupCode != "" && !groupCodePattern.MatchString(groupCode) {
		return &BusinessError{Message: "Invalid group_code format"}
	}

	row, found, err := FindFirstByCode(ctx, code, groupCode, groupCode != "")
	if err != nil || !found {
		return &BusinessError{Message: "配置不存在"}
	}

	if row.IsSys == 1 {
		return &BusinessError{Message: "系统配置不允许删除"}
	}

	return SoftDeleteByID(ctx, row.ID)
}

// --- service internals ----------------------------------------------------

// fetchConfig mirrors ConfigService::config: one row by code (+group) with
// the deterministic id order, the JSON content decoded, and the default
// []any{} when the row is missing or the content is null (an empty string
// stays the raw string, like the PHP $content ?? $default chain).
func fetchConfig(ctx context.Context, code, groupCode string) (any, error) {
	row, found, err := FindFirstByCode(ctx, code, groupCode, groupCode != "")
	if err != nil {
		return nil, err
	}
	if !found || row.Content == nil {
		return []any{}, nil
	}

	return decodeOrRaw(row.Content), nil
}

// configUpdate mirrors ConfigService::update: locate by code (+group),
// then update in place or insert a fresh row.
func configUpdate(ctx context.Context, code string, content any, options map[string]any, uid int64) error {
	processed := content
	if m, ok := content.(map[string]any); ok {
		buf, err := json.Marshal(m)
		if err != nil {
			return err
		}

		processed = string(buf)
	}

	groupOpt, hasGroup := "", false
	if raw, ok := options["group_code"]; ok {
		groupOpt = text(raw)
		hasGroup = true
	}

	if hasGroup && !groupCodePattern.MatchString(groupOpt) {
		return &BusinessError{Message: "Invalid group_code format"}
	}

	row, _, err := FindFirstByCode(ctx, code, groupOpt, hasGroup)
	if err != nil {
		return err
	}

	// the Eloquent save hook stamps updated_by alongside updated_at.
	now := time.Now().Unix()

	if row != nil && row.ID != 0 {
		data := db.Values{"content": processed}
		if hasGroup {
			data["group_code"] = groupOpt
		}
		if name, ok := options["name"]; ok {
			data["name"] = text(name)
		}
		if enabled, ok := options["enabled"]; ok {
			data["enabled"] = PhpToNumber(enabled)
		}
		if uid != 0 {
			data["updated_by"] = uid
		}
		if _, ok := data["updated_at"]; !ok {
			data["updated_at"] = now
		}

		return UpdateByID(ctx, row.ID, data)
	}

	data := db.Values{
		"code":       code,
		"content":    processed,
		"name":       code,
		"enabled":    int64(1),
		"created_at": now,
		"updated_at": now,
	}
	if name, ok := options["name"]; ok {
		data["name"] = text(name)
	}
	if enabled, ok := options["enabled"]; ok {
		data["enabled"] = PhpToNumber(enabled)
	}
	if hasGroup {
		data["group_code"] = groupOpt
	}

	id := snowflake.Next()
	data["id"] = id
	if uid != 0 {
		data["created_by"] = uid
	}

	return Insert(ctx, data)
}

// configSetValue mirrors ConfigService::setValue: decode, set the dot-path,
// and persist through configUpdate.
func configSetValue(ctx context.Context, code, key string, value any, groupCode string, uid int64) error {
	current, err := fetchConfig(ctx, code, groupCode)
	if err != nil {
		return err
	}

	base, ok := current.(map[string]any)
	if !ok {
		base = map[string]any{}
	}

	setNestedValue(base, key, value)

	options := map[string]any{}
	if groupCode != "" {
		options["group_code"] = groupCode
	}

	return configUpdate(ctx, code, base, options, uid)
}

// nestedGet walks the dot path inside the decoded content; a nil hit or a
// missing key reports not-found like the PHP null check.
func nestedGet(config any, key string) (any, bool) {
	if _, ok := config.(map[string]any); !ok {
		return nil, false
	}

	if !strings.Contains(key, ".") {
		value, exists := config.(map[string]any)[key]
		if !exists || value == nil {
			return nil, false
		}

		return value, true
	}

	parts := strings.Split(key, ".")
	var current any = config
	for _, part := range parts {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}

		value, exists := m[part]
		if !exists || value == nil {
			return nil, false
		}

		current = value
	}

	return current, true
}

// setNestedValue walks/creates the dot path and assigns the leaf.
func setNestedValue(target map[string]any, key string, value any) {
	if !strings.Contains(key, ".") {
		target[key] = value

		return
	}

	parts := strings.Split(key, ".")
	current := target
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			current[part] = next
		}

		current = next
	}

	current[parts[len(parts)-1]] = value
}

// configEntry renders one sys_config row with the PHP string casts and the
// created_date/updated_date appends.
func configEntry(row models.Config, content any) map[string]any {
	return map[string]any{
		"id":           strconv.FormatInt(row.ID, 10),
		"source":       row.Source,
		"group_code":   row.GroupCode,
		"code":         row.Code,
		"name":         row.Name,
		"content":      content,
		"is_sys":       row.IsSys,
		"enabled":      row.Enabled,
		"sort":         row.Sort,
		"created_at":   row.CreatedAt,
		"created_by":   ptrIDString(row.CreatedBy),
		"updated_at":   row.UpdatedAt,
		"updated_by":   ptrIDString(row.UpdatedBy),
		"deleted_at":   row.DeletedAt,
		"remark":       row.Remark,
		"created_date": admin.PhpDate(row.CreatedAt),
		"updated_date": admin.PhpDate(row.UpdatedAt),
	}
}

// decodeOrRaw renders the stored content the PHP way: a null stays null,
// an empty string or invalid JSON keeps the original text, valid JSON
// decodes.
func decodeOrRaw(raw *string) any {
	if raw == nil {
		return nil
	}

	var decoded any
	if err := json.Unmarshal([]byte(*raw), &decoded); err != nil {
		return *raw
	}

	return decoded
}

// convertValue mirrors ConfigController::convertValue: everything stores
// as a string, with booleans collapsing to 1/0 and non-string json values
// re-encoded.
func convertValue(value any, typ string) string {
	switch typ {
	case "boolean":
		if PhpBool(value) {
			return "1"
		}

		return "0"
	case "json":
		if text, ok := value.(string); ok {
			return text
		}

		buf, err := json.Marshal(value)
		if err != nil {
			return ""
		}

		return string(buf)
	default:
		return phpToString(value)
	}
}

// checkRateLimit mirrors ConfigTestService::checkRateLimit: one submission
// per channel+target per minute.
func checkRateLimit(ctx context.Context, channel, target string) error {
	sum := md5.Sum([]byte(target))
	key := "config_test:" + channel + ":" + hex.EncodeToString(sum[:])

	if _, ok, _ := cache.Get[string](ctx, key); ok {
		return &BusinessError{Message: "测试发送过于频繁，请 60 秒后再试"}
	}

	return cache.Put(ctx, key, "1", 60*time.Second)
}

// normalizeEmail strips the zero-width and full-width characters pasting
// leaves behind.
func normalizeEmail(email string) string {
	replacer := strings.NewReplacer(
		"\u200B", "", "\u200C", "", "\u200D", "", "\uFEFF", "",
		"＠", "@", "。", ".",
	)

	return strings.TrimSpace(replacer.Replace(email))
}

func maskMobile(mobile string) string { return communication.MaskMobile(mobile) }

func maskEmail(email string) string {
	name, domain, _ := strings.Cut(email, "@")
	if len(name) > 2 {
		name = name[:2]
	}

	return name + "***@" + domain
}

var (
	// emailPattern mirrors FILTER_VALIDATE_EMAIL for the test endpoint.
	mustEmailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	// mobilePattern mirrors the PHP ^1[3-9]\d{9}$ check.
	mustMobilePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)
)

// PhpBool mirrors the PHP truthiness table ("" and "0" and numeric zero
// are false).
func PhpBool(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != "" && v != "0"
	case float64:
		return v != 0
	case int64:
		return v != 0
	case json.Number:
		return v.String() != "" && v.String() != "0"
	default:
		return true
	}
}

// PhpToNumber renders PHP's (int) cast over the JSON-decoded body values.
func PhpToNumber(value any) int64 {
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

// phpToString mirrors the PHP (string) cast over JSON values.
func phpToString(value any) string {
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

// ToString mirrors the local PHP-flavored string cast used by the test endpoints.
func ToString(value any) string {
	if raw, ok := value.(string); ok {
		return raw
	}

	return phpToString(value)
}

// OrDefault returns fallback when value is nil.
func OrDefault(value any, fallback any) any {
	if value == nil {
		return fallback
	}

	return value
}

func ptrIDString(value *int64) any {
	if value == nil {
		return nil
	}

	return strconv.FormatInt(*value, 10)
}

func text(value any) string {
	if raw, ok := value.(string); ok {
		return raw
	}

	return ""
}

package web

import (
	"context"
	"encoding/json"
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"regexp"
	"sort"
	"strings"
)

// --- site settings --------------------------------------------------------

// siteConfigCode and the 14 whitelisted keys mirror
// services/admin/web/SiteConfigService.
const siteConfigCode = "web_site_setting"

var siteAllowedKeys = []string{
	"site_open", "site_url",
	"site_name", "site_logo", "contact_email",
	"site_copyright", "site_record_no", "site_icp_url",
	"site_network_security", "site_network_security_url",
	"show_apply", "show_powered",
	"tongji_enabled", "tongji_key",
}

var siteMaxLengths = map[string]int{
	"site_name":                 100,
	"site_copyright":            255,
	"site_record_no":            100,
	"site_network_security":     100,
	"site_logo":                 255,
	"site_icp_url":              255,
	"site_network_security_url": 255,
	"contact_email":             100,
	"tongji_key":                64,
}

var nonAlnumPattern = regexp.MustCompile(`[^a-z0-9]`)

// SiteConfig answers GET /web/site-config: the 14 keys normalized with their
// PHP defaults, leaving unrelated keys of the sys_config row untouched.
func SiteConfig(r *web.Request) *web.Response {
	return envelope.SuccessMsg("获取成功", getSiteConfig(r.Context()))
}

// SiteConfigSave answers POST /web/site-config: whitelist merge into the
// web_site_setting config row.
func SiteConfigSave(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	filtered := map[string]any{}
	for _, key := range siteAllowedKeys {
		if value, ok := body[key]; ok {
			filtered[key] = value
		}
	}
	if len(filtered) == 0 {
		return envelope.SuccessMsg("操作成功", getSiteConfig(r.Context()))
	}

	for _, key := range []string{"show_apply", "show_powered", "tongji_enabled"} {
		if value, ok := filtered[key]; ok {
			filtered[key] = asBoolLoose(value)
		}
	}
	if value, ok := filtered["site_open"]; ok {
		if asBoolLoose(value) {
			filtered["site_open"] = int64(1)
		} else {
			filtered["site_open"] = int64(0)
		}
	}

	for key, max := range siteMaxLengths {
		if key == "tongji_key" {
			continue
		}
		if raw, ok := filtered[key]; ok {
			filtered[key] = truncateRunes(asString(raw), max)
		}
	}

	if raw, ok := filtered["tongji_key"]; ok {
		key := nonAlnumPattern.ReplaceAllString(asString(raw), "")
		if len(key) > 64 {
			key = key[:64]
		}
		filtered["tongji_key"] = key
	}
	if key, _ := filtered["tongji_key"].(string); key == "" {
		filtered["tongji_enabled"] = false
	}

	current, _ := fetchConfigMap(r.Context(), siteConfigCode, "default")
	merged := make(map[string]any, len(current)+len(filtered))
	for key, value := range current {
		merged[key] = value
	}
	for key, value := range filtered {
		merged[key] = value
	}

	if err := saveConfigMap(r.Context(), r, siteConfigCode, "default", "站点设置（前台门户）", merged); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("操作成功", getSiteConfig(r.Context()))
}

func getSiteConfig(ctx context.Context) map[string]any {
	saved, _ := fetchConfigMap(ctx, siteConfigCode, "default")
	return normalizeSiteConfig(saved)
}

func normalizeSiteConfig(saved map[string]any) map[string]any {
	cfg := make(map[string]any, len(siteAllowedKeys))
	for _, key := range siteAllowedKeys {
		cfg[key] = saved[key]
	}

	siteOpen := asInt(saved["site_open"])
	if raw, ok := saved["site_open"]; ok {
		if _, isBool := raw.(bool); isBool {
			if asBoolLoose(raw) {
				siteOpen = 1
			} else {
				siteOpen = 0
			}
		}
	} else {
		siteOpen = 1
	}
	cfg["site_open"] = siteOpen

	cfg["site_url"] = strings.TrimSpace(asString(cfg["site_url"]))
	cfg["site_name"] = strings.TrimSpace(asString(cfg["site_name"]))
	cfg["site_logo"] = asString(cfg["site_logo"])
	cfg["contact_email"] = strings.TrimSpace(asString(cfg["contact_email"]))
	cfg["site_copyright"] = asString(cfg["site_copyright"])
	cfg["site_record_no"] = asString(cfg["site_record_no"])
	cfg["site_icp_url"] = strings.TrimSpace(asString(cfg["site_icp_url"]))
	if cfg["site_icp_url"] == "" {
		cfg["site_icp_url"] = "https://beian.miit.gov.cn/"
	}
	cfg["site_network_security"] = asString(cfg["site_network_security"])
	cfg["site_network_security_url"] = strings.TrimSpace(asString(cfg["site_network_security_url"]))

	showApply := true
	if raw, ok := saved["show_apply"]; ok && raw != nil {
		showApply = asBool(raw)
	}
	cfg["show_apply"] = showApply

	showPowered := true
	if raw, ok := saved["show_powered"]; ok && raw != nil {
		showPowered = asBool(raw)
	}
	cfg["show_powered"] = showPowered

	tongjiKey := nonAlnumPattern.ReplaceAllString(asString(saved["tongji_key"]), "")
	cfg["tongji_key"] = tongjiKey
	cfg["tongji_enabled"] = tongjiKey != "" && asBool(saved["tongji_enabled"])

	return cfg
}

// --- third-party login configuration --------------------------------------

const (
	thirdPartyConfigCode = "web_third_party_config"
	loginConfigCode      = "web_login_config"
)

var secretFields = []string{"app_secret", "token", "aes_key"}

var thirdPartyAllFields = []string{
	"enabled", "app_id", "app_secret", "redirect_uri", "token", "aes_key",
	"title", "icon", "color", "sort", "web_display",
}

var loginDefaults = map[string]any{
	"is_username":      int64(1),
	"is_mobile":        int64(0),
	"is_auth_register": int64(1),
	"is_bind_mobile":   int64(0),
	"is_wechat_scan":   int64(0),
	"is_third_party":   int64(0),
	"agreement_show":   int64(0),
}

var builtinScenes = map[string]string{
	"web_login":   "登录弹窗",
	"member_bind": "会员中心绑定",
}

type platformDef struct {
	Key        string
	Platform   int64
	Name       string
	Title      string
	Icon       string
	Color      string
	Sort       int64
	WebDisplay int64
}

var platformDefs = []platformDef{
	{"qq", 1, "QQ", "QQ", "ri:qq-fill", "#12b7f5", 10, 1},
	{"wechat", 2, "微信", "微信", "ri:wechat-fill", "#07c160", 20, 1},
	{"weibo", 3, "微博", "微博", "ri:weibo-fill", "#e6162d", 30, 1},
	{"douyin", 4, "抖音", "抖音", "ri:tiktok-fill", "#161823", 40, 1},
	{"wechat_oa", 5, "微信公众号", "微信公众号", "ri:wechat-2-fill", "#07c160", 50, 2},
	{"weapp", 6, "微信小程序", "微信小程序", "ri:wechat-2-fill", "#07c160", 60, 0},
	{"gitee", 7, "Gitee", "Gitee", "ri:gitee-fill", "#c71d23", 70, 1},
	{"github", 8, "GitHub", "GitHub", "ri:github-fill", "#24292f", 80, 1},
}

var platformByKey map[string]platformDef

func init() {
	platformByKey = make(map[string]platformDef, len(platformDefs))
	for _, def := range platformDefs {
		platformByKey[def.Key] = def
	}
}

var sceneCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

type thirdPartyError struct {
	message string
}

func (err *thirdPartyError) Error() string { return err.message }

// ThirdPartyConfig answers GET /web/site-config/third-party with secrets
// masked (only has_* flags accompany the blank secret fields).
func ThirdPartyConfig(r *web.Request) *web.Response {
	return envelope.SuccessMsg("获取成功", thirdPartyGet(r.Context()))
}

// ThirdPartyConfigSave answers POST /web/site-config/third-party: whitelist
// merge of global_enabled, platforms[key], render_scenes, reset, and
// register_verify_method, returning the masked config.
func ThirdPartyConfigSave(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	data, err := thirdPartySave(r, body)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("操作成功", data)
}

func thirdPartyGet(ctx context.Context) map[string]any {
	stored := thirdPartyStored(ctx)
	effective := effectivePlatforms(asMap(stored["platforms"]))
	scenes := renderScenesForGet(asMap(stored["render_scenes"]), effective)

	platforms := make([]map[string]any, 0, len(platformDefs))
	for _, def := range platformDefs {
		cfg := effective[def.Key]
		entry := map[string]any{
			"key":            def.Key,
			"platform":       def.Platform,
			"name":           def.Name,
			"enabled":        intVal(cfg["enabled"]),
			"app_id":         strVal(cfg["app_id"]),
			"redirect_uri":   strVal(cfg["redirect_uri"]),
			"title":          strVal(cfg["title"]),
			"icon":           strVal(cfg["icon"]),
			"color":          strVal(cfg["color"]),
			"sort":           intVal(cfg["sort"]),
			"web_display":    intVal(cfg["web_display"]),
			"app_secret":     "",
			"token":          "",
			"aes_key":        "",
			"has_app_secret": strVal(cfg["app_secret"]) != "",
			"has_token":      strVal(cfg["token"]) != "",
			"has_aes_key":    strVal(cfg["aes_key"]) != "",
			"is_default":     !hasKey(asMap(stored["platforms"]), def.Key),
		}
		platforms = append(platforms, entry)
	}

	codes := make([]string, 0, len(scenes))
	for code := range scenes {
		codes = append(codes, code)
	}
	sort.Strings(codes)

	sceneList := make([]map[string]any, 0, len(scenes))
	for _, code := range codes {
		scene := asMap(scenes[code])
		sceneList = append(sceneList, map[string]any{
			"code":         code,
			"name":         scene["name"],
			"builtin":      scene["builtin"],
			"enabled":      scene["enabled"],
			"support_bind": scene["support_bind"],
			"items":        scene["items"],
		})
	}

	login, _ := fetchConfigMap(ctx, loginConfigCode, "default")
	globalEnabled := int64(0)
	if asBool(login["is_third_party"]) {
		globalEnabled = 1
	}

	return map[string]any{
		"global_enabled":         globalEnabled,
		"register_verify_method": stored["register_verify_method"],
		"platforms":              platforms,
		"render_scenes":          sceneList,
	}
}

// thirdPartySave mirrors services/admin/web/ThirdPartyConfigService::save.
func thirdPartySave(r *web.Request, body map[string]any) (map[string]any, error) {
	ctx := r.Context()
	stored := thirdPartyStored(ctx)
	effective := effectivePlatforms(asMap(stored["platforms"]))
	changed := false

	if raw, ok := body["reset"]; ok {
		keys, ok := raw.([]any)
		if ok && len(keys) > 0 {
			for _, item := range keys {
				key := asString(item)
				if _, valid := platformByKey[key]; !valid {
					return nil, &thirdPartyError{message: "无效的第三方平台"}
				}
				storedPlatforms := asMap(stored["platforms"])
				if _, exists := storedPlatforms[key]; exists {
					delete(storedPlatforms, key)
					changed = true
				}
			}
		}
	}

	if raw, ok := body["register_verify_method"]; ok {
		method := "email"
		if asString(raw) == "mobile" {
			method = "mobile"
		}
		if stored["register_verify_method"] != method {
			stored["register_verify_method"] = method
			changed = true
		}
	}

	if raw, ok := body["platforms"]; ok && raw != nil {
		platforms, ok := raw.(map[string]any)
		if !ok {
			return nil, &thirdPartyError{message: "平台配置格式错误"}
		}
		storedPlatforms := asMap(stored["platforms"])
		for key, value := range platforms {
			def, valid := platformByKey[key]
			values, mapOK := value.(map[string]any)
			if !valid || !mapOK {
				return nil, &thirdPartyError{message: "平台配置格式错误"}
			}

			entry := asMap(storedPlatforms[key])
			before := cloneMap(entry)

			for _, field := range thirdPartyAllFields {
				fieldValue, present := values[field]
				if !present {
					continue
				}
				switch field {
				case "enabled":
					if asBoolLoose(fieldValue) {
						entry[field] = int64(1)
					} else {
						entry[field] = int64(0)
					}
				case "sort":
					sort := asInt(fieldValue)
					if sort < 0 {
						sort = 0
					}
					if sort > 9999 {
						sort = 9999
					}
					entry[field] = sort
				case "web_display":
					display := asInt(fieldValue)
					if display == 0 || display == 1 || display == 2 {
						entry[field] = display
					} else {
						entry[field] = def.WebDisplay
					}
				default:
					text := truncateRunes(asString(fieldValue), 255)
					if isSecretField(field) && text == "" {
						continue
					}
					entry[field] = text
				}
			}

			storedPlatforms[key] = entry
			if !sameMap(before, entry) {
				changed = true
			}
		}
		stored["platforms"] = storedPlatforms
	}

	if raw, ok := body["render_scenes"]; ok {
		before := asMap(stored["render_scenes"])
		normal, err := normalizeAdminScenes(raw, effective)
		if err != nil {
			return nil, err
		}
		stored["render_scenes"] = normal
		if !sameMap(before, normal) {
			changed = true
		}
	}

	if changed {
		if err := saveConfigMap(ctx, r, thirdPartyConfigCode, "default", "第三方登录配置", stored); err != nil {
			return nil, err
		}
	}

	if raw, ok := body["global_enabled"]; ok {
		login, _ := fetchConfigMap(ctx, loginConfigCode, "default")
		merged := cloneMap(login)
		for key, value := range loginDefaults {
			if _, exists := merged[key]; !exists {
				merged[key] = value
			}
		}
		if asBoolLoose(raw) {
			merged["is_third_party"] = int64(1)
		} else {
			merged["is_third_party"] = int64(0)
		}
		if err := saveConfigMap(ctx, r, loginConfigCode, "default", "站点登录配置", merged); err != nil {
			return nil, err
		}
	}

	return thirdPartyGet(ctx), nil
}

// thirdPartyStored mirrors CoreThirdPartyConfigService::stored with legacy
// flat-key migration and scene normalization.
func thirdPartyStored(ctx context.Context) map[string]any {
	saved, _ := fetchConfigMap(ctx, thirdPartyConfigCode, "default")

	platforms := asMap(saved["platforms"])
	if _, hasPlatforms := saved["platforms"]; !hasPlatforms {
		for _, def := range platformDefs {
			if flat, ok := saved[def.Key].(map[string]any); ok {
				platforms[def.Key] = flat
			}
		}
	}

	verifyMethod := "email"
	if asString(saved["register_verify_method"]) == "mobile" {
		verifyMethod = "mobile"
	}

	scenes := asMap(saved["render_scenes"])
	if len(scenes) == 0 {
		scenes = legacyScenes(platforms)
	} else {
		scenes = normalizeStoredScenes(scenes, platforms)
	}

	return map[string]any{
		"platforms":              platforms,
		"register_verify_method": verifyMethod,
		"render_scenes":          scenes,
	}
}

// effectivePlatforms merges stored overrides with the platform defaults
// (env defaults in PHP are empty for this Go port).
func effectivePlatforms(stored map[string]any) map[string]map[string]any {
	out := make(map[string]map[string]any, len(platformDefs))
	for _, def := range platformDefs {
		entry := asMap(stored[def.Key])
		effective := map[string]any{
			"platform":     def.Platform,
			"name":         def.Name,
			"enabled":      int64(0),
			"app_id":       "",
			"app_secret":   "",
			"redirect_uri": "",
			"token":        "",
			"aes_key":      "",
			"title":        def.Title,
			"icon":         def.Icon,
			"color":        def.Color,
			"sort":         def.Sort,
			"web_display":  def.WebDisplay,
		}
		for _, field := range thirdPartyAllFields {
			raw, exists := entry[field]
			if !exists || raw == nil || asString(raw) == "" {
				continue
			}
			switch field {
			case "enabled":
				effective[field] = asInt(raw)
			case "sort":
				effective[field] = asInt(raw)
			case "web_display":
				display := asInt(raw)
				if display == 0 || display == 1 || display == 2 {
					effective[field] = display
				}
			default:
				effective[field] = asString(raw)
			}
		}
		out[def.Key] = effective
	}

	return out
}

// legacyScenes builds the two builtin scenes from platform defaults.
func legacyScenes(platforms map[string]any) map[string]any {
	effective := effectivePlatforms(platforms)
	scenes := map[string]any{}
	for code, name := range builtinScenes {
		items := map[string]any{}
		for _, def := range platformDefs {
			items[def.Key] = sceneItem(def, map[string]any{}, effective[def.Key], true)
		}
		scenes[code] = map[string]any{
			"name": name, "builtin": int64(1), "enabled": int64(1),
			"support_bind": int64(1), "items": items,
		}
	}

	return scenes
}

// normalizeStoredScenes mirrors CoreThirdPartyConfigService::normalizeScenes.
func normalizeStoredScenes(scenes, platforms map[string]any) map[string]any {
	effective := effectivePlatforms(platforms)
	result := map[string]any{}
	for code, raw := range scenes {
		if !sceneCodePattern.MatchString(code) {
			continue
		}
		scene, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		_, builtin := builtinScenes[code]
		name := truncateRunes(asString(scene["name"]), 50)
		if name == "" {
			if builtin {
				name = builtinScenes[code]
			} else {
				name = code
			}
		}

		rawItems := asMap(scene["items"])
		items := map[string]any{}
		for _, def := range platformDefs {
			value, exists := rawItems[def.Key]
			if !exists {
				if builtin {
					items[def.Key] = sceneItem(def, map[string]any{}, effective[def.Key], true)
				}
				continue
			}
			item, ok := value.(map[string]any)
			if !ok {
				continue
			}
			items[def.Key] = sceneItem(def, item, effective[def.Key], true)
		}

		enabled := int64(1)
		if raw, exists := scene["enabled"]; exists && asInt(raw) != 1 {
			enabled = 0
		}
		supportBind := int64(1)
		if raw, exists := scene["support_bind"]; exists && asInt(raw) != 1 {
			supportBind = 0
		}
		builtinFlag := int64(0)
		if builtin {
			builtinFlag = 1
		}

		result[code] = map[string]any{
			"name": name, "builtin": builtinFlag, "enabled": enabled,
			"support_bind": supportBind, "items": items,
		}
	}

	return result
}

// normalizeAdminScenes mirrors ThirdPartyConfigService::normalizeScenes (the
// save-side scene writer), which stores items without identity fields.
func normalizeAdminScenes(raw any, effective map[string]map[string]any) (map[string]any, error) {
	scenes, ok := raw.(map[string]any)
	if !ok {
		return nil, &thirdPartyError{message: "场景配置格式错误"}
	}

	result := map[string]any{}
	for code, value := range scenes {
		if !sceneCodePattern.MatchString(code) {
			return nil, &thirdPartyError{message: "无效的场景配置"}
		}
		scene, ok := value.(map[string]any)
		if !ok {
			return nil, &thirdPartyError{message: "无效的场景配置"}
		}
		_, builtin := builtinScenes[code]
		name := truncateRunes(asString(scene["name"]), 50)
		if name == "" {
			if builtin {
				name = builtinScenes[code]
			} else {
				name = code
			}
		}

		rawItems, ok := scene["items"].(map[string]any)
		if scene["items"] != nil && !ok {
			return nil, &thirdPartyError{message: "场景按钮配置格式错误"}
		}
		items := map[string]any{}
		for key, itemRaw := range rawItems {
			def, valid := platformByKey[key]
			item, mapOK := itemRaw.(map[string]any)
			if !valid || !mapOK {
				return nil, &thirdPartyError{message: "无效的场景按钮配置"}
			}
			items[key] = sceneItem(def, item, effective[key], false)
		}
		if builtin {
			for _, def := range platformDefs {
				if _, exists := items[def.Key]; !exists {
					items[def.Key] = sceneItem(def, map[string]any{}, effective[def.Key], false)
				}
			}
		}

		enabled := int64(1)
		if value, exists := scene["enabled"]; exists && !asBoolLoose(value) {
			enabled = 0
		}
		supportBind := int64(1)
		if value, exists := scene["support_bind"]; exists && !asBoolLoose(value) {
			supportBind = 0
		}
		builtinFlag := int64(0)
		if builtin {
			builtinFlag = 1
		}

		result[code] = map[string]any{
			"name": name, "builtin": builtinFlag, "enabled": enabled,
			"support_bind": supportBind, "items": items,
		}
	}

	for code, name := range builtinScenes {
		if _, exists := result[code]; exists {
			continue
		}
		items := map[string]any{}
		for _, def := range platformDefs {
			items[def.Key] = sceneItem(def, map[string]any{}, effective[def.Key], false)
		}
		result[code] = map[string]any{
			"name": name, "builtin": int64(1), "enabled": int64(1),
			"support_bind": int64(1), "items": items,
		}
	}

	return result, nil
}

// sceneItem normalizes one button entry; withIdentity adds the platform/name
// fields the runtime reader emits.
func sceneItem(def platformDef, values, defaults map[string]any, withIdentity bool) map[string]any {
	defaultTitle := strVal(defaults["title"])
	if defaultTitle == "" {
		defaultTitle = def.Title
	}
	defaultIcon := strVal(defaults["icon"])
	if defaultIcon == "" {
		defaultIcon = def.Icon
	}
	defaultColor := strVal(defaults["color"])
	if defaultColor == "" {
		defaultColor = def.Color
	}
	defaultSort := intVal(defaults["sort"])
	if defaultSort == 0 {
		defaultSort = def.Sort
	}
	defaultView := intVal(defaults["web_display"])
	if defaultView != 0 && defaultView != 1 && defaultView != 2 {
		defaultView = def.WebDisplay
	}

	enabled := int64(1)
	if raw, exists := values["enabled"]; exists && asInt(raw) != 1 {
		enabled = 0
	}
	title := truncateRunes(asString(values["title"]), 50)
	if title == "" {
		title = defaultTitle
	}
	icon := truncateRunes(asString(values["icon"]), 100)
	if icon == "" {
		icon = defaultIcon
	}
	color := truncateRunes(asString(values["color"]), 30)
	if color == "" {
		color = defaultColor
	}
	sort := defaultSort
	if raw, exists := values["sort"]; exists {
		sort = asInt(raw)
	}
	if sort < 0 {
		sort = 0
	}
	if sort > 9999 {
		sort = 9999
	}
	visible := defaultView
	if raw, exists := values["visible"]; exists && !crudBlank(raw) {
		if candidate := asInt(raw); candidate == 0 || candidate == 1 || candidate == 2 {
			visible = candidate
		}
	}

	item := map[string]any{
		"enabled": enabled,
		"title":   title,
		"icon":    icon,
		"color":   color,
		"sort":    sort,
		"visible": visible,
	}
	if withIdentity {
		item["platform"] = def.Platform
		item["name"] = def.Name
	}

	return item
}

// renderScenesForGet normalizes the stored scenes into the runtime shape
// CoreThirdPartyConfigService::renderScenes returns.
func renderScenesForGet(stored map[string]any, effective map[string]map[string]any) map[string]any {
	scenes := normalizeStoredScenes(stored, effectivePlatformsFromEffective(effective))
	for code, name := range builtinScenes {
		if _, exists := scenes[code]; exists {
			continue
		}
		items := map[string]any{}
		for _, def := range platformDefs {
			items[def.Key] = sceneItem(def, map[string]any{}, effective[def.Key], true)
		}
		scenes[code] = map[string]any{
			"name": name, "builtin": int64(1), "enabled": int64(1),
			"support_bind": int64(1), "items": items,
		}
	}

	return scenes
}

// effectivePlatformsFromEffective adapts the effective map back to the
// map[string]any shape normalizeStoredScenes expects.
func effectivePlatformsFromEffective(effective map[string]map[string]any) map[string]any {
	out := make(map[string]any, len(effective))
	for key, value := range effective {
		out[key] = value
	}

	return out
}

// --- map helpers ----------------------------------------------------------

func asMap(value any) map[string]any {
	if m, ok := value.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func cloneMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}

func sameMap(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	left, errA := json.Marshal(a)
	right, errB := json.Marshal(b)

	return errA == nil && errB == nil && string(left) == string(right)
}

func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func isSecretField(field string) bool {
	for _, secret := range secretFields {
		if secret == field {
			return true
		}
	}
	return false
}

func intVal(value any) int64  { return asInt(value) }
func strVal(value any) string { return asString(value) }

func crudBlank(value any) bool {
	if value == nil {
		return true
	}
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text) == ""
	}
	return false
}

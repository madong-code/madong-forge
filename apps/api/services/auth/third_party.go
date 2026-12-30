package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"io"
	svcmember "madong/apps/admin/services/member"
	svcweb "madong/apps/admin/services/web"
	"madong/apps/api/services"
	"madong/core/foundation/snowflake"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	thirdPartyConfigCode = "web_third_party_config"
	loginConfigCode      = "web_login_config"
	scenePrefix          = "third_party_scene:"
	ticketPrefix         = "third_party_ticket:"
	sceneTTL             = 5 * time.Minute
	wechatTokenCache     = "wechat_access_token"
	wechatTicketCache    = "wechat_jsapi_ticket"
)

var sceneCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

type platformDef struct {
	ID         int
	Key        string
	Name       string
	Title      string
	Icon       string
	Color      string
	Sort       int
	WebDisplay int
}

var platformDefs = []platformDef{
	{1, "qq", "QQ", "QQ", "ri:qq-fill", "#12b7f5", 10, 1},
	{2, "wechat", "微信", "微信", "ri:wechat-fill", "#07c160", 20, 1},
	{3, "weibo", "微博", "微博", "ri:weibo-fill", "#e6162d", 30, 1},
	{4, "douyin", "抖音", "抖音", "ri:tiktok-fill", "#161823", 40, 1},
	{5, "wechat_oa", "微信公众号", "微信公众号", "ri:wechat-2-fill", "#07c160", 50, 2},
	{6, "weapp", "微信小程序", "微信小程序", "ri:wechat-2-fill", "#07c160", 60, 0},
	{7, "gitee", "Gitee", "Gitee", "ri:gitee-fill", "#c71d23", 70, 1},
	{8, "github", "GitHub", "GitHub", "ri:github-fill", "#24292f", 80, 1},
}

func platformByID(id int) (*platformDef, bool) {
	for i := range platformDefs {
		if platformDefs[i].ID == id {
			return &platformDefs[i], true
		}
	}
	return nil, false
}

func platformByKey(key string) (*platformDef, bool) {
	for i := range platformDefs {
		if platformDefs[i].Key == key {
			return &platformDefs[i], true
		}
	}
	return nil, false
}

func (p platformDef) bindMode() string {
	if p.ID == 2 {
		return "qr"
	}
	return "redirect"
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}

func asInt(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int:
		return int64(x)
	case int64:
		return x
	case json.Number:
		n, _ := x.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	default:
		return 0
	}
}

func asText(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func envPlatform(key string) map[string]any {
	upper := strings.ToUpper(strings.ReplaceAll(key, "_", ""))
	out := map[string]any{}
	if id := os.Getenv("THIRD_PARTY_" + upper + "_APP_ID"); id != "" {
		out["app_id"] = id
	}
	if secret := os.Getenv("THIRD_PARTY_" + upper + "_APP_SECRET"); secret != "" {
		out["app_secret"] = secret
	}
	if uri := os.Getenv("THIRD_PARTY_" + upper + "_REDIRECT_URI"); uri != "" {
		out["redirect_uri"] = uri
	}
	if key == "wechat_oa" || key == "weapp" {
		prefix := "WECHAT_OA_"
		if key == "weapp" {
			prefix = "WECHAT_MINI_"
		}
		if id := os.Getenv(prefix + "APP_ID"); id != "" {
			out["app_id"] = id
		}
		if secret := os.Getenv(prefix + "APP_SECRET"); secret != "" {
			out["app_secret"] = secret
		}
		if key == "wechat_oa" {
			for _, field := range []string{"TOKEN", "AES_KEY", "REDIRECT_URI"} {
				if v := os.Getenv("WECHAT_OA_" + field); v != "" {
					out[strings.ToLower(field)] = v
				}
			}
		}
	}
	return out
}

type thirdPartySettings struct {
	globalEnabled  bool
	registerVerify string
	platforms      map[string]map[string]any
	scenes         map[string]map[string]any
}

func loadThirdPartySettings(ctx context.Context) thirdPartySettings {
	stored, _ := svcweb.FetchConfigMap(ctx, thirdPartyConfigCode, "default")
	login, _ := svcweb.FetchConfigMap(ctx, loginConfigCode, "default")
	settings := thirdPartySettings{
		globalEnabled:  asInt(login["is_third_party"]) == 1,
		registerVerify: firstNonEmpty(asText(stored["register_verify_method"]), os.Getenv("THIRD_PARTY_REGISTER_VERIFY_METHOD"), "email"),
		platforms:      map[string]map[string]any{},
		scenes:         map[string]map[string]any{},
	}
	if settings.registerVerify != "mobile" {
		settings.registerVerify = "email"
	}

	rawPlatforms := asMap(stored["platforms"])
	if _, exists := stored["platforms"]; !exists {
		rawPlatforms = stored
	}
	for _, p := range platformDefs {
		cfg := map[string]any{}
		for k, v := range envPlatform(p.Key) {
			cfg[k] = v
		}
		for k, v := range asMap(rawPlatforms[p.Key]) {
			if v != nil && asText(v) != "" {
				cfg[k] = v
			}
		}
		settings.platforms[p.Key] = cfg
	}

	rawScenes := asMap(stored["render_scenes"])
	for _, code := range []string{"web_login", "member_bind"} {
		raw := asMap(rawScenes[code])
		scene := map[string]any{
			"enabled":      int64(1),
			"support_bind": int64(1),
			"items":        map[string]any{},
		}
		if v, ok := raw["enabled"]; ok {
			scene["enabled"] = asInt(v)
		}
		if v, ok := raw["support_bind"]; ok {
			scene["support_bind"] = asInt(v)
		}
		items := asMap(raw["items"])
		for _, p := range platformDefs {
			cfg := settings.platforms[p.Key]
			item := map[string]any{
				"platform": p.ID,
				"name":     p.Name,
				"enabled":  int64(1),
				"title":    firstNonEmpty(asText(cfg["title"]), p.Title),
				"icon":     firstNonEmpty(asText(cfg["icon"]), p.Icon),
				"color":    firstNonEmpty(asText(cfg["color"]), p.Color),
				"sort":     p.Sort,
				"visible":  p.WebDisplay,
			}
			if v, ok := cfg["sort"]; ok {
				item["sort"] = asInt(v)
			}
			if v, ok := cfg["web_display"]; ok {
				item["visible"] = asInt(v)
			}
			if custom, ok := items[p.Key]; ok {
				c := asMap(custom)
				if v, ok := c["enabled"]; ok {
					item["enabled"] = asInt(v)
				}
				if v := firstNonEmpty(asText(c["title"])); v != "" {
					item["title"] = v
				}
				if v := firstNonEmpty(asText(c["icon"])); v != "" {
					item["icon"] = v
				}
				if v := firstNonEmpty(asText(c["color"])); v != "" {
					item["color"] = v
				}
				if v, ok := c["sort"]; ok {
					item["sort"] = asInt(v)
				}
				if v, ok := c["visible"]; ok {
					item["visible"] = asInt(v)
				}
			}
			scene["items"].(map[string]any)[p.Key] = item
		}
		settings.scenes[code] = scene
	}
	for code, raw := range rawScenes {
		if !sceneCodePattern.MatchString(code) {
			continue
		}
		if _, builtin := settings.scenes[code]; builtin {
			continue
		}
		rawScene := asMap(raw)
		scene := map[string]any{"enabled": int64(1), "support_bind": int64(1), "items": map[string]any{}}
		if v, ok := rawScene["enabled"]; ok {
			scene["enabled"] = asInt(v)
		}
		if v, ok := rawScene["support_bind"]; ok {
			scene["support_bind"] = asInt(v)
		}
		for _, p := range platformDefs {
			custom, exists := asMap(rawScene["items"])[p.Key]
			if !exists {
				continue
			}
			item := asMap(custom)
			cfg := settings.platforms[p.Key]
			entry := map[string]any{
				"platform": p.ID,
				"name":     p.Name,
				"enabled":  int64(1),
				"title":    firstNonEmpty(asText(item["title"]), asText(cfg["title"]), p.Title),
				"icon":     firstNonEmpty(asText(item["icon"]), asText(cfg["icon"]), p.Icon),
				"color":    firstNonEmpty(asText(item["color"]), asText(cfg["color"]), p.Color),
				"sort":     p.Sort,
				"visible":  p.WebDisplay,
			}
			if v, ok := item["enabled"]; ok {
				entry["enabled"] = asInt(v)
			}
			if v, ok := item["sort"]; ok {
				entry["sort"] = asInt(v)
			}
			if v, ok := item["visible"]; ok {
				entry["visible"] = asInt(v)
			}
			scene["items"].(map[string]any)[p.Key] = entry
		}
		settings.scenes[code] = scene
	}
	return settings
}

func sceneDisplay(item map[string]any, p platformDef) map[string]any {
	visible := int64(p.WebDisplay)
	if v, ok := item["visible"]; ok {
		visible = asInt(v)
	}
	if visible != 0 && visible != 1 && visible != 2 {
		visible = int64(p.WebDisplay)
	}
	return map[string]any{
		"title":       firstNonEmpty(asText(item["title"]), p.Title),
		"icon":        firstNonEmpty(asText(item["icon"]), p.Icon),
		"color":       firstNonEmpty(asText(item["color"]), p.Color),
		"sort":        asInt(item["sort"]),
		"visible":     visible,
		"web_display": visible,
		"web_visible": boolInt(visible == 1),
	}
}

func boolInt(v bool) int64 {
	if v {
		return 1
	}
	return 0
}

func (s thirdPartySettings) platformEnabled(p platformDef, renderScene string) bool {
	if !s.globalEnabled {
		return false
	}
	cfg := s.platforms[p.Key]
	if asInt(cfg["enabled"]) != 1 || asText(cfg["app_id"]) == "" || asText(cfg["app_secret"]) == "" {
		return false
	}
	if renderScene != "" {
		scene := s.scenes[renderScene]
		if asInt(scene["enabled"]) != 1 {
			return false
		}
		item := asMap(asMap(scene["items"])[p.Key])
		if len(item) == 0 || asInt(item["enabled"]) != 1 {
			return false
		}
	}
	return true
}

func (s thirdPartySettings) sceneEnabled(code string) bool {
	scene, ok := s.scenes[code]
	return ok && sceneCodePattern.MatchString(code) && asInt(scene["enabled"]) == 1
}

func (s thirdPartySettings) sceneBindable(code string) bool {
	scene, ok := s.scenes[code]
	return ok && sceneCodePattern.MatchString(code) && asInt(scene["enabled"]) == 1 && asInt(scene["support_bind"]) == 1
}

// Providers returns the enabled, credential-free platforms for a render scene.
func Providers(ctx context.Context, renderScene string) ([]map[string]any, error) {
	s := loadThirdPartySettings(ctx)
	if !s.globalEnabled {
		return []map[string]any{}, nil
	}
	scene, ok := s.scenes[renderScene]
	if !ok || asInt(scene["enabled"]) != 1 {
		return []map[string]any{}, nil
	}
	items := asMap(scene["items"])
	out := []map[string]any{}
	for key, raw := range items {
		p, ok := platformByKey(key)
		if !ok {
			continue
		}
		item := asMap(raw)
		if asInt(item["enabled"]) != 1 {
			continue
		}
		cfg := s.platforms[key]
		enabled := asInt(cfg["enabled"]) == 1
		configured := asText(cfg["app_id"]) != "" && asText(cfg["app_secret"]) != ""
		entry := map[string]any{
			"platform":     p.ID,
			"name":         p.Name,
			"type":         p.Key,
			"enabled":      boolInt(enabled),
			"configured":   boolInt(configured),
			"available":    boolInt(enabled && configured),
			"bind_mode":    p.bindMode(),
			"render_scene": renderScene,
		}
		for k, v := range sceneDisplay(item, *p) {
			entry[k] = v
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := asInt(out[i]["sort"]), asInt(out[j]["sort"])
		if a != b {
			return a < b
		}
		return asInt(out[i]["platform"]) < asInt(out[j]["platform"])
	})
	return out, nil
}

// RegistrationConfig returns the front-end new-member verification method.
func RegistrationConfig(ctx context.Context) map[string]any {
	return map[string]any{"verify_method": loadThirdPartySettings(ctx).registerVerify}
}

func baseURL(ctx context.Context, r *http.Request) string {
	if v := strings.TrimRight(os.Getenv("APP_URL"), "/"); v != "" {
		return v
	}
	if r != nil && r.Host != "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		return scheme + "://" + r.Host
	}
	return ""
}

func callbackURL(ctx context.Context, p platformDef, r *http.Request) string {
	slug := p.Key
	if p.ID == 5 {
		slug = "wechat-oa"
	}
	return baseURL(ctx, r) + "/api/auth/" + slug + "/callback"
}

func buildAuthorizeURL(p platformDef, cfg map[string]any, redirectURI, sceneID string) (string, error) {
	appID := url.QueryEscape(asText(cfg["app_id"]))
	redirect := url.QueryEscape(redirectURI)
	switch p.ID {
	case 1:
		return "https://graph.qq.com/oauth2.0/show?which=Login&display=pc&response_type=code&client_id=" + appID +
			"&redirect_uri=" + redirect + "&state=" + sceneID + "&scope=get_user_info", nil
	case 2:
		return "https://open.weixin.qq.com/connect/qrconnect?appid=" + appID +
			"&redirect_uri=" + redirect + "&response_type=code&scope=snsapi_login&state=" + sceneID + "#wechat_redirect", nil
	case 3:
		return "https://api.weibo.com/oauth2/authorize?client_id=" + appID +
			"&response_type=code&redirect_uri=" + redirect + "&state=" + sceneID, nil
	case 4:
		return "https://open.douyin.com/oauth2/authorize?client_key=" + appID +
			"&response_type=code&redirect_uri=" + redirect + "&scope=user_info&state=" + sceneID, nil
	case 5:
		return "https://open.weixin.qq.com/connect/oauth2/authorize?appid=" + appID +
			"&redirect_uri=" + redirect + "&response_type=code&scope=snsapi_userinfo&state=" + sceneID + "#wechat_redirect", nil
	case 6:
		return "", services.NewError(400, "小程序请在客户端调用 /api/auth/weapp")
	case 7:
		return "https://gitee.com/oauth/authorize?client_id=" + appID +
			"&redirect_uri=" + redirect + "&response_type=code&scope=user_info&state=" + sceneID, nil
	case 8:
		return "https://github.com/login/oauth/authorize?client_id=" + appID +
			"&redirect_uri=" + redirect + "&scope=read:user%20user:email&state=" + sceneID, nil
	}
	return "", services.NewError(400, "无效的平台类型")
}

func saveScene(ctx context.Context, id string, data map[string]any) error {
	return c(ctx).Put(ctx, scenePrefix+id, data, sceneTTL)
}

func loadScene(ctx context.Context, id string) (map[string]any, bool) {
	data, ok, _ := c(ctx).Get[map[string]any](ctx, scenePrefix+id)
	return data, ok
}

func deleteScene(ctx context.Context, id string) { _ = c(ctx).Forget(ctx, scenePrefix+id) }

func assertTenant(data map[string]any, tenantID string) error {
	sceneTenant := asText(data["tenant_id"])
	if sceneTenant != "" && tenantID != "" && sceneTenant != tenantID {
		return services.NewError(403, "授权场景与当前租户不匹配")
	}
	return nil
}

// Authorize creates a one-time OAuth scene and returns the authorization URL.
func Authorize(ctx context.Context, platformID int, purpose, renderScene, tenantID, memberID string, r *http.Request) (map[string]any, error) {
	p, ok := platformByID(platformID)
	if !ok {
		return nil, services.NewError(400, "无效的平台类型")
	}
	if purpose != "login" && purpose != "bind" {
		return nil, services.NewError(400, "无效的授权场景")
	}
	if renderScene == "" {
		if purpose == "bind" {
			renderScene = "member_bind"
		} else {
			renderScene = "web_login"
		}
	}
	s := loadThirdPartySettings(ctx)
	if !s.sceneEnabled(renderScene) {
		return nil, services.NewError(400, "无效的展示场景")
	}
	if purpose == "bind" && !s.sceneBindable(renderScene) {
		return nil, services.NewError(400, "该场景不支持第三方绑定")
	}
	if !s.platformEnabled(*p, renderScene) {
		return nil, services.NewError(400, "该第三方登录未启用或未配置")
	}
	if purpose == "bind" && memberID == "" {
		return nil, services.NewError(401, "用户未登录")
	}
	cfg := s.platforms[p.Key]
	redirectURI := firstNonEmpty(asText(cfg["redirect_uri"]), callbackURL(ctx, *p, r))
	sceneID, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	sceneID = "s_" + sceneID
	authURL, err := buildAuthorizeURL(*p, cfg, redirectURI, sceneID)
	if err != nil {
		return nil, err
	}
	scene := map[string]any{
		"scene_id":     sceneID,
		"platform":     p.ID,
		"purpose":      purpose,
		"render_scene": renderScene,
		"tenant_id":    nullable(tenantID),
		"member_id":    nullable(memberID),
		"status":       "pending",
		"redirect_uri": redirectURI,
		"created_at":   time.Now().Unix(),
	}
	if err := saveScene(ctx, sceneID, scene); err != nil {
		return nil, err
	}
	return map[string]any{
		"scene_id":      sceneID,
		"authorize_url": authURL,
		"qr_code":       "https://api.qrserver.com/v1/create-qr-code/?size=200x200&data=" + url.QueryEscape(authURL),
		"expires_in":    300,
	}, nil
}

// Status polls a scene, consuming it once it reaches a terminal state.
func Status(ctx context.Context, sceneID, tenantID string) (map[string]any, error) {
	scene, ok := loadScene(ctx, sceneID)
	if !ok {
		return map[string]any{"scene_id": sceneID, "status": "expired"}, nil
	}
	if err := assertTenant(scene, tenantID); err != nil {
		return nil, err
	}
	status := firstNonEmpty(asText(scene["status"]), "pending")
	if status != "pending" {
		deleteScene(ctx, sceneID)
	}
	out := map[string]any{
		"scene_id": sceneID,
		"status":   status,
		"platform": asInt(scene["platform"]),
		"purpose":  firstNonEmpty(asText(scene["purpose"]), "login"),
	}
	for _, field := range []string{"login_result", "ticket", "third_party", "reason"} {
		if v, ok := scene[field]; ok {
			out[field] = v
		}
	}
	return out, nil
}

func validateTicketData(ctx context.Context, ticket, tenantID string) (map[string]any, error) {
	if ticket == "" {
		return nil, services.NewError(400, "绑定凭证不能为空")
	}
	data, ok, _ := c(ctx).Get[map[string]any](ctx, ticketPrefix+ticket)
	if !ok || len(data) == 0 {
		return nil, services.NewError(400, "绑定凭证已过期或不存在")
	}
	if err := assertTenant(data, tenantID); err != nil {
		return nil, err
	}
	p, ok := platformByID(int(asInt(data["platform"])))
	if !ok || asText(asMap(data["third_party"])["openid"]) == "" {
		return nil, services.NewError(400, "绑定凭证无效")
	}
	if err := assertBindable(ctx, *p, asText(asMap(data["third_party"])["openid"]), asText(asMap(data["third_party"])["unionid"]), ""); err != nil {
		return nil, err
	}
	return data, nil
}

// ValidateRegisterTicket verifies that a bind ticket can be used for new registration.
func ValidateRegisterTicket(ctx context.Context, ticket, tenantID string) error {
	_, err := validateTicketData(ctx, ticket, tenantID)
	return err
}

func findThirdByOpenID(ctx context.Context, platformID int, openid string) (*thirdPartyRow, error) {
	row, err := db.Table(memberThirdTable).WhereEq("platform", platformID).WhereEq("openid", openid).
		OrderBy("id").First[thirdPartyRow](ctx)
	if err != nil {
		var missing *db.NotFoundError
		if errors.As(err, &missing) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

type thirdPartyRow struct {
	ID        int64   `db:"id"`
	MemberID  int64   `db:"member_id"`
	Platform  int64   `db:"platform"`
	OpenID    string  `db:"openid"`
	UnionID   *string `db:"unionid"`
	Nickname  *string `db:"nickname"`
	Avatar    *string `db:"avatar"`
	Gender    int64   `db:"gender"`
	Enabled   int64   `db:"enabled"`
	CreatedAt *int64  `db:"created_at"`
	UpdatedAt *int64  `db:"updated_at"`
}

func assertBindable(ctx context.Context, p platformDef, openid, unionid, memberID string) error {
	bound, err := findThirdByOpenID(ctx, p.ID, openid)
	if err != nil {
		return err
	}
	if bound != nil && strconv.FormatInt(bound.MemberID, 10) != memberID {
		return services.NewError(400, "该第三方账号已被其他用户绑定")
	}
	if unionid != "" {
		exists, err := db.Table(memberThirdTable).WhereEq("platform", p.ID).WhereEq("unionid", unionid).WhereEq("enabled", 1).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			row, err := db.Table(memberThirdTable).WhereEq("platform", p.ID).WhereEq("unionid", unionid).WhereEq("enabled", 1).First[thirdPartyRow](ctx)
			if err == nil && strconv.FormatInt(row.MemberID, 10) != memberID {
				return services.NewError(400, "该第三方账号已被其他用户绑定")
			}
		}
	}
	return nil
}

func bindThirdPartyRow(ctx context.Context, memberID int64, p platformDef, info map[string]any) error {
	now := time.Now().Unix()
	values := db.Values{
		"id":            snowflake.Next(),
		"member_id":     memberID,
		"platform":      p.ID,
		"openid":        asText(info["openid"]),
		"unionid":       nullable(asText(info["unionid"])),
		"nickname":      nullable(asText(info["nickname"])),
		"avatar":        nullable(asText(info["avatar"])),
		"gender":        int(asInt(info["gender"])),
		"country":       asText(info["country"]),
		"province":      asText(info["province"]),
		"city":          asText(info["city"]),
		"access_token":  asText(info["access_token"]),
		"refresh_token": asText(info["refresh_token"]),
		"enabled":       1,
		"created_at":    now,
		"updated_at":    now,
	}
	return db.Table(memberThirdTable).Insert(ctx, values)
}

// BindTicket binds the third-party identity carried by a one-time ticket to
// the authenticated member.
func BindTicket(ctx context.Context, ticket, tenantID, memberID, ip string) (map[string]any, error) {
	if memberID == "" {
		return nil, services.NewError(401, "用户未登录")
	}
	data, err := validateTicketData(ctx, ticket, tenantID)
	if err != nil {
		return nil, err
	}
	p, _ := platformByID(int(asInt(data["platform"])))
	info := asMap(data["third_party"])
	if err := assertBindable(ctx, *p, asText(info["openid"]), asText(info["unionid"]), memberID); err != nil {
		return nil, err
	}
	if bound, err := findThirdByOpenID(ctx, p.ID, asText(info["openid"])); err != nil {
		return nil, err
	} else if bound == nil {
		mid, _ := strconv.ParseInt(memberID, 10, 64)
		if err := bindThirdPartyRow(ctx, mid, *p, info); err != nil {
			return nil, err
		}
	}
	_ = c(ctx).Forget(ctx, ticketPrefix+ticket)
	mid, _ := strconv.ParseInt(memberID, 10, 64)
	m, err := FindMemberByID(ctx, mid)
	if err != nil || m == nil || m.Enabled != 1 {
		return nil, services.NewError(401, "用户状态异常")
	}
	return BuildLoginResult(ctx, m, ip)
}

// RegisterWithEmail creates a new member from an email code and binds the ticket.
func RegisterWithEmail(ctx context.Context, in map[string]any, tenantID, ip string) (map[string]any, error) {
	ticket, email, code := Strings(in, "ticket"), Strings(in, "email"), Strings(in, "code")
	if ticket == "" || email == "" || code == "" {
		return nil, services.NewError(400, "注册绑定参数不完整")
	}
	data, err := validateTicketData(ctx, ticket, tenantID)
	if err != nil {
		return nil, err
	}
	p, _ := platformByID(int(asInt(data["platform"])))
	info := asMap(data["third_party"])
	if err := VerifyEmailCode(ctx, email, code); err != nil {
		return nil, err
	}
	if exists, err := db.Table(memberTable).WhereNull("deleted_at").WhereEq("email", email).Exists(ctx); err != nil {
		return nil, err
	} else if exists {
		return nil, services.NewError(400, "该邮箱已注册")
	}
	localPart := strings.Split(email, "@")[0]
	if idx := strings.Index(localPart, "@"); idx >= 0 {
		localPart = localPart[:idx]
	}
	randPwd, _ := randomHex(16)
	m, err := CreateMember(ctx, "user_"+randPwd[:10], randPwd,
		firstNonEmpty(asText(info["nickname"]), "用户_"+localPart), "", email, asText(info["avatar"]))
	if err != nil {
		return nil, err
	}
	if err := bindThirdPartyRow(ctx, m.ID, *p, info); err != nil {
		return nil, err
	}
	_ = c(ctx).Forget(ctx, ticketPrefix+ticket)
	_ = c(ctx).Forget(ctx, "email_code:"+email)
	return BuildLoginResult(ctx, m, ip)
}

// RegisterWithMobileThirdParty creates a new member from an SMS code and binds the ticket.
func RegisterWithMobileThirdParty(ctx context.Context, in map[string]any, tenantID, ip string) (map[string]any, error) {
	ticket, mobile, code := Strings(in, "ticket"), Strings(in, "mobile"), Strings(in, "code")
	if ticket == "" || mobile == "" || code == "" {
		return nil, services.NewError(400, "注册绑定参数不完整")
	}
	data, err := validateTicketData(ctx, ticket, tenantID)
	if err != nil {
		return nil, err
	}
	if !mobilePattern.MatchString(mobile) {
		return nil, services.NewError(400, "手机号格式不正确")
	}
	if err := VerifySmsCode(ctx, mobile, code); err != nil {
		return nil, err
	}
	if exists, err := db.Table(memberTable).WhereNull("deleted_at").WhereEq("phone", mobile).Exists(ctx); err != nil {
		return nil, err
	} else if exists {
		return nil, services.NewError(400, "该手机号已注册")
	}
	p, _ := platformByID(int(asInt(data["platform"])))
	info := asMap(data["third_party"])
	suffix := mobile[len(mobile)-4:]
	randPwd, _ := randomHex(16)
	m, err := CreateMember(ctx, "user_"+suffix, randPwd,
		firstNonEmpty(asText(info["nickname"]), "用户_"+suffix), mobile, "", asText(info["avatar"]))
	if err != nil {
		return nil, err
	}
	if err := bindThirdPartyRow(ctx, m.ID, *p, info); err != nil {
		return nil, err
	}
	_ = c(ctx).Forget(ctx, ticketPrefix+ticket)
	return BuildLoginResult(ctx, m, ip)
}

// BindThirdParty is the legacy ticket-based bind endpoint.
func BindThirdParty(ctx context.Context, in map[string]any, tenantID, memberID, ip string) (map[string]any, error) {
	ticket := Strings(in, "ticket")
	if ticket == "" {
		return nil, services.NewError(400, "请通过第三方授权完成绑定")
	}
	return BindTicket(ctx, ticket, tenantID, memberID, ip)
}

// UnbindThirdParty soft-deletes the member's binding for a platform.
func UnbindThirdParty(ctx context.Context, platformID int, memberID string) error {
	if _, ok := platformByID(platformID); !ok {
		return services.NewError(400, "无效的平台类型")
	}
	if memberID == "" {
		return services.NewError(401, "用户未登录")
	}
	mid, _ := strconv.ParseInt(memberID, 10, 64)
	exists, err := db.Table(memberThirdTable).WhereEq("member_id", mid).WhereEq("platform", platformID).WhereEq("enabled", 1).Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return services.NewError(404, "未找到绑定记录")
	}
	_, err = db.Table(memberThirdTable).WhereEq("member_id", mid).WhereEq("platform", platformID).
		Update(ctx, db.Values{"enabled": 0, "updated_at": time.Now().Unix()})
	return err
}

// GetThirdPartyList lists the member's visible platform bindings.
func GetThirdPartyList(ctx context.Context, renderScene, memberID string) ([]map[string]any, error) {
	s := loadThirdPartySettings(ctx)
	if !s.sceneBindable(renderScene) {
		renderScene = "member_bind"
	}
	if !s.sceneBindable(renderScene) {
		return []map[string]any{}, nil
	}
	if memberID == "" {
		return nil, services.NewError(401, "用户未登录")
	}
	mid, _ := strconv.ParseInt(memberID, 10, 64)
	rows, err := db.Table(memberThirdTable).WhereEq("member_id", mid).WhereEq("enabled", 1).
		OrderBy("id").Get[thirdPartyRow](ctx)
	if err != nil {
		return nil, err
	}
	bound := map[int]thirdPartyRow{}
	for _, row := range rows {
		bound[int(row.Platform)] = row
	}
	items := asMap(s.scenes[renderScene]["items"])
	out := []map[string]any{}
	for _, p := range platformDefs {
		custom, exists := items[p.Key]
		if !exists {
			continue
		}
		item := asMap(custom)
		enabled := s.platformEnabled(p, renderScene)
		display := sceneDisplay(item, p)
		if !enabled || asInt(display["web_visible"]) != 1 {
			continue
		}
		row, isBound := bound[p.ID]
		entry := map[string]any{
			"type":      p.Key,
			"name":      p.Name,
			"platform":  p.ID,
			"bind_mode": p.bindMode(),
			"enabled":   boolInt(enabled),
			"binded":    isBound,
		}
		for k, v := range display {
			entry[k] = v
		}
		if isBound {
			account := deref(row.Nickname)
			if account == "" {
				account = row.OpenID
			}
			entry["info"] = map[string]any{
				"account": account,
				"avatar":  deref(row.Avatar),
				"gender":  row.Gender,
				"openid":  row.OpenID,
			}
			ts := row.UpdatedAt
			if ts == nil {
				ts = row.CreatedAt
			}
			if ts != nil {
				entry["bind_time"] = time.Unix(*ts, 0).Format("2006-01-02 15:04:05")
			} else {
				entry["bind_time"] = ""
			}
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := asInt(out[i]["sort"]), asInt(out[j]["sort"])
		if a != b {
			return a < b
		}
		return asInt(out[i]["platform"]) < asInt(out[j]["platform"])
	})
	return out, nil
}

// GenerateBindQrCode starts a QR-code binding scene (WeChat Open Platform).
func GenerateBindQrCode(ctx context.Context, platformID int, renderScene, tenantID, memberID string, r *http.Request) (map[string]any, error) {
	p, ok := platformByID(platformID)
	if !ok || p.bindMode() != "qr" {
		return nil, services.NewError(400, "该平台不支持扫码绑定")
	}
	if memberID == "" {
		return nil, services.NewError(401, "用户未登录")
	}
	return Authorize(ctx, platformID, "bind", renderScene, tenantID, memberID, r)
}

// RelayCallback resolves an OAuth code handed over by the front end.
func RelayCallback(ctx context.Context, scene, code, tenantID string, r *http.Request) (string, error) {
	data, ok := loadScene(ctx, scene)
	if !ok {
		return "", services.NewError(400, "授权已过期或不存在")
	}
	if err := assertTenant(data, tenantID); err != nil {
		return "", err
	}
	p, ok := platformByID(int(asInt(data["platform"])))
	if !ok {
		return "", services.NewError(400, "授权平台无效")
	}
	return HandleCallback(ctx, p.Key, scene, code, r)
}

func frontendCallbackURL(ctx context.Context, scene map[string]any, r *http.Request) string {
	params := url.Values{}
	params.Set("scene", asText(scene["scene_id"]))
	for _, key := range []string{"purpose", "platform", "render_scene"} {
		if v := asText(scene[key]); v != "" {
			params.Set(key, v)
		}
	}
	prefix := ""
	if r != nil && r.Header.Get("X-Path-Prefix") != "" {
		prefix = strings.TrimRight(r.Header.Get("X-Path-Prefix"), "/")
	}
	return baseURL(ctx, r) + prefix + "/auth/third-party?" + params.Encode()
}

// HandleCallback exchanges an OAuth code for a third-party identity and
// writes the resulting status into the scene.
func HandleCallback(ctx context.Context, platformKey, scene, code string, r *http.Request) (string, error) {
	p, ok := platformByKey(platformKey)
	if !ok {
		return "", services.NewError(400, "无效的平台类型")
	}
	data, ok := loadScene(ctx, scene)
	if !ok {
		return "", services.NewError(400, "授权已过期或不存在")
	}
	if int(asInt(data["platform"])) != p.ID {
		return "", services.NewError(400, "授权平台不匹配")
	}
	info, err := fetchUserInfo(ctx, *p, code, asText(data["redirect_uri"]))
	if err != nil || asText(info["openid"]) == "" {
		reason := "获取第三方用户信息失败"
		if err != nil {
			reason = err.Error()
		}
		data["status"] = "failed"
		data["reason"] = reason
	} else {
		data, err = resolveIdentity(ctx, data, info, "", "")
		if err != nil {
			data["status"] = "failed"
			data["reason"] = err.Error()
		}
	}
	_ = saveScene(ctx, scene, data)
	return frontendCallbackURL(ctx, data, r), nil
}

func resolveIdentity(ctx context.Context, scene map[string]any, info map[string]any, tenantID, ip string) (map[string]any, error) {
	p, ok := platformByID(int(asInt(scene["platform"])))
	if !ok {
		return nil, services.NewError(400, "无效的平台类型")
	}
	openid, unionid := asText(info["openid"]), asText(info["unionid"])
	if asText(scene["purpose"]) == "bind" && asText(scene["member_id"]) != "" {
		memberID := asText(scene["member_id"])
		if err := assertBindable(ctx, *p, openid, unionid, memberID); err != nil {
			return nil, err
		}
		if bound, err := findThirdByOpenID(ctx, p.ID, openid); err != nil {
			return nil, err
		} else if bound == nil {
			mid, _ := strconv.ParseInt(memberID, 10, 64)
			if err := bindThirdPartyRow(ctx, mid, *p, info); err != nil {
				return nil, err
			}
		}
		scene["status"] = "success"
		return scene, nil
	}

	var member *svcmember.MemberRow
	bound, err := findThirdByOpenID(ctx, p.ID, openid)
	if err != nil {
		return nil, err
	}
	if bound != nil {
		member, err = FindMemberByID(ctx, bound.MemberID)
		if err != nil {
			return nil, err
		}
	}
	if member == nil && unionid != "" {
		row, err := db.Table(memberThirdTable).WhereEq("platform", p.ID).WhereEq("unionid", unionid).WhereEq("enabled", 1).
			OrderBy("id").First[thirdPartyRow](ctx)
		if err == nil {
			member, err = FindMemberByID(ctx, row.MemberID)
			if err != nil {
				return nil, err
			}
		}
	}
	if member != nil && member.Enabled == 1 {
		result, err := BuildLoginResult(ctx, member, ip)
		if err != nil {
			return nil, err
		}
		scene["status"] = "success"
		scene["login_result"] = result
		return scene, nil
	}

	ticket, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	ticket = "t_" + ticket
	ticketData := map[string]any{
		"ticket":      ticket,
		"platform":    p.ID,
		"tenant_id":   nullable(firstNonEmpty(asText(scene["tenant_id"]), tenantID)),
		"third_party": info,
		"created_at":  time.Now().Unix(),
	}
	if err := c(ctx).Put(ctx, ticketPrefix+ticket, ticketData, sceneTTL); err != nil {
		return nil, err
	}
	scene["status"] = "need_bind"
	scene["ticket"] = ticket
	scene["third_party"] = map[string]any{
		"platform": p.ID,
		"name":     asText(info["nickname"]),
		"avatar":   asText(info["avatar"]),
		"openid":   openid,
	}
	return scene, nil
}

// HandleWeappLogin signs in via a WeChat Mini Program code.
func HandleWeappLogin(ctx context.Context, in map[string]any, tenantID, ip string) (map[string]any, error) {
	code := Strings(in, "code")
	if code == "" {
		return nil, services.NewError(400, "登录 code 不能为空")
	}
	p, _ := platformByID(6)
	s := loadThirdPartySettings(ctx)
	if !s.platformEnabled(*p, "") {
		return nil, services.NewError(400, "小程序登录未启用或未配置")
	}
	cfg := s.platforms[p.Key]
	q := url.Values{"appid": {asText(cfg["app_id"])}, "secret": {asText(cfg["app_secret"])},
		"js_code": {code}, "grant_type": {"authorization_code"}}
	body, err := httpRequest(ctx, "GET", "https://api.weixin.qq.com/sns/jscode2session?"+q.Encode(), nil, nil)
	if err != nil {
		return nil, services.NewError(400, "小程序登录失败："+err.Error())
	}
	var session map[string]any
	_ = json.Unmarshal(body, &session)
	openid := asText(session["openid"])
	if openid == "" {
		return nil, services.NewError(400, "小程序登录失败："+asText(session["errmsg"]))
	}
	info := map[string]any{"openid": openid, "unionid": asText(session["unionid"])}
	if enc, iv := Strings(in, "encrypted_data"), Strings(in, "iv"); enc != "" && iv != "" {
		if decrypted, err := decryptWeappData(enc, asText(session["session_key"]), iv); err == nil {
			info["nickname"] = asText(decrypted["nickName"])
			info["avatar"] = asText(decrypted["avatarUrl"])
			info["gender"] = convertGender(asText(decrypted["gender"]))
			info["country"] = asText(decrypted["country"])
			info["province"] = asText(decrypted["province"])
			info["city"] = asText(decrypted["city"])
		}
	}
	scene := map[string]any{"platform": p.ID, "purpose": "login", "tenant_id": nullable(tenantID)}
	return resolveIdentity(ctx, scene, info, tenantID, ip)
}

// HandleWechatOaLogin signs in via a WeChat Official Account code.
func HandleWechatOaLogin(ctx context.Context, in map[string]any, tenantID, ip string) (map[string]any, error) {
	code := Strings(in, "code")
	if code == "" {
		return nil, services.NewError(400, "授权码不能为空")
	}
	p, _ := platformByID(5)
	s := loadThirdPartySettings(ctx)
	if !s.platformEnabled(*p, "") {
		return nil, services.NewError(400, "公众号登录未启用或未配置")
	}
	info, err := fetchUserInfo(ctx, *p, code, "")
	if err != nil {
		return nil, services.NewError(400, err.Error())
	}
	scene := map[string]any{"platform": p.ID, "purpose": "login", "tenant_id": nullable(tenantID)}
	return resolveIdentity(ctx, scene, info, tenantID, ip)
}

// CheckWechatAvailability reports the switch state for WeChat logins.
func CheckWechatAvailability(ctx context.Context) map[string]any {
	s := loadThirdPartySettings(ctx)
	oa, _ := platformByID(5)
	weapp, _ := platformByID(6)
	return map[string]any{
		"wechat_enabled": s.platformEnabled(*oa, ""),
		"weapp_enabled":  s.platformEnabled(*weapp, ""),
	}
}

func convertGender(v string) int {
	switch strings.ToLower(v) {
	case "男", "m", "male", "1":
		return 1
	case "女", "f", "female", "2":
		return 2
	default:
		return 0
	}
}

func decryptWeappData(encrypted, sessionKey, iv string) (map[string]any, error) {
	key, err := base64.StdEncoding.DecodeString(sessionKey)
	if err != nil || len(key) != 32 {
		return nil, errors.New("invalid session key")
	}
	ivBytes, err := base64.StdEncoding.DecodeString(iv)
	if err != nil || len(ivBytes) != aes.BlockSize {
		return nil, errors.New("invalid iv")
	}
	raw, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil || len(raw) < aes.BlockSize {
		return nil, errors.New("invalid encrypted data")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(raw)-aes.BlockSize)
	cipher.NewCBCDecrypter(block, ivBytes).CryptBlocks(plain, raw[aes.BlockSize:])
	pad := int(plain[len(plain)-1])
	if pad <= 0 || pad > aes.BlockSize || pad > len(plain) {
		return nil, errors.New("invalid padding")
	}
	var out map[string]any
	if err := json.Unmarshal(plain[:len(plain)-pad], &out); err != nil {
		return nil, err
	}
	return out, nil
}

var httpClient = &http.Client{Timeout: 15 * time.Second}

func httpRequest(ctx context.Context, method, target string, form url.Values, headers map[string]string) ([]byte, error) {
	if relay := strings.TrimRight(os.Getenv("THIRD_PARTY_HTTP_RELAY"), "/"); relay != "" && relay != "0" {
		payload, _ := json.Marshal(map[string]any{"method": method, "url": target, "headers": headers, "body": form.Encode()})
		req, err := http.NewRequestWithContext(ctx, "POST", relay+"/relay", strings.NewReader(string(payload)))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		return io.ReadAll(res.Body)
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(res.Body)
}

func jsonRequest(ctx context.Context, method, target string, body any, headers map[string]string) (map[string]any, error) {
	var reader io.Reader
	if body != nil {
		var raw []byte
		var err error
		if values, ok := body.(url.Values); ok {
			raw = []byte(values.Encode())
		} else {
			raw, err = json.Marshal(body)
			if err != nil {
				return nil, err
			}
		}
		reader = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		// Some providers (QQ me) answer JSONP.
		start, end := strings.Index(string(raw), "{"), strings.LastIndex(string(raw), "}")
		if start >= 0 && end > start {
			_ = json.Unmarshal(raw[start:end+1], &out)
		}
	}
	if out == nil {
		return nil, errors.New("invalid OAuth response")
	}
	return out, nil
}

func fetchUserInfo(ctx context.Context, p platformDef, code, redirectURI string) (map[string]any, error) {
	s := loadThirdPartySettings(ctx)
	cfg := s.platforms[p.Key]
	appID, secret := asText(cfg["app_id"]), asText(cfg["app_secret"])
	switch p.ID {
	case 1: // QQ
		q := url.Values{"grant_type": {"authorization_code"}, "client_id": {appID}, "client_secret": {secret}, "code": {code}, "redirect_uri": {redirectURI}}
		raw, err := httpRequest(ctx, "GET", "https://graph.qq.com/oauth2.0/token?"+q.Encode(), nil, nil)
		if err != nil {
			return nil, err
		}
		vals, _ := url.ParseQuery(string(raw))
		token := vals.Get("access_token")
		if token == "" {
			return nil, errors.New("获取 QQ access_token 失败")
		}
		meRaw, err := httpRequest(ctx, "GET", "https://graph.qq.com/oauth2.0/me?access_token="+url.QueryEscape(token), nil, nil)
		if err != nil {
			return nil, err
		}
		me := map[string]any{}
		start, end := strings.Index(string(meRaw), "{"), strings.LastIndex(string(meRaw), "}")
		if start >= 0 && end > start {
			_ = json.Unmarshal(meRaw[start:end+1], &me)
		}
		openid := asText(me["openid"])
		if openid == "" {
			return nil, errors.New("获取 QQ openid 失败")
		}
		u := url.Values{"access_token": {token}, "oauth_consumer_key": {appID}, "openid": {openid}}
		user, err := jsonRequest(ctx, "GET", "https://graph.qq.com/user/get_user_info?"+u.Encode(), nil, nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{"openid": openid, "nickname": asText(user["nickname"]), "avatar": asText(user["figureurl_qq_2"]),
			"gender": convertGender(asText(user["gender"]))}, nil
	case 2, 5: // WeChat Open Platform / Official Account
		q := url.Values{"appid": {appID}, "secret": {secret}, "code": {code}, "grant_type": {"authorization_code"}}
		if p.ID == 2 {
			q.Set("redirect_uri", redirectURI)
		}
		token, err := jsonRequest(ctx, "GET", "https://api.weixin.qq.com/sns/oauth2/access_token?"+q.Encode(), nil, nil)
		if err != nil {
			return nil, err
		}
		openid := asText(token["openid"])
		if openid == "" {
			return nil, errors.New("微信授权失败：" + asText(token["errmsg"]))
		}
		if p.ID == 5 && asText(token["scope"]) == "snsapi_base" {
			return map[string]any{"openid": openid, "unionid": asText(token["unionid"]), "access_token": asText(token["access_token"]),
				"refresh_token": asText(token["refresh_token"])}, nil
		}
		u := url.Values{"access_token": {asText(token["access_token"])}, "openid": {openid}, "lang": {"zh_CN"}}
		user, err := jsonRequest(ctx, "GET", "https://api.weixin.qq.com/sns/userinfo?"+u.Encode(), nil, nil)
		if err != nil {
			return nil, err
		}
		if asText(user["errcode"]) != "" && asText(user["errcode"]) != "0" {
			return nil, errors.New("获取微信用户信息失败：" + asText(user["errmsg"]))
		}
		return map[string]any{"openid": openid, "unionid": asText(user["unionid"]), "nickname": asText(user["nickname"]),
			"avatar": asText(user["headimgurl"]), "gender": int(asInt(user["sex"])), "country": asText(user["country"]),
			"province": asText(user["province"]), "city": asText(user["city"]),
			"access_token": asText(token["access_token"]), "refresh_token": asText(token["refresh_token"])}, nil
	case 3: // Weibo
		form := url.Values{"client_id": {appID}, "client_secret": {secret}, "grant_type": {"authorization_code"},
			"code": {code}, "redirect_uri": {redirectURI}}
		token, err := jsonRequest(ctx, "POST", "https://api.weibo.com/oauth2/access_token", form, nil)
		if err != nil {
			return nil, err
		}
		q := url.Values{"access_token": {asText(token["access_token"])}, "uid": {asText(token["uid"])}}
		user, err := jsonRequest(ctx, "GET", "https://api.weibo.com/2/users/show.json?"+q.Encode(), nil, nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{"openid": asText(user["id"]), "nickname": asText(user["screen_name"]),
			"avatar": asText(user["avatar_large"]), "gender": convertGender(asText(user["gender"])),
			"access_token": asText(token["access_token"])}, nil
	case 4: // Douyin
		form := url.Values{"client_key": {appID}, "client_secret": {secret}, "code": {code}, "grant_type": {"authorization_code"}}
		token, err := jsonRequest(ctx, "POST", "https://open.douyin.com/oauth/access_token/", form, nil)
		if err != nil {
			return nil, err
		}
		access := asMap(token["data"])["access_token"]
		u := url.Values{"access_token": {asText(access)}, "open_id": {asText(asMap(token["data"])["open_id"])}}
		resp, err := jsonRequest(ctx, "GET", "https://open.douyin.com/oauth/userinfo/?"+u.Encode(), nil, nil)
		if err != nil {
			return nil, err
		}
		uInfo := asMap(resp["data"])
		return map[string]any{"openid": asText(uInfo["open_id"]), "unionid": asText(uInfo["union_id"]),
			"nickname": asText(uInfo["nickname"]), "avatar": asText(uInfo["avatar"]),
			"gender": int(asInt(uInfo["gender"])) - 1, "access_token": asText(access)}, nil
	case 7: // Gitee
		form := url.Values{"grant_type": {"authorization_code"}, "client_id": {appID}, "redirect_uri": {redirectURI},
			"code": {code}, "client_secret": {secret}}
		token, err := jsonRequest(ctx, "POST", "https://gitee.com/oauth/token", form, nil)
		if err != nil {
			return nil, err
		}
		q := url.Values{"access_token": {asText(token["access_token"])}}
		user, err := jsonRequest(ctx, "GET", "https://gitee.com/api/v5/user?"+q.Encode(), nil, nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{"openid": strconv.FormatInt(asInt(user["id"]), 10), "nickname": asText(user["name"]),
			"avatar": asText(user["avatar_url"]), "access_token": asText(token["access_token"])}, nil
	case 8: // GitHub
		form := url.Values{"client_id": {appID}, "client_secret": {secret}, "code": {code}, "redirect_uri": {redirectURI}}
		token, err := jsonRequest(ctx, "POST", "https://github.com/login/oauth/access_token", form, nil)
		if err != nil {
			return nil, err
		}
		user, err := jsonRequest(ctx, "GET", "https://api.github.com/user", nil, map[string]string{
			"Authorization": "Bearer " + asText(token["access_token"]), "User-Agent": "madong"})
		if err != nil {
			return nil, err
		}
		return map[string]any{"openid": strconv.FormatInt(asInt(user["id"]), 10), "nickname": asText(user["name"]),
			"avatar": asText(user["avatar_url"]), "access_token": asText(token["access_token"])}, nil
	}
	return nil, services.NewError(400, "无效的平台类型")
}

// WeChatAuthCode creates an OAuth authorization URL for the system endpoint.
func WeChatAuthCode(ctx context.Context, r *http.Request, redirectURL string) (map[string]any, error) {
	if redirectURL == "" {
		return nil, services.NewError(400, "回调URL不能为空")
	}
	s := loadThirdPartySettings(ctx)
	p, _ := platformByID(5)
	cfg := s.platforms[p.Key]
	if asText(cfg["app_id"]) == "" || asText(cfg["app_secret"]) == "" {
		return nil, services.NewError(400, "微信配置未完成")
	}
	state, _ := randomHex(8)
	q := url.Values{"appid": {asText(cfg["app_id"])}, "redirect_uri": {redirectURL}, "response_type": {"code"},
		"scope": {"snsapi_userinfo"}, "state": {state}}
	return map[string]any{"auth_url": "https://open.weixin.qq.com/connect/oauth2/authorize?" + q.Encode() + "#wechat_redirect",
		"state": state}, nil
}

// WeChatUserInfo resolves the WeChat identity by authorization code.
func WeChatUserInfo(ctx context.Context, code string) (map[string]any, error) {
	p, _ := platformByID(5)
	s := loadThirdPartySettings(ctx)
	if asText(s.platforms[p.Key]["app_id"]) == "" {
		return nil, services.NewError(400, "微信公众号配置未完成")
	}
	if code == "" {
		return nil, services.NewError(400, "微信授权失败：授权码不能为空")
	}
	info, err := fetchUserInfo(ctx, *p, code, "")
	if err != nil {
		return nil, services.NewError(400, "获取微信用户信息失败："+err.Error())
	}
	return info, nil
}

// WeChatJssdkConfig signs a JSSDK configuration for the given page URL.
func WeChatJssdkConfig(ctx context.Context, pageURL string) (map[string]any, error) {
	if pageURL == "" {
		return nil, services.NewError(400, "URL不能为空")
	}
	s := loadThirdPartySettings(ctx)
	p, _ := platformByID(5)
	cfg := s.platforms[p.Key]
	appID, secret := asText(cfg["app_id"]), asText(cfg["app_secret"])
	if appID == "" || secret == "" {
		return nil, services.NewError(400, "微信配置未完成")
	}
	ticket, ok, _ := c(ctx).Get[string](ctx, wechatTicketCache)
	if !ok || ticket == "" {
		token, ok, _ := c(ctx).Get[string](ctx, wechatTokenCache)
		if !ok || token == "" {
			q := url.Values{"grant_type": {"client_credential"}, "appid": {appID}, "secret": {secret}}
			resp, err := jsonRequest(ctx, "GET", "https://api.weixin.qq.com/cgi-bin/token?"+q.Encode(), nil, nil)
			if err != nil || asText(resp["access_token"]) == "" {
				return nil, services.NewError(400, "获取微信 access_token 失败")
			}
			token = asText(resp["access_token"])
			_ = c(ctx).Put(ctx, wechatTokenCache, token, 7200*time.Second)
		}
		q := url.Values{"access_token": {token}, "type": {"jsapi"}}
		resp, err := jsonRequest(ctx, "GET", "https://api.weixin.qq.com/cgi-bin/ticket/getticket?"+q.Encode(), nil, nil)
		if err != nil || asText(resp["ticket"]) == "" {
			return nil, services.NewError(400, "获取 JSSDK ticket 失败")
		}
		ticket = asText(resp["ticket"])
		_ = c(ctx).Put(ctx, wechatTicketCache, ticket, 7200*time.Second)
	}
	nonce, _ := randomHex(8)
	ts := time.Now().Unix()
	sign := sha1.Sum([]byte(fmt.Sprintf("jsapi_ticket=%s&noncestr=%s&timestamp=%d&url=%s", ticket, nonce, ts, pageURL)))
	return map[string]any{
		"appId":     appID,
		"timestamp": ts,
		"nonceStr":  nonce,
		"signature": hex.EncodeToString(sign[:]),
		"url":       pageURL,
	}, nil
}

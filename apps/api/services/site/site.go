// Package site implements the front-end site content services ported from
// PHP app/service/api/site.
package site

import (
	"bytes"
	"context"
	"encoding/json"
	"go.laravel.com/db"
	svcweb "madong/apps/admin/services/web"
	"madong/apps/api/services"
	svcauth "madong/apps/api/services/auth"
	"madong/core/foundation/snowflake"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	tableAdv    = "web_adv"
	tableLink   = "web_link"
	tableMenu   = "web_menu"
	tableConfig = "sys_config"
)

type advRow struct {
	ID          int64   `db:"id" json:"id"`
	Title       string  `db:"title" json:"title"`
	Link        *string `db:"link" json:"link"`
	Image       string  `db:"image" json:"image"`
	Description *string `db:"description" json:"description"`
	Sort        int64   `db:"sort" json:"sort"`
	Enabled     int64   `db:"enabled" json:"enabled"`
	StartTime   *string `db:"start_time" json:"start_time"`
	EndTime     *string `db:"end_time" json:"end_time"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt   *int64  `db:"deleted_at" json:"deleted_at"`
}

type linkRow struct {
	ID          int64   `db:"id" json:"id"`
	Name        string  `db:"name" json:"name"`
	URL         string  `db:"url" json:"url"`
	Logo        *string `db:"logo" json:"logo"`
	Description *string `db:"description" json:"description"`
	Contact     *string `db:"contact" json:"contact"`
	Category    string  `db:"category" json:"category"`
	Target      string  `db:"target" json:"target"`
	Enabled     int64   `db:"enabled" json:"enabled"`
	Sort        int64   `db:"sort" json:"sort"`
	ClickCount  int64   `db:"click_count" json:"click_count"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt   *int64  `db:"deleted_at" json:"deleted_at"`
}

type menuRow struct {
	ID        int64   `db:"id" json:"id"`
	PID       int64   `db:"pid" json:"pid"`
	App       string  `db:"app" json:"app"`
	Category  string  `db:"category" json:"category"`
	Source    string  `db:"source" json:"source"`
	Code      *string `db:"code" json:"code"`
	IsPublic  int64   `db:"is_public" json:"is_public"`
	IsNoAuth  int64   `db:"is_no_auth" json:"is_no_auth"`
	Name      string  `db:"name" json:"name"`
	URL       *string `db:"url" json:"url"`
	Icon      *string `db:"icon" json:"icon"`
	Level     int64   `db:"level" json:"level"`
	Type      int64   `db:"type" json:"type"`
	Sort      int64   `db:"sort" json:"sort"`
	Target    int64   `db:"target" json:"target"`
	Extra     *string `db:"extra" json:"extra"`
	IsShow    int64   `db:"is_show" json:"is_show"`
	Enabled   int64   `db:"enabled" json:"enabled"`
	CreatedAt *int64  `db:"created_at" json:"created_at"`
	UpdatedAt *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt *int64  `db:"deleted_at" json:"deleted_at"`
}

func structToMap(v any) map[string]any {
	raw, err := json.Marshal(v)
	if err != nil {
		return map[string]any{}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	out := map[string]any{}
	if dec.Decode(&out) != nil {
		return map[string]any{}
	}
	return out
}

func parseTimeValue(raw *string) int64 {
	if raw == nil {
		return 0
	}
	text := strings.TrimSpace(*raw)
	if text == "" {
		return 0
	}
	if n, err := strconv.ParseInt(text, 10, 64); err == nil {
		return n
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02", time.RFC3339} {
		if t, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return t.Unix()
		}
	}
	return 0
}

// Ads returns enabled advertisements within their effective time window.
func Ads(ctx context.Context) ([]map[string]any, error) {
	rows, err := db.Table(tableAdv).WhereNull("deleted_at").WhereEq("enabled", 1).
		OrderBy("sort").OrderBy("id").Get[advRow](ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	out := []map[string]any{}
	for _, item := range rows {
		row := structToMap(item)
		start := parseTimeValue(item.StartTime)
		end := parseTimeValue(item.EndTime)
		if start > 0 && now < start {
			continue
		}
		if end > 0 && now > end {
			continue
		}
		row["enabled_text"] = enabledLabel(item.Enabled)
		out = append(out, row)
	}
	return out, nil
}

func enabledLabel(v int64) string {
	if v == 1 {
		return "启用"
	}
	if v == 0 {
		return "禁用"
	}
	return "未知"
}

// Links returns enabled friendly links ordered by category and sort.
func Links(ctx context.Context, linkType string) ([]map[string]any, error) {
	q := db.Table(tableLink).WhereNull("deleted_at").WhereEq("enabled", 1)
	if linkType != "" {
		q = q.WhereEq("category", linkType)
	} else {
		q = q.OrderBy("category")
	}
	rows, err := q.OrderBy("sort").OrderBy("id").Get[linkRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, item := range rows {
		row := structToMap(item)
		row["target_text"] = targetLabel(item.Target)
		row["enabled_text"] = enabledLabel(item.Enabled)
		out = append(out, row)
	}
	return out, nil
}

func targetLabel(v string) string {
	switch v {
	case "_blank":
		return "新窗口"
	case "_self":
		return "当前窗口"
	default:
		return "未知"
	}
}

var httpURLPattern = regexp.MustCompile(`^https?://`)

// ApplyLink records a new friendly-link application (disabled by default).
func ApplyLink(ctx context.Context, in map[string]any) error {
	name := strings.TrimSpace(svcauth.Strings(in, "name"))
	rawURL := strings.TrimSpace(svcauth.Strings(in, "url"))
	if name == "" || len([]rune(name)) > 64 {
		return services.NewError(400, "站点名称不能为空且不能超过64字")
	}
	if !httpURLPattern.MatchString(rawURL) {
		rawURL = "https://" + rawURL
	}
	if !httpURLPattern.MatchString(rawURL) || len(rawURL) > 512 {
		return services.NewError(400, "站点链接格式不正确，需以 http:// 或 https:// 开头")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return services.NewError(400, "站点链接格式不正确，需以 http:// 或 https:// 开头")
	}
	rows, err := db.Table(tableLink).WhereNull("deleted_at").WhereEq("category", "footer").
		Pluck[string](ctx, "url")
	if err != nil {
		return err
	}
	for _, existing := range rows {
		if sameHost(existing, parsed.Host) {
			return services.NewError(400, "该站点已提交或已收录，请勿重复申请")
		}
	}
	now := time.Now().Unix()
	return db.Table(tableLink).Insert(ctx, db.Values{
		"id": snowflake.Next(), "name": name, "url": rawURL,
		"logo":        nullable(svcauth.Strings(in, "logo")),
		"description": nullable(svcauth.Strings(in, "description")),
		"contact":     nullable(svcauth.Strings(in, "contact")),
		"category":    "footer", "target": "_blank", "enabled": 0, "sort": 0,
		"created_at": now, "updated_at": now,
	})
}

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func sameHost(raw, host string) bool {
	if !httpURLPattern.MatchString(raw) {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Hostname(), strings.TrimPrefix(host, "www.")) ||
		strings.EqualFold("www."+parsed.Hostname(), host)
}

// Navigation returns visible menus filtered by member login and tag permissions.
func Navigation(ctx context.Context, memberID string) ([]map[string]any, error) {
	rows, err := db.Table(tableMenu).WhereNull("deleted_at").WhereEq("enabled", 1).WhereEq("is_show", 1).
		OrderBy("sort").OrderBy("id").Get[menuRow](ctx)
	if err != nil {
		return nil, err
	}
	perms := map[string]bool{}
	if memberID != "" {
		for _, code := range svcauth.MemberPermissions(ctx, mustInt64(memberID)) {
			perms[code] = true
		}
	}
	out := []map[string]any{}
	for _, item := range rows {
		row := structToMap(item)
		if item.IsPublic == 0 {
			if memberID == "" {
				continue
			}
			code := svcauth.Strings(row, "code")
			if item.IsNoAuth == 0 && code != "" && !perms[code] && !strings.Contains(code, "*") {
				continue
			}
		}
		out = append(out, parseMenuRow(row))
	}
	return out, nil
}

func mustInt64(v string) int64 {
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}

func parseMenuRow(row map[string]any) map[string]any {
	extra := map[string]any{}
	if raw := svcauth.Strings(row, "extra"); raw != "" {
		var decoded map[string]any
		if json.Unmarshal([]byte(raw), &decoded) == nil {
			extra = decoded
		}
	}
	if _, ok := extra["type"]; !ok {
		extra["type"] = svcauth.Int64(row, "type")
	}
	if _, ok := extra["target"]; !ok {
		extra["target"] = svcauth.Int64(row, "target")
	}
	row["extra"] = extra
	return row
}

// SiteConfig returns the front-end site settings derived from web_site_setting.
func SiteConfig(ctx context.Context) map[string]any {
	saved, _ := svcweb.FetchConfigMap(ctx, "web_site_setting", "default")
	str := func(key, def string) string {
		if v := strings.TrimSpace(svcauth.Strings(saved, key)); v != "" {
			return v
		}
		return def
	}
	tongjiKey := ""
	if key := strings.TrimSpace(svcauth.Strings(saved, "tongji_key")); regexp.MustCompile(`^[a-z0-9]+$`).MatchString(key) {
		tongjiKey = key
	}
	return map[string]any{
		"site_name":          str("site_name", "madong.tech"),
		"site_logo":          str("site_logo", ""),
		"contact_email":      str("contact_email", ""),
		"copyright":          str("site_copyright", ""),
		"icp_number":         str("site_record_no", ""),
		"icp_url":            str("site_icp_url", "https://beian.miit.gov.cn/"),
		"police_number":      str("site_network_security", ""),
		"police_url":         str("site_network_security_url", "https://beian.mps.gov.cn/"),
		"show_apply":         true,
		"show_powered":       true,
		"tongji_enabled":     tongjiKey != "",
		"tongji_key":         tongjiKey,
		"membership_enabled": false,
	}
}

// SiteData aggregates advertisements, links, navigation and web-group config.
func SiteData(ctx context.Context, memberID string) (map[string]any, error) {
	ads, err := Ads(ctx)
	if err != nil {
		return nil, err
	}
	links, err := Links(ctx, "")
	if err != nil {
		return nil, err
	}
	menus, err := Navigation(ctx, memberID)
	if err != nil {
		return nil, err
	}
	config, _ := svcweb.FetchConfigMap(ctx, "web", "web")
	return map[string]any{
		"advertisements": ads,
		"links":          links,
		"menus":          menus,
		"config":         config,
	}, nil
}

// NavConfig returns the categorized navigation tree plus permission codes.
func NavConfig(ctx context.Context) (map[string]any, error) {
	items, err := db.Table(tableMenu).WhereNull("deleted_at").WhereEq("enabled", 1).WhereEq("is_show", 1).
		OrderBy("sort").OrderBy("id").Get[menuRow](ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(items))
	for _, item := range items {
		rows = append(rows, structToMap(item))
	}
	webCfg, _ := svcweb.FetchConfigMap(ctx, "web", "web")
	codes := []string{}
	seen := map[string]bool{}
	byCategory := map[string][]map[string]any{}
	for _, row := range rows {
		code := svcauth.Strings(row, "code")
		if code != "" && !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
		url := svcauth.Strings(row, "url")
		external := svcauth.Int64(row, "target") == 2 || httpURLPattern.MatchString(url)
		activePrefix := []string{}
		if !external && url != "" {
			activePrefix = append(activePrefix, url)
		}
		node := map[string]any{
			"id":            row["id"],
			"pid":           row["pid"],
			"name":          row["name"],
			"url":           url,
			"icon":          deref(row["icon"]),
			"external":      external,
			"active_prefix": activePrefix,
			"is_public":     svcauth.Int64(row, "is_public"),
			"is_no_auth":    svcauth.Int64(row, "is_no_auth"),
			"code":          code,
			"sort":          svcauth.Int64(row, "sort"),
			"extra":         parseMenuRow(cloneMap(row))["extra"],
			"children":      []map[string]any{},
		}
		cat := svcauth.Strings(row, "category")
		if cat == "" {
			cat = "1"
		}
		byCategory[cat] = append(byCategory[cat], node)
	}
	build := func(cat string) []map[string]any { return categoryTree(byCategory[cat]) }
	out := map[string]any{
		"codes":          codes,
		"menus":          build("1"),
		"member_menus":   build("2"),
		"header_actions": build("3"),
		"footer_menus":   build("4"),
	}
	if mode := svcauth.Strings(webCfg, "routing_mode"); mode == "frontend" || mode == "backend" || mode == "hybrid" {
		out["routing_mode"] = mode
	}
	if v, ok := webCfg["menu_visibility"]; ok {
		out["menu_visibility"] = v
	}
	if v := svcauth.Int64(webCfg, "max_nav_items"); v > 0 {
		out["max_nav_items"] = v
	}
	return out, nil
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func deref(v any) string {
	if v == nil {
		return ""
	}
	return svcauth.Strings(map[string]any{"v": v}, "v")
}

func categoryTree(nodes []map[string]any) []map[string]any {
	byID := map[string]map[string]any{}
	for _, n := range nodes {
		byID[svcauth.Strings(n, "id")] = n
	}
	roots := []map[string]any{}
	for _, n := range nodes {
		pid := svcauth.Strings(n, "pid")
		if parent, ok := byID[pid]; ok && pid != svcauth.Strings(n, "id") {
			children, _ := parent["children"].([]map[string]any)
			parent["children"] = append(children, n)
			continue
		}
		roots = append(roots, n)
	}
	sort.Slice(roots, func(i, j int) bool {
		a, b := svcauth.Int64(roots[i], "sort"), svcauth.Int64(roots[j], "sort")
		if a != b {
			return a < b
		}
		return svcauth.Int64(roots[i], "id") < svcauth.Int64(roots[j], "id")
	})
	return roots
}

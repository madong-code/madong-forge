// Package communication is the application-domain layer for the message
// template resolver/renderer, the email and SMS transports, the config
// connectivity tests and the realtime message push pipeline. It mirrors the
// PHP core\communication/* contracts (template, email, sms, notify) so the
// existing admin front end and sys_config rows keep working unchanged.
package communication

import (
	"context"
	"encoding/json"
	"errors"
	"go.laravel.com/db"
	"madong/apps/admin/services/content"
	"strings"
)

// Template channels understood by the resolver and its adapters.
const (
	ChannelSystem  = "system"
	ChannelEmail   = "email"
	ChannelSMS     = "sms"
	ChannelWebhook = "webhook"
)

// DefaultTemplateCodes mirrors core.communication.template.defaults: the
// fallback template key tried after the definition/scene candidates.
var DefaultTemplateCodes = map[string]string{
	ChannelSystem:  "system_notice",
	ChannelEmail:   "email_notice",
	ChannelSMS:     "sms_notice",
	ChannelWebhook: "webhook_notice",
}

// DefaultSourcePriority mirrors core.communication.template.priority.default.
var DefaultSourcePriority = []string{"inline", "user", "plugin:*", "system", "operator"}

// ErrTemplateNotFound is wrapped by Render when an explicitly requested
// template cannot be resolved (mirrors TemplateNotFoundException).
var ErrTemplateNotFound = errors.New("消息模板未找到")

// MessageTemplate is the normalized template DTO every provider returns.
type MessageTemplate struct {
	Channel         string
	Code            string
	Source          string
	Origin          string
	Managed         bool
	Priority        int
	Title           *string
	Subject         *string
	Content         *string
	TemplateID      *string
	PayloadTemplate *string
	WebhookURL      *string
	ButtonTemplate  *string
	URL             *string
	UniURL          *string
	Image           *string
	Enabled         bool
	Extra           map[string]any
	// PushRule/Minute carry the sys_message_template delay settings so the
	// pusher can enqueue delayed deliveries.
	PushRule int64
	Minute   int64
}

func nullableString(value any) *string {
	if value == nil {
		return nil
	}
	switch typed := value.(type) {
	case string:
		return &typed
	case *string:
		return typed
	default:
		text := Stringify(typed)
		return &text
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// With returns a copy of the template with the override fields applied (the
// Go equivalent of MessageTemplate::with + fromArray).
func (template MessageTemplate) With(overrides map[string]any) MessageTemplate {
	copyTemplate := template
	for key, value := range overrides {
		switch key {
		case "channel":
			copyTemplate.Channel = Stringify(value)
		case "code":
			copyTemplate.Code = Stringify(value)
		case "source":
			copyTemplate.Source = Stringify(value)
		case "origin":
			copyTemplate.Origin = Stringify(value)
		case "managed":
			copyTemplate.Managed = BoolValue(value)
		case "priority":
			copyTemplate.Priority = IntValue(value)
		case "title":
			copyTemplate.Title = nullableString(value)
		case "subject":
			copyTemplate.Subject = nullableString(value)
		case "content", "content_template":
			copyTemplate.Content = nullableString(value)
		case "template_id":
			copyTemplate.TemplateID = nullableString(value)
		case "payload_template":
			copyTemplate.PayloadTemplate = nullableString(normalizePayloadText(value))
		case "webhook_url":
			copyTemplate.WebhookURL = nullableString(value)
		case "button_template":
			copyTemplate.ButtonTemplate = nullableString(value)
		case "url":
			copyTemplate.URL = nullableString(value)
		case "uni_url":
			copyTemplate.UniURL = nullableString(value)
		case "image":
			copyTemplate.Image = nullableString(value)
		case "enabled":
			copyTemplate.Enabled = BoolValue(value)
		case "extra":
			if extra, ok := value.(map[string]any); ok {
				copyTemplate.Extra = extra
			}
		case "push_rule":
			copyTemplate.PushRule = int64(IntValue(value))
		case "minute":
			copyTemplate.Minute = int64(IntValue(value))
		}
	}
	if copyTemplate.Subject == nil && copyTemplate.Title != nil {
		copyTemplate.Subject = copyTemplate.Title
	}
	return copyTemplate
}

func normalizePayloadText(value any) any {
	if value == nil {
		return nil
	}
	switch typed := value.(type) {
	case string:
		return typed
	case map[string]any, []any:
		return MarshalJSON(typed)
	default:
		return Stringify(typed)
	}
}

// SourceMatcherMatches mirrors core\communication\template\support\SourceMatcher:
// empty/"*" matches all, plugin:* matches any plugin source, suffix ".*"
// matches a prefix, otherwise exact.
func SourceMatcherMatches(wanted string, actual string) bool {
	if wanted == "" || wanted == "*" {
		return true
	}
	if wanted == "plugin:*" {
		return strings.HasPrefix(actual, "plugin:")
	}
	if strings.HasSuffix(wanted, ".*") {
		return strings.HasPrefix(actual, strings.TrimSuffix(wanted, "*"))
	}
	return wanted == actual
}

// TemplateGateway describes one operator template entry in the gateways config.
type TemplateGateway struct {
	Gateway    string
	Code       string
	Subject    string
	Content    string
	TemplateID string
}

// GatewayTemplates mirrors core.communication.template.gateways in config
// order (aliyun -> dypns -> tencent). Tencent has no built-in templates.
var GatewayTemplates = []TemplateGateway{
	{Gateway: "aliyun", Code: "10001", Subject: "验证码", Content: "", TemplateID: "10001"},
	{
		Gateway: "dypns", Code: "100001", Subject: "登录/注册模板",
		Content:    "您的验证码为${code}，尊敬的客户，以上验证码${min}分钟内有效，请注意保密，切勿告知他人。",
		TemplateID: "100001",
	},
	{
		Gateway: "dypns", Code: "100002", Subject: "修改绑定手机号模板",
		Content:    "尊敬的客户，您正在进行修改手机号操作，您的验证码为${code}。以上验证码${min}分钟内有效，请注意保密，切勿告知他人。",
		TemplateID: "100002",
	},
	{
		Gateway: "dypns", Code: "100003", Subject: "重置密码模板",
		Content:    "尊敬的客户，您正在进行重置密码操作，您的验证码为${code}。以上验证码${min}分钟内有效，请注意保密，切勿告知他人。",
		TemplateID: "100003",
	},
	{
		Gateway: "dypns", Code: "100004", Subject: "绑定新手机号模板",
		Content:    "尊敬的客户，您正在进行绑定新手机号操作，您的验证码为${code}。以上验证码${min}分钟内有效，请注意保密，切勿告知他人。",
		TemplateID: "100004",
	},
	{
		Gateway: "dypns", Code: "100005", Subject: "验证绑定手机号模板",
		Content:    "尊敬的客户，您正在进行验证绑定手机号操作，您的验证码为${code}。以上验证码${min}分钟内有效，请注意保密，切勿告知他人。",
		TemplateID: "100005",
	},
}

// OperatorTemplateCodes returns the dypns no-application template ids
// (100001..100005) in config order.
func OperatorTemplateCodes() []string {
	codes := make([]string, 0, 5)
	for _, entry := range GatewayTemplates {
		if entry.Gateway == "dypns" && entry.TemplateID != "" {
			codes = append(codes, entry.TemplateID)
		}
	}
	return codes
}

// GatewayFirstTemplateID returns the first operator template id of the named
// gateway (aliyun -> 10001, dypns -> 100001, tencent -> "").
func GatewayFirstTemplateID(gateway string) string {
	for _, entry := range GatewayTemplates {
		if entry.Gateway == gateway && entry.TemplateID != "" {
			return entry.TemplateID
		}
	}
	return ""
}

// HasOperatorTemplate reports whether the gateway config declares code.
func HasOperatorTemplate(gateway, code string) bool {
	for _, entry := range GatewayTemplates {
		if entry.Gateway == gateway && entry.Code == code {
			return true
		}
	}
	return false
}

// allowedContextKeys mirrors MessageTemplateResolver::ALLOWED_CONTEXT.
var allowedContextKeys = map[string]bool{
	"template": true, "source": true, "subject": true, "title": true,
	"gateway": true, "definition_key": true, "scene": true, "tenant_id": true,
	"url": true, "payload_template": true,
}

func normalizeContext(options map[string]any) map[string]any {
	normalized := make(map[string]any, len(options))
	for key, value := range options {
		if allowedContextKeys[key] {
			normalized[key] = value
		}
	}
	if _, ok := normalized["subject"]; !ok {
		if title, ok := normalized["title"]; ok {
			normalized["subject"] = title
		}
	}
	return normalized
}

func candidateCodes(channel string, code *string, context map[string]any) []string {
	if source, _ := context["source"].(string); source == "inline" {
		return []string{"inline"}
	}
	if code != nil && *code != "" {
		return []string{*code}
	}
	if template, ok := context["template"]; ok && template != nil && Stringify(template) != "" {
		return []string{Stringify(template)}
	}

	candidates := make([]string, 0, 4)
	seen := map[string]bool{}
	add := func(value string) {
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		candidates = append(candidates, value)
	}
	if key, _ := context["definition_key"].(string); key != "" {
		add(key)
	}
	if scene, _ := context["scene"].(string); scene != "" {
		add(channel + "." + scene)
		add(scene)
	}
	if fallback, ok := DefaultTemplateCodes[channel]; ok {
		add(fallback)
	}
	return candidates
}

func sourceCandidates(context map[string]any) []string {
	if source, _ := context["source"].(string); source != "" {
		return []string{source}
	}
	return DefaultSourcePriority
}

// Resolver resolves a MessageTemplate from the context (the stateless Go
// equivalent of MessageTemplateResolver::instance()).
type Resolver struct{}

// Resolve tries each candidate code against each candidate source and returns
// the first matching enabled template. ok is false when nothing matches.
func (Resolver) Resolve(ctx context.Context, channel string, code *string, options map[string]any) (*MessageTemplate, bool) {
	context := normalizeContext(options)
	codes := candidateCodes(channel, code, context)
	sources := sourceCandidates(context)

	for _, candidate := range codes {
		for _, source := range sources {
			attempt := make(map[string]any, len(context)+1)
			for key, value := range context {
				attempt[key] = value
			}
			attempt["source"] = source
			if template, found := findOne(ctx, channel, candidate, attempt, context); found {
				return template, true
			}
		}
	}
	return nil, false
}

func findOne(ctx context.Context, channel, code string, attempt, original map[string]any) (*MessageTemplate, bool) {
	// inline only resolves when the caller explicitly asks for source=inline;
	// the default priority list merely carries it as a placeholder, so the
	// provider is skipped unless the original context asked for it.
	providers := []func(context.Context, string, string, map[string]any) *MessageTemplate{
		eventTemplateFind,
		databaseTemplateFind,
		operatorTemplateFind,
	}
	if source, _ := original["source"].(string); source == "inline" {
		providers = append([]func(context.Context, string, string, map[string]any) *MessageTemplate{inlineTemplateFind}, providers...)
	}

	for _, provider := range providers {
		template := provider(ctx, channel, code, attempt)
		if template == nil || !template.Enabled {
			continue
		}
		if template.Channel != channel {
			continue
		}
		wanted, _ := attempt["source"].(string)
		if !SourceMatcherMatches(wanted, template.Source) {
			continue
		}
		resolved := applyOverrides(*template, channel, original)
		return &resolved, true
	}
	return nil, false
}

func applyOverrides(template MessageTemplate, channel string, context map[string]any) MessageTemplate {
	overrides := map[string]any{}
	if channel == ChannelEmail || channel == ChannelSystem {
		if subject, ok := context["subject"]; ok {
			overrides["subject"] = subject
			if channel == ChannelSystem {
				overrides["title"] = subject
			}
		}
	}
	if channel == ChannelWebhook {
		if payload, ok := context["payload_template"]; ok {
			overrides["payload_template"] = payload
		}
		if url, ok := context["url"]; ok {
			overrides["webhook_url"] = url
		}
	}
	if len(overrides) == 0 {
		return template
	}
	return template.With(overrides)
}

// --- Inline provider ---

func inlineTemplateFind(_ context.Context, channel, _ string, context map[string]any) *MessageTemplate {
	if source, _ := context["source"].(string); source != "inline" {
		return nil
	}
	_, hasTemplate := context["template"]
	_, hasSubject := context["subject"]
	_, hasPayload := context["payload_template"]
	if !hasTemplate && !hasSubject && !hasPayload {
		return nil
	}

	template := MessageTemplate{
		Channel:  channel,
		Code:     "inline",
		Source:   "inline",
		Origin:   "inline",
		Managed:  false,
		Priority: 0,
		Enabled:  true,
		Extra:    map[string]any{},
	}
	body, hasBody := context["template"]
	var bodyText *string
	if hasBody && body != nil {
		text := Stringify(body)
		bodyText = &text
	}

	switch channel {
	case ChannelSMS:
		template.TemplateID = bodyText
	case ChannelWebhook:
		payload, ok := context["payload_template"]
		if !ok {
			payload = body
		}
		template.PayloadTemplate = inlinePayloadString(payload)
		if url, ok := context["url"]; ok {
			template.URL = nullableString(url)
		}
	default:
		template.Content = bodyText
		subject, ok := context["subject"]
		if !ok {
			subject = context["title"]
		}
		if subject != nil {
			template.Subject = nullableString(subject)
			template.Title = nullableString(subject)
		}
	}
	return &template
}

func inlinePayloadString(payload any) *string {
	if payload == nil {
		return nil
	}
	switch typed := payload.(type) {
	case string:
		return &typed
	case map[string]any, []any:
		text := MarshalJSON(typed)
		return &text
	default:
		return nil
	}
}

// --- Event provider (framework built-in templates) ---

var eventTemplates = buildEventTemplates()

func eventTemplateFind(_ context.Context, channel, code string, context map[string]any) *MessageTemplate {
	wanted, _ := context["source"].(string)
	wantedGateway, _ := context["gateway"].(string)

	var matches []MessageTemplate
	for _, template := range eventTemplates {
		if template.Channel != channel || !template.Enabled || template.Code != code {
			continue
		}
		if !SourceMatcherMatches(wanted, template.Source) {
			continue
		}
		if gateway, ok := template.Extra["gateway"]; ok && gateway != nil {
			if Stringify(gateway) != wantedGateway {
				continue
			}
		}
		matches = append(matches, template)
	}
	if len(matches) == 0 {
		return nil
	}
	best := matches[0]
	for _, template := range matches[1:] {
		if template.Priority < best.Priority {
			best = template
		}
	}
	return &best
}

// --- Database provider ---

// hasDatabaseContext reports whether ctx carries a framework application or an
// explicit DB connection. db.From panics without one, so pure unit tests that
// call the resolver with context.Background are treated as "no database rows"
// instead of crashing.
func hasDatabaseContext(ctx context.Context) (ok bool) {
	if ctx == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_ = db.From(ctx)
	return true
}

func databaseTemplateFind(ctx context.Context, channel, code string, context map[string]any) *MessageTemplate {
	if source, _ := context["source"].(string); source == "inline" {
		return nil
	}
	if !hasDatabaseContext(ctx) {
		return nil
	}
	wanted, _ := context["source"].(string)

	rows, err := content.ListEnabledTemplatesByTypeKey(ctx, channel, code)
	if err != nil {
		return nil
	}
	var row *content.TemplateRow
	for i := range rows {
		source := rows[i].Source
		if source == "" {
			source = "user"
		}
		if SourceMatcherMatches(wanted, source) {
			row = &rows[i]
			break
		}
	}

	if row == nil && code == "" {
		if definitionKey, _ := context["definition_key"].(string); definitionKey != "" {
			definition, err := content.FindEnabledDefinitionByKey(ctx, definitionKey)
			if err == nil && definition != nil {
				linked, err := content.ListEnabledTemplatesByDefinitionType(ctx, definition.ID, channel)
				if err == nil {
					for i := range linked {
						source := linked[i].Source
						if source == "" {
							source = "user"
						}
						if SourceMatcherMatches(wanted, source) {
							row = &linked[i]
							break
						}
					}
				}
			}
		}
	}
	if row == nil || row.Enabled != 1 {
		return nil
	}
	return templateFromRow(channel, code, *row)
}

func templateFromRow(channel, code string, row content.TemplateRow) *MessageTemplate {
	source := row.Source
	if source == "" {
		source = "user"
	}

	template := MessageTemplate{
		Channel:         channel,
		Code:            code,
		Source:          source,
		Origin:          "database",
		Managed:         source == "user",
		Priority:        100,
		Title:           row.Title,
		Subject:         row.Title,
		Content:         row.ContentTemplate,
		TemplateID:      row.TemplateID,
		PayloadTemplate: row.PayloadTemplate,
		WebhookURL:      row.WebhookURL,
		ButtonTemplate:  row.ButtonTemplate,
		URL:             row.URL,
		UniURL:          row.UniURL,
		Image:           row.Image,
		Enabled:         row.Enabled == 1,
		Extra:           map[string]any{},
		PushRule:        row.PushRule,
		Minute:          row.Minute,
	}
	if row.Key != nil && *row.Key != "" {
		template.Code = *row.Key
	}
	return &template
}

// --- Operator provider ---

func operatorTemplateFind(_ context.Context, channel, code string, context map[string]any) *MessageTemplate {
	if source, _ := context["source"].(string); source != "operator" || code == "" {
		return nil
	}
	wantedGateway, _ := context["gateway"].(string)
	for _, entry := range GatewayTemplates {
		if wantedGateway != "" && entry.Gateway != wantedGateway {
			continue
		}
		if entry.Code != code {
			continue
		}
		templateID := entry.TemplateID
		if templateID == "" {
			templateID = code
		}
		subject := entry.Subject
		messageContent := entry.Content
		template := MessageTemplate{
			Channel:    channel,
			Code:       code,
			Source:     "operator",
			Origin:     "operator",
			Managed:    false,
			Priority:   100,
			Title:      &subject,
			Subject:    &subject,
			Content:    &messageContent,
			TemplateID: &templateID,
			Enabled:    true,
			Extra:      map[string]any{"gateway": entry.Gateway},
		}
		return &template
	}
	return nil
}

// --- Resolver facade ---

// Resolve resolves a template using the default resolver. See Resolver.Resolve.
func Resolve(ctx context.Context, channel string, code *string, options map[string]any) (*MessageTemplate, bool) {
	return Resolver{}.Resolve(ctx, channel, code, options)
}

// EventTemplates returns the framework built-in static templates (email/sms
// auth scenes and the dypns verification-code scenes) in declaration order.
func EventTemplates() []MessageTemplate {
	out := make([]MessageTemplate, len(eventTemplates))
	copy(out, eventTemplates)
	return out
}

// Render resolves and renders a template for the given channel. When the
// template is explicitly requested (non-nil code, or options carrying
// template/source) and missing, an error wrapping ErrTemplateNotFound is
// returned; when nothing was requested explicitly, (nil, nil) is returned.
func Render(ctx context.Context, channel string, code *string, vars map[string]any, options map[string]any) (map[string]any, error) {
	template, found := Resolve(ctx, channel, code, options)
	explicit := code != nil
	if !explicit {
		if _, ok := options["template"]; ok {
			explicit = true
		}
		if _, ok := options["source"]; ok {
			explicit = true
		}
	}
	if !found {
		if explicit {
			requested := ""
			if code != nil {
				requested = *code
			} else if templateOpt, ok := options["template"]; ok && templateOpt != nil {
				requested = Stringify(templateOpt)
			}
			return nil, errors.New("消息模板未找到: channel=" + channel + ", code=" + requested)
		}
		return nil, nil
	}
	return renderAdapter(channel, *template, vars, options)
}

func renderAdapter(channel string, template MessageTemplate, vars map[string]any, context map[string]any) (map[string]any, error) {
	switch channel {
	case ChannelEmail:
		subjectTemplate := stringValue(template.Subject)
		if subject, ok := context["subject"]; ok && subject != nil {
			subjectTemplate = Stringify(subject)
		} else if subjectTemplate == "" {
			subjectTemplate = stringValue(template.Title)
		}
		return map[string]any{
			"subject": RenderHTMLString(subjectTemplate, vars),
			"content": RenderHTMLString(stringValue(template.Content), vars),
		}, nil
	case ChannelSMS:
		templateID := stringValue(template.TemplateID)
		if templateID == "" {
			templateID = template.Code
		}
		var gateway any
		if configured, ok := context["gateway"]; ok {
			gateway = configured
		} else if extraGateway, ok := template.Extra["gateway"]; ok {
			gateway = extraGateway
		}
		return map[string]any{
			"template_id": templateID,
			"data":        GatewayVars(vars),
			"gateway":     gateway,
		}, nil
	case ChannelSystem:
		titleTemplate := stringValue(template.Title)
		if subject, ok := context["subject"]; ok && subject != nil {
			titleTemplate = Stringify(subject)
		}
		messageContent := RenderTemplateString(stringValue(template.Content), vars)
		return map[string]any{
			"title":           RenderTemplateString(titleTemplate, vars),
			"content":         SanitizeHTML(messageContent),
			"button_template": RenderNullable(template.ButtonTemplate, vars),
			"url":             RenderNullable(template.URL, vars),
			"uni_url":         RenderNullable(template.UniURL, vars),
		}, nil
	case ChannelWebhook:
		var payloadTemplate any = template.PayloadTemplate
		if payload, ok := context["payload_template"]; ok {
			payloadTemplate = payload
		}
		url := stringValue(template.WebhookURL)
		if override, ok := context["url"]; ok && override != nil {
			url = Stringify(override)
		}
		return map[string]any{
			"url":     url,
			"payload": buildWebhookPayload(payloadTemplate, vars),
		}, nil
	default:
		return nil, errors.New("不支持的消息模板渠道: " + channel)
	}
}

// --- Variable rendering ---

func normalizeVars(vars map[string]any) map[string]string {
	normalized := make(map[string]string, len(vars))
	for key, value := range vars {
		if key == "" {
			continue
		}
		placeholder := key
		if !(strings.HasPrefix(key, "{") && strings.HasSuffix(key, "}")) {
			placeholder = "{" + key + "}"
		}
		normalized[placeholder] = stringifyValue(value)
	}
	return normalized
}

// GatewayVars renders SMS gateway data with bare variable names, accepting
// callers that pass {var} keys.
func GatewayVars(vars map[string]any) map[string]any {
	result := make(map[string]any, len(vars))
	for key, value := range vars {
		if key == "" {
			continue
		}
		if strings.HasPrefix(key, "{") && strings.HasSuffix(key, "}") {
			key = key[1 : len(key)-1]
		}
		result[key] = stringifyValue(value)
	}
	return result
}

func stringifyValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		if typed {
			return "1"
		}
		return "0"
	case map[string]any, []any:
		return MarshalJSON(typed)
	default:
		return Stringify(typed)
	}
}

// RenderTemplateString replaces {var} placeholders; missing variables stay
// untouched (the historical strtr behavior).
func RenderTemplateString(template string, vars map[string]any) string {
	if template == "" {
		return template
	}
	return replacePlaceholders(template, normalizeVars(vars))
}

// RenderNullable renders an optional template field, returning nil when the
// field is absent.
func RenderNullable(template *string, vars map[string]any) any {
	if template == nil {
		return nil
	}
	return RenderTemplateString(*template, vars)
}

// RenderHTMLString renders a template whose variables are HTML-escaped by
// default; keys prefixed with raw_ are inserted verbatim.
func RenderHTMLString(template string, vars map[string]any) string {
	if template == "" {
		return template
	}
	htmlVars := make(map[string]string, len(vars))
	for key, value := range vars {
		if key == "" {
			continue
		}
		raw := strings.HasPrefix(key, "raw_")
		placeholder := key
		if !(strings.HasPrefix(key, "{") && strings.HasSuffix(key, "}")) {
			placeholder = "{" + key + "}"
		}
		text := stringifyValue(value)
		if raw {
			htmlVars[placeholder] = text
		} else {
			htmlVars[placeholder] = escapeHTMLQuotes(text)
		}
	}
	return replacePlaceholders(template, htmlVars)
}

func replacePlaceholders(template string, values map[string]string) string {
	if len(values) == 0 {
		return template
	}
	pairs := make([]string, 0, len(values)*2)
	for placeholder, value := range values {
		pairs = append(pairs, placeholder, value)
	}
	return strings.NewReplacer(pairs...).Replace(template)
}

func escapeHTMLQuotes(text string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		"\"", "&quot;",
		"'", "&#039;",
	)
	return replacer.Replace(text)
}

// --- Webhook payload ---

func buildWebhookPayload(payloadTemplate any, vars map[string]any) any {
	if payloadTemplate == nil || payloadTemplate == "" {
		normalized := normalizeVars(vars)
		payload := make(map[string]any, len(normalized))
		for key, value := range normalized {
			payload[key] = value
		}
		return payload
	}
	if text, ok := payloadTemplate.(string); ok {
		var decoded map[string]any
		if err := json.Unmarshal([]byte(text), &decoded); err != nil {
			return RenderTemplateString(text, vars)
		}
		payloadTemplate = decoded
	}
	switch typed := payloadTemplate.(type) {
	case map[string]any:
		result := map[string]any{}
		for key, value := range typed {
			setNestedPayload(result, parsePayloadPath(key), renderPayloadValue(value, vars))
		}
		return result
	case []any:
		return renderPayloadValue(typed, vars)
	default:
		return map[string]any{}
	}
}

func renderPayloadValue(value any, vars map[string]any) any {
	switch typed := value.(type) {
	case string:
		return RenderTemplateString(typed, vars)
	case map[string]any:
		result := map[string]any{}
		for key, item := range typed {
			result[key] = renderPayloadValue(item, vars)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for i, item := range typed {
			result[i] = renderPayloadValue(item, vars)
		}
		return result
	default:
		return value
	}
}

func parsePayloadPath(key string) []string {
	var parts []string
	var current strings.Builder
	for i := 0; i < len(key); i++ {
		char := key[i]
		if char == '\\' && i+1 < len(key) && key[i+1] == '.' {
			current.WriteByte('.')
			i++
			continue
		}
		if char == '.' {
			parts = append(parts, current.String())
			current.Reset()
			continue
		}
		current.WriteByte(char)
	}
	parts = append(parts, current.String())
	return parts
}

func setNestedPayload(result map[string]any, path []string, value any) {
	current := result
	for index, part := range path {
		if index == len(path)-1 {
			current[part] = value
			return
		}
		next, ok := current[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
}

package communication

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"log"
	"madong/apps/admin/services/content"
	"madong/core/foundation/snowflake"
	"regexp"
	"strings"
	"time"
)

// Push client types mirroring PushClientType.
const (
	PushClientBackend = "backend"
	defaultModule     = "admin"
	defaultEvent      = "message"
	defaultPriority   = 3
	defaultExpireDays = 30
)

var modulePattern = regexp.MustCompile(`^[a-z0-9_]+$`)

// PushMessage is one sys_message row created for a recipient. It is both the
// persisted record and the element carried in the push payload.
type PushMessage struct {
	ID           int64   `json:"id"`
	DefinitionID *int64  `json:"definition_id,omitempty"`
	CategoryID   *int64  `json:"category_id,omitempty"`
	Title        string  `json:"title"`
	Content      *string `json:"content,omitempty"`
	SenderID     *int64  `json:"sender_id,omitempty"`
	ReceiverID   int64   `json:"receiver_id"`
	Status       string  `json:"status"`
	Priority     int64   `json:"priority"`
	Channel      string  `json:"channel"`
	RelatedID    *string `json:"related_id,omitempty"`
	RelatedType  *string `json:"related_type,omitempty"`
	ActionURL    *string `json:"action_url,omitempty"`
	ActionParams *string `json:"action_params,omitempty"`
	ExtraData    *string `json:"extra_data,omitempty"`
	MessageUUID  string  `json:"message_uuid"`
	ReadAt       *int64  `json:"read_at,omitempty"`
	CreatedAt    int64   `json:"created_at"`
	UpdatedAt    int64   `json:"updated_at"`
	ExpiredAt    int64   `json:"expired_at"`
}

// PushOptions configures one push dispatch.
type PushOptions struct {
	UserIDs      []int64
	DefinitionID *int64
	CategoryID   *int64
	Event        string
	Data         map[string]any
	MessageData  map[string]any
	SocketID     string
}

// BuildChannel builds the pusher channel name client-module-userId ("*" when
// userId is nil), validating the module pattern like the PHP service.
func BuildChannel(clientType, businessModule string, userID *int64) (string, error) {
	module := strings.TrimSpace(businessModule)
	if module == "" {
		module = defaultModule
	}
	if !modulePattern.MatchString(module) {
		return "", errors.New("业务模块只能包含小写字母、数字和下划线")
	}
	suffix := "*"
	if userID != nil {
		suffix = int64Text(*userID)
	}
	return clientType + "-" + module + "-" + suffix, nil
}

func channelAliases(clientType, businessModule string, userID int64) []string {
	module := strings.TrimSpace(businessModule)
	if module == "" {
		module = defaultModule
	}
	current := clientType + "-" + module + "-" + int64Text(userID)
	if userID == 0 {
		return []string{current}
	}
	tenant := clientType + "-" + module + "-*-" + int64Text(userID)
	zero := clientType + "-" + module + "-0-" + int64Text(userID)
	return uniqueStrings(current, tenant, zero)
}

func uniqueStrings(values ...string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

// SendAndRecord writes one sys_message row per recipient and pushes the
// "message" event (with a per-recipient unread_count pseudo message first in
// messages) to every recipient channel alias.
func SendAndRecord(ctx context.Context, opts PushOptions) (map[string]any, error) {
	userIDs := normalizeUserIDs(opts.UserIDs)
	result := map[string]any{"push_count": 0, "messages": []PushMessage{}}
	if len(userIDs) == 0 {
		return result, nil
	}

	event := opts.Event
	if event == "" {
		event = defaultEvent
	}
	messageData := map[string]any{}
	for key, value := range opts.MessageData {
		messageData[key] = value
	}
	channelName, err := BuildChannel(PushClientBackend, defaultModule, nil)
	if err != nil {
		return result, nil
	}
	messageData["channel"] = channelName

	created, err := createMessages(ctx, userIDs, messageData)
	if err != nil {
		log.Printf("communication: 写入消息失败: %v", err)
		return result, nil
	}

	socketID := opts.SocketID
	pushedChannels := make([]string, 0, len(userIDs))
	for _, userID := range userIDs {
		unread, _ := UnreadCountFor(ctx, userID)
		pseudo := map[string]any{"type": "unread_count", "data": unread}

		messages := make([]any, 0, len(created)+1)
		messages = append(messages, pseudo)
		for _, message := range created {
			if message.ReceiverID != userID {
				continue
			}
			messages = append(messages, pushMessagePayload(message))
		}

		pushData := map[string]any{}
		for key, value := range opts.Data {
			pushData[key] = value
		}
		pushData["messages"] = messages

		channels := channelAliases(PushClientBackend, defaultModule, userID)
		Trigger(channels, event, pushData, socketID)
		pushedChannels = append(pushedChannels, channels...)
	}

	result["push_count"] = len(pushedChannels)
	result["messages"] = created
	return result, nil
}

func pushMessagePayload(message PushMessage) map[string]any {
	payload := map[string]any{
		"id":            int64Text(message.ID),
		"definition_id": nullableInt64Value(message.DefinitionID),
		"category_id":   nullableInt64Value(message.CategoryID),
		"title":         message.Title,
		"content":       nullableStringValue(message.Content),
		"sender_id":     nullableInt64Value(message.SenderID),
		"receiver_id":   int64Text(message.ReceiverID),
		"status":        message.Status,
		"priority":      message.Priority,
		"channel":       message.Channel,
		"related_id":    nullableStringValue(message.RelatedID),
		"related_type":  nullableStringValue(message.RelatedType),
		"action_url":    nullableStringValue(message.ActionURL),
		"action_params": nullableStringValue(message.ActionParams),
		"extra_data":    nullableStringValue(message.ExtraData),
		"message_uuid":  message.MessageUUID,
		"read_at":       nullableInt64Value(message.ReadAt),
		"created_at":    content.ISOTime(int64Ptr(message.CreatedAt)),
		"updated_at":    content.ISOTime(int64Ptr(message.UpdatedAt)),
		"expired_at":    message.ExpiredAt,
	}
	return payload
}

func nullableInt64Value(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func int64Ptr(value int64) *int64 {
	return &value
}

func nullableStringValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func createMessages(ctx context.Context, receiverIDs []int64, messageData map[string]any) ([]PushMessage, error) {
	now := time.Now().Unix()

	title := Stringify(messageData["title"])
	contentValue := Stringify(messageData["content"])
	var contentPtr *string
	if contentValue != "" {
		contentPtr = &contentValue
	}
	priority := int64(IntValue(messageData["priority"]))
	if priority == 0 {
		priority = defaultPriority
	}
	channel := Stringify(messageData["channel"])
	definitionID := optionalInt64(messageData["definition_id"])
	categoryID := optionalInt64(messageData["category_id"])
	var senderID *int64
	if value, ok := messageData["sender_id"]; ok {
		senderID = optionalInt64(value)
	}
	relatedID := optionalString(messageData["related_id"])
	relatedType := optionalString(messageData["related_type"])
	actionURL := optionalString(messageData["action_url"])
	actionParams := optionalString(normalizeJSONString(messageData["action_params"]))
	extraData := optionalString(normalizeJSONString(messageData["extra_data"]))
	expiredAt := now + int64(defaultExpireDays)*86400
	if rawExpire := optionalInt64(messageData["expired_at"]); rawExpire != nil {
		expiredAt = now + (*rawExpire)*86400
	}
	messageUUID := Stringify(messageData["message_uuid"])
	if messageUUID == "" {
		messageUUID = uuid.NewString()
	}

	created := make([]PushMessage, 0, len(receiverIDs))
	for _, receiverID := range receiverIDs {
		id := snowflake.Next()
		values := db.Values{
			"id":            id,
			"definition_id": definitionID,
			"category_id":   categoryID,
			"title":         title,
			"content":       contentPtr,
			"sender_id":     senderID,
			"receiver_id":   receiverID,
			"status":        "unread",
			"priority":      priority,
			"channel":       channel,
			"related_id":    relatedID,
			"related_type":  relatedType,
			"action_url":    actionURL,
			"action_params": actionParams,
			"extra_data":    extraData,
			"message_uuid":  messageUUID,
			"read_at":       nil,
			"created_at":    now,
			"updated_at":    now,
			"expired_at":    expiredAt,
		}
		if err := content.InsertMessage(ctx, values); err != nil {
			return created, err
		}
		message := PushMessage{
			ID:           id,
			DefinitionID: definitionID,
			CategoryID:   categoryID,
			Title:        title,
			Content:      contentPtr,
			SenderID:     senderID,
			ReceiverID:   receiverID,
			Status:       "unread",
			Priority:     priority,
			Channel:      channel,
			RelatedID:    relatedID,
			RelatedType:  relatedType,
			ActionURL:    actionURL,
			ActionParams: actionParams,
			ExtraData:    extraData,
			MessageUUID:  messageUUID,
			ReadAt:       nil,
			CreatedAt:    now,
			UpdatedAt:    now,
			ExpiredAt:    expiredAt,
		}
		created = append(created, message)
	}
	return created, nil
}

func normalizeJSONString(value any) any {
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

func optionalString(value any) *string {
	if value == nil {
		return nil
	}
	text := Stringify(value)
	if text == "" {
		return nil
	}
	return &text
}

func optionalInt64(value any) *int64 {
	switch typed := value.(type) {
	case nil:
		return nil
	case *int64:
		return typed
	case int64:
		return &typed
	case int:
		converted := int64(typed)
		return &converted
	case float64:
		converted := int64(typed)
		return &converted
	case json.Number:
		number, err := typed.Int64()
		if err != nil {
			return nil
		}
		return &number
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return nil
		}
		number, err := parseInt64(trimmed)
		if err != nil {
			return nil
		}
		return &number
	default:
		return nil
	}
}

func parseInt64(text string) (int64, error) {
	var result int64
	negative := false
	if strings.HasPrefix(text, "-") {
		negative = true
		text = text[1:]
	}
	if text == "" {
		return 0, errors.New("invalid integer")
	}
	for _, char := range text {
		if char < '0' || char > '9' {
			return 0, errors.New("invalid integer")
		}
		result = result*10 + int64(char-'0')
	}
	if negative {
		result = -result
	}
	return result, nil
}

func int64Text(value int64) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	digits := make([]byte, 0, 20)
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}

func normalizeUserIDs(ids []int64) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// UnreadCountFor mirrors NotifyService::getUnreadCount: total unread plus one
// entry per category with its key/name.
func UnreadCountFor(ctx context.Context, userID int64) (map[string]any, error) {
	total, err := content.CountUnreadNotify(ctx, userID)
	if err != nil {
		return map[string]any{"total": 0, "categories": []any{}}, err
	}
	counts, err := content.ListUnreadNotifyCategoryCounts(ctx, userID)
	if err != nil {
		return map[string]any{"total": total, "categories": []any{}}, nil
	}
	categories := make([]map[string]any, 0, len(counts))
	for _, row := range counts {
		key := ""
		name := ""
		if category, err := content.FindCategory(ctx, row.CategoryID); err == nil && category != nil {
			key = category.Key
			name = category.Name
		}
		categories = append(categories, map[string]any{
			"category_id": row.CategoryID,
			"key":         key,
			"name":        name,
			"count":       row.Cnt,
		})
	}
	return map[string]any{"total": total, "categories": categories}, nil
}

// NotifySend mirrors NotifyService::send: it filters out recipients who opted
// out of the definition (a sys_message_subscribe row means opted out) and then
// delegates to SendAndRecord.
func NotifySend(ctx context.Context, opts PushOptions) (map[string]any, error) {
	userIDs := normalizeUserIDs(opts.UserIDs)
	result := map[string]any{"push_count": 0, "messages": []PushMessage{}}
	if len(userIDs) == 0 {
		return result, nil
	}

	definitionID := opts.DefinitionID
	if definitionID == nil && opts.MessageData != nil {
		definitionID = optionalInt64(opts.MessageData["definition_id"])
	}
	if definitionID == nil {
		definitionID = resolveSubscribeDefinition(ctx, opts.MessageData)
	}
	if definitionID != nil && *definitionID != 0 {
		filtered := make([]int64, 0, len(userIDs))
		for _, userID := range userIDs {
			subscribed, err := content.ExistsSubscribe(ctx, userID, *definitionID)
			if err == nil && subscribed {
				continue // a row means the user opted out
			}
			filtered = append(filtered, userID)
		}
		userIDs = filtered
	}
	if len(userIDs) == 0 {
		return result, nil
	}
	if opts.MessageData == nil {
		opts.MessageData = map[string]any{}
	}
	if definitionID != nil {
		opts.MessageData["definition_id"] = *definitionID
	}
	opts.UserIDs = userIDs
	return SendAndRecord(ctx, opts)
}

func resolveSubscribeDefinition(ctx context.Context, messageData map[string]any) *int64 {
	categoryID := optionalInt64(messageData["category_id"])
	if categoryID == nil {
		if categoryKey := Stringify(messageData["category_key"]); categoryKey != "" {
			if category, err := content.FindCategoryByKey(ctx, categoryKey); err == nil && category != nil {
				id := category.ID
				categoryID = &id
			}
		}
	}
	moduleID := optionalInt64(messageData["module_id"])
	if moduleID == nil && categoryID != nil {
		if moduleKey := Stringify(messageData["module_key"]); moduleKey != "" {
			if definition, err := content.FindDefinitionByCategoryAndKey(ctx, *categoryID, moduleKey); err == nil && definition != nil {
				id := definition.ID
				moduleID = &id
			}
		}
	}
	return moduleID
}

// Pusher mirrors core\communication\notify\MessagePusher.
type Pusher struct{}

// NewPusher returns a MessagePusher equivalent.
func NewPusher() *Pusher { return &Pusher{} }

// Send dispatches a message whose title/content are provided directly.
func (p *Pusher) Send(ctx context.Context, userIDs []int64, definitionKey, title, contentText string, relatedID, actionURL *string, options map[string]any) (map[string]any, error) {
	definition, err := content.FindEnabledDefinitionByKey(ctx, definitionKey)
	if err != nil {
		return nil, err
	}
	if definition == nil {
		return map[string]any{"push_count": 0, "messages": []PushMessage{}, "delivered": false}, nil
	}
	return p.dispatch(ctx, userIDs, definitionKey, definition, title, contentText, relatedID, actionURL, options)
}

func (p *Pusher) dispatch(ctx context.Context, userIDs []int64, definitionKey string, definition *content.DefinitionRow, title, contentText string, relatedID, actionURL *string, options map[string]any) (map[string]any, error) {
	messageData := map[string]any{
		"title":    title,
		"content":  contentText,
		"priority": defaultPriority,
	}
	if rawPriority, ok := options["priority"]; ok && rawPriority != nil {
		messageData["priority"] = IntValue(rawPriority)
	}
	if relatedID != nil {
		messageData["related_id"] = *relatedID
	}
	if definition != nil {
		messageData["definition_id"] = definition.ID
		messageData["category_id"] = definition.CategoryID
	}
	if senderID, ok := options["sender_id"]; ok && senderID != nil {
		messageData["sender_id"] = senderID
	}
	if relatedType, ok := options["related_type"]; ok && relatedType != nil {
		messageData["related_type"] = relatedType
	}
	if actionURL != nil {
		messageData["action_url"] = *actionURL
	}
	if payload, ok := options["action_params"]; ok && payload != nil {
		messageData["action_params"] = normalizeJSONString(payload)
	}
	if extra, ok := options["extra_data"]; ok && extra != nil {
		if mapped, ok := extra.(map[string]any); ok && len(mapped) > 0 {
			messageData["extra_data"] = MarshalJSON(mapped)
		} else if text := Stringify(extra); text != "" {
			messageData["extra_data"] = text
		}
	}

	pushData := map[string]any{}
	if extra, ok := options["extra_data"].(map[string]any); ok {
		for key, value := range extra {
			pushData[key] = value
		}
	}
	if relatedID != nil {
		pushData["related_id"] = *relatedID
	}
	if actionURL != nil {
		pushData["action_url"] = *actionURL
	}
	pushData["definition_key"] = definitionKey

	event := defaultEvent
	if rawEvent, ok := options["event"]; ok && Stringify(rawEvent) != "" {
		event = Stringify(rawEvent)
	}
	force := false
	if rawForce, ok := options["force"]; ok {
		force = BoolValue(rawForce)
	}

	pushOptions := PushOptions{
		UserIDs:     userIDs,
		Event:       event,
		Data:        pushData,
		MessageData: messageData,
	}
	if definition != nil {
		id := definition.ID
		pushOptions.DefinitionID = &id
	}

	var result map[string]any
	var err error
	if force {
		result, err = SendAndRecord(ctx, pushOptions)
	} else {
		result, err = NotifySend(ctx, pushOptions)
	}
	if err != nil {
		return nil, err
	}
	result["delivered"] = true
	return result, nil
}

// SendWithTemplate resolves the system template (or falls back to the
// definition's linked template), then dispatches — immediately or through the
// queue when the resolved template asks for a delayed push (push_rule=1 with
// minute>0).
func (p *Pusher) SendWithTemplate(ctx context.Context, userIDs []int64, definitionKey string, templateVars map[string]any, relatedID, actionURL *string, options map[string]any) (map[string]any, error) {
	explicit := false
	for _, key := range []string{"template", "source", "subject"} {
		if _, ok := options[key]; ok {
			explicit = true
		}
	}

	contextOptions := map[string]any{}
	for key, value := range options {
		contextOptions[key] = value
	}
	contextOptions["definition_key"] = definitionKey
	if _, ok := contextOptions["scene"]; !ok {
		if eventValue, ok := contextOptions["event"]; ok && Stringify(eventValue) != "" {
			contextOptions["scene"] = Stringify(eventValue)
		}
	}

	var templateCode *string
	if raw, ok := options["template"]; ok && raw != nil {
		code := Stringify(raw)
		templateCode = &code
	}
	rendered, renderErr := Render(ctx, ChannelSystem, templateCode, templateVars, contextOptions)
	definition, err := content.FindEnabledDefinitionByKey(ctx, definitionKey)
	if err != nil {
		return nil, err
	}

	title := ""
	messageContent := ""
	if renderErr == nil && rendered != nil {
		title = Stringify(rendered["title"])
		messageContent = Stringify(rendered["content"])
	} else {
		if definition == nil {
			return map[string]any{"push_count": 0, "messages": []PushMessage{}, "delivered": false}, nil
		}
		if rawTitle, ok := options["title"]; ok && Stringify(rawTitle) != "" {
			title = Stringify(rawTitle)
		} else if rawSubject, ok := options["subject"]; ok && Stringify(rawSubject) != "" {
			title = Stringify(rawSubject)
		} else {
			title = definition.Name
		}
		if rawContent, ok := options["content"]; ok {
			messageContent = Stringify(rawContent)
		}
		if messageContent == "" {
			if row, err := content.FindPreferredTemplateForDefinition(ctx, definition.ID); err == nil && row != nil {
				messageContent = stringValue(row.ContentTemplate)
			}
		}
		title = RenderTemplateString(title, templateVars)
		messageContent = RenderTemplateString(messageContent, templateVars)
	}

	if definition == nil && !explicit {
		return map[string]any{"push_count": 0, "messages": []PushMessage{}, "delivered": false}, nil
	}

	sendOptions := map[string]any{}
	for key, value := range options {
		switch key {
		case "template", "source", "subject", "title", "definition_key":
			continue
		}
		sendOptions[key] = value
	}
	if rendered != nil {
		if value, ok := rendered["button_template"]; ok && value != nil {
			sendOptions["button_template"] = value
		}
		if value, ok := rendered["url"]; ok && value != nil {
			sendOptions["url"] = value
		}
		if value, ok := rendered["uni_url"]; ok && value != nil {
			sendOptions["uni_url"] = value
		}
	}

	// Delayed delivery: when the resolved template carries push_rule=1 and a
	// positive minute, enqueue a job instead of pushing synchronously.
	if delay := p.resolveDelay(ctx, templateCode, contextOptions, rendered); delay > 0 {
		job := PushMessageJob{
			UserIDs:       userIDs,
			DefinitionKey: definitionKey,
			Title:         title,
			Content:       messageContent,
			RelatedID:     stringPtrOrNil(relatedID),
			ActionURL:     stringPtrOrNil(actionURL),
			Options:       sendOptions,
		}
		if _, err := queue.Delay(delay).Dispatch(ctx, job); err != nil {
			return nil, err
		}
		return map[string]any{"push_count": 0, "messages": []PushMessage{}, "delivered": true, "queued": true}, nil
	}

	return p.dispatch(ctx, userIDs, definitionKey, definition, title, messageContent, relatedID, actionURL, sendOptions)
}

func (p *Pusher) resolveDelay(ctx context.Context, templateCode *string, contextOptions, rendered map[string]any) time.Duration {
	if len(rendered) == 0 {
		return 0
	}
	template, found := Resolve(ctx, ChannelSystem, templateCode, contextOptions)
	if !found || template == nil {
		return 0
	}
	if template.PushRule == 1 && template.Minute > 0 {
		return time.Duration(template.Minute) * time.Minute
	}
	return 0
}

func stringPtrOrNil(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// PushMessageJob is the queued delayed push: Handle performs the synchronous
// dispatch once the delay elapses.
type PushMessageJob struct {
	UserIDs       []int64        `json:"user_ids"`
	DefinitionKey string         `json:"definition_key"`
	Title         string         `json:"title"`
	Content       string         `json:"content"`
	RelatedID     string         `json:"related_id"`
	ActionURL     string         `json:"action_url"`
	Options       map[string]any `json:"options"`
}

// Handle implements the queue job contract.
func (job PushMessageJob) Handle(ctx context.Context) error {
	relatedID := job.RelatedID
	actionURL := job.ActionURL
	var relatedPtr, actionPtr *string
	if relatedID != "" {
		relatedPtr = &relatedID
	}
	if actionURL != "" {
		actionPtr = &actionURL
	}
	options := job.Options
	if options == nil {
		options = map[string]any{}
	}
	_, err := NewPusher().Send(ctx, job.UserIDs, job.DefinitionKey, job.Title, job.Content, relatedPtr, actionPtr, options)
	return err
}

// --- Menu badge push ---

// MenuBadgePush mirrors core\communication\notify\MenuBadgePushService.
type MenuBadgePush struct{}

// NewMenuBadgePush returns a MenuBadgePushService equivalent.
func NewMenuBadgePush() *MenuBadgePush { return &MenuBadgePush{} }

func (m *MenuBadgePush) channels(userIDs []int64) []string {
	out := make([]string, 0, len(userIDs)*3)
	for _, userID := range userIDs {
		out = append(out, channelAliases(PushClientBackend, "admin", userID)...)
	}
	return out
}

// PushBadgeUpdate pushes one badge update event for the given menu path.
func (m *MenuBadgePush) PushBadgeUpdate(userIDs []int64, path, badge, variant, badgeType string) int {
	if variant == "" {
		variant = "primary"
	}
	if badgeType == "" {
		badgeType = "normal"
	}
	data := map[string]any{
		"type": "update",
		"data": map[string]any{
			"path":           path,
			"badge":          badge,
			"badge_type":     badgeType,
			"badge_variants": variant,
		},
	}
	return Trigger(m.channels(normalizeUserIDs(userIDs)), "menu_badge", data, "")
}

// PushBadgeBatchUpdate pushes a batch_update event with the updates payload.
func (m *MenuBadgePush) PushBadgeBatchUpdate(userIDs []int64, updates []map[string]any) int {
	data := map[string]any{"type": "batch_update", "data": updates}
	return Trigger(m.channels(normalizeUserIDs(userIDs)), "menu_badge", data, "")
}

// PushBadgeClear pushes a clear event for the given menu path.
func (m *MenuBadgePush) PushBadgeClear(userIDs []int64, path string) int {
	data := map[string]any{"type": "clear", "data": map[string]any{"path": path}}
	return Trigger(m.channels(normalizeUserIDs(userIDs)), "menu_badge", data, "")
}

// PushBadgeReset pushes a reset event clearing every badge for the users.
func (m *MenuBadgePush) PushBadgeReset(userIDs []int64) int {
	data := map[string]any{"type": "reset", "data": map[string]any{}}
	return Trigger(m.channels(normalizeUserIDs(userIDs)), "menu_badge", data, "")
}

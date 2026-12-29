package communication

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/net/websocket"
)

// The in-process WebSocket hub serves the Pusher protocol subset consumed by
// template/admin/src/utils/push/push-vue.js: /app/{app_key} upgrades,
// connection_established, ping/pong, subscribe/unsubscribe and per-channel
// events. Multiple connections per channel are supported; one writer mutex per
// connection keeps frames serialized.

const (
	defaultPushAppKey    = "60756ede2a9737a05384aad849e220f8"
	defaultPushAppSecret = "5042267ccd10745be938a5e54eba9375"

	pushEventConnectionEstablished = "pusher:connection_established"
	pushEventPing                  = "pusher:ping"
	pushEventPong                  = "pusher:pong"
	pushEventError                 = "pusher:error"
	pushEventSubscribe             = "pusher:subscribe"
	pushEventUnsubscribe           = "pusher:unsubscribe"
	pushEventSubscriptionSucceeded = "pusher_internal:subscription_succeeded"
)

// PushAppKey returns the configured app key (WEBMAN_PUSH_APP_KEY override).
func PushAppKey() string {
	if value := strings.TrimSpace(os.Getenv("WEBMAN_PUSH_APP_KEY")); value != "" {
		return value
	}
	return defaultPushAppKey
}

// PushAppSecret returns the configured app secret (WEBMAN_PUSH_APP_SECRET).
func PushAppSecret() string {
	if value := strings.TrimSpace(os.Getenv("WEBMAN_PUSH_APP_SECRET")); value != "" {
		return value
	}
	return defaultPushAppSecret
}

// SocketAuth computes the private-channel signature returned by the auth
// endpoint: "{key}:{hex(hmac_sha256(secret, socketID + ":" + channel))}".
func SocketAuth(channel, socketID string) string {
	mac := hmac.New(sha256.New, []byte(PushAppSecret()))
	mac.Write([]byte(socketID + ":" + channel))
	return PushAppKey() + ":" + hex.EncodeToString(mac.Sum(nil))
}

type pushFrame struct {
	Event   string `json:"event"`
	Data    any    `json:"data"`
	Channel string `json:"channel,omitempty"`
}

type pushConnection struct {
	conn     *websocket.Conn
	mu       sync.Mutex
	socketID string
	channels map[string]bool
	closed   bool
}

func (c *pushConnection) send(frame pushFrame) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	return websocket.JSON.Send(c.conn, frame)
}

func (c *pushConnection) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	_ = c.conn.Close()
}

// PushHub tracks channel subscriptions across all live connections.
type PushHub struct {
	mu       sync.RWMutex
	channels map[string]map[*pushConnection]struct{}
	counter  atomic.Uint64
}

// DefaultHub is the process-wide hub the WS handler and Trigger share.
var DefaultHub = NewPushHub()

// NewPushHub constructs an empty hub.
func NewPushHub() *PushHub {
	return &PushHub{channels: map[string]map[*pushConnection]struct{}{}}
}

func (hub *PushHub) subscribe(channel string, conn *pushConnection) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	subscribers, ok := hub.channels[channel]
	if !ok {
		subscribers = map[*pushConnection]struct{}{}
		hub.channels[channel] = subscribers
	}
	subscribers[conn] = struct{}{}
	conn.channels[channel] = true
}

func (hub *PushHub) unsubscribe(channel string, conn *pushConnection) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if subscribers, ok := hub.channels[channel]; ok {
		delete(subscribers, conn)
		if len(subscribers) == 0 {
			delete(hub.channels, channel)
		}
	}
	delete(conn.channels, channel)
}

func (hub *PushHub) remove(conn *pushConnection) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	for channel := range conn.channels {
		if subscribers, ok := hub.channels[channel]; ok {
			delete(subscribers, conn)
			if len(subscribers) == 0 {
				delete(hub.channels, channel)
			}
		}
	}
	conn.channels = map[string]bool{}
}

// Trigger sends one event frame to every connection on the given channels. A
// non-empty socketID excludes that connection (Pusher "excluding socket"
// semantics). Returns the frame count delivered.
func (hub *PushHub) Trigger(channels []string, event string, data map[string]any, socketID string) int {
	if len(channels) == 0 || event == "" {
		return 0
	}
	dataJSON := MarshalJSON(data)
	if dataJSON == "" {
		dataJSON = "{}"
	}

	hub.mu.RLock()
	targets := make(map[*pushConnection][]string)
	order := make([]*pushConnection, 0)
	seenChannel := make(map[string]bool, len(channels))
	for _, channel := range channels {
		if channel == "" || seenChannel[channel] {
			continue
		}
		seenChannel[channel] = true
		for conn := range hub.channels[channel] {
			if socketID != "" && conn.socketID == socketID {
				continue
			}
			if _, ok := targets[conn]; !ok {
				order = append(order, conn)
			}
			// Pusher delivers one frame per matching channel: the front end
			// subscribes the notify store and the menu badge hook to different
			// channel aliases on one socket, so each alias must be addressed
			// with its own channel name for the event listener to fire.
			targets[conn] = append(targets[conn], channel)
		}
	}
	hub.mu.RUnlock()

	delivered := 0
	for _, conn := range order {
		for _, channel := range targets[conn] {
			if err := conn.send(pushFrame{Event: event, Data: dataJSON, Channel: channel}); err != nil {
				break
			}
			delivered++
		}
	}
	return delivered
}

// Trigger publishes through DefaultHub.
func Trigger(channels []string, event string, data map[string]any, socketID string) int {
	return DefaultHub.Trigger(channels, event, data, socketID)
}

// PushWebSocketHandler serves GET /app/{app_key}. It validates the app key,
// upgrades the connection and runs the Pusher frame loop.
func PushWebSocketHandler(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/app/")
	appKey := strings.SplitN(path, "/", 2)[0]
	if appKey == "" || appKey != PushAppKey() {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	server := websocket.Server{
		Handshake: func(config *websocket.Config, _ *http.Request) error {
			config.Origin = nil // dev front end (5500) connects cross-origin to 8500
			return nil
		},
		Handler: func(ws *websocket.Conn) {
			servePushConnection(ws)
		},
	}
	server.ServeHTTP(w, r)
}

func servePushConnection(ws *websocket.Conn) {
	conn := &pushConnection{
		conn:     ws,
		socketID: "go-" + int64Text(int64(DefaultHub.counter.Add(1))) + "-" + randomHex(6),
		channels: map[string]bool{},
	}
	defer func() {
		DefaultHub.remove(conn)
		conn.close()
	}()

	established := MarshalJSON(map[string]any{"socket_id": conn.socketID, "activity_timeout": 120})
	if err := conn.send(pushFrame{Event: pushEventConnectionEstablished, Data: established}); err != nil {
		return
	}

	for {
		message, err := readPushFrame(ws)
		if err != nil {
			return
		}
		switch message.Event {
		case pushEventPing:
			if err := conn.send(pushFrame{Event: pushEventPong, Data: "{}"}); err != nil {
				return
			}
		case pushEventSubscribe:
			channel := pushFrameChannel(message.Data)
			if channel == "" {
				_ = conn.send(pushFrame{Event: pushEventError, Data: pushErrorData("channel is required")})
				continue
			}
			DefaultHub.subscribe(channel, conn)
			if err := conn.send(pushFrame{Event: pushEventSubscriptionSucceeded, Channel: channel, Data: "{}"}); err != nil {
				return
			}
		case pushEventUnsubscribe:
			channel := pushFrameChannel(message.Data)
			if channel != "" {
				DefaultHub.unsubscribe(channel, conn)
			}
		default:
			if strings.HasPrefix(message.Event, "pusher:") {
				_ = conn.send(pushFrame{Event: pushEventError, Data: pushErrorData("unsupported event: " + message.Event)})
			}
			// client-* events are ignored (presence features are not served).
		}
	}
}

type incomingPushFrame struct {
	Event   string          `json:"event"`
	Data    json.RawMessage `json:"data"`
	Channel string          `json:"channel"`
}

func readPushFrame(ws *websocket.Conn) (incomingPushFrame, error) {
	for {
		var raw string
		if err := websocket.Message.Receive(ws, &raw); err != nil {
			return incomingPushFrame{}, err
		}
		var frame incomingPushFrame
		if err := json.Unmarshal([]byte(raw), &frame); err != nil {
			continue
		}
		if frame.Event == "" {
			continue
		}
		return frame, nil
	}
}

// pushFrameChannel extracts the subscribed channel from a pusher:subscribe
// data payload ({"channel": "..."}).
func pushFrameChannel(data json.RawMessage) string {
	if len(data) == 0 {
		return ""
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		return ""
	}
	if channel, ok := object["channel"].(string); ok {
		return strings.TrimSpace(channel)
	}
	return ""
}

// pushErrorData returns the JSON string pusher clients expect in a
// pusher:error frame; push-vue.js parses data twice (JSON.parse(params.data)
// then data.message), so data must be a serialized JSON object, not an object.
func pushErrorData(message string) string {
	return MarshalJSON(map[string]any{"message": message})
}

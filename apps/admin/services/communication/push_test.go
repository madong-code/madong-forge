package communication

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestPushMessagePayloadUsesISOTimestamps(t *testing.T) {
	payload := pushMessagePayload(PushMessage{
		ID: 1, ReceiverID: 2, CreatedAt: 1700000000, UpdatedAt: 1700000060, ExpiredAt: 1702592000,
	})
	if payload["created_at"] != "2023-11-14T22:13:20.000000Z" {
		t.Fatalf("created_at = %v", payload["created_at"])
	}
	if payload["updated_at"] != "2023-11-14T22:14:20.000000Z" {
		t.Fatalf("updated_at = %v", payload["updated_at"])
	}
	if payload["expired_at"] != int64(1702592000) {
		t.Fatalf("expired_at = %v", payload["expired_at"])
	}
	if payload["id"] != "1" || payload["receiver_id"] != "2" {
		t.Fatalf("id strings = %v / %v", payload["id"], payload["receiver_id"])
	}
}

func TestSocketAuth(t *testing.T) {
	t.Setenv("WEBMAN_PUSH_APP_KEY", "key1")
	t.Setenv("WEBMAN_PUSH_APP_SECRET", "secret1")
	got := SocketAuth("private-user-1", "123.456")
	if !strings.HasPrefix(got, "key1:") {
		t.Fatalf("auth = %q", got)
	}
	if got == SocketAuth("private-user-1", "123.456") && len(got) != len("key1:")+64 {
		t.Fatalf("malformed auth: %q", got)
	}
	if got == SocketAuth("private-user-2", "123.456") {
		t.Error("different channel must produce a different signature")
	}
	if got == SocketAuth("private-user-1", "123.457") {
		t.Error("different socket must produce a different signature")
	}
	if PushAppKey() != "key1" || PushAppSecret() != "secret1" {
		t.Error("env overrides were not picked up")
	}
}

func TestPushAppKeyDefaults(t *testing.T) {
	t.Setenv("WEBMAN_PUSH_APP_KEY", "")
	t.Setenv("WEBMAN_PUSH_APP_SECRET", "")
	if PushAppKey() != defaultPushAppKey || PushAppSecret() != defaultPushAppSecret {
		t.Errorf("defaults = %q/%q", PushAppKey(), PushAppSecret())
	}
}

func TestBuildChannelAndAliases(t *testing.T) {
	if got, err := BuildChannel("backend", "admin", nil); err != nil || got != "backend-admin-*" {
		t.Errorf("BuildChannel(*): %q %v", got, err)
	}
	uid := int64(42)
	if got, err := BuildChannel("backend", "admin", &uid); err != nil || got != "backend-admin-42" {
		t.Errorf("BuildChannel(42): %q %v", got, err)
	}
	if got, err := BuildChannel("backend", "", nil); err != nil || got != "backend-admin-*" {
		t.Errorf("BuildChannel(default module): %q %v", got, err)
	}
	if _, err := BuildChannel("backend", "Bad-Module", nil); err == nil {
		t.Error("invalid module must fail")
	}
	aliases := channelAliases("backend", "admin", 42)
	want := []string{"backend-admin-42", "backend-admin-*-42", "backend-admin-0-42"}
	if strings.Join(aliases, ",") != strings.Join(want, ",") {
		t.Errorf("aliases = %v", aliases)
	}
	if zero := channelAliases("backend", "admin", 0); len(zero) != 1 || zero[0] != "backend-admin-0" {
		t.Errorf("zero id aliases = %v", zero)
	}
}

func TestNormalizeUserIDsAndIntHelpers(t *testing.T) {
	ids := normalizeUserIDs([]int64{0, 5, 5, 3, 0, 9})
	if len(ids) != 3 || ids[0] != 5 || ids[1] != 3 || ids[2] != 9 {
		t.Errorf("normalizeUserIDs = %v", ids)
	}
	if int64Text(0) != "0" || int64Text(-42) != "-42" || int64Text(9223372036854775807) != "9223372036854775807" {
		t.Error("int64Text mismatch")
	}
	if value, err := parseInt64("-123"); err != nil || value != -123 {
		t.Errorf("parseInt64 = %d %v", value, err)
	}
	if _, err := parseInt64("12x"); err == nil {
		t.Error("parseInt64 should reject non-digits")
	}
}

func TestPushHubTriggerDeliversAndExcludesSocket(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(PushWebSocketHandler))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/app/" + PushAppKey()

	conn1, err := websocket.Dial(wsURL, "", "http://localhost/")
	if err != nil {
		t.Fatalf("dial conn1: %v", err)
	}
	defer conn1.Close()
	conn2, err := websocket.Dial(wsURL, "", "http://localhost/")
	if err != nil {
		t.Fatalf("dial conn2: %v", err)
	}
	defer conn2.Close()

	readFrame := func(conn *websocket.Conn) map[string]any {
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		var raw string
		if err := websocket.Message.Receive(conn, &raw); err != nil {
			t.Fatalf("receive: %v", err)
		}
		var frame map[string]any
		if err := json.Unmarshal([]byte(raw), &frame); err != nil {
			t.Fatalf("decode frame %q: %v", raw, err)
		}
		return frame
	}

	// connection_established carries a JSON-string data payload with socket_id.
	established1 := readFrame(conn1)
	if established1["event"] != pushEventConnectionEstablished {
		t.Fatalf("first frame event = %v", established1["event"])
	}
	dataText, ok := established1["data"].(string)
	if !ok {
		t.Fatalf("connection_established data is %T, want string", established1["data"])
	}
	var establishedData map[string]any
	if err := json.Unmarshal([]byte(dataText), &establishedData); err != nil || establishedData["socket_id"] == "" {
		t.Fatalf("established data = %q (%v)", dataText, err)
	}
	socketID1, _ := establishedData["socket_id"].(string)
	established2 := readFrame(conn2)
	if established2["event"] != pushEventConnectionEstablished {
		t.Fatalf("conn2 first frame event = %v", established2["event"])
	}

	// ping -> pong with string data.
	if err := websocket.Message.Send(conn1, `{"event":"pusher:ping","data":{}}`); err != nil {
		t.Fatal(err)
	}
	pong := readFrame(conn1)
	if pong["event"] != pushEventPong {
		t.Fatalf("pong event = %v", pong["event"])
	}
	if _, ok := pong["data"].(string); !ok {
		t.Errorf("pong data is %T, want a JSON string", pong["data"])
	}

	// Empty subscribe channel produces a pusher:error frame whose data is a
	// parseable JSON string (push-vue.js does JSON.parse(params.data)).
	_ = websocket.Message.Send(conn1, `{"event":"pusher:subscribe","data":{"channel":""}}`)
	errorFrame := readFrame(conn1)
	if errorFrame["event"] != pushEventError {
		t.Fatalf("error event = %v", errorFrame["event"])
	}
	errorText, ok := errorFrame["data"].(string)
	if !ok {
		t.Fatalf("error data is %T, want a string", errorFrame["data"])
	}
	var errorPayload map[string]any
	if err := json.Unmarshal([]byte(errorText), &errorPayload); err != nil || errorPayload["message"] == "" {
		t.Errorf("error payload = %q (%v)", errorText, err)
	}

	channel := "backend-admin-*-" + "1"
	for _, conn := range []*websocket.Conn{conn1, conn2} {
		if err := websocket.Message.Send(conn, `{"event":"pusher:subscribe","data":{"channel":"`+channel+`"}}`); err != nil {
			t.Fatal(err)
		}
		sub := readFrame(conn)
		if sub["event"] != pushEventSubscriptionSucceeded || sub["channel"] != channel {
			t.Fatalf("subscribe ack = %v", sub)
		}
		if _, ok := sub["data"].(string); !ok {
			t.Errorf("subscription data is %T, want string", sub["data"])
		}
	}

	// Trigger reaches both connections once each.
	pushed := Trigger([]string{channel, "backend-admin-1"}, "message", map[string]any{"hello": "world"}, "")
	if pushed != 2 {
		t.Errorf("Trigger delivered %d, want 2", pushed)
	}
	for index, conn := range []*websocket.Conn{conn1, conn2} {
		frame := readFrame(conn)
		if frame["event"] != "message" || frame["channel"] != channel {
			t.Errorf("conn%d event frame = %v", index+1, frame)
		}
		eventData, _ := frame["data"].(string)
		if !strings.Contains(eventData, "world") {
			t.Errorf("conn%d event data = %q", index+1, eventData)
		}
	}

	// Socket exclusion: conn1's socket_id must not receive the frame.
	if delivered := Trigger([]string{channel}, "message", map[string]any{"excluded": true}, socketID1); delivered != 1 {
		t.Errorf("excluded Trigger delivered %d, want 1", delivered)
	}
	excluded := readFrame(conn2)
	if excluded["event"] != "message" {
		t.Errorf("conn2 did not receive excluded frame: %v", excluded)
	}
	_ = conn1.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	var lingering string
	if err := websocket.Message.Receive(conn1, &lingering); err == nil {
		t.Errorf("conn1 should not receive the excluded frame, got %s", lingering)
	}
}

func TestPushWebSocketRejectsWrongAppKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(PushWebSocketHandler))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/app/wrong-key"
	if conn, err := websocket.Dial(wsURL, "", "http://localhost/"); err == nil {
		_ = conn.Close()
		t.Fatal("expected dial to fail for an unknown app key")
	}
}

func TestMenuBadgePushPayloads(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(PushWebSocketHandler))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/app/" + PushAppKey()
	conn, err := websocket.Dial(wsURL, "", "http://localhost/")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	readFrame := func() map[string]any {
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		var raw string
		if err := websocket.Message.Receive(conn, &raw); err != nil {
			t.Fatalf("receive: %v", err)
		}
		var frame map[string]any
		if err := json.Unmarshal([]byte(raw), &frame); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		return frame
	}
	readFrame() // connection_established
	channel := "backend-admin-*-7"
	_ = websocket.Message.Send(conn, `{"event":"pusher:subscribe","data":{"channel":"`+channel+`"}}`)
	if sub := readFrame(); sub["event"] != pushEventSubscriptionSucceeded {
		t.Fatalf("subscribe ack = %v", sub)
	}

	badge := NewMenuBadgePush()
	if delivered := badge.PushBadgeUpdate([]int64{7}, "/system/message", "3", "", ""); delivered != 1 {
		t.Fatalf("PushBadgeUpdate delivered %d", delivered)
	}
	frame := readFrame()
	if frame["event"] != "menu_badge" || frame["channel"] != channel {
		t.Fatalf("badge frame = %v", frame)
	}
	var payload map[string]any
	_ = json.Unmarshal([]byte(frame["data"].(string)), &payload)
	if payload["type"] != "update" {
		t.Errorf("payload = %v", payload)
	}
	data, _ := payload["data"].(map[string]any)
	if data["path"] != "/system/message" || data["badge"] != "3" || data["badge_type"] != "normal" || data["badge_variants"] != "primary" {
		t.Errorf("badge data = %v", data)
	}

	badge.PushBadgeBatchUpdate([]int64{7}, []map[string]any{{"path": "/a", "badge": "1"}})
	batch := readFrame()
	var batchPayload map[string]any
	_ = json.Unmarshal([]byte(batch["data"].(string)), &batchPayload)
	if batchPayload["type"] != "batch_update" {
		t.Errorf("batch payload = %v", batchPayload)
	}

	badge.PushBadgeClear([]int64{7}, "/a")
	clear := readFrame()
	var clearPayload map[string]any
	_ = json.Unmarshal([]byte(clear["data"].(string)), &clearPayload)
	if clearPayload["type"] != "clear" {
		t.Errorf("clear payload = %v", clearPayload)
	}

	badge.PushBadgeReset([]int64{7})
	reset := readFrame()
	var resetPayload map[string]any
	_ = json.Unmarshal([]byte(reset["data"].(string)), &resetPayload)
	if resetPayload["type"] != "reset" {
		t.Errorf("reset payload = %v", resetPayload)
	}
}

func TestTriggerEmitsOneFramePerMatchingChannelAlias(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(PushWebSocketHandler))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/app/" + PushAppKey()
	conn, err := websocket.Dial(wsURL, "", "http://localhost/")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	readFrame := func() map[string]any {
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		var raw string
		if err := websocket.Message.Receive(conn, &raw); err != nil {
			t.Fatalf("receive: %v", err)
		}
		var frame map[string]any
		if err := json.Unmarshal([]byte(raw), &frame); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		return frame
	}
	readFrame() // connection_established

	// The front end subscribes the menu badge hook and the notify store to
	// two different aliases of the same user over one WebSocket; each alias
	// must receive a frame carrying its own channel name.
	aliasA := "backend-admin-0-" + "1"
	aliasB := "backend-admin-*-" + "1"
	for _, alias := range []string{aliasA, aliasB} {
		_ = websocket.Message.Send(conn, `{"event":"pusher:subscribe","data":{"channel":"`+alias+`"}}`)
		if sub := readFrame(); sub["event"] != pushEventSubscriptionSucceeded || sub["channel"] != alias {
			t.Fatalf("subscribe ack = %v", sub)
		}
	}

	if delivered := Trigger([]string{aliasA, aliasB}, "message", map[string]any{"k": "v"}, ""); delivered != 2 {
		t.Fatalf("Trigger delivered %d, want 2", delivered)
	}
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		frame := readFrame()
		if frame["event"] != "message" {
			t.Fatalf("frame %d event = %v", i, frame["event"])
		}
		channel, _ := frame["channel"].(string)
		if channel != aliasA && channel != aliasB {
			t.Fatalf("frame %d channel = %v", i, channel)
		}
		seen[channel] = true
	}
	if !seen[aliasA] || !seen[aliasB] {
		t.Errorf("channels seen = %v, want both aliases", seen)
	}
}

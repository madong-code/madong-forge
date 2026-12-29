// Package realtime implements the /ws/ai WebSocket gateway: ticket
// authentication, per-UID connection routing, ping/pong, resume replay and
// Redis pub/sub fanout — mirroring PHP process/AiWsProcess.php and
// app/support/realtime/*.
package realtime

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/websocket"
	aicfg "madong/plugin/ai/internal/config"
	ailang "madong/plugin/ai/internal/lang"
	"madong/plugin/ai/internal/support"
)

type connEntry struct {
	conn *websocket.Conn
	uid  string
}

// Hub tracks active WebSocket connections keyed by AiRequestContext.UID().
type Hub struct {
	mu    sync.RWMutex
	conns map[int64]*connEntry
	next  int64
}

var (
	hub        = &Hub{conns: map[int64]*connEntry{}}
	startOnce  sync.Once
	subscribed atomic.Bool
)

// Start launches the Redis pub/sub subscriber and the worker heartbeat.
func Start(ctx context.Context) {
	startOnce.Do(func() {
		go subscribe(ctx)
		go heartbeat(ctx)
	})
}

func heartbeat(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	store := support.Store(ctx)
	_ = store.Set(ctx, "ai:heartbeat:ws", "1", 90*time.Second)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = store.Set(ctx, "ai:heartbeat:ws", support.StrOf(support.NowUnix()), 90*time.Second)
		}
	}
}

func subscribe(ctx context.Context) {
	channel := aicfg.Static().Realtime.PushChannel
	if channel == "" {
		channel = "ai:push"
	}
	store := support.Store(ctx)
	msgs, cancel, err := store.Subscribe(ctx, channel)
	if err != nil {
		return
	}
	subscribed.Store(true)
	defer func() {
		subscribed.Store(false)
		cancel()
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case raw, ok := <-msgs:
			if !ok {
				return
			}
			var payload struct {
				UID   string         `json:"u"`
				Frame map[string]any `json:"f"`
			}
			if json.Unmarshal([]byte(raw), &payload) != nil || payload.UID == "" {
				continue
			}
			hub.Send(payload.UID, payload.Frame)
		}
	}
}

func (h *Hub) add(conn *websocket.Conn, uid string) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.next++
	id := h.next
	h.conns[id] = &connEntry{conn: conn, uid: uid}
	return id
}

func (h *Hub) remove(id int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.conns, id)
}

func (h *Hub) Send(uid string, frame map[string]any) {
	raw, err := json.Marshal(frame)
	if err != nil {
		return
	}
	h.mu.RLock()
	var targets []*websocket.Conn
	for _, entry := range h.conns {
		if entry.uid == uid {
			targets = append(targets, entry.conn)
		}
	}
	h.mu.RUnlock()
	for _, conn := range targets {
		_ = websocket.Message.Send(conn, string(raw))
	}
}

// Publish pushes a frame to one UID and, when streamID is set, buffers it for
// resume replay. Returns the assigned seq (0 when no stream ID).
func Publish(ctx context.Context, uid string, frame map[string]any, streamID string) (int64, error) {
	var seq int64
	if streamID != "" {
		var err error
		seq, err = (support.StreamBuffer{}).Push(ctx, streamID, frame)
		if err != nil {
			return 0, err
		}
		frame["seq"] = seq
	}
	if _, ok := frame["ts"]; !ok {
		frame["ts"] = support.NowUnix()
	}
	channel := aicfg.Static().Realtime.PushChannel
	if channel == "" {
		channel = "ai:push"
	}
	payload, err := json.Marshal(map[string]any{"u": uid, "f": frame})
	if err != nil {
		return seq, err
	}
	_ = support.Store(ctx).Publish(ctx, channel, string(payload))
	// Direct delivery only when the Redis pub/sub subscriber is not active,
	// otherwise every frame would be delivered twice.
	if !subscribed.Load() {
		hub.Send(uid, frame)
	}
	return seq, nil
}

// ServeWS handles GET /ws/ai?ticket=... upgrades.
func ServeWS(w http.ResponseWriter, r *http.Request) {
	ticket := strings.TrimSpace(r.URL.Query().Get("ticket"))
	info, ok := (support.WsTicketService{}).Consume(r.Context(), ticket)
	if !ok {
		http.Error(w, "HTTP/1.1 401 Unauthorized", http.StatusUnauthorized)
		return
	}
	server := websocket.Server{
		Handler: func(conn *websocket.Conn) {
			defer conn.Close()
			id := hub.add(conn, info.UID())
			defer hub.remove(id)
			locale := support.LocaleHTTP(r)
			pong, _ := json.Marshal(map[string]any{"e": "pong", "t": support.NowUnix()})
			_ = websocket.Message.Send(conn, string(pong))

			idle := time.Duration(aicfg.Static().Realtime.IdleTimeoutS) * time.Second
			if idle <= 0 {
				idle = 300 * time.Second
			}
			_ = conn.SetReadDeadline(time.Now().Add(idle))
			for {
				var text string
				if err := websocket.Message.Receive(conn, &text); err != nil {
					return
				}
				_ = conn.SetReadDeadline(time.Now().Add(idle))
				var msg map[string]any
				if json.Unmarshal([]byte(text), &msg) != nil {
					continue
				}
				switch support.StrOf(msg["a"]) {
				case "ping":
					_ = websocket.Message.Send(conn, string(pong))
				case "resume":
					streamID := support.StrOf(msg["stream_id"])
					if streamID == "" {
						continue
					}
					lastSeq := support.Int64Of(msg["last_seq"])
					frames, err := (support.StreamBuffer{}).Since(conn.Request().Context(), streamID, lastSeq)
					if err != nil || frames == nil {
						errFrame, _ := json.Marshal(map[string]any{
							"e": "error",
							"d": map[string]any{
								"code":    "stream_expired",
								"message": ailang.LocalizeMessage(locale, "流缓冲已过期，请刷新快照"),
							},
						})
						_ = websocket.Message.Send(conn, string(errFrame))
						continue
					}
					for _, frame := range frames {
						raw, _ := json.Marshal(frame)
						_ = websocket.Message.Send(conn, string(raw))
					}
				}
			}
		},
		Handshake: func(cfg *websocket.Config, req *http.Request) error {
			origin, err := websocket.Origin(cfg, req)
			if err != nil {
				return err
			}
			cfg.Origin = origin
			return nil
		},
	}
	server.ServeHTTP(w, r)
}

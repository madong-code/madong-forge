package support

import (
	"context"
	"encoding/json"
	"time"

	aicfg "madong/plugin/ai/internal/config"
)

// StreamBuffer mirrors PHP app/support/StreamBuffer.php: per-stream ordered
// frame buffer in Redis so WS reconnect can replay missed frames by seq.
type StreamBuffer struct{}

const (
	seqPrefix = "ai:stream:seq:"
	bufPrefix = "ai:stream:"
)

func (StreamBuffer) TTL() int {
	return aicfg.Static().Realtime.StreamTTLS
}

func (StreamBuffer) Max() int {
	return aicfg.Static().Realtime.StreamMax
}

func (StreamBuffer) Push(ctx context.Context, streamID string, frame map[string]any) (int64, error) {
	store := Store(ctx)
	ttl := time.Duration(maxInt(1, StreamBuffer{}.TTL())) * time.Second
	seq, err := store.Incr(ctx, seqPrefix+streamID)
	if err != nil {
		return 0, err
	}
	_ = store.Expire(ctx, seqPrefix+streamID, ttl)
	frame["stream_id"] = streamID
	frame["seq"] = seq
	if _, ok := frame["ts"]; !ok {
		frame["ts"] = NowUnix()
	}
	raw, err := json.Marshal(frame)
	if err != nil {
		return seq, err
	}
	key := bufPrefix + streamID
	if err := store.RPush(ctx, key, string(raw)); err != nil {
		return seq, err
	}
	_ = store.LTrim(ctx, key, -maxInt(1, StreamBuffer{}.Max()), -1)
	_ = store.Expire(ctx, key, ttl)
	return seq, nil
}

// Since returns frames with seq > lastSeq, or nil when the buffer expired.
func (StreamBuffer) Since(ctx context.Context, streamID string, lastSeq int64) ([]map[string]any, error) {
	store := Store(ctx)
	key := bufPrefix + streamID
	items, err := store.LRange(ctx, key, 0, -1)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		exists, _ := store.Exists(ctx, key)
		if exists {
			return []map[string]any{}, nil
		}
		return nil, nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		var frame map[string]any
		if json.Unmarshal([]byte(raw), &frame) != nil {
			continue
		}
		if Int64Of(frame["seq"]) > lastSeq {
			out = append(out, frame)
		}
	}
	return out, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

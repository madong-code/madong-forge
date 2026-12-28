// Package sse renders server-sent events byte-for-byte compatible with the
// PHP Sse tool: "id:\nevent:\ndata:\n\n" frames whose data JSON carries
// {data,event,uuid,extend,key,date} with the status/progress payload nested
// under data. Events used by the front-end: progress, completed, error,
// runtime_error, warning, heartbeat, retry.
package sse

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"time"
)

// Payload is the data-JSON shape every event carries.
type Payload struct {
	Data   any            `json:"data"`
	Event  string         `json:"event"`
	UUID   string         `json:"uuid"`
	Extend map[string]any `json:"extend"`
	Key    any            `json:"key"`
	Date   string         `json:"date"`
}

// Event is one named SSE frame.
type Event struct {
	Name    string
	UUID    string
	Payload Payload
}

// Frame renders the wire format, ending with a blank line.
func (e Event) Frame() ([]byte, error) {
	raw, err := json.Marshal(e.Payload)
	if err != nil {
		raw, err = json.Marshal(map[string]string{"error": "JSON encode error"})
		if err != nil {
			return nil, err
		}
	}

	return []byte(fmt.Sprintf("id: %s\nevent: %s\ndata: %s\n\n", e.Payload.UUID, e.Name, raw)), nil
}

func newEvent(name string, data any, id string, extend map[string]any, key any) Event {
	if id == "" {
		id = uuid.NewString()
	}

	return Event{
		Name: name,
		UUID: id,
		Payload: Payload{
			Data:   data,
			Event:  name,
			UUID:   id,
			Extend: extend,
			Key:    key,
			Date:   time.Now().Format("2006-01-02 15:04:05"),
		},
	}
}

// Progress reports a percentage step; it keeps the connection open.
func Progress(message string, progress int, data any, id string, extend map[string]any, key any) Event {
	return newEvent("progress", map[string]any{
		"status": "progress", "message": message, "progress": progress, "data": data,
	}, id, extend, key)
}

// Completed closes the operation with success.
func Completed(message string, data any, id string, extend map[string]any, key any) Event {
	return newEvent("completed", map[string]any{
		"status": "completed", "message": message, "data": data,
	}, id, extend, key)
}

// Error signals a connection-level failure; the front-end closes the stream.
func Error(message string, data any, id string, extend map[string]any, key any) Event {
	return newEvent("error", map[string]any{
		"status": "error", "message": message, "data": data, "error_type": "connection",
	}, id, extend, key)
}

// RuntimeError reports a failure that must not close the connection.
func RuntimeError(message string, data any, id string, extend map[string]any, key any) Event {
	return newEvent("runtime_error", map[string]any{
		"status": "error", "message": message, "data": data, "error_type": "runtime",
	}, id, extend, key)
}

// Warning reports a recoverable problem mid-stream.
func Warning(message string, data any, id string, extend map[string]any, key any) Event {
	return newEvent("warning", map[string]any{
		"status": "warning", "message": message, "data": data,
	}, id, extend, key)
}

// Heartbeat keeps a quiet stream alive.
func Heartbeat(id string) Event {
	return newEvent("heartbeat", map[string]any{
		"status": "heartbeat", "message": "keep alive",
	}, id, nil, nil)
}

// Retry asks the browser to reconnect after the given delay.
func Retry(retryMs int, id string) Event {
	event := newEvent("retry", map[string]any{"status": "retry", "retry_ms": retryMs}, id, nil, nil)
	event.Name = "retry"

	return event
}

// Writer streams events over an http.ResponseWriter, flushing after each.
type Writer struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

// NewWriter sets the SSE response headers; the route must run with
// .Timeout(0) so the framework does not cancel a long-lived stream.
func NewWriter(w http.ResponseWriter) *Writer {
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	header.Set("Access-Control-Allow-Origin", "*")
	header.Set("Access-Control-Allow-Headers", "X-Requested-With, Content-Type")
	header.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")

	return &Writer{w: w, flusher: w.(http.Flusher)}
}

// Send writes one event frame.
func (sw *Writer) Send(event Event) error {
	frame, err := event.Frame()
	if err != nil {
		return err
	}

	if _, err := sw.w.Write(frame); err != nil {
		return err
	}

	sw.flusher.Flush()

	return nil
}

// Retry writes the reconnect hint as a bare "retry:" line plus payload.
func (sw *Writer) Retry(retryMs int) error {
	event := Retry(retryMs, "")
	raw, err := json.Marshal(event.Payload)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(sw.w, "id: %s\nevent: retry\nretry: %d\ndata: %s\n\n", event.UUID, retryMs, raw)
	if err != nil {
		return err
	}

	sw.flusher.Flush()

	return nil
}

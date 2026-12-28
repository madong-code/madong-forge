package sse_test

import (
	"encoding/json"
	"madong/core/foundation/sse"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestFrameMatchesTheWireFormat(t *testing.T) {
	event := sse.Progress("installing", 42, map[string]string{"step": "unzip"}, "fixed-uuid", nil, nil)

	frame, err := event.Frame()
	if err != nil {
		t.Fatalf("rendering the frame: %v", err)
	}

	text := string(frame)
	start := strings.Index(text, "data: ")
	if !strings.HasPrefix(text, "id: fixed-uuid\nevent: progress\ndata: ") || start < 0 {
		t.Fatalf("frame = %q", text)
	}

	if !strings.HasSuffix(text, "\n\n") {
		t.Fatal("the frame must end with a blank line")
	}

	// The data JSON nests the progress payload under "data" exactly like
	// the PHP Sse tool.
	var payload sse.Payload
	if err := json.Unmarshal([]byte(text[start+len("data: "):]), &payload); err != nil {
		t.Fatalf("decoding the data JSON: %v", err)
	}

	if payload.Event != "progress" || payload.UUID != "fixed-uuid" {
		t.Fatalf("payload envelope = %v", payload)
	}

	step, ok := payload.Data.(map[string]any)
	if !ok || step["status"] != "progress" || step["message"] != "installing" {
		t.Fatalf("payload data = %v", payload.Data)
	}

	if step["progress"] != float64(42) {
		t.Fatalf("progress = %v, want 42", step["progress"])
	}

	if matched, _ := regexp.MatchString(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`, payload.Date); !matched {
		t.Fatalf("date = %q, want Y-m-d H:i:s", payload.Date)
	}
}

func TestFactoriesCarryTheRightStatuses(t *testing.T) {
	cases := []struct {
		name      string
		event     sse.Event
		eventName string
		status    string
		errorType string // "" = absent
	}{
		{"completed", sse.Completed("done", nil, "", nil, nil), "completed", "completed", ""},
		{"error", sse.Error("boom", nil, "", nil, nil), "error", "error", "connection"},
		{"runtime", sse.RuntimeError("boom", nil, "", nil, nil), "runtime_error", "error", "runtime"},
		{"warning", sse.Warning("careful", nil, "", nil, nil), "warning", "warning", ""},
		{"heartbeat", sse.Heartbeat(""), "heartbeat", "heartbeat", ""},
		{"retry", sse.Retry(3000, ""), "retry", "retry", ""},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			frame, err := testCase.event.Frame()
			if err != nil {
				t.Fatalf("rendering: %v", err)
			}

			start := strings.Index(string(frame), "data: ")
			if start < 0 {
				t.Fatalf("frame lacks a data line: %q", frame)
			}

			var payload struct {
				Event string `json:"event"`
				Data  struct {
					Status    string `json:"status"`
					ErrorType string `json:"error_type"`
					RetryMs   int    `json:"retry_ms"`
				} `json:"data"`
			}

			if err := json.Unmarshal([]byte(string(frame)[start+len("data: "):]), &payload); err != nil {
				t.Fatalf("decoding: %v", err)
			}

			if payload.Event != testCase.eventName {
				t.Fatalf("event = %q, want %q", payload.Event, testCase.eventName)
			}

			if payload.Data.Status != testCase.status {
				t.Fatalf("status = %q, want %q", payload.Data.Status, testCase.status)
			}

			if payload.Data.ErrorType != testCase.errorType {
				t.Fatalf("error_type = %q, want %q", payload.Data.ErrorType, testCase.errorType)
			}

			if testCase.name == "retry" && payload.Data.RetryMs != 3000 {
				t.Fatalf("retry_ms = %d, want 3000", payload.Data.RetryMs)
			}
		})
	}
}

func TestWriterStreamsFrames(t *testing.T) {
	recorder := httptest.NewRecorder()
	writer := sse.NewWriter(recorder)

	if err := writer.Send(sse.Completed("done", map[string]string{"k": "v"}, "uuid-1", nil, nil)); err != nil {
		t.Fatalf("sending: %v", err)
	}

	if err := writer.Retry(1500); err != nil {
		t.Fatalf("writing the retry hint: %v", err)
	}

	header := recorder.Header()
	if header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content type = %q", header.Get("Content-Type"))
	}

	if header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("cache control = %q", header.Get("Cache-Control"))
	}

	body := recorder.Body.String()
	if !strings.Contains(body, "event: completed\n") {
		t.Fatalf("body lacks the completed frame: %q", body)
	}

	if !strings.Contains(body, "event: retry\nretry: 1500\n") {
		t.Fatalf("body lacks the retry line: %q", body)
	}
}

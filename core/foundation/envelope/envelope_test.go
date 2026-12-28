package envelope_test

import (
	"encoding/json"
	"madong/core/foundation/envelope"
	"testing"
)

func decodeBody(t *testing.T, body []byte) map[string]any {
	t.Helper()

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decoding the envelope body: %v", err)
	}

	return payload
}

func TestSuccessWrapsTheEnvelope(t *testing.T) {
	res := envelope.Success(map[string]any{"name": "admin"})
	if res.Status != 200 {
		t.Fatalf("success status = %d, want 200", res.Status)
	}

	payload := decodeBody(t, res.Body)
	if payload["code"] != float64(0) {
		t.Fatalf("success code = %v, want 0", payload["code"])
	}

	if payload["msg"] != envelope.MsgSuccess {
		t.Fatalf("success msg = %v", payload["msg"])
	}

	data, ok := payload["data"].(map[string]any)
	if !ok || data["name"] != "admin" {
		t.Fatalf("success data = %v", payload["data"])
	}
}

func TestFailKeepsMinusOneOverHTTP200(t *testing.T) {
	res := envelope.Fail(nil)
	payload := decodeBody(t, res.Body)

	if res.Status != 200 {
		t.Fatalf("fail status = %d, want 200", res.Status)
	}

	if payload["code"] != float64(-1) {
		t.Fatalf("fail code = %v, want -1", payload["code"])
	}

	// code=0 from a caller must never pass through as success.
	res = envelope.FailCode(0, "oops")
	payload = decodeBody(t, res.Body)
	if payload["code"] != float64(-1) {
		t.Fatalf("fail code 0 corrected to %v, want -1", payload["code"])
	}
}

func TestFailCodeSetsUnauthorizedStatus(t *testing.T) {
	res := envelope.FailCode(envelope.CodeUnauthorized, "请先登录")
	if res.Status != 401 {
		t.Fatalf("unauthorized status = %d, want 401", res.Status)
	}

	payload := decodeBody(t, res.Body)
	if payload["code"] != float64(401) {
		t.Fatalf("unauthorized code = %v, want 401", payload["code"])
	}
}

func TestListWrapsItemsAndTotal(t *testing.T) {
	res := envelope.List([]map[string]any{{"id": 1}}, 42, 2, 10)
	payload := decodeBody(t, res.Body)

	data, ok := payload["data"].(map[string]any)
	if !ok {
		t.Fatalf("list data = %v", payload["data"])
	}

	if data["total"] != float64(42) || data["page"] != float64(2) || data["limit"] != float64(10) {
		t.Fatalf("list pagination = %v", data)
	}

	items, ok := data["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("list items = %v", data["items"])
	}
}

func TestLongSnowflakeNumbersSerializeAsStrings(t *testing.T) {
	const id = 482100327730000001 // 18 digits, over JavaScript's safe range

	res := envelope.Success(map[string]any{"id": id, "small": 12345})
	payload := decodeBody(t, res.Body)

	data := payload["data"].(map[string]any)
	if text, ok := data["id"].(string); !ok || text != "482100327730000001" {
		t.Fatalf("long id = %#v, want string", data["id"])
	}

	if _, isNumber := data["small"].(float64); !isNumber {
		t.Fatalf("short number must stay numeric, got %#v", data["small"])
	}
}

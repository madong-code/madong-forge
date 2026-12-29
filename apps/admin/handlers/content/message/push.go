package message

import (
	"go.laravel.com/web"
	"madong/apps/admin/services/communication"
	"net/http"
	"strings"
)

// PushAuth answers POST /plugin/webman/push/auth (the webman/push private
// channel auth endpoint referenced by template/admin/src/utils/push/client.ts).
// push-vue.js posts urlencoded channel_name/socket_id without an Authorization
// header and parses the raw JSON body with JSON.parse(responseText), so the
// payload is the bare {"auth": "..."} object rather than the api envelope.
func PushAuth(r *web.Request) *web.Response {
	channel, socketID := pushAuthInput(r)
	if channel == "" || socketID == "" {
		response := web.JSON(map[string]string{"error": "channel_name and socket_id are required"})
		response.Status = http.StatusBadRequest
		return response
	}
	return web.JSON(map[string]string{"auth": communication.SocketAuth(channel, socketID)})
}

func pushAuthInput(r *web.Request) (string, string) {
	channel := strings.TrimSpace(r.PostFormValue("channel_name"))
	socketID := strings.TrimSpace(r.PostFormValue("socket_id"))
	if channel != "" && socketID != "" {
		return channel, socketID
	}

	// JSON body fallback for clients posting application/json.
	var payload map[string]any
	if err := r.BindInto(&payload); err == nil {
		if channel == "" {
			channel = strings.TrimSpace(communication.Stringify(payload["channel_name"]))
		}
		if socketID == "" {
			socketID = strings.TrimSpace(communication.Stringify(payload["socket_id"]))
		}
	}
	return channel, socketID
}

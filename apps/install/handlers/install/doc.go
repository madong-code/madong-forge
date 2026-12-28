// Package install serves the installation wizard (PHP
// app/install/controller/Index + core/business/install/InstallService).
//
// Endpoint -> required permission codes:
//
//	GET    /install/agreement        (none — anonymous, no #[Permission])
//	GET    /install/check            (none — anonymous, no #[Permission])
//	GET    /install/environment      (none — anonymous, no #[Permission])
//	POST   /install/test-database    (none — anonymous, no #[Permission])
//	POST   /install/validate-config  (none — anonymous, no #[Permission])
//	GET    /install                  (none — anonymous, SSE installer)
//	POST   /install                  (none — anonymous, SSE installer)
//
// The Go routes mount these under /adminapi/install/*; all are anonymous
// (no #[AllowAnonymous] attribute in PHP because the install controller sits
// outside the admin middleware group entirely).
package install

import (
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"net/http"
)

// failWithData renders Json::fail($msg, $data) over HTTP 200.
func failWithData(msg string, data any) *web.Response {
	body := map[string]any{"code": envelope.CodeFail, "msg": msg}
	if data != nil {
		body["data"] = data
	}
	return web.JSON(body)
}

// readBody decodes the request body (query params are merged for GET).
func readBody(r *web.Request) map[string]any {
	body := map[string]any{}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if err := r.BindInto(&body); err == nil && body != nil {
			return body
		}
		body = map[string]any{}
	}

	for key, values := range r.URL.Query() {
		if len(values) > 0 {
			body[key] = values[len(values)-1]
		}
	}

	return body
}

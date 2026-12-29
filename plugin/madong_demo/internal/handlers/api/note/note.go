// Package note is the site-facing presentation layer of the demo plugin.
// It shares the same service layer as the admin handlers.
package note

import (
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/madong_demo/internal/services/note"
)

// PublicIndex answers GET /adminapi/web/demo/notes/public.
func PublicIndex(r *web.Request) *web.Response {
	rows, err := note.PublicList(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", rows)
}

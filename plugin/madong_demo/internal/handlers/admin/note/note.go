// Package note is the presentation layer of the demo plugin: parse requests
// and return envelopes; queries stay in services/note.
package note

import (
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/madong_demo/internal/services/note"
)

// Index answers GET /adminapi/demo/notes.
func Index(r *web.Request) *web.Response {
	rows, err := note.List(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", rows)
}

// Store answers POST /adminapi/demo/notes.
func Store(r *web.Request) *web.Response {
	var input note.CreateInput
	if err := r.BindInto(&input); err != nil {
		return envelope.Fail(err)
	}

	row, err := note.Create(r.Context(), input)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("创建成功", row)
}

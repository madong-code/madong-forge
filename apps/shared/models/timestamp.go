// Package models row structs share this timestamp column type: every table
// stores unix seconds in bigint, but the PHP Eloquent datetime casts emit
// ISO-8601 strings ("2026-03-13T03:33:32.000000Z", JSON null for zero), so
// Timestamp marshals itself that way and db scans it like any int64.
package models

import "time"

// Timestamp is a unix-second column value that serializes as the Eloquent
// datetime-cast shape. Zero marshals to null (an unset row column reads as
// NULL, which the pointer form already covers).
type Timestamp int64

// MarshalJSON renders the ISO-8601 UTC string with microseconds.
func (t Timestamp) MarshalJSON() ([]byte, error) {
	if t <= 0 {
		return []byte("null"), nil
	}

	stamp := time.Unix(int64(t), 0).UTC().Format("2006-01-02T15:04:05.000000Z")

	return []byte(`"` + stamp + `"`), nil
}

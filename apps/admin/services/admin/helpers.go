package admin

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"madong/apps/shared/models"
	"time"
)

// phpISO renders a Unix timestamp the way Eloquent serializes datetime
// casts: UTC with microseconds, e.g. 2025-10-30T12:24:09.000000Z. nil stays
// JSON null. The models.Timestamp type marshals itself this way; this
// helper remains for the hand-written maps in the auth admin.
func phpISO(ts *models.Timestamp) any {
	if ts == nil || *ts <= 0 {
		return nil
	}

	return time.Unix(int64(*ts), 0).UTC().Format("2006-01-02T15:04:05.000000Z")
}

// PhpDate renders a Unix timestamp like PHP date('Y-m-d H:i:s') in the
// server timezone — the shape of the BaseModel created_date/updated_date
// accessors every model appends.
func PhpDate(ts *models.Timestamp) string {
	if ts == nil || *ts <= 0 {
		return ""
	}

	return time.Unix(int64(*ts), 0).Format("2006-01-02 15:04:05")
}

// md5Hex is the md5(...) hex digest used for login-log keys.
func md5Hex(text string) (string, error) {
	digest := md5.Sum([]byte(text))

	return hex.EncodeToString(digest[:]), nil
}

// jsonMarshal encodes v compactly without escaping HTML, mirroring
// json_encode(..., JSON_UNESCAPED_UNICODE) for the backend_setting blob.
func jsonMarshal(v any) (string, error) {
	raw, err := json.Marshal(v)

	return string(raw), err
}

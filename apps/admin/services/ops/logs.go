package ops

import (
	"context"
	"encoding/json"
	"errors"
)

// LoginLogShow returns one login log with its account relation flattened onto
// the top level the way LoginLogController::show does.
func LoginLogShow(ctx context.Context, id int64) (map[string]any, error) {
	row, err := FindLoginLog(ctx, id)
	if err != nil {
		return nil, errors.New("数据未找到")
	}

	rows, err := DecorateLoginLogs(ctx, []*LoginLogRow{row})
	if err != nil {
		return nil, err
	}

	payload, err := json.Marshal(rows[0])
	if err != nil {
		return nil, err
	}

	var out map[string]any
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, err
	}

	if account, ok := out["account"].(map[string]any); ok {
		for key, value := range account {
			out[key] = value
		}
		delete(out, "account")
	}

	return out, nil
}

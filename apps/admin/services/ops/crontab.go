package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"madong/core/crud"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
	"time"
)

// CrontabShow returns one task with cycle_rule flattened onto the top level
// and the cycle_rule key removed like CrontabController::show.
func CrontabShow(ctx context.Context, id int64) (map[string]any, error) {
	row, err := FindCrontab(ctx, id)
	if err != nil {
		if errors.Is(err, ErrRecordNotFound) {
			return nil, errors.New("数据未找到")
		}
		return nil, err
	}

	rows, err := DecorateCrontabs(ctx, []*CrontabRow{row})
	if err != nil {
		return nil, err
	}

	encoded, err := json.Marshal(rows[0])
	if err != nil {
		return nil, err
	}

	var out map[string]any
	if err := json.Unmarshal(encoded, &out); err != nil {
		return nil, err
	}
	delete(out, "cycle_rule")

	return out, nil
}

// CrontabStore validates cycle fields, generates the cron rule, and inserts
// one task row.
func CrontabStore(ctx context.Context, data db.Values, uid int64, hasUID bool) (int64, error) {
	cycle := extractCycle(data)
	taskCycle := asInt(data["task_cycle"])
	if taskCycle == 0 {
		taskCycle = 1
		data["task_cycle"] = taskCycle
	}

	rule, err := generateRule(taskCycle, cycle)
	if err != nil {
		return 0, err
	}

	source := "custom"
	if pluginCode := crud.ToString(data["plugin_code"]); pluginCode != "" {
		source = "plugin:" + pluginCode
	}

	now := time.Now().Unix()
	id := snowflake.Next()
	data["id"] = id
	data["source"] = source
	data["cycle_rule"] = mustJSON(cycle)
	data["rule"] = rule
	data["first_started"] = 0
	if crud.IsBlank(data["enabled"]) {
		data["enabled"] = 1
	}
	if crud.IsBlank(data["singleton"]) {
		data["singleton"] = 1
	}
	data["created_at"] = now
	data["updated_at"] = now
	StampCreatedBy(uid, hasUID, data)
	StampUpdatedBy(uid, hasUID, data)
	delete(data, "plugin_code")

	if err := Insert(ctx, TableCrontab, data); err != nil {
		return 0, err
	}

	return id, nil
}

// CrontabUpdate regenerates the cron rule and applies values to one task.
func CrontabUpdate(ctx context.Context, id int64, data db.Values, uid int64, hasUID bool) error {
	cycle := extractCycle(data)
	if len(cycle) == 0 {
		if existing, err := FindCrontab(ctx, id); err == nil && existing.CycleRule != nil {
			_ = json.Unmarshal(*existing.CycleRule, &cycle)
		}
	}

	taskCycle := asInt(data["task_cycle"])
	if taskCycle == 0 {
		taskCycle = 1
	}
	rule, err := generateRule(taskCycle, cycle)
	if err != nil {
		return err
	}

	data["cycle_rule"] = mustJSON(cycle)
	data["rule"] = rule
	if pluginCode := crud.ToString(data["plugin_code"]); pluginCode != "" {
		data["source"] = "plugin:" + pluginCode
	}
	data["updated_at"] = time.Now().Unix()
	StampUpdatedBy(uid, hasUID, data)
	delete(data, "plugin_code")
	delete(data, "id")

	return UpdateByID(ctx, TableCrontab, id, data)
}

// CrontabDelete disables each task, deletes its logs, and removes the task.
func CrontabDelete(ctx context.Context, ids []int64) ([]string, error) {
	deleted := make([]string, 0, len(ids))
	for _, id := range ids {
		exists, err := Exists(ctx, TableCrontab, id)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}

		if err := UpdateByID(ctx, TableCrontab, id, db.Values{
			"enabled":    0,
			"updated_at": time.Now().Unix(),
		}); err != nil {
			return nil, err
		}
		if err := DeleteCrontabLogsByCrontabID(ctx, id); err != nil {
			return nil, err
		}
		if err := DeleteByID(ctx, TableCrontab, id); err != nil {
			return nil, err
		}

		deleted = append(deleted, strconv.FormatInt(id, 10))
	}

	return deleted, nil
}

// CrontabSetEnabled pauses or resumes one task.
func CrontabSetEnabled(ctx context.Context, id, enabled int64) error {
	exists, err := Exists(ctx, TableCrontab, id)
	if err != nil {
		return err
	}
	if !exists {
		return ErrRecordNotFound
	}

	return UpdateByID(ctx, TableCrontab, id, db.Values{
		"enabled":    enabled,
		"updated_at": time.Now().Unix(),
	})
}

// CrontabExecute records one empty run in sys_crontab_log and bumps the
// task's execution counters. The execution itself remains a no-op in phase 1,
// matching the current behavior (phase 5 will implement real execution).
func CrontabExecute(ctx context.Context, id int64) (map[string]any, error) {
	if id == 0 {
		return nil, errors.New("执行失败任务不存在---任务id: 0")
	}

	task, err := FindCrontab(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("执行任务失败, 任务不存在---任务id: %d", id)
	}

	now := time.Now().Unix()
	times := int64(1)
	if task.RunningTimes != nil {
		times = *task.RunningTimes + 1
	}
	values := db.Values{
		"running_times":     times,
		"last_running_time": now,
		"updated_at":        now,
	}
	if task.Singleton == 0 {
		values["enabled"] = 0
	}
	if err := UpdateByID(ctx, TableCrontab, id, values); err != nil {
		return nil, err
	}

	started := time.Now()
	target := stringValue(task.Target)
	result, execErr := ExecuteTarget(ctx, target)
	running := fmt.Sprintf("%.2f", time.Since(started).Seconds())

	logText := fmt.Sprintf("任务 %s 执行完成 (return_code=%d, running_time=%s)",
		stringValue(task.Title), result.ReturnCode, running)
	if stdout := strings.TrimSpace(result.Stdout); stdout != "" {
		logText += "\n" + stdout
	}
	if stderr := strings.TrimSpace(result.Stderr); stderr != "" {
		logText += "\n" + stderr
	}
	if len(logText) > 3000 {
		logText = logText[:3000] + "..."
	}

	logID := snowflake.Next()
	logRow := db.Values{
		"id":           logID,
		"source":       task.Source,
		"crontab_id":   id,
		"target":       task.Target,
		"log":          logText,
		"return_code":  result.ReturnCode,
		"running_time": running,
		"created_at":   now,
		"updated_at":   now,
	}
	if err := Insert(ctx, TableCrontabLog, logRow); err != nil {
		return nil, err
	}

	if execErr != nil {
		return map[string]any{
			"code":       result.ReturnCode,
			"log":        logText,
			"crontab_id": strconv.FormatInt(id, 10),
		}, nil
	}

	return map[string]any{
		"code":       0,
		"log":        logText,
		"crontab_id": strconv.FormatInt(id, 10),
	}, nil
}

// --- cycle rule helpers ---------------------------------------------------

func extractCycle(data db.Values) map[string]any {
	cycle := make(map[string]any, len(CycleFields))
	for _, field := range CycleFields {
		value := data[field]
		if value == nil {
			value = ""
		}
		cycle[field] = value
		delete(data, field)
	}

	return cycle
}

func generateRule(taskCycle int64, cycle map[string]any) (string, error) {
	get := func(field string, max int64) (string, error) {
		value, ok := cycle[field]
		if !ok || crud.IsBlank(value) {
			return "0", nil
		}
		number := asInt(value)
		if number < 0 || number > max {
			return "", fmt.Errorf("任务周期参数 %s 超出范围", field)
		}

		return strconv.FormatInt(number, 10), nil
	}

	minute, err := get("minute", 59)
	if err != nil {
		return "", err
	}
	hour, err := get("hour", 23)
	if err != nil {
		return "", err
	}
	day, err := get("day", 31)
	if err != nil {
		return "", err
	}
	week, err := get("week", 6)
	if err != nil {
		return "", err
	}
	month, err := get("month", 12)
	if err != nil {
		return "", err
	}
	second, err := get("second", 59)
	if err != nil {
		return "", err
	}

	switch taskCycle {
	case 1: // DAILY
		return fmt.Sprintf("0 %s %s * * *", minute, hour), nil
	case 2: // HOURLY
		return fmt.Sprintf("0 %s * * * *", minute), nil
	case 3: // WEEKLY
		return fmt.Sprintf("0 %s %s * * %s", minute, hour, week), nil
	case 4: // MONTHLY
		return fmt.Sprintf("0 %s %s %s * *", minute, hour, day), nil
	case 5: // YEARLY
		return fmt.Sprintf("0 %s %s %s %s *", minute, hour, day, month), nil
	case 6: // N_HOURS
		return fmt.Sprintf("0 %s */%s * * *", minute, hour), nil
	case 7: // N_MINUTES
		return fmt.Sprintf("0 */%s * * * *", minute), nil
	case 8: // N_SECONDS
		seconds := asInt(cycle["second"])
		if seconds > 0 && 60%seconds != 0 {
			return "", fmt.Errorf("秒级任务必须是60的因数")
		}
		return fmt.Sprintf("*/%s * * * * *", second), nil
	default:
		return "", fmt.Errorf("任务周期不正确")
	}
}

func asInt(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	case float64:
		return int64(typed)
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		if err == nil {
			return parsed
		}
	}

	return 0
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func mustJSON(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}

	return string(raw)
}

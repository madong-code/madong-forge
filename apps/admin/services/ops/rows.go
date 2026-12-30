package ops

import (
	"encoding/json"
	"fmt"
	"madong/apps/admin/services/admin"
	"madong/apps/shared/models"
	"madong/core/crud"
	"strconv"
	"strings"
	"time"
)

// Column whitelists mirror the PHP model $fillable arrays.
var (
	CrontabColumns = []string{
		"id", "source", "biz_id", "title", "type", "task_cycle", "cycle_rule",
		"rule", "target", "parameter", "running_times", "last_running_time",
		"first_started", "enabled", "created_at", "created_by", "deleted_at",
		"updated_at", "updated_by", "singleton", "remark",
	}
	CrontabLogColumns = []string{
		"id", "source", "crontab_id", "target", "log", "return_code",
		"running_time", "created_at", "updated_at",
	}
	LoginLogColumns = []string{
		"id", "user_id", "app", "ip", "ip_location", "os", "browser", "status",
		"message", "login_time", "key", "created_at", "expires_at", "updated_at",
		"deleted_at", "remark",
	}
	OperateLogColumns = []string{
		"id", "name", "app", "ip", "ip_location", "browser", "os", "url",
		"class_name", "action", "method", "param", "result", "created_at",
		"updated_at", "user_name",
	}
	RateLimiterColumns = []string{
		"id", "name", "enabled", "priority", "match_type", "ip", "methods",
		"path", "limit_type", "limit_value", "period", "ttl", "message",
		"created_by", "updated_by", "created_at", "updated_at",
	}
	RateRestrictionsColumns = []string{
		"id", "ip", "name", "enabled", "priority", "methods", "path", "message",
		"start_time", "end_time", "created_at", "updated_at", "created_by",
		"updated_by", "remark",
	}
	DateInputKeys = []string{"start_date", "end_date"}
	CycleFields   = []string{"month", "week", "day", "hour", "minute", "second"}
)

// CrontabRow is one row of sys_crontab with its PHP appends.
type CrontabRow struct {
	ID              int64             `db:"id" json:"id"`
	Source          *string           `db:"source" json:"source"`
	BizID           *string           `db:"biz_id" json:"biz_id"`
	Title           *string           `db:"title" json:"title"`
	Type            *int64            `db:"type" json:"type"`
	TaskCycle       *int64            `db:"task_cycle" json:"task_cycle"`
	CycleRule       *json.RawMessage  `db:"cycle_rule" json:"cycle_rule"`
	Rule            *string           `db:"rule" json:"rule"`
	Target          *string           `db:"target" json:"target"`
	Parameter       *json.RawMessage  `db:"parameter" json:"parameter"`
	RunningTimes    *int64            `db:"running_times" json:"running_times"`
	LastRunningTime *int64            `db:"last_running_time" json:"-"`
	LastRunningDate string            `db:"-" json:"last_running_time"`
	FirstStarted    int64             `db:"first_started" json:"first_started"`
	Enabled         int64             `db:"enabled" json:"enabled"`
	CreatedAt       *models.Timestamp `db:"created_at" json:"created_at"`
	CreatedBy       *int64            `db:"created_by" json:"created_by"`
	DeletedAt       *models.Timestamp `db:"deleted_at" json:"deleted_at"`
	UpdatedAt       *models.Timestamp `db:"updated_at" json:"updated_at"`
	UpdatedBy       *int64            `db:"updated_by" json:"updated_by"`
	Singleton       int64             `db:"singleton" json:"singleton"`
	Remark          *string           `db:"remark" json:"remark"`
	CreatedDate     string            `db:"-" json:"created_date"`
	UpdatedDate     string            `db:"-" json:"updated_date"`
	RuleName        string            `db:"-" json:"rule_name"`
	Logs            map[string]any    `db:"-" json:"logs,omitempty"`
	Minute          any               `db:"-" json:"minute,omitempty"`
	Hour            any               `db:"-" json:"hour,omitempty"`
	Day             any               `db:"-" json:"day,omitempty"`
	Week            any               `db:"-" json:"week,omitempty"`
	Month           any               `db:"-" json:"month,omitempty"`
	Second          any               `db:"-" json:"second,omitempty"`
}

// FillDates fills the PHP date appends.
func (row *CrontabRow) FillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
	row.LastRunningDate = FormatDateText(row.LastRunningTime)
}

// MarshalJSON forces the PHP string casts.
func (row *CrontabRow) MarshalJSON() ([]byte, error) {
	type alias CrontabRow

	return crud.StringifyJSON(alias(*row), "id", "created_by", "updated_by")
}

// ApplyCycleRule flattens cycle_rule onto the generated fields.
func (row *CrontabRow) ApplyCycleRule() {
	var cycle map[string]any
	if row.CycleRule != nil && len(*row.CycleRule) > 0 && json.Unmarshal(*row.CycleRule, &cycle) == nil {
		row.Minute = NormalizeCycleValue(cycle["minute"])
		row.Hour = NormalizeCycleValue(cycle["hour"])
		row.Day = NormalizeCycleValue(cycle["day"])
		row.Week = NormalizeCycleValue(cycle["week"])
		row.Month = NormalizeCycleValue(cycle["month"])
		row.Second = NormalizeCycleValue(cycle["second"])
		if row.TaskCycle != nil {
			row.RuleName = DescribeRule(*row.TaskCycle, cycle)
		}
	}
}

// DescribeRule renders the PHP Crontab::getRuleNameAttribute text, e.g. "30秒".
func DescribeRule(taskCycle int64, cycle map[string]any) string {
	num := func(key string, fallback int64) int64 {
		if cycle == nil {
			return fallback
		}
		value := NormalizeCycleValue(cycle[key])
		if n, ok := value.(int64); ok {
			return n
		}
		return fallback
	}
	minute := num("minute", 0)
	hour := num("hour", 0)
	day := num("day", 1)
	month := num("month", 1)
	week := num("week", 0)
	second := num("second", 0)

	baseTime := fmt.Sprintf("%d分", minute)
	if hour > 0 {
		baseTime = fmt.Sprintf("%d点%d分", hour, minute)
	}
	weekMap := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	weekName := "未知星期"
	if week >= 0 && int(week) < len(weekMap) {
		weekName = weekMap[week]
	}

	switch taskCycle {
	case 1:
		return "每天" + baseTime
	case 2:
		return fmt.Sprintf("每小时第%d分", minute)
	case 3:
		return fmt.Sprintf("每%s%s", weekName, baseTime)
	case 4:
		return fmt.Sprintf("每月%d号%s", day, baseTime)
	case 5:
		return fmt.Sprintf("每年%d月%d号%s", month, day, baseTime)
	case 6:
		return fmt.Sprintf("%d小时第%d分", hour, minute)
	case 7:
		return fmt.Sprintf("%d分", minute)
	case 8:
		return fmt.Sprintf("%d秒", second)
	default:
		return "未知任务规则"
	}
}

// FormatDateText mirrors the PHP getDateText helper used by Crontab's
// last_running_time accessor: a human-readable relative or short date string.
func FormatDateText(stamp *int64) string {
	if stamp == nil || *stamp == 0 {
		return "--"
	}
	now := time.Now()
	ts := time.Unix(*stamp, 0)
	elapsed := int64(now.Sub(ts).Seconds())
	if elapsed <= 0 {
		return "刚刚"
	}
	switch {
	case elapsed < 60:
		return fmt.Sprintf("%d秒前", elapsed)
	case elapsed < 3600:
		return fmt.Sprintf("%d分钟前", elapsed/60)
	case elapsed < 86400:
		return fmt.Sprintf("%d小时前", elapsed/3600)
	case elapsed < 86400*2:
		return "昨天 " + ts.Format("15:04")
	case elapsed < 86400*3:
		return "前天 " + ts.Format("15:04")
	case elapsed < 86400*30:
		return ts.Format("01月02日 15:04")
	case elapsed < 86400*365 && ts.Year() == now.Year():
		return ts.Format("01月02日")
	default:
		return ts.Format("2006年01月02日")
	}
}

// CrontabLogRow is one row of sys_crontab_log.
type CrontabLogRow struct {
	ID          int64             `db:"id" json:"id"`
	Source      *string           `db:"source" json:"source"`
	CrontabID   *int64            `db:"crontab_id" json:"crontab_id"`
	Target      *string           `db:"target" json:"target"`
	Log         *string           `db:"log" json:"log"`
	ReturnCode  *int64            `db:"return_code" json:"return_code"`
	RunningTime *string           `db:"running_time" json:"running_time"`
	CreatedAt   *models.Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt   *models.Timestamp `db:"updated_at" json:"updated_at"`
	CreatedDate string            `db:"-" json:"created_date"`
	UpdatedDate string            `db:"-" json:"updated_date"`
}

// FillDates fills the PHP date appends.
func (row *CrontabLogRow) FillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON forces the PHP string casts.
func (row *CrontabLogRow) MarshalJSON() ([]byte, error) {
	type alias CrontabLogRow

	return crud.StringifyJSON(alias(*row), "id", "crontab_id")
}

// LoginLogRow is one row of sys_login_log with its PHP appends and account.
type LoginLogRow struct {
	models.LoginLog
	CreatedDate string         `db:"-" json:"created_date"`
	UpdatedDate string         `db:"-" json:"updated_date"`
	Account     map[string]any `db:"-" json:"account,omitempty"`
}

// FillDates fills the PHP date appends.
func (row *LoginLogRow) FillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON forces the PHP string casts.
func (row *LoginLogRow) MarshalJSON() ([]byte, error) {
	type alias LoginLogRow

	return crud.StringifyJSON(alias(*row), "id", "user_id")
}

// AccountRow is one row of sys_admin referenced by a login log.
type AccountRow struct {
	ID       int64   `db:"id" json:"id"`
	UserName *string `db:"user_name" json:"user_name"`
	RealName *string `db:"real_name" json:"real_name"`
}

// JSONValue mirrors the PHP 'array' cast on longtext columns: valid JSON is
// emitted inline, plain text degrades to a JSON string.
type JSONValue string

// MarshalJSON implements the PHP longtext cast.
func (v JSONValue) MarshalJSON() ([]byte, error) {
	if json.Valid([]byte(v)) {
		return []byte(v), nil
	}

	return json.Marshal(string(v))
}

// OperateLogRow is one row of sys_operate_log.
type OperateLogRow struct {
	ID          int64             `db:"id" json:"id"`
	Name        *string           `db:"name" json:"name"`
	App         *string           `db:"app" json:"app"`
	IP          *string           `db:"ip" json:"ip"`
	IPLocation  *string           `db:"ip_location" json:"ip_location"`
	Browser     *string           `db:"browser" json:"browser"`
	OS          *string           `db:"os" json:"os"`
	URL         *string           `db:"url" json:"url"`
	ClassName   *string           `db:"class_name" json:"class_name"`
	Action      *string           `db:"action" json:"action"`
	Method      *string           `db:"method" json:"method"`
	Param       JSONValue         `db:"param" json:"param"`
	Result      JSONValue         `db:"result" json:"result"`
	CreatedAt   *models.Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt   *models.Timestamp `db:"updated_at" json:"updated_at"`
	UserName    *string           `db:"user_name" json:"user_name"`
	CreatedDate string            `db:"-" json:"created_date"`
	UpdatedDate string            `db:"-" json:"updated_date"`
}

// FillDates fills the PHP date appends.
func (row *OperateLogRow) FillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON forces the PHP string casts.
func (row *OperateLogRow) MarshalJSON() ([]byte, error) {
	type alias OperateLogRow

	return crud.StringifyJSON(alias(*row), "id")
}

// RateLimiterRow is one row of sys_rate_limiter.
type RateLimiterRow struct {
	ID          int64             `db:"id" json:"id"`
	Name        *string           `db:"name" json:"name"`
	Enabled     int64             `db:"enabled" json:"enabled"`
	Priority    *int64            `db:"priority" json:"priority"`
	MatchType   *string           `db:"match_type" json:"match_type"`
	IP          *string           `db:"ip" json:"ip"`
	Methods     *string           `db:"methods" json:"methods"`
	Path        *string           `db:"path" json:"path"`
	LimitType   *string           `db:"limit_type" json:"limit_type"`
	LimitValue  *int64            `db:"limit_value" json:"limit_value"`
	Period      *int64            `db:"period" json:"period"`
	TTL         *int64            `db:"ttl" json:"ttl"`
	Message     *string           `db:"message" json:"message"`
	CreatedBy   *int64            `db:"created_by" json:"created_by"`
	UpdatedBy   *int64            `db:"updated_by" json:"updated_by"`
	CreatedAt   *models.Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt   *models.Timestamp `db:"updated_at" json:"updated_at"`
	CreatedDate string            `db:"-" json:"created_date"`
	UpdatedDate string            `db:"-" json:"updated_date"`
}

// FillDates fills the PHP date appends.
func (row *RateLimiterRow) FillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON forces the PHP string casts.
func (row *RateLimiterRow) MarshalJSON() ([]byte, error) {
	type alias RateLimiterRow

	return crud.StringifyJSON(alias(*row), "id", "created_by", "updated_by")
}

// RateRestrictionsRow is one row of sys_rate_restrictions.
type RateRestrictionsRow struct {
	ID          int64             `db:"id" json:"id"`
	IP          *string           `db:"ip" json:"ip"`
	Name        *string           `db:"name" json:"name"`
	Enabled     int64             `db:"enabled" json:"enabled"`
	Priority    *int64            `db:"priority" json:"priority"`
	Methods     *string           `db:"methods" json:"methods"`
	Path        *string           `db:"path" json:"path"`
	Message     *string           `db:"message" json:"message"`
	StartTime   *int64            `db:"start_time" json:"start_time"`
	EndTime     *int64            `db:"end_time" json:"end_time"`
	CreatedAt   *models.Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt   *models.Timestamp `db:"updated_at" json:"updated_at"`
	CreatedBy   *int64            `db:"created_by" json:"created_by"`
	UpdatedBy   *int64            `db:"updated_by" json:"updated_by"`
	Remark      *string           `db:"remark" json:"remark"`
	CreatedDate string            `db:"-" json:"created_date"`
	UpdatedDate string            `db:"-" json:"updated_date"`
	StartDate   *string           `db:"-" json:"start_date"`
	EndDate     *string           `db:"-" json:"end_date"`
}

// FillDates fills the PHP date appends.
func (row *RateRestrictionsRow) FillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
	row.StartDate = CarbonDate(row.StartTime)
	row.EndDate = CarbonDate(row.EndTime)
}

// MarshalJSON forces the PHP string casts.
func (row *RateRestrictionsRow) MarshalJSON() ([]byte, error) {
	type alias RateRestrictionsRow

	return crud.StringifyJSON(alias(*row), "id", "created_by", "updated_by")
}

// CarbonDate renders a unix timestamp as a local datetime string.
func CarbonDate(stamp *int64) *string {
	if stamp == nil || *stamp == 0 {
		return nil
	}
	formatted := time.Unix(*stamp, 0).Local().Format("2006-01-02 15:04:05")

	return &formatted
}

// CycleLabel returns the Chinese label of a task_cycle value.
func CycleLabel(taskCycle int64) string {
	switch taskCycle {
	case 1:
		return "每天"
	case 2:
		return "每小时"
	case 3:
		return "每周"
	case 4:
		return "每月"
	case 5:
		return "每年"
	case 6:
		return "N小时"
	case 7:
		return "N分钟"
	case 8:
		return "N秒"
	default:
		return ""
	}
}

// NormalizeCycleValue converts a cycle value to an int64 when numeric.
func NormalizeCycleValue(value any) any {
	if value == nil {
		return ""
	}
	text := strings.TrimSpace(crud.ToString(value))
	if text == "" {
		return ""
	}
	if number, err := strconv.ParseInt(text, 10, 64); err == nil {
		return number
	}

	return text
}

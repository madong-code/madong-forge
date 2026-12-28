package commands

import (
	"context"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/schedule"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
	"time"
)

type cronTask struct {
	ID        int64   `db:"id"`
	Title     *string `db:"title"`
	Rule      *string `db:"rule"`
	Target    *string `db:"target"`
	Singleton *int64  `db:"singleton"`
	Enabled   *int64  `db:"enabled"`
}

// Schedule registers enabled sys_crontab rows on the framework scheduler.
// PHP stores six-field cron rules (seconds first); the laravel-go scheduler
// uses five-field expressions, so the seconds field is dropped for scheduling
// while the execution log stays compatible with sys_crontab_log.
func Schedule(ctx context.Context, s *schedule.Schedule) {
	rows, err := db.Table("sys_crontab").WhereEq("enabled", 1).
		Get[cronTask](ctx)
	if err != nil {
		return
	}

	for _, task := range rows {
		expression := fiveFieldCron(stringValue(task.Rule))
		if expression == "" {
			continue
		}

		id := task.ID
		single := task.Singleton != nil && *task.Singleton == 1
		title := stringValue(task.Title)
		if title == "" {
			title = strconv.FormatInt(id, 10)
		}

		job := s.Call("crontab:"+title, func(ctx context.Context) error {
			return runScheduledCrontab(ctx, id)
		}).Cron(expression)
		if single {
			job.WithoutOverlapping()
		}
	}
}

func runScheduledCrontab(ctx context.Context, id int64) error {
	task, err := db.Table("sys_crontab").WhereEq("id", id).First[cronTask](ctx)
	if err != nil {
		return err
	}

	now := time.Now().Unix()
	if _, err := db.Table("sys_crontab").WhereEq("id", id).
		Update(ctx, db.Values{"last_running_time": now, "updated_at": now}); err != nil {
		return err
	}

	started := time.Now()
	result, _ := ExecuteTarget(ctx, stringValue(task.Target))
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

	return db.Table("sys_crontab_log").Insert(ctx, db.Values{
		"id":           snowflake.Next(),
		"crontab_id":   id,
		"target":       task.Target,
		"log":          logText,
		"return_code":  result.ReturnCode,
		"running_time": running,
		"created_at":   now,
		"updated_at":   now,
	})
}

// fiveFieldCron converts PHP's 6-field (seconds-first) cron expression to the
// five-field form accepted by the scheduler.
func fiveFieldCron(rule string) string {
	fields := strings.Fields(strings.TrimSpace(rule))
	if len(fields) == 6 {
		fields = fields[1:]
	}
	if len(fields) != 5 {
		return ""
	}

	return strings.Join(fields, " ")
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

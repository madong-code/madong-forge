package ops

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
)

type schedulerTaskRow struct {
	ID           int64   `db:"id"`
	Rule         *string `db:"rule"`
	FirstStarted int64   `db:"first_started"`
	Enabled      int64   `db:"enabled"`
	Singleton    int64   `db:"singleton"`
}

// StartCrontabScheduler polls sys_crontab every second and executes enabled
// tasks whose six-field cron rule (seconds first, matching PHP's workerman
// crontab) fires at the current second. Reloading rows on each tick picks up
// newly created, edited, paused, and deleted tasks without restarting serve.
func StartCrontabScheduler(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	fired := make(map[string]time.Time)
	for {
		select {
		case <-ctx.Done():
			return
		case tick := <-ticker.C:
			now := tick.Local().Truncate(time.Second)
			pruneFiredKeys(fired, now)
			runDueCrontabs(ctx, now, fired)
		}
	}
}

func runDueCrontabs(ctx context.Context, now time.Time, fired map[string]time.Time) {
	tasks, err := db.Table("sys_crontab").WhereEq("enabled", 1).Get[schedulerTaskRow](ctx)
	if err != nil {
		slog.Warn("crontab scheduler query failed", "err", err)
		return
	}

	for _, task := range tasks {
		rule := stringValue(task.Rule)
		if !MatchesSixFieldCron(rule, now) {
			continue
		}
		key := fmt.Sprintf("%d:%s", task.ID, rule)
		if _, ok := fired[key]; ok {
			continue
		}
		fired[key] = now

		id := task.ID
		firstStarted := task.FirstStarted
		go func() {
			if firstStarted == 0 {
				_, _ = db.Table("sys_crontab").WhereEq("id", id).
					Update(ctx, db.Values{"first_started": 1, "updated_at": now.Unix()})
				return
			}
			if _, err := CrontabExecute(ctx, id); err != nil {
				slog.Warn("crontab execution failed", "id", id, "err", err)
			}
		}()
	}
}

func pruneFiredKeys(fired map[string]time.Time, now time.Time) {
	for key, at := range fired {
		if now.Sub(at) > 10*time.Minute {
			delete(fired, key)
		}
	}
}

// MatchesSixFieldCron evaluates a six-field cron expression (second, minute,
// hour, day of month, month, day of week) against now.
func MatchesSixFieldCron(rule string, now time.Time) bool {
	fields := strings.Fields(strings.TrimSpace(rule))
	if len(fields) != 6 {
		return false
	}
	if !matchCronField(fields[0], now.Second(), 0, 59) ||
		!matchCronField(fields[1], now.Minute(), 0, 59) ||
		!matchCronField(fields[2], now.Hour(), 0, 23) ||
		!matchCronField(fields[4], int(now.Month()), 1, 12) {
		return false
	}

	domAny, dowAny := fields[3] == "*", fields[5] == "*"
	domOK := domAny || matchCronField(fields[3], now.Day(), 1, 31)
	dowOK := dowAny || matchCronField(fields[5], int(now.Weekday()), 0, 6)
	if domAny || dowAny {
		return domOK && dowOK
	}

	return domOK || dowOK
}

func matchCronField(expr string, value, min, max int) bool {
	for _, part := range strings.Split(expr, ",") {
		span, stepText, stepped := strings.Cut(part, "/")
		step := 1
		if stepped {
			parsed, err := strconv.Atoi(stepText)
			if err != nil || parsed < 1 {
				continue
			}
			step = parsed
		}

		low, high := min, max
		switch {
		case span == "*":
			if stepped {
				low = min
			}
		case strings.Contains(span, "-"):
			from, to, ok := strings.Cut(span, "-")
			parsedLow, err1 := strconv.Atoi(from)
			parsedHigh, err2 := strconv.Atoi(to)
			if !ok || err1 != nil || err2 != nil || parsedLow > parsedHigh {
				continue
			}
			low, high = parsedLow, parsedHigh
		default:
			parsed, err := strconv.Atoi(span)
			if err != nil {
				continue
			}
			low = parsed
			if !stepped {
				high = parsed
			}
		}

		if value >= low && value <= high && (value-low)%step == 0 {
			return true
		}
	}

	return false
}

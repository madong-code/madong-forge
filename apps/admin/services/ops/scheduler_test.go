package ops

import (
	"testing"
	"time"
)

func TestMatchesSixFieldCron(t *testing.T) {
	halfMinute := time.Date(2026, 12, 29, 14, 30, 30, 0, time.Local)
	onMinute := halfMinute.Truncate(time.Minute)
	cases := []struct {
		rule string
		at   time.Time
		want bool
	}{
		{"*/30 * * * * *", halfMinute, true},
		{"*/10 * * * * *", halfMinute, true},
		{"*/20 * * * * *", halfMinute, false},
		{"0 */5 * * * *", halfMinute, false},
		{"0 30 14 * * *", onMinute, true},
		{"0 30 15 * * *", onMinute, false},
		{"0 30 */2 * * *", onMinute, true},
		{"0 0 9 * * 2", onMinute, false}, // 2026-12-29 is Tuesday (2), but hour 9 != 14
		{"0 30 14 * * 2", onMinute, true},
		{"0 30 14 29 12 *", onMinute, true},
		{"0 30 14 29 11 *", onMinute, false},
		{"invalid", onMinute, false},
	}
	for _, tc := range cases {
		if got := MatchesSixFieldCron(tc.rule, tc.at); got != tc.want {
			t.Errorf("MatchesSixFieldCron(%q, %v) = %v, want %v", tc.rule, tc.at, got, tc.want)
		}
	}
}

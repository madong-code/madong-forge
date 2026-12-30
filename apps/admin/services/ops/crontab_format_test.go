package ops

import (
	"encoding/json"
	"testing"
	"time"
)

func TestFormatDateText(t *testing.T) {
	now := time.Now().Unix()
	cases := []struct {
		name  string
		stamp *int64
		want  string
	}{
		{"nil", nil, "--"},
		{"zero", int64Ptr(0), "--"},
		{"just now", int64Ptr(now), "刚刚"},
		{"seconds", int64Ptr(now - 30), "30秒前"},
		{"minutes", int64Ptr(now - 5*60), "5分钟前"},
		{"hours", int64Ptr(now - 3*3600), "3小时前"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatDateText(tc.stamp); got != tc.want {
				t.Fatalf("FormatDateText() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDescribeRule(t *testing.T) {
	cycle := map[string]any{"second": "30", "minute": 1, "hour": "0"}
	if got := DescribeRule(8, cycle); got != "30秒" {
		t.Fatalf("DescribeRule(8) = %q, want 30秒", got)
	}
	if got := DescribeRule(1, map[string]any{"minute": 15, "hour": 8}); got != "每天8点15分" {
		t.Fatalf("DescribeRule(1) = %q, want 每天8点15分", got)
	}
	if got := DescribeRule(3, map[string]any{"minute": 0, "hour": 9, "week": 1}); got != "每周一9点0分" {
		t.Fatalf("DescribeRule(3) = %q, want 每周一9点0分", got)
	}
}

func TestCrontabRowMarshalFormatsLastRunningTime(t *testing.T) {
	now := time.Now().Unix()
	row := &CrontabRow{
		ID:              123,
		LastRunningTime: int64Ptr(now - 10),
		TaskCycle:       int64Ptr(8),
	}
	row.FillDates()
	row.ApplyCycleRule()

	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out["last_running_time"] != "10秒前" {
		t.Fatalf("last_running_time = %v, want 10秒前", out["last_running_time"])
	}
	if out["rule_name"] != "" {
		t.Fatalf("rule_name with empty cycle = %v, want empty", out["rule_name"])
	}
}

func int64Ptr(v int64) *int64 { return &v }

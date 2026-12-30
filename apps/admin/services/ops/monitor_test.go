package ops

import (
	"context"
	"testing"
	"time"
)

func TestServerMonitorEnvironmentAndDynamicConfig(t *testing.T) {
	payload := ServerMonitor(context.Background())
	if _, legacy := payload["php"]; legacy {
		t.Fatal("monitor payload must not expose legacy php section")
	}

	for _, section := range []string{"environment", "dynamic"} {
		items, ok := payload[section].([]MonitorConfigItem)
		if !ok || len(items) == 0 {
			t.Fatalf("%s section must be a non-empty config item list", section)
		}
		for _, item := range items {
			if item.Name == "" || item.Value == "" {
				t.Fatalf("%s contains empty name or value: %+v", section, item)
			}
		}
	}

	env := payload["environment"].([]MonitorConfigItem)
	if env[0].Name != "运行环境" || env[0].Value != "Go" {
		t.Fatalf("unexpected environment runtime entry: %+v", env[0])
	}

	mem := payload["memory"].(map[string]any)
	if _, ok := mem["process_memory_usage"]; !ok {
		t.Fatal("memory payload must expose process_memory_usage")
	}
	if _, ok := mem["php_memory_usage"]; ok {
		t.Fatal("memory payload must not expose php_memory_usage")
	}
}

func TestFormatUptime(t *testing.T) {
	cases := map[string]string{
		"0s":      "0秒",
		"3m4s":    "3分4秒",
		"25h3m4s": "1天1小时3分4秒",
		"49h0m0s": "2天1小时0秒",
	}
	for input, want := range cases {
		d, err := time.ParseDuration(input)
		if err != nil {
			t.Fatalf("parse %s: %v", input, err)
		}
		if got := formatUptime(d); got != want {
			t.Errorf("formatUptime(%s) = %s, want %s", input, got, want)
		}
	}
}

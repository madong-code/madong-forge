package middleware

import (
	"testing"
	"time"
)

func TestGatewayMatchPath(t *testing.T) {
	cases := []struct {
		rule, request, matchType string
		want                     bool
	}{
		{"/adminapi/ops/crontab", "/adminapi/ops/crontab", "exact", true},
		{"adminapi/ops/crontab", "/adminapi/ops/crontab", "exact", true},
		{"/adminapi/ops/*", "/adminapi/ops/crontab", "wildcard", true},
		{"adminapi/ops/*", "/adminapi/system/rule", "wildcard", false},
		{`^/adminapi/ai/\d+$`, "/adminapi/ai/123", "regex", true},
		{`^/adminapi/ai/\d+$`, "/adminapi/ai/abc", "regex", false},
	}
	for _, tc := range cases {
		if got := gatewayMatchPath(tc.rule, tc.request, tc.matchType); got != tc.want {
			t.Errorf("gatewayMatchPath(%q, %q, %q) = %v, want %v",
				tc.rule, tc.request, tc.matchType, got, tc.want)
		}
	}
}

func TestGatewayRuleMatches(t *testing.T) {
	now := time.Now().Unix()
	rule := gatewayRule{
		ip:        "127.0.0.1",
		methods:   "GET",
		path:      "/adminapi/ops/*",
		matchType: "wildcard",
		startTime: now - 60,
		endTime:   now + 60,
	}
	if !gatewayRuleMatches(rule, "/adminapi/ops/crontab", "GET", "127.0.0.1", now) {
		t.Fatal("expected rule to match")
	}
	if gatewayRuleMatches(rule, "/adminapi/ops/crontab", "POST", "127.0.0.1", now) {
		t.Fatal("expected method mismatch")
	}
	if gatewayRuleMatches(rule, "/adminapi/ops/crontab", "GET", "10.0.0.1", now) {
		t.Fatal("expected IP mismatch")
	}
	if gatewayRuleMatches(rule, "/adminapi/ops/crontab", "GET", "127.0.0.1", now+120) {
		t.Fatal("expected expired rule not to match")
	}
	if gatewayRuleMatches(rule, "/adminapi/ops/crontab", "GET", "127.0.0.1", now-120) {
		t.Fatal("expected future rule not to match")
	}
}

func TestGatewayHitCounter(t *testing.T) {
	state := &gatewayState{hits: make(map[string]gatewayHit)}
	for i := int64(1); i <= 3; i++ {
		if got := state.increment("probe", 5*time.Second); got != i {
			t.Fatalf("increment = %d, want %d", got, i)
		}
	}
	state.pruneHits(time.Now().Add(10 * time.Second))
	if got := state.increment("probe", 5*time.Second); got != 1 {
		t.Fatalf("increment after prune = %d, want 1", got)
	}
}

package support

import (
	"context"
	"time"
)

// RateLimiter mirrors PHP app/support/RateLimiter.php with a fixed-window
// counter stored in Redis (or the process-local fallback).
type RateLimiter struct{}

func (RateLimiter) Allow(ctx context.Context, key string, limit, windowS int) bool {
	if limit <= 0 || windowS <= 0 {
		return true
	}
	store := Store(ctx)
	k := "ai:rate:" + key
	n, err := store.Incr(ctx, k)
	if err != nil {
		return true
	}
	if n == 1 {
		_ = store.Expire(ctx, k, time.Duration(windowS)*time.Second)
	}
	return n <= int64(limit)
}

func (RateLimiter) Hit(ctx context.Context, key string, windowS int) int64 {
	if windowS <= 0 {
		windowS = 60
	}
	store := Store(ctx)
	k := "ai:rate:" + key
	n, err := store.Incr(ctx, k)
	if err == nil && n == 1 {
		_ = store.Expire(ctx, k, time.Duration(windowS)*time.Second)
	}
	return n
}

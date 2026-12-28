package snowflake_test

import (
	"madong/core/foundation/snowflake"
	"strconv"
	"sync"
	"testing"
)

func TestNextProducesUniqueIncreasingIDs(t *testing.T) {
	const count = 5000

	ids := make([]int64, count)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for j := 0; j < count/8; j++ {
				id := snowflake.Next()
				mu.Lock()
				ids[base*count/8+j] = id
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()

	seen := make(map[int64]bool, count)
	for _, id := range ids {
		if id == 0 {
			t.Fatal("snowflake produced 0")
		}

		if seen[id] {
			t.Fatalf("snowflake produced duplicate id %d", id)
		}

		seen[id] = true
	}

	// Snowflake IDs are 19 digits long and time-ordered overall.
	if text := strconv.FormatInt(ids[0], 10); len(text) != 19 {
		t.Fatalf("snowflake id %s isn't 19 digits", text)
	}

	for i := 1; i < count/8; i++ {
		if ids[i] < ids[i-1] {
			t.Fatalf("snowflake ids not increasing within a goroutine: %d < %d", ids[i], ids[i-1])
		}
	}
}

// Package snowflake generates 64-bit, time-ordered unique IDs with the
// madong layout: 42-bit millisecond timestamp, 3-bit node, 7-bit worker,
// 12-bit sequence, counting from the Twitter epoch (2010-11-04) so IDs stay
// 19 digits for the next century and serialize as strings at the response
// boundary (see the envelope package).
package snowflake

import (
	"strconv"
	"sync"
	"time"
)

const (
	epoch int64 = 1288834974657 // 2010-11-04T01:42:54.657Z (Twitter epoch)

	nodeBits     = 3
	workerBits   = 7
	sequenceBits = 12

	maxSequence = -1 ^ (-1 << sequenceBits)

	nodeShift      = sequenceBits
	workerShift    = sequenceBits + nodeBits
	timestampShift = sequenceBits + nodeBits + workerBits
)

var (
	mu        sync.Mutex
	lastStamp int64
	sequence  int64
)

// Next returns a fresh snowflake ID.
func Next() int64 {
	mu.Lock()
	defer mu.Unlock()

	stamp := time.Now().UnixMilli()
	if stamp < lastStamp {
		stamp = lastStamp
	}

	if stamp == lastStamp {
		sequence = (sequence + 1) & maxSequence
		if sequence == 0 {
			for stamp <= lastStamp {
				stamp = time.Now().UnixMilli()
			}
		}
	} else {
		sequence = 0
	}

	lastStamp = stamp

	return (stamp-epoch)<<timestampShift | 1<<workerShift | 1<<nodeShift | sequence
}

// NextString returns the ID as a decimal string.
func NextString() string {
	return strconv.FormatInt(Next(), 10)
}

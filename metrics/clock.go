//go:build !windows

package metrics

import (
	"sync/atomic"
	"time"
)

// transferClock is the time of a transfer, which lastUp, lastDown and lastActive need only to within
// transferResolution: the wall clock at the base, plus the monotonic clock since. It reads one clock where time.Now
// reads two, on every read and write of a conn. Each tick sets the base again, so that the time follows a change of
// the wall clock, and a suspend, during which the monotonic clock stops, within a tick.
var transferBase atomic.Pointer[time.Time]

func init() { rebaseTransferClock(time.Now()) }

// rebaseTransferClock sets the base of transferNow to now, as time.Now reads it.
func rebaseTransferClock(now time.Time) { transferBase.Store(&now) }

// transferNow is the time of a transfer in Unix nanoseconds.
func transferNow() int64 {
	base := transferBase.Load()
	return base.UnixNano() + int64(time.Since(*base))
}

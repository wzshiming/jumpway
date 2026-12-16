package metrics

import "time"

// On Windows time.Now reads the clocks Windows keeps in memory shared with every process, which costs less than
// the monotonic clock the other platforms' transferNow reads with time.Since: the time of a transfer is time.Now's.

// rebaseTransferClock does nothing: transferNow has no base.
func rebaseTransferClock(time.Time) {}

// transferNow is the time of a transfer in Unix nanoseconds.
func transferNow() int64 { return time.Now().UnixNano() }

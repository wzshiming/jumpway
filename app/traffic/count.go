package traffic

import (
	"math"
	"time"
)

// count is what the runtime counts of a rule, URL, target or route, or the sum of several.
type count struct {
	// stats lacks the latencies and the times.
	stats Stats
	// latencySum and latencies are the time the dials that succeeded took, in seconds, and their number. lastDial is the
	// time the last one took, of what was last active at dialed; that and the other times are Unix seconds.
	latencySum                   float64
	latencies                    uint64
	lastDial, dialed             float64
	lastActive, lastUp, lastDown float64
}

// add adds other to c. The runtime tells neither the peak of a sum, which is at least the highest of its parts, nor which of
// them dialed last: that is taken to be the one active last.
func (c *count) add(other *count) {
	c.stats.Up += other.stats.Up
	c.stats.Down += other.stats.Down
	c.stats.RateUp += other.stats.RateUp
	c.stats.RateDown += other.stats.RateDown
	c.stats.PeakRateUp = max(c.stats.PeakRateUp, other.stats.PeakRateUp, c.stats.RateUp)
	c.stats.PeakRateDown = max(c.stats.PeakRateDown, other.stats.PeakRateDown, c.stats.RateDown)
	c.stats.Active += other.stats.Active
	c.stats.Total += other.stats.Total
	c.stats.Dials += other.stats.Dials
	c.stats.DialFailures += other.stats.DialFailures
	c.latencySum += other.latencySum
	c.latencies += other.latencies
	if other.latencies != 0 && other.lastActive > c.dialed {
		c.lastDial, c.dialed = other.lastDial, other.lastActive
	}
	c.lastActive = max(c.lastActive, other.lastActive)
	c.lastUp = max(c.lastUp, other.lastUp)
	c.lastDown = max(c.lastDown, other.lastDown)
}

func (c *count) finish() Stats {
	stats := c.stats
	stats.LatencyMs = c.lastDial * 1000
	if c.latencies != 0 {
		stats.AvgLatencyMs = c.latencySum / float64(c.latencies) * 1000
	}
	stats.LastActive, stats.LastUp, stats.LastDown = format(c.lastActive), format(c.lastUp), format(c.lastDown)
	return stats
}

// format is at, in Unix seconds, as RFC 3339 text in UTC, or empty for zero.
func format(at float64) string {
	if at == 0 {
		return ""
	}
	return timeOf(at).UTC().Format(time.RFC3339Nano)
}

// timeOf is at, in Unix seconds, to the microsecond, as a float64 holds no less.
func timeOf(at float64) time.Time { return time.UnixMicro(int64(math.Round(at * 1e6))) }

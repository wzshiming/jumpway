package stats

import (
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/jumpway/metrics"
)

// Source is the running registry the service reads and manages.
type Source interface {
	Snapshot() metrics.Snapshot
	Summary() metrics.Summary
	Reset()
	Disconnect(id uint64) error
}

// reuse is how long a snapshot or summary answers further requests, so that several open pages share one.
const reuse = time.Second

// StatsService exposes traffic statistics of the running rules
// #path:"/stats/"#
type StatsService struct {
	source Source
	// changes counts the resets and disconnects: an answer taken before one is not reused after it.
	changes  atomic.Uint64
	snapshot reused[metrics.Snapshot]
	summary  reused[metrics.Summary]

	// Overridden in tests.
	now func() time.Time
}

// NewStatsService returns the service that reads and manages the statistics of source.
func NewStatsService(source Source) *StatsService {
	return &StatsService{source: source, now: time.Now}
}

// Get the traffic statistics of every enabled rule, with their hops, targets and live connections
// #route:"GET /"#
func (s *StatsService) Get() (snapshot *metrics.Snapshot, err error) {
	current := s.snapshot.get(s.now(), s.changes.Load(), s.source.Snapshot)
	return &current, nil
}

// GetSummary gets the totals of every enabled rule, without their hops, targets and live connections
// #route:"GET /summary"#
func (s *StatsService) GetSummary() (summary *metrics.Summary, err error) {
	current := s.summary.get(s.now(), s.changes.Load(), s.source.Summary)
	return &current, nil
}

// Reset all traffic statistics
// #route:"DELETE /"#
func (s *StatsService) Reset() (err error) {
	s.source.Reset()
	s.changes.Add(1)
	return nil
}

// Disconnect closes one current connection
// #route:"DELETE /connections/{id}"#
func (s *StatsService) Disconnect(id string /* #name:"id"# */) (err error) {
	parsed, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return err
	}
	err = s.source.Disconnect(parsed)
	s.changes.Add(1)
	return err
}

// reused is the last answer taken, which answers the requests that follow within reuse.
type reused[T any] struct {
	mu      sync.Mutex
	value   T
	taken   time.Time
	changes uint64
}

// get is the last answer, unless it is older than reuse at now or was taken before the change numbered changes;
// otherwise take's. Requests that come while take runs wait for its answer.
func (r *reused[T]) get(now time.Time, changes uint64, take func() T) T {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.taken.IsZero() || r.changes != changes || now.Sub(r.taken) >= reuse {
		r.value, r.taken, r.changes = take(), now, changes
	}
	return r.value
}

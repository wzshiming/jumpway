package stats

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/metrics"
)

// countingSource numbers its snapshots and summaries in Since; a snapshot waits for block, when set.
type countingSource struct {
	mu        sync.Mutex
	snapshots int
	summaries int
	block     chan struct{}
	entered   chan struct{}
}

func (c *countingSource) Snapshot() metrics.Snapshot {
	if c.block != nil {
		c.entered <- struct{}{}
		<-c.block
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snapshots++
	return metrics.Snapshot{Since: string(rune('0' + c.snapshots))}
}

func (c *countingSource) Summary() metrics.Summary {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.summaries++
	return metrics.Summary{Since: string(rune('0' + c.summaries))}
}

func (c *countingSource) Reset() {}

func (c *countingSource) Disconnect(id uint64) error {
	if id == 0 {
		return errors.New("connection 0 not found")
	}
	return nil
}

func (c *countingSource) counts() (int, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshots, c.summaries
}

func newTestService(source Source) (*StatsService, *time.Time) {
	now := time.Unix(100, 0)
	service := NewStatsService(source)
	service.now = func() time.Time { return now }
	return service, &now
}

func get(t *testing.T, service *StatsService) string {
	t.Helper()
	snapshot, err := service.Get()
	if err != nil {
		t.Fatal(err)
	}
	return snapshot.Since
}

func getSummary(t *testing.T, service *StatsService) string {
	t.Helper()
	summary, err := service.GetSummary()
	if err != nil {
		t.Fatal(err)
	}
	return summary.Since
}

func TestReusedForASecond(t *testing.T) {
	source := &countingSource{}
	service, now := newTestService(source)
	if got := get(t, service); got != "1" {
		t.Fatalf("first snapshot = %q", got)
	}
	*now = now.Add(reuse - time.Millisecond)
	if got := get(t, service); got != "1" {
		t.Fatalf("snapshot within %v = %q, want the first again", reuse, got)
	}
	if got := getSummary(t, service); got != "1" {
		t.Fatalf("first summary = %q", got)
	}
	*now = now.Add(time.Millisecond)
	if got := get(t, service); got != "2" {
		t.Fatalf("snapshot after %v = %q, want a new one", reuse, got)
	}
	if got := getSummary(t, service); got != "1" {
		t.Fatalf("summary %v after it was taken = %q, want it again", time.Millisecond, got)
	}
	if snapshots, summaries := source.counts(); snapshots != 2 || summaries != 1 {
		t.Fatalf("taken %d snapshots and %d summaries, want 2 and 1", snapshots, summaries)
	}
}

func TestNotReusedAfterAChange(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*StatsService) error
		reused bool
	}{
		{name: "reset", change: (*StatsService).Reset},
		{name: "disconnect", change: func(s *StatsService) error { return s.Disconnect("7") }},
		// The connection may have closed meanwhile: whatever the source answers, its connections may have changed.
		{name: "failed disconnect", change: func(s *StatsService) error { s.Disconnect("0"); return nil }},
		{name: "invalid connection ID", change: func(s *StatsService) error { s.Disconnect("x"); return nil }, reused: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, _ := newTestService(&countingSource{})
			get(t, service)
			getSummary(t, service)
			if err := test.change(service); err != nil {
				t.Fatal(err)
			}
			want := "2"
			if test.reused {
				want = "1"
			}
			if snapshot, summary := get(t, service), getSummary(t, service); snapshot != want || summary != want {
				t.Fatalf("after the change: snapshot %q and summary %q, want %q", snapshot, summary, want)
			}
		})
	}
}

// Requests that come while a snapshot is taken wait for it rather than take their own.
func TestConcurrentRequestsShareASnapshot(t *testing.T) {
	source := &countingSource{block: make(chan struct{}), entered: make(chan struct{}, 1)}
	service, _ := newTestService(source)
	answers := make(chan string, 3)
	var group sync.WaitGroup
	group.Go(func() { answers <- get(t, service) })
	<-source.entered
	for range 2 {
		group.Go(func() { answers <- get(t, service) })
	}
	// The summary does not wait for the snapshot.
	if got := getSummary(t, service); got != "1" {
		t.Fatalf("summary = %q", got)
	}
	// Let the other requests reach the service: one that took its own snapshot would wait for block as well.
	time.Sleep(10 * time.Millisecond)
	close(source.block)
	group.Wait()
	close(answers)
	for answer := range answers {
		if answer != "1" {
			t.Fatalf("answer = %q, want the one snapshot", answer)
		}
	}
	if snapshots, _ := source.counts(); snapshots != 1 {
		t.Fatalf("taken %d snapshots, want 1", snapshots)
	}
}

// A snapshot that was being taken when the statistics were reset may predate the reset: it answers its own request only.
func TestSnapshotTakenDuringAResetIsNotReused(t *testing.T) {
	source := &countingSource{block: make(chan struct{}), entered: make(chan struct{}, 1)}
	service, _ := newTestService(source)
	answered := make(chan string, 1)
	go func() { answered <- get(t, service) }()
	<-source.entered
	if err := service.Reset(); err != nil {
		t.Fatal(err)
	}
	source.block <- struct{}{}
	if got := <-answered; got != "1" {
		t.Fatalf("snapshot taken during the reset = %q", got)
	}
	go func() { answered <- get(t, service) }()
	<-source.entered
	source.block <- struct{}{}
	if got := <-answered; got != "2" {
		t.Fatalf("snapshot after the reset = %q, want a new one", got)
	}
}

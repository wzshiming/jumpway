package watchdog

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// recorder is a watchdog whose ends record what they are told.
type recorder struct {
	mu     sync.Mutex
	alive  int
	hungAs string
	hung   chan struct{}
}

func newWatchdog(r *recorder) watchdog {
	r.hung = make(chan struct{})
	return watchdog{
		interval: time.Millisecond,
		timeout:  20 * time.Millisecond,
		failures: 3,
		hung: func(name string, _ int, _ error) {
			r.mu.Lock()
			r.hungAs = name
			r.mu.Unlock()
			close(r.hung)
		},
		alive: func() {
			r.mu.Lock()
			r.alive++
			r.mu.Unlock()
		},
	}
}

func (r *recorder) aliveCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.alive
}

func TestRunEndsAProcessThatStaysWithoutAnswer(t *testing.T) {
	r := &recorder{}
	w := newWatchdog(r)
	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	done := make(chan struct{})
	go func() {
		w.run(context.Background(), []Probe{
			{Name: "fine", Check: func(context.Context) error { return nil }},
			// Ignores its context, as a deadlocked part would.
			{Name: "worker", Check: func(context.Context) error { <-stuck; return nil }},
		})
		close(done)
	}()
	select {
	case <-r.hung:
	case <-time.After(5 * time.Second):
		t.Fatal("no end for a probe that never answers")
	}
	<-done
	if r.hungAs != "worker" || r.aliveCount() != 1 {
		t.Fatalf("hung as %q, told alive %d times, want worker and only at start", r.hungAs, r.aliveCount())
	}
}

func TestRunForgivesFailuresThatDoNotLast(t *testing.T) {
	r := &recorder{}
	w := newWatchdog(r)
	var mu sync.Mutex
	calls := 0
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.run(ctx, []Probe{{Name: "web", Check: func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			calls++
			// Fails two checks in three, never three in a row.
			if calls%3 != 0 {
				return errors.New("slow")
			}
			return nil
		}}})
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for r.aliveCount() < 4 {
		if time.Now().After(deadline) {
			t.Fatalf("told alive %d times", r.aliveCount())
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	select {
	case <-r.hung:
		t.Fatal("took failures that did not last for a hang")
	default:
	}
}

func TestRunStopsWithItsContext(t *testing.T) {
	r := &recorder{}
	w := newWatchdog(r)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		// Fails always; a stop must not be taken for a hang.
		w.run(ctx, []Probe{{Name: "web", Check: func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}}})
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run goes on after its context is done")
	}
	select {
	case <-r.hung:
		t.Fatal("took a stop for a hang")
	default:
	}
}

func TestRunWithoutProbesTellsItIsAlive(t *testing.T) {
	r := &recorder{}
	w := newWatchdog(r)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.run(ctx, nil)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for r.aliveCount() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("told alive %d times", r.aliveCount())
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
}

func TestPanicHungReportsTheProbe(t *testing.T) {
	defer func() {
		recovered, _ := recover().(string)
		if !strings.Contains(recovered, "worker failed 4 checks") || !strings.Contains(recovered, "deadlock") {
			t.Fatalf("panic = %q", recovered)
		}
	}()
	panicHung("worker", 4, errors.New("deadlock"))
}

package watchdog

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// recorder is a monitor whose ends record what they are told.
type recorder struct {
	mu     sync.Mutex
	hungAs string
	hung   chan struct{}
}

func newMonitor(r *recorder) monitor {
	r.hung = make(chan struct{})
	return monitor{
		interval: time.Millisecond,
		timeout:  20 * time.Millisecond,
		failures: 3,
		hung: func(name string, _ int, _ error) {
			r.mu.Lock()
			r.hungAs = name
			r.mu.Unlock()
			close(r.hung)
		},
	}
}

func TestRunEndsAProcessThatStaysWithoutAnswer(t *testing.T) {
	r := &recorder{}
	m := newMonitor(r)
	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	done := make(chan struct{})
	go func() {
		m.run(context.Background(), []Probe{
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
	if r.hungAs != "worker" {
		t.Fatalf("hung as %q, want worker", r.hungAs)
	}
}

func TestRunForgivesFailuresThatDoNotLast(t *testing.T) {
	r := &recorder{}
	m := newMonitor(r)
	var mu sync.Mutex
	calls := 0
	callCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return calls
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		m.run(ctx, []Probe{{Name: "web", Check: func(context.Context) error {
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
	// Four rounds of two failures and a pass: more failures than it takes for a hang, none of them three in a row.
	deadline := time.Now().Add(5 * time.Second)
	for callCount() < 12 {
		select {
		case <-r.hung:
			t.Fatal("took failures that did not last for a hang")
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("checked %d times", callCount())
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
	m := newMonitor(r)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		// Fails always; a stop must not be taken for a hang.
		m.run(ctx, []Probe{{Name: "web", Check: func(ctx context.Context) error {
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

func TestPanicHungReportsTheProbe(t *testing.T) {
	defer func() {
		recovered, _ := recover().(string)
		if !strings.Contains(recovered, "worker failed 4 checks") || !strings.Contains(recovered, "deadlock") {
			t.Fatalf("panic = %q", recovered)
		}
	}()
	panicHung("worker", 4, errors.New("deadlock"))
}

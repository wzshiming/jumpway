package engine

import (
	"slices"
	"testing"
)

func TestActionsRunInOrder(t *testing.T) {
	e := &Engine{actions: make(chan func())}
	e.startWorker()

	// Hold the worker so the actions below pile up behind it.
	release := make(chan struct{})
	e.do(func() { <-release })

	const n = 200
	var got []int
	for i := range n {
		e.do(func() { got = append(got, i) })
	}
	close(release)
	// doSync queues behind every action above, so they have all run once it returns.
	_ = e.doSync(func() error { return nil })

	want := make([]int, n)
	for i := range want {
		want[i] = i
	}
	if !slices.Equal(got, want) {
		t.Fatalf("actions ran out of order: %v", got)
	}
}

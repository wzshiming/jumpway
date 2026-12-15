package tray

import (
	"slices"
	"sync"
	"testing"

	"github.com/wzshiming/jumpway/engine"
)

// ttState is the state a test tray shows, as its engine would report it.
type ttState struct {
	mu sync.Mutex
	engine.Snapshot
}

func (s *ttState) get() engine.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := s.Snapshot
	snapshot.Rules = slices.Clone(snapshot.Rules)
	return snapshot
}

func (s *ttState) set(fn func(*engine.Snapshot)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.Snapshot)
}

// ttMenuApp is a tray, without a system tray, showing state.
func ttMenuApp(state *ttState) *App {
	return &App{snapshot: state.get}
}

// ttForceCaptureSupported makes both capture entries supported until the test ends.
func ttForceCaptureSupported(test *testing.T) {
	test.Helper()
	swap(test, &tunSupported, func() bool { return true })
	swap(test, &tproxySupported, func() bool { return true })
}

// swap sets *target to value until the test ends, for the hooks of the package.
func swap[T any](test *testing.T, target *T, value T) {
	test.Helper()
	previous := *target
	*target = value
	test.Cleanup(func() { *target = previous })
}

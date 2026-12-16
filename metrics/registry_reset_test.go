package metrics

import (
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/config"
)

func TestRegistryResetKeepsConnections(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	rule := registry.Rule("rule")
	connected, peer := dialRulePipe(t, rule, "example.com:443")
	start := time.Now()
	registry.tick(start)
	transferBytes(t, connected, peer, 3)
	transferBytes(t, peer, connected, 5)
	registry.tick(start.Add(time.Second))
	before := registry.Snapshot().Rules[0].Connections
	other, _ := dialRulePipe(t, rule, "other.example.com:443")
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
	resetAt := time.Now()
	registry.Reset()
	snapshot := registry.Snapshot().Rules[0]
	if len(snapshot.Connections) != 1 {
		t.Fatalf("reset connections = %+v, want one connection", snapshot.Connections)
	}
	connection := snapshot.Connections[0]
	if connection.ID != before[0].ID || connection.Client != before[0].Client ||
		connection.Target != before[0].Target || connection.Via != before[0].Via || connection.Network != before[0].Network ||
		!reflect.DeepEqual(connection.Path, before[0].Path) {
		t.Fatalf("reset connection = %+v, want identity and path from %+v", connection, before[0])
	}
	if connection.Stats != (Stats{}) {
		t.Fatalf("reset connection stats = %+v, want empty counters", connection.Stats)
	}
	started, err := time.Parse(time.RFC3339Nano, connection.Started)
	if err != nil {
		t.Fatal(err)
	}
	if started.Before(resetAt) {
		t.Fatalf("reset connection started = %v, want at or after %v", started, resetAt)
	}
	if len(snapshot.Targets) != 1 || snapshot.Targets[0].Address != "example.com:443" || snapshot.Targets[0].Stats != (Stats{}) {
		t.Fatalf("reset targets = %+v, want only the live target with empty counters", snapshot.Targets)
	}
	if snapshot.Stats != (Stats{}) {
		t.Fatalf("reset aggregates = %+v, want empty counters", snapshot)
	}
	transferBytes(t, connected, peer, 7)
	transferBytes(t, peer, connected, 11)
	registry.tick(start.Add(2 * time.Second))
	snapshot = registry.Snapshot().Rules[0]
	connection = snapshot.Connections[0]
	if connection.Stats.Up != 7 || connection.Stats.Down != 11 || connection.Stats.RateUp != 7 || connection.Stats.RateDown != 11 {
		t.Fatalf("post-reset traffic = %+v, want only post-reset bytes and latest rates", connection)
	}
	if snapshot.Targets[0].Stats.Up != 7 || snapshot.Targets[0].Stats.Down != 11 {
		t.Fatalf("post-reset target traffic = %+v, want only post-reset bytes", snapshot.Targets[0])
	}
	dialRulePipe(t, rule, "example.com:443")
	snapshot = registry.Snapshot().Rules[0]
	if len(snapshot.Connections) != 2 || snapshot.Connections[1].ID <= before[0].ID {
		t.Fatalf("post-reset IDs = %+v, want increasing IDs", snapshot.Connections)
	}
	if err := registry.Disconnect(before[0].ID); err != nil {
		t.Fatal(err)
	}
	snapshot = registry.Snapshot().Rules[0]
	if len(snapshot.Connections) != 1 || snapshot.Targets[0].Stats.Active != 1 || snapshot.Targets[0].Stats.Total != 1 {
		t.Fatalf("old connection close changed new target = %+v", snapshot)
	}
}

func TestReset(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	rule := registry.Rule("rule")
	hopCount := rule.HopWrapper(Forward)(0, "ssh://hop:22", &net.Dialer{}).(*hopDialer).count
	targetCount := rule.target(targetKey{address: "target:443"})
	for _, count := range []*counter{rule.count, hopCount, targetCount} {
		count.up.Store(20)
		count.down.Store(40)
		count.active.Store(1)
		count.total.Store(2)
		count.dial(5*time.Millisecond, time.Now(), nil)
	}
	rule.targetsEvicted = 3
	registry.since = time.Unix(1, 0)
	registry.tick(time.Now().Add(time.Second))
	before := time.Now()
	registry.Reset()
	if registry.since.Before(before) || registry.since.After(time.Now()) {
		t.Fatal("reset did not update since")
	}
	if registry.Rule("rule") != rule {
		t.Fatal("reset replaced rule handle")
	}
	snapshot := registry.Snapshot().Rules[0]
	if snapshot.Stats != (Stats{}) || snapshot.Forward[0].Stats != (Stats{}) || snapshot.Forward[0].URLs[0].Stats != (Stats{}) {
		t.Fatalf("reset counters = %+v", snapshot)
	}
	if len(snapshot.Targets) != 0 || snapshot.Targets == nil || snapshot.TargetsEvicted != 0 {
		t.Fatal("reset did not clear target state")
	}
	if count := rule.HopWrapper(Forward)(0, "ssh://hop:22", &net.Dialer{}).(*hopDialer).count; count != hopCount {
		t.Fatal("reset detached existing hop wrappers")
	}
	rule.count.up.Add(100)
	hopCount.down.Add(80)
	registry.tick(registry.lastTick.Add(time.Second))
	snapshot = registry.Snapshot().Rules[0]
	if snapshot.Stats.RateUp != 100 || snapshot.Forward[0].Stats.RateDown != 80 {
		t.Fatal("reset retained previous rate samples")
	}
}

func TestResetWithOpenConnections(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	rule := registry.Rule("rule")
	oldInner, oldPeer := net.Pipe()
	closeOnCleanup(t, oldPeer)
	old, err := rule.WrapListener(&pipeListener{connection: oldInner}).Accept()
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, old)
	registry.Reset()
	if registry.Snapshot().Rules[0].Stats.Active != 0 {
		t.Fatal("reset did not zero active count")
	}
	newInner, newPeer := net.Pipe()
	closeOnCleanup(t, newPeer)
	current, err := rule.WrapListener(&pipeListener{connection: newInner}).Accept()
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, current)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	if registry.Snapshot().Rules[0].Stats.Active != 1 {
		t.Fatal("old close decremented a post-reset connection")
	}
	if err := current.Close(); err != nil {
		t.Fatal(err)
	}
	if registry.Snapshot().Rules[0].Stats.Active != 0 {
		t.Fatal("new close did not return active count to zero")
	}
}

package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
)

func TestSummary(t *testing.T) {
	registry := NewRegistry()
	if data, err := json.Marshal(registry.Summary()); err != nil || !reflect.DeepEqual(jsonKeys(t, data), []string{"rules", "since"}) {
		t.Fatalf("empty summary = %s, %v", data, err)
	}
	registry.Sync([]config.Rule{
		{Name: "b", Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{"ssh://u:secret@h:22"}}}}},
		{Name: "a"},
	}, "", nil)
	rule := registry.Rule("b")
	inner, peer := net.Pipe()
	closeOnCleanup(t, inner)
	closeOnCleanup(t, peer)
	connected, err := rule.WrapDialer(rule.HopWrapper(Forward)(0, "ssh://u:secret@h:22", bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		return inner, nil
	}))).DialContext(context.Background(), "tcp", "example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, connected)
	setDeadlines(t, connected, peer)
	transferBytes(t, connected, peer, 3)
	registry.tick(time.Now())
	summary, snapshot := registry.Summary(), registry.Snapshot()
	if summary.Since != snapshot.Since || len(summary.Rules) != len(snapshot.Rules) {
		t.Fatalf("summary = %+v, snapshot = %+v", summary, snapshot)
	}
	for index, rule := range summary.Rules {
		if want := (RuleSummary{Name: snapshot.Rules[index].Name, Stats: snapshot.Rules[index].Stats}); !reflect.DeepEqual(rule, want) {
			t.Fatalf("summary rule %d = %+v, want %+v", index, rule, want)
		}
	}
	if summary.Rules[0].Name != "b" || summary.Rules[0].Stats.Dials != 1 || summary.Rules[0].Stats.LastActive == "" {
		t.Fatalf("summary of b = %+v", summary.Rules[0])
	}
	data, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Rules []json.RawMessage `json:"rules"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if keys := jsonKeys(t, decoded.Rules[0]); !reflect.DeepEqual(keys, []string{"name", "stats"}) {
		t.Fatalf("summary rule keys = %v, want only the name and stats: %s", keys, data)
	}
}

func jsonKeys(t *testing.T, data []byte) []string {
	t.Helper()
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func TestStatsReusesFormattedTimes(t *testing.T) {
	count := newCounter(time.Now())
	first := time.Date(2026, 9, 15, 12, 0, 0, 123, time.UTC)
	count.dial(time.Millisecond, first, nil)
	want := first.Format(time.RFC3339Nano)
	if stats := count.stats(); stats.LastActive != want || stats.LastUp != "" || stats.LastDown != "" {
		t.Fatalf("stats = %+v, want last activity %q only", stats, want)
	}
	formatted := count.formatted.lastActive.Load()
	if stats := count.stats(); stats.LastActive != want || count.formatted.lastActive.Load() != formatted {
		t.Fatalf("unchanged activity formatted again: %q", stats.LastActive)
	}
	second := first.Add(time.Second)
	count.dial(time.Millisecond, second, nil)
	if stats := count.stats(); stats.LastActive != second.Format(time.RFC3339Nano) {
		t.Fatalf("later activity = %q, want %q", stats.LastActive, second.Format(time.RFC3339Nano))
	}
	count.reset(time.Now())
	if stats := count.stats(); stats.LastActive != "" {
		t.Fatalf("activity after reset = %q, want none", stats.LastActive)
	}
}

// A snapshot copies what it needs under the registry's lock and reads the rest after releasing it: a connection
// opens while one is still reading its targets.
func TestSnapshotReleasesTheRegistryBeforeReadingTargets(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	rule := registry.Rule("rule")
	dialer := rule.WrapDialer(bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		inner, peer := net.Pipe()
		closeOnCleanup(t, peer)
		return inner, nil
	}))
	connected, err := dialer.DialContext(context.Background(), "tcp", "192.0.2.1:443")
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, connected)
	// Reading the first target waits for its counter.
	first := rule.targets[targetKey{network: "tcp", address: "192.0.2.1:443"}]
	first.mu.Lock()
	snapshots := make(chan Snapshot, 1)
	go func() { snapshots <- registry.Snapshot() }()
	time.Sleep(10 * time.Millisecond)
	dialed := make(chan error, 1)
	go func() {
		connected, err := dialer.DialContext(context.Background(), "tcp", "192.0.2.2:443")
		if err == nil {
			closeOnCleanup(t, connected)
		}
		dialed <- err
	}()
	select {
	case err := <-dialed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		first.mu.Unlock()
		t.Fatal("a dial waited for a snapshot reading the targets")
	}
	first.mu.Unlock()
	if snapshot := <-snapshots; len(snapshot.Rules[0].Targets) == 0 {
		t.Fatalf("snapshot = %+v, want the first target", snapshot)
	}
}

// Snapshots read the hops, targets and connections that dials, new hop URLs, ticks and resets change at the same time.
func TestSnapshotConcurrentChanges(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule", Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{"ssh://h:22"}}}}}}, "", nil)
	rule := registry.Rule("rule")
	base := bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		inner, peer := net.Pipe()
		peer.Close()
		return inner, nil
	})
	done := make(chan struct{})
	var group sync.WaitGroup
	group.Go(func() {
		for index := range 200 {
			hop := rule.HopWrapper(Forward)(index%2, fmt.Sprintf("ssh://h%d:22", index), base)
			connected, err := rule.WrapDialer(hop).DialContext(context.Background(), "tcp", fmt.Sprintf("192.0.2.%d:443", index))
			if err != nil {
				t.Error(err)
				return
			}
			connected.Close()
		}
	})
	group.Go(func() {
		for {
			select {
			case <-done:
				return
			default:
			}
			registry.tick(time.Now())
			registry.Reset()
		}
	})
	snapshots := 0
	for range 50 {
		registry.Snapshot()
		registry.Summary()
		snapshots++
	}
	close(done)
	group.Wait()
	if snapshot := registry.Snapshot(); len(snapshot.Rules[0].Forward) != 2 || snapshots == 0 {
		t.Fatalf("forward hops = %+v", snapshot.Rules[0].Forward)
	}
}

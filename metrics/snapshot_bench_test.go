package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
)

// These benchmarks use only the exported API, so that CI runs them on the base of a pull request as well, to compare.

// benchLive is how many of a benchmark rule's targets keep a connection open.
const benchLive = 100

// benchRule is a registry whose rule has MaxTargets targets, each with one connection that transferred a few bytes
// each way, as a rule the web UI shows after a while of browsing; benchLive of the connections stay open.
func benchRule(b *testing.B) *Registry {
	b.Helper()
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	dialer := registry.Rule("rule").WrapDialer(bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		local, remote := net.Pipe()
		go func() {
			io.CopyN(remote, remote, 4)
			remote.Close()
		}()
		return local, nil
	}))
	for index := range MaxTargets {
		conn, err := dialer.DialContext(context.Background(), "tcp", fmt.Sprintf("10.0.%d.%d:443", index/256, index%256))
		if err != nil {
			b.Fatal(err)
		}
		if _, err := conn.Write([]byte("ping")); err != nil {
			b.Fatal(err)
		}
		if _, err := io.ReadFull(conn, make([]byte, 4)); err != nil {
			b.Fatal(err)
		}
		if index < benchLive {
			b.Cleanup(func() { conn.Close() })
		} else {
			conn.Close()
		}
	}
	return registry
}

// BenchmarkSnapshot is one stats request of the web UI, which it makes every second, for a rule of MaxTargets targets.
func BenchmarkSnapshot(b *testing.B) {
	registry := benchRule(b)
	b.Run("snapshot", func(b *testing.B) {
		for b.Loop() {
			registry.Snapshot()
		}
	})
	b.Run("json", func(b *testing.B) {
		for b.Loop() {
			if _, err := json.Marshal(registry.Snapshot()); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkDialDuringSnapshots is a connection opened and closed while stats requests of a rule of MaxTargets targets
// follow each other: registering and dropping a live connection waits for a snapshot that holds the registry.
func BenchmarkDialDuringSnapshots(b *testing.B) {
	registry := benchRule(b)
	dialer := registry.Rule("rule").WrapDialer(bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		local, remote := net.Pipe()
		remote.Close()
		return local, nil
	}))
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for ctx.Err() == nil {
			registry.Snapshot()
		}
	}()
	for b.Loop() {
		conn, err := dialer.DialContext(context.Background(), "tcp", "10.0.0.0:443")
		if err != nil {
			b.Fatal(err)
		}
		conn.Close()
	}
	cancel()
	wg.Wait()
}

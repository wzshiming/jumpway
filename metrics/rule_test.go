package metrics

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/netflow/addrport"
)

func TestRuleWrapListener(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	inner, peer := net.Pipe()
	closeOnCleanup(t, peer)
	wrapped := registry.Rule("rule").WrapListener(&pipeListener{connection: inner})
	accepted, err := wrapped.Accept()
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, accepted)
	stats := registry.Snapshot().Rules[0].Stats
	if stats.Total != 1 || stats.Active != 1 || stats.LastActive == "" {
		t.Fatalf("rule accept = %+v", stats)
	}
	if err := accepted.Close(); err != nil {
		t.Fatal(err)
	}
	if registry.Snapshot().Rules[0].Stats.Active != 0 {
		t.Fatal("rule accept remains active")
	}
}

func TestRuleWrapConnCountsTheRuleAlone(t *testing.T) {
	client := &net.UDPAddr{IP: net.IPv4(198, 18, 0, 2), Port: 50000}
	for _, addressed := range []bool{false, true} {
		registry := NewRegistry()
		registry.Sync([]config.Rule{{Name: "rule", Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://hop:1080"}}}}}}, "", nil)
		inner, peer := net.Pipe()
		closeOnCleanup(t, peer)
		var accepted net.Conn = inner
		if addressed {
			accepted = &ttAddressedConn{Conn: inner, client: client, read: "abc"}
		}
		wrapped := registry.Rule("rule").WrapConn(accepted)
		closeOnCleanup(t, wrapped)
		if stats := registry.Snapshot().Rules[0].Stats; stats.Total != 1 || stats.Active != 1 {
			t.Fatalf("rule stats after WrapConn = %+v, want total 1 and active 1", stats)
		}
		packet, isPacket := wrapped.(net.PacketConn)
		if isPacket != addressed {
			t.Fatalf("wrapped %T is a net.PacketConn: %v, want %v", wrapped, isPacket, addressed)
		}
		if addressed {
			// Accepted conns that address datagrams keep doing so.
			if n, from, err := packet.ReadFrom(make([]byte, 64)); err != nil || n != 3 || from != client {
				t.Fatalf("ReadFrom = %d, %v, %v; want 3 bytes from %v", n, from, err, client)
			}
			if n, err := packet.WriteTo([]byte("hello"), client); err != nil || n != 5 {
				t.Fatalf("WriteTo = %d, %v; want 5 bytes", n, err)
			}
		} else {
			setDeadlines(t, wrapped, peer)
			transferBytes(t, peer, wrapped, 3)
			transferBytes(t, wrapped, peer, 5)
		}
		rule := registry.Snapshot().Rules[0]
		if rule.Stats.Up != 3 || rule.Stats.Down != 5 {
			t.Fatalf("rule stats = %+v, want 3 bytes up read from the client and 5 down written to it", rule.Stats)
		}
		if len(rule.Targets) != 0 || len(rule.Connections) != 0 || rule.Forward[0].Stats != (Stats{}) {
			t.Fatalf("targets %+v, connections %+v, hop %+v; want WrapConn to leave all but the rule's own stats", rule.Targets, rule.Connections, rule.Forward[0].Stats)
		}
		if err := wrapped.Close(); err != nil {
			t.Fatal(err)
		}
		if stats := registry.Snapshot().Rules[0].Stats; stats.Active != 0 || stats.Total != 1 {
			t.Fatalf("rule stats after Close = %+v, want active 0 of total 1", stats)
		}
	}
}

func TestHopWrapperLazy(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	rule := registry.Rule("rule")
	const raw = "ssh://user:secret@host:22"
	first := rule.HopWrapper(Forward)(2, raw, &net.Dialer{}).(*hopDialer)
	second := rule.HopWrapper(Forward)(2, raw, &net.Dialer{}).(*hopDialer)
	if first.count != second.count {
		t.Fatal("same URL created separate counters")
	}
	first.count.up.Store(7)
	rule.HopWrapper(Listen)(0, "ssh://user:secret@%zz", &net.Dialer{})
	snapshot := registry.Snapshot().Rules[0]
	if len(snapshot.Forward) != 3 || snapshot.Forward[2].Stats.Up != 7 || snapshot.Forward[2].URLs[0].URL != "ssh://user:xxxxx@host:22" {
		t.Fatalf("lazy hop = %+v", snapshot.Forward)
	}
	if snapshot.Forward[0].URLs == nil || snapshot.Forward[1].URLs == nil || snapshot.Listen[0].URLs[0].URL != "<invalid url>" {
		t.Fatal("empty hop or invalid URL is not normalized")
	}
	before := registry.Snapshot()
	snapshot.Forward[2].URLs[0].URL = "changed"
	if !reflect.DeepEqual(before, registry.Snapshot()) {
		t.Fatal("snapshot shares storage with registry")
	}
}

func TestTargetCap(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	rule := registry.Rule("rule")
	inner, peer := net.Pipe()
	closeOnCleanup(t, peer)
	wrapped := rule.WrapDialer(bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		return inner, nil
	}))
	active, err := wrapped.DialContext(context.Background(), "tcp", "active:443")
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, active)
	rule.targets[targetKey{network: "tcp", address: "active:443"}].lastActive.Store(1)
	failing := rule.WrapDialer(bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("offline")
	}))
	for index := range MaxTargets + 2 {
		address := fmt.Sprintf("target-%04d:443", index)
		if connected, err := failing.DialContext(context.Background(), "tcp", address); connected != nil || err == nil {
			t.Fatalf("expected failed dial, got (%v, %v)", connected, err)
		}
		rule.targets[targetKey{network: "tcp", address: address}].lastActive.Store(int64(index + 2))
	}
	snapshot := registry.Snapshot().Rules[0]
	if len(snapshot.Targets) != MaxTargets || snapshot.TargetsEvicted != 3 {
		t.Fatalf("targets = %d, evicted = %d", len(snapshot.Targets), snapshot.TargetsEvicted)
	}
	if snapshot.Targets[0].Address != "active:443" || snapshot.Targets[0].Stats.Active != 1 {
		t.Fatal("oldest active target did not survive")
	}
	for index := range 3 {
		if _, exists := rule.targets[targetKey{network: "tcp", address: fmt.Sprintf("target-%04d:443", index)}]; exists {
			t.Fatalf("old idle target %d was not evicted", index)
		}
	}
	for index := 3; index < MaxTargets+2; index++ {
		if _, exists := rule.targets[targetKey{network: "tcp", address: fmt.Sprintf("target-%04d:443", index)}]; !exists {
			t.Fatalf("newer idle target %d was evicted", index)
		}
	}
	for key, count := range rule.targets {
		count.active.Store(1)
		if key.address != "active:443" {
			count.lastActive.Store(time.Now().UnixNano())
		}
	}
	if connected, err := failing.DialContext(context.Background(), "tcp", "all-active-new:443"); connected != nil || err == nil {
		t.Fatalf("expected failed dial, got (%v, %v)", connected, err)
	}
	if _, exists := rule.targets[targetKey{network: "tcp", address: "active:443"}]; exists || rule.targetsEvicted != 4 {
		t.Fatal("oldest target was not evicted when every entry was active")
	}
}

// ttAddrPortConn is a conn that has the AddrPort methods of the conns of netflow, see package addrport.
type ttAddrPortConn interface {
	ReadFromAddrPort([]byte) (int, netip.AddrPort, error)
	WriteToAddrPort([]byte, netip.AddrPort) (int, error)
}

func TestWrappedPacketConnsKeepTheAddrPortMethods(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	client := netip.MustParseAddrPort("198.18.0.2:50000")
	inner, peer := net.Pipe()
	closeOnCleanup(t, peer)
	wrapped := registry.Rule("rule").WrapConn(&ttAddressedConn{Conn: inner, client: net.UDPAddrFromAddrPort(client), read: "abc"})
	closeOnCleanup(t, wrapped)
	if _, ok := wrapped.(ttAddrPortConn); !ok {
		t.Fatalf("WrapConn returned %T, without the AddrPort methods netflow's relay reads and writes datagrams with", wrapped)
	}
	packet := wrapped.(net.PacketConn)
	if n, from, err := addrport.ReadFrom(packet, make([]byte, 64)); err != nil || n != 3 || from != client {
		t.Fatalf("ReadFromAddrPort = %d, %v, %v; want 3 bytes from %v", n, from, err, client)
	}
	if n, err := addrport.WriteTo(packet, []byte("hello"), client); err != nil || n != 5 {
		t.Fatalf("WriteToAddrPort = %d, %v; want 5 bytes", n, err)
	}
	if stats := registry.Snapshot().Rules[0].Stats; stats.Up != 3 || stats.Down != 5 {
		t.Fatalf("rule stats = %+v, want 3 bytes up and 5 down", stats)
	}

	session := registry.Rule("rule").WrapPacketConn(context.Background(), &ttPacketConn{reads: make(chan ttPacket)})
	if _, ok := session.(ttAddrPortConn); !ok {
		t.Fatalf("WrapPacketConn returned %T, without the AddrPort methods", session)
	}
}

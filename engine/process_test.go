package engine

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/route"
	"github.com/wzshiming/jumpway/sockowner"
)

func TestProcessOf(t *testing.T) {
	owner := sockowner.Socket{Network: "tcp", Addr: netip.MustParseAddrPort("192.0.2.10:50000")}
	var asked []sockowner.Socket
	defer func(lookup, executable, addrs any) {
		lookupOwners = lookup.(func(context.Context, []sockowner.Socket) (map[sockowner.Socket]sockowner.Process, error))
		executableOf = executable.(func(context.Context, int) (string, error))
		interfaceAddrs = addrs.(func() ([]net.Addr, error))
		localAddrs.read = localAddrs.read.AddDate(-1, 0, 0)
		socketProcesses.found = nil
	}(lookupOwners, executableOf, interfaceAddrs)
	socketProcesses.found = nil
	lookupOwners = func(_ context.Context, sockets []sockowner.Socket) (map[sockowner.Socket]sockowner.Process, error) {
		asked = append(asked, sockets...)
		if sockets[0] == owner {
			return map[sockowner.Socket]sockowner.Process{owner: {PID: 42, Name: "curl"}}, nil
		}
		return nil, nil
	}
	executableOf = func(_ context.Context, pid int) (string, error) {
		if pid == 42 {
			return "/usr/bin/curl", nil
		}
		return "", errors.New("no such process")
	}
	interfaceAddrs = func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("192.0.2.10"), Mask: net.CIDRMask(24, 32)}}, nil
	}
	localAddrs.read = localAddrs.read.AddDate(-1, 0, 0)

	if got, ok := processOf(context.Background(), "tcp", netip.MustParseAddrPort("[::ffff:192.0.2.10]:50000")); !ok ||
		got != (route.Process{Name: "curl", Path: "/usr/bin/curl"}) {
		t.Errorf("the process of a client of this machine = %+v, %v, want curl", got, ok)
	}
	if _, ok := processOf(context.Background(), "tcp", netip.MustParseAddrPort("127.0.0.1:1")); ok {
		t.Error("a socket of no process was told one")
	}
	asked = nil
	// A client of another machine has no process of this one to look for.
	if _, ok := processOf(context.Background(), "tcp", netip.MustParseAddrPort("192.0.2.11:50000")); ok || len(asked) != 0 {
		t.Errorf("a client of another machine was looked up: %v", asked)
	}
	// A socket found is not looked up again while it is fresh: a connection is routed more than once.
	if _, ok := processOf(context.Background(), "tcp", owner.Addr); !ok || len(asked) != 0 {
		t.Errorf("a socket found was looked up again: %v", asked)
	}
	// An interface that comes later, as the TUN, is found once a second passed.
	interfaceAddrs = func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("192.0.2.11"), Mask: net.CIDRMask(24, 32)}}, nil
	}
	localAddrs.read = localAddrs.read.Add(-2 * time.Second)
	if processOf(context.Background(), "tcp", netip.MustParseAddrPort("192.0.2.11:50000")); len(asked) != 1 {
		t.Errorf("a client of an interface that came later was not looked up: %v", asked)
	}
}

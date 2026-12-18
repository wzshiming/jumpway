package engine

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/fakeip"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
)

func TestSelectTUNServesFakeIP(test *testing.T) {
	defaults := []netip.Prefix{netip.MustParsePrefix("198.19.0.0/16"), netip.MustParsePrefix("fd00:6a77:7761:1::/64")}
	for _, scenario := range []struct {
		name   string
		fake   config.FakeIP
		ranges []netip.Prefix
	}{
		{name: "off"},
		{name: "off with ranges", fake: config.FakeIP{Ranges: []string{"10.200.0.0/16"}}},
		{name: "default ranges", fake: config.FakeIP{Enabled: true}, ranges: defaults},
		{name: "own range", fake: config.FakeIP{Enabled: true, Ranges: []string{"10.200.0.0/16"}}, ranges: []netip.Prefix{netip.MustParsePrefix("10.200.0.0/16")}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			own := config.TUN{Rules: []string{"tcp", "udp"}}
			app, opts := ttSelectTUNOptions(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, TUN: own, DNS: config.DNS{FakeIP: scenario.fake}})
			if scenario.ranges == nil {
				if opts.FakeIP.Pool != nil || app.fakeIP.Load() != nil {
					test.Fatalf("TUN served with the fake addresses %v, want none", opts.FakeIP.Pool.Ranges())
				}
				if rules, _ := tunRules(nil, own); !reflect.DeepEqual(opts.Rules, rules) {
					test.Fatalf("TUN served with rules %v, want its own %v", opts.Rules, rules)
				}
				return
			}
			pool := opts.FakeIP.Pool
			if pool == nil || !slices.Equal(pool.Ranges(), scenario.ranges) {
				test.Fatalf("TUN served with the fake addresses of %v, want %v", pool, scenario.ranges)
			}
			if opts.FakeIP.Rules == nil || opts.FakeIP.Rules() == nil || opts.FakeIP.Direct == nil || opts.FakeIP.DirectListenConfig == nil {
				test.Fatalf("TUN served with fake addresses %+v, want them decided by rules and let through directly", opts.FakeIP)
			}
			if app.fakeIP.Load() != pool {
				test.Fatal("the rules dial the fake addresses of another pool than the TUN's")
			}
			// The fake addresses are captured first, whatever the TUN's own rules, and routed into the TUN.
			if rules, _ := tunRules(nil, own.WithFakeIP(scenario.ranges)); !reflect.DeepEqual(opts.Rules, rules) || len(rules) != 3 {
				test.Fatalf("TUN served with rules %v, want the fake addresses captured first, %v", opts.Rules, rules)
			}
			routes := netset.PrefixesOf(opts.Config.Routes...)
			for _, network := range scenario.ranges {
				if !routes.Contains(network.Addr().Next()) {
					test.Fatalf("the TUN routes %v leave the fake addresses %v out", opts.Config.Routes, network)
				}
			}
			explained, err := app.ExplainTUN(own)
			if err != nil {
				test.Fatal(err)
			}
			if routes := ttParsePrefixes(test, explained.Routes...); !routes.Contains(scenario.ranges[0].Addr().Next()) {
				test.Fatalf("ExplainTUN routes %v leave the fake addresses out", explained.Routes)
			}
			// The flows to the fake addresses are decided by the domains of the rules alone.
			matcher := opts.FakeIP.Rules()
			if got, ok := matcher.First(rule.Traffic{Network: "tcp", Dst: netip.AddrPortFrom(scenario.ranges[0].Addr().Next(), 443), Domain: "example.com"}); !ok || got.Action != rule.Capture {
				test.Fatalf("a flow to a fake address of example.com is decided %+v, %v, want captured", got, ok)
			}
			app.Stop()
			app.Wait()
			if app.fakeIP.Load() != nil {
				test.Fatal("the rules still dial the fake addresses of a TUN that stopped")
			}
		})
	}
}

// TestFakeIPBaseTranslatesTheFakeAddresses checks that this machine, as a client through a capture of fake addresses,
// dials no fake address: a real address of its domain, and none for an address no domain holds.
func TestFakeIPBaseTranslatesTheFakeAddresses(test *testing.T) {
	pool, err := fakeip.New([]netip.Prefix{netip.MustParsePrefix("198.19.0.0/16")}, nil)
	if err != nil {
		test.Fatal(err)
	}
	var current atomic.Pointer[fakeip.Pool]
	var dialled []string
	inner := localBase{Network: localNetwork, dialer: bridge.DialFunc(func(_ context.Context, network, address string) (net.Conn, error) {
		dialled = append(dialled, network+" "+address)
		return nil, errors.New("no network")
	})}
	base := fakeIPBase(inner, current.Load)
	if other := fakeIPBase(localNetwork, current.Load); other != localNetwork {
		test.Fatal("fakeIPBase changed a base that is no localBase")
	}
	ctx := context.Background()
	// Without a pool, as while no capture runs, every address is dialled as it is.
	base.DialContext(ctx, "tcp", "198.19.0.5:80")
	current.Store(pool)
	base.DialContext(ctx, "tcp", "127.0.0.1:80")
	if _, err := base.DialContext(ctx, "tcp", "198.19.0.5:80"); !errors.Is(err, fakeip.ErrUnknown) {
		test.Fatalf("a dial of a fake address no domain holds failed with %v, want %v", err, fakeip.ErrUnknown)
	}
	if want := []string{"tcp 198.19.0.5:80", "tcp 127.0.0.1:80"}; !slices.Equal(dialled, want) {
		test.Fatalf("dialled %q, want %q", dialled, want)
	}
}

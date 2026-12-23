package tunproxy

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/wzshiming/jumpway/internal/testutil"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/tun"
)

func TestServeReturnsOpenError(test *testing.T) {
	openErr := fmt.Errorf("tt open: %w", tun.ErrNotElevated)
	var requested []tun.Config
	var ups atomic.Int32
	err := Serve(context.Background(), Options{
		Config: ttConfig,
		Open: func(ctx context.Context, cfg tun.Config) (*tun.Device, error) {
			requested = append(requested, cfg)
			return nil, openErr
		},
		Up: func(*tun.Device) { ups.Add(1) },
	})
	if !errors.Is(err, tun.ErrNotElevated) || err.Error() != openErr.Error() {
		test.Fatalf("Serve = %v, want the open error %v", err, openErr)
	}
	if len(requested) != 1 || requested[0].Name != ttConfig.Name {
		test.Fatalf("opened with %+v, want once with %+v", requested, ttConfig)
	}
	if n := ups.Load(); n != 0 {
		test.Fatalf("Up called %d times after a failed open, want none", n)
	}
}

func TestServeCallsUpThenRelaysFlowsThroughHandlerUntilCtxEnds(test *testing.T) {
	device := testutil.NewDevice("tt9")
	opened := &tun.Device{Device: device, Interface: "tt9"}
	var ups []*tun.Device
	var early bool
	calls := make(chan ttDial, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, Options{
			Config: ttConfig,
			Open:   func(context.Context, tun.Config) (*tun.Device, error) { return opened, nil },
			Up: func(dev *tun.Device) {
				ups = append(ups, dev)
				select {
				case <-device.Reads:
					early = true
				default:
				}
			},
			Dialer:       ttRecordingDialer(calls),
			ListenConfig: ttRecordingListenConfig(calls),
		})
	}()
	ttWithin(test, device.Reads, "the first read of the device")
	device.Inbound <- ttUDPPacket(ttClientAddr, netip.MustParseAddrPort("192.0.2.1:443"), testutil.DNSQuery())
	if got, want := ttWithin(test, calls, "the listen of the flow"), (ttDial{network: "udp4", address: ":0", client: ttClientAddr.String()}); got != want {
		test.Fatalf("served %+v, want %+v", got, want)
	}
	cancel()
	ttWithin(test, done, "the return of Serve")
	if len(ups) != 1 || ups[0] != opened || early {
		test.Fatalf("Up got %v, read before Up = %v; want the opened device once, before the first read", ups, early)
	}
	if !device.Closed() {
		test.Fatal("the device is open after Serve returned, want it closed")
	}
}

func TestServeEndsWhenDeviceFails(test *testing.T) {
	device := testutil.NewDevice("tt9")
	device.ReadErr = errors.New("tt device gone")
	done := make(chan error, 1)
	go func() {
		done <- Serve(context.Background(), Options{Config: ttConfig, Open: func(context.Context, tun.Config) (*tun.Device, error) { return &tun.Device{Device: device}, nil }})
	}()
	if err := ttWithin(test, done, "the return of Serve"); err == nil {
		test.Fatal("Serve = nil after the device failed, want an error")
	}
}

func TestCaptureUpdateReconfiguresTheDeviceThenDecidesTheNextFlowsByTheNewRules(test *testing.T) {
	device := testutil.NewDevice("tt9")
	opened := &tun.Device{Device: device, Interface: "tt9"}
	captured, passed := make(ttRecordingListenConfig, 1), make(ttRecordingListenConfig, 1)
	var reconfigured []tun.Config
	reconfigureErr := errors.New("tt: the helper refused")
	fail := false
	started := make(chan *Capture, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, Options{
			Config: ttConfig,
			Rules:  testutil.Rules(test, "pass->192.0.2.0/24", "udp"),
			Open:   func(context.Context, tun.Config) (*tun.Device, error) { return opened, nil },
			Reconfigure: func(_ context.Context, dev *tun.Device, cfg tun.Config) ([]string, error) {
				if dev != opened {
					test.Errorf("Reconfigure got device %v, want the opened one", dev)
				}
				reconfigured = append(reconfigured, cfg)
				if fail {
					return nil, reconfigureErr
				}
				return []string{"tt: no IPv6"}, nil
			},
			Started:      func(c *Capture) { started <- c },
			Direct:       DirectHandler(ttRecordingDialer(passed), passed),
			Dialer:       ttRecordingDialer(captured),
			ListenConfig: captured,
		})
	}()
	c := ttWithin(test, started, "the capture to start")
	if c.dev != opened {
		test.Fatalf("Capture.dev = %v, want the opened device", c.dev)
	}
	ttWithin(test, device.Reads, "the first read of the device")
	target := netip.MustParseAddrPort("192.0.2.1:443")
	send := func(client netip.AddrPort) {
		device.Inbound <- ttUDPPacket(client, target, []byte("tt"))
	}
	send(ttClientAddr)
	if got := ttWithin(test, passed, "the flow the rules let through"); got.client != ttClientAddr.String() {
		test.Fatalf("passed %+v, want the flow from %s", got, ttClientAddr)
	}

	// A failed reconfiguration keeps the rules.
	fail = true
	cfg := ttConfig
	cfg.Routes = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	if _, err := c.Update(ctx, cfg, testutil.Rules(test, "udp"), nil); !errors.Is(err, reconfigureErr) {
		test.Fatalf("Update = %v, want %v", err, reconfigureErr)
	}
	send(netip.MustParseAddrPort("198.18.0.2:50001"))
	ttWithin(test, passed, "the flow the kept rules let through")

	// Rules that do not check fail before the device is touched.
	if _, err := c.Update(ctx, cfg, testutil.Rules(test, "pass->@nowhere"), nil); err == nil || len(reconfigured) != 1 {
		test.Fatalf("Update with a missing set = %v after %d reconfigurations, want an error and none", err, len(reconfigured)-1)
	}

	fail = false
	warnings, err := c.Update(ctx, cfg, testutil.Rules(test, "udp"), nil)
	if err != nil || !slices.Equal(warnings, []string{"tt: no IPv6"}) {
		test.Fatalf("Update = %v, %v; want the warnings of Reconfigure", warnings, err)
	}
	if len(reconfigured) != 2 || !reflect.DeepEqual(reconfigured[1], cfg) {
		test.Fatalf("reconfigured %+v, want the second with %+v", reconfigured, cfg)
	}
	send(netip.MustParseAddrPort("198.18.0.2:50002"))
	if got := ttWithin(test, captured, "the flow the new rules capture"); got.client != "198.18.0.2:50002" {
		test.Fatalf("captured %+v, want the flow from 198.18.0.2:50002", got)
	}
	select {
	case got := <-passed:
		test.Fatalf("passed %+v after the update, want it captured", got)
	default:
	}
	cancel()
	ttWithin(test, done, "the return of Serve")
}

func TestCaptureRefusesToRelayToItsOwnNetworks(test *testing.T) {
	c := &Capture{}
	networks := []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30"), netip.MustParsePrefix("fd00:6a77:7761::1/64")}
	c.networks.Store(&networks)
	for _, scenario := range []struct {
		name, network, target string
		relayed               bool
	}{
		{name: "NetBIOS broadcast of the subnet", network: "udp", target: "198.18.0.3:137", relayed: false},
		{name: "an address of the subnet", network: "tcp", target: "198.18.0.2:80", relayed: false},
		{name: "IPv6 of the subnet", network: "udp", target: "[fd00:6a77:7761::5]:5353", relayed: false},
		{name: "mapped IPv4 of the subnet", network: "udp", target: "[::ffff:198.18.0.3]:137", relayed: false},
		{name: "next to the subnet", network: "udp", target: "198.18.0.4:137", relayed: true},
		{name: "elsewhere", network: "tcp", target: "192.0.2.1:443", relayed: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			var relayed atomic.Bool
			direct := c.refuseOwnNetworks(netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) { relayed.Store(true) }))
			flow := ttNewFlow(scenario.network, scenario.target)
			direct.ServeFlow(context.Background(), flow.typed())
			if relayed.Load() != scenario.relayed || flow.rejected.Load() == scenario.relayed {
				test.Fatalf("relayed %v, rejected %v; want relayed %v", relayed.Load(), flow.rejected.Load(), scenario.relayed)
			}
		})
	}
}

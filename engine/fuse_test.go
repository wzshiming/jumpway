package engine

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
)

func TestFuseBlockRejectsWhatTheEntryCaptures(test *testing.T) {
	tunSettings := config.TUN{Rules: []string{"pass->@reserved,@local", "office=tcp->1.1.0.0/16", "reject:udp->443", "tcp", "udp"}}
	block, ok := fuseBlock(tunKind, tunPlan(nil, tunSettings), config.TPROXYBackendNFTables)
	want := tproxy.Config{
		Backend: config.TPROXYBackendNFTables,
		Rules:   ttTPROXYRules(test, "pass->@reserved,@local", "reject:tcp->1.1.0.0/16", "reject:udp->443", "reject:tcp", "reject:udp"),
	}
	if !ok || !reflect.DeepEqual(block, want) {
		test.Fatalf("block of the TUN = %+v, %v, want %+v: its capture rules rejecting, nameless, through the backend given", block, ok, want)
	}

	tproxySettings := config.TPROXY{Backend: config.TPROXYBackendIPTables, Rules: []string{"udp->53", "pass->@reserved", "tcp"}}
	block, ok = fuseBlock(tproxyKind, tproxyPlan(nil, tproxySettings), config.TPROXYBackendNFTables)
	want = tproxy.Config{
		Backend: config.TPROXYBackendIPTables,
		Rules:   ttTPROXYRules(test, "reject:udp->53", "pass->@reserved", "reject:tcp"),
	}
	if !ok || !reflect.DeepEqual(block, want) {
		test.Fatalf("block of the TPROXY entry = %+v, %v, want %+v: its capture rules rejecting, through its own backend", block, ok, want)
	}

	// Rules that capture nothing leave nothing to block.
	if _, ok := fuseBlock(tunKind, tunPlan(nil, config.TUN{Rules: []string{"pass->@reserved"}}), ""); ok {
		test.Fatal("a block of rules that capture nothing, want none")
	}
}

// ttFuseTUNApp is an app with the fuse of the TUN on whose TUN opens through opener once gate is closed,
// and whose packet filter, that of the block, runs through fake.
func ttFuseTUNApp(test *testing.T, opener *ttTUNOpener, fake *ttTPROXY, gate <-chan struct{}) *Engine {
	test.Helper()
	app := ttNewTPROXYApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, TUN: config.TUN{Fuse: config.Fuse{Block: true}}}, fake)
	app.openTUN = func(ctx context.Context, cfg tun.Config) (*tun.Device, error) {
		select {
		case <-gate:
			return opener.open(ctx, cfg)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return app
}

// ttServing is how many captures fake serves.
func (fake *ttTPROXY) servingNow() int {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return fake.serving
}

// ttDialedThrough reports whether the sockets of fake dialed address.
func (fake *ttTPROXY) dialedThrough(address string) bool {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return slices.Contains(fake.dialed, address)
}

// ttCONNECT has the HTTP proxy at proxy dial target, and waits for its answer.
func ttCONNECT(test *testing.T, proxy, target string) {
	test.Helper()
	conn, err := net.DialTimeout("tcp", proxy, ttWait)
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(ttWait))
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		test.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		test.Fatalf("CONNECT %s through %s = %s", target, proxy, response.Status)
	}
}

// ttTarget is a loopback listener that accepts connections and closes them.
func ttTarget(test *testing.T) string {
	test.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	return listener.Addr().String()
}

func TestFuseBlocksUntilTheTUNIsUp(test *testing.T) {
	ttFastRetries(test)
	fake := &ttTPROXY{}
	opener := &ttTUNOpener{}
	gate := make(chan struct{})
	app := ttFuseTUNApp(test, opener, fake, gate)
	status := ttStart(test, app)
	if !status.Fuse.Block.Supported || !status.Modes.TUN.Fuse.Block || status.Modes.TPROXY.Fuse.Block || status.Fuse.Block.Blocking {
		test.Fatalf("fuse with no entry on = %+v, modes %+v, want that of TUN on and blocking nothing", status.Fuse, status.Modes)
	}
	if runs, _, _ := fake.counts(); runs != 0 {
		test.Fatalf("the packet filter ran %d times with no entry on, want none", runs)
	}

	// The TUN does not open yet: the block holds, with the rules of the TUN rejecting what it would capture.
	if err := app.selectTUN("alpha"); err != nil {
		test.Fatal(err)
	}
	status = ttWaitStatus(test, app, func(status api.Status) bool { return status.Fuse.Block.Blocking && status.Rules[0].Running })
	want := ttTPROXYRules(test, "pass->@reserved,@local", "reject:tcp", "reject:udp")
	if got := fake.request(0); !reflect.DeepEqual(got.Rules, want) {
		test.Fatalf("block rules = %v, want %v", got.Rules, want)
	}
	// JumpWay's own sockets leave through the helper of the block, out of it.
	target := ttTarget(test)
	ttCONNECT(test, status.Rules[0].Address, target)
	if !fake.dialedThrough(target) {
		test.Fatalf("a dial of rule alpha while the block holds did not go through its helper")
	}

	// Once the TUN is up the block gives way, and the sockets leave through the bypass of the TUN.
	close(gate)
	status = ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Tun == "utun9" && !status.Fuse.Block.Blocking
	})
	ttWaitUntil(test, "the block to be released", func() bool { return fake.servingNow() == 0 })
	second := ttTarget(test)
	ttCONNECT(test, status.Rules[0].Address, second)
	if fake.dialedThrough(second) {
		test.Fatalf("a dial of rule alpha once the TUN is up went through the helper of the block")
	}

	// A change of the config that reopens the TUN has the block hold before the TUN stops.
	var closedFirst bool
	fake.mu.Lock()
	fake.opened = func(tproxy.Config) { closedFirst = opener.device(0).isClosed() }
	fake.mu.Unlock()
	conf, err := app.store.Load()
	if err != nil {
		test.Fatal(err)
	}
	conf.TUN.MTU = 1400
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	ttWaitUntil(test, "the TUN to reopen", func() bool { return opener.calls.Load() == 2 })
	if runs, _, _ := fake.counts(); runs != 2 {
		test.Fatalf("the packet filter ran %d times, want the block again as the TUN reopened", runs)
	}
	fake.mu.Lock()
	closed := closedFirst
	fake.mu.Unlock()
	if closed {
		test.Fatal("the TUN stopped before the block held")
	}
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Tun == "utun9" && !status.Fuse.Block.Blocking })
	ttWaitUntil(test, "the block to be released again", func() bool { return fake.servingNow() == 0 })
}

func TestFuseOffBlocksNothing(test *testing.T) {
	ttFastRetries(test)
	fake := &ttTPROXY{}
	app := ttFuseTUNApp(test, &ttTUNOpener{}, fake, make(chan struct{}))
	ttStart(test, app)
	if err := app.selectTUN("alpha"); err != nil {
		test.Fatal(err)
	}
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Fuse.Block.Blocking })

	// Turning it off releases the block, though the TUN is still not up; that of the TPROXY entry, the entry that is
	// not on, blocks nothing.
	ttSetFuses(test, app, false, true)
	status := ttWaitStatus(test, app, func(status api.Status) bool { return !status.Modes.TUN.Fuse.Block && !status.Fuse.Block.Blocking })
	ttWaitUntil(test, "the block to be released", func() bool { return fake.servingNow() == 0 })
	if !status.Modes.TPROXY.Fuse.Block || status.Rules[0].Tun != "" {
		test.Fatalf("modes %+v, TUN %q, want the fuse of TPROXY on and the TUN still not up", status.Modes, status.Rules[0].Tun)
	}

	// Back on, it holds again; with the entry off, it lets go.
	ttSetFuses(test, app, true, false)
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Modes.TUN.Fuse.Block && status.Fuse.Block.Blocking })
	if err := app.selectTUN(""); err != nil {
		test.Fatal(err)
	}
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Modes.TUN.Fuse.Block && !status.Fuse.Block.Blocking })
	ttWaitUntil(test, "the block to be released", func() bool { return fake.servingNow() == 0 })
}

// ttSetFuses saves whether the fuses of the TUN and of the TPROXY entry block in the config of app, and reloads it.
func ttSetFuses(test *testing.T, app *Engine, tun, tproxy bool) {
	test.Helper()
	conf, err := app.store.Load()
	if err != nil {
		test.Fatal(err)
	}
	conf.TUN.Fuse.Block, conf.TPROXY.Fuse.Block = tun, tproxy
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
}

func TestFuseThatIsDeniedTellsWhy(test *testing.T) {
	ttFastRetries(test)
	fake := &ttTPROXY{denied: true}
	app := ttFuseTUNApp(test, &ttTUNOpener{}, fake, make(chan struct{}))
	ttStart(test, app)
	if err := app.selectTUN("alpha"); err != nil {
		test.Fatal(err)
	}
	status := ttWaitStatus(test, app, func(status api.Status) bool { return status.Fuse.Block.Error != "" })
	if status.Fuse.Block.Blocking || !strings.Contains(status.Fuse.Block.Error, "denied") {
		test.Fatalf("fuse whose privileges were denied = %+v, want why it does not block", status.Fuse)
	}
	// It does not ask again by itself.
	time.Sleep(100 * time.Millisecond)
	if runs, _, _ := fake.counts(); runs != 1 {
		test.Fatalf("the packet filter ran %d times after a denial, want it asked once", runs)
	}
}

func TestFuseKeepsTheTPROXYRulesInPlace(test *testing.T) {
	ttFastRetries(test)
	fake := &ttTPROXY{fail: make(chan error, 1)}
	app := ttNewTPROXYApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, TPROXY: config.TPROXY{Fuse: config.Fuse{Block: true}}}, fake)
	ttStart(test, app)
	if err := app.selectTPROXY("alpha"); err != nil {
		test.Fatal(err)
	}
	ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" && !status.Fuse.Block.Blocking
	})
	captures := func(cfg tproxy.Config) bool {
		return slices.ContainsFunc(cfg.Rules, func(r rule.Rule) bool { return r.Action == rule.Capture })
	}
	isBlock := func(cfg tproxy.Config) bool {
		return !captures(cfg) && slices.ContainsFunc(cfg.Rules, func(r rule.Rule) bool { return r.Action == rule.Reject })
	}

	// Its fuse turned off and on leaves the entry that is up as it is: no restart, and its rules unchanged.
	before := len(fake.updated())
	ttSetFuses(test, app, false, false)
	if status := app.Status(); status.Modes.TPROXY.Fuse.Block || !status.Rules[0].Running || status.Rules[0].TProxy != "tt-pf" {
		test.Fatalf("status with the fuse off = %+v, want the entry still up", status)
	}
	ttSetFuses(test, app, false, true)
	if runs, _, _ := fake.counts(); runs != 1 || len(fake.updated()) != before {
		test.Fatalf("the packet filter ran %d times with %d updates, want the entry's helper untouched", runs, len(fake.updated())-before)
	}

	// A change of the config that restarts the entry turns its rules into the block's and back, in the same helper.
	conf, err := app.store.Load()
	if err != nil {
		test.Fatal(err)
	}
	updates := len(fake.updated())
	conf.IP.DisableIPv6 = true
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	ttWaitUntil(test, "the entry to take the helper back", func() bool { return len(fake.updated()) >= updates+2 })
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" })
	got := fake.updated()[updates:]
	if !isBlock(got[0]) || !captures(got[1]) {
		test.Fatalf("updates of the helper as the entry restarted = %+v, want the block then the capture", got)
	}
	if runs, _, _ := fake.counts(); runs != 1 {
		test.Fatalf("the packet filter ran %d times, want one helper throughout", runs)
	}

	// A helper that dies has the block start anew, which the entry takes as it starts again.
	captureRetryFirst, captureRetryMax = 200*time.Millisecond, 200*time.Millisecond
	fake.fail <- errors.New("tt helper died")
	ttWaitUntil(test, "the block to start again", func() bool { runs, _, _ := fake.counts(); return runs == 2 })
	if block := fake.request(1); !isBlock(block) {
		test.Fatalf("the packet filter opened again with %+v, want the block", block)
	}
	ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" && !status.Fuse.Block.Blocking
	})
	if got := fake.updated(); !captures(got[len(got)-1]) {
		test.Fatalf("the entry took the block with %+v, want its capture", got[len(got)-1])
	}

	// Turning the entry off closes the helper.
	if err := app.selectTPROXY(""); err != nil {
		test.Fatal(err)
	}
	ttWaitUntil(test, "the helper to close", func() bool { return fake.servingNow() == 0 })
	if status := app.Status(); status.Fuse.Block.Blocking {
		test.Fatalf("fuse with the entry off = %+v, want it blocking nothing", status.Fuse)
	}
}

func TestTPROXYWithoutFuseClosesItsHelper(test *testing.T) {
	ttFastRetries(test)
	fake := &ttTPROXY{}
	app := ttNewTPROXYApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}, fake)
	ttStart(test, app)
	if err := app.selectTPROXY("alpha"); err != nil {
		test.Fatal(err)
	}
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].TProxy == "tt-pf" })
	if err := app.selectTPROXY(""); err != nil {
		test.Fatal(err)
	}
	ttWaitUntil(test, "the helper to close", func() bool { return fake.servingNow() == 0 })
	if updates := fake.updated(); len(updates) != 0 {
		test.Fatalf("the helper took %+v, want no block without the fuse", updates)
	}
}

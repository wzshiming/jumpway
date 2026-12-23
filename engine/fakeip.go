package engine

import (
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/fakeip"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/permuteproxy"
)

// liveFakeIP is the pool of the fake addresses of a running capture, and the rules the flows to them are decided by,
// which follow the rules of the capture as an update changes them, see fakeip.Rules.
type liveFakeIP struct {
	pool  *fakeip.Pool
	rules atomic.Pointer[rule.Matcher]
	// next returns the rules of the TUN that runs beside a TPROXY capture with the same pool, see tunproxy.FakeIP.Next;
	// nil for the TUN.
	next func() *rule.Matcher
}

// sharedFakeIP is the pool the captures that run share, so that the TUN and the TPROXY capture that run side by side
// answer the queries each captures with the addresses of the same pool, and serve the flows to them alike.
type sharedFakeIP struct {
	mu   sync.Mutex
	pool *fakeip.Pool
	// ranges are those of pool, and refs the captures that hold it.
	ranges []netip.Prefix
	refs   int
	// tun is the TUN capture's, while it runs: what a TPROXY capture lets through of the flows to the fake addresses,
	// which it takes first whatever its rules, the TUN would take next.
	tun *liveFakeIP
}

// tunRules are the rules the TUN that holds pool decides the flows to its fake addresses by; nil when none runs.
func (s *sharedFakeIP) tunRules(pool *fakeip.Pool) *rule.Matcher {
	s.mu.Lock()
	tun := s.tun
	s.mu.Unlock()
	if tun == nil || tun.pool != pool {
		return nil
	}
	return tun.rules.Load()
}

// openFakeIP opens the pool of the fake addresses of the capture of kind and policy, whose flows to them rules and sets
// decide, or takes the one of the same ranges an earlier or another capture opened, so that a client that holds an
// address of it, in its cache or a connection, reaches the same domain across a restart or a change of the mode; and
// has the dials of every rule translate its addresses. nil when policy gives none.
func (e *Engine) openFakeIP(kind captureKind, policy rulePolicy, rules []rule.Rule, sets rule.Sets) (*liveFakeIP, error) {
	if len(policy.fakeRanges) == 0 {
		return nil, nil
	}
	shared := &e.sharedFake
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if shared.pool == nil || !slices.Equal(shared.ranges, policy.fakeRanges) {
		pool, err := fakeip.New(policy.fakeRanges, policy.fakeFilter)
		if err != nil {
			return nil, err
		}
		// A capture that holds a pool of other ranges, of a config of before, keeps it until it stops.
		shared.pool, shared.ranges, shared.refs = pool, slices.Clone(policy.fakeRanges), 0
	} else {
		shared.pool.SetFilter(policy.fakeFilter)
	}
	shared.refs++
	f := &liveFakeIP{pool: shared.pool}
	f.set(rules, sets)
	if kind.mode == config.CaptureTUN {
		shared.tun = f
	} else {
		f.next = func() *rule.Matcher { return shared.tunRules(f.pool) }
	}
	e.fakeIP.Store(shared.pool)
	return f, nil
}

// closeFakeIP lets go of the pool of f. Once no capture holds it, it is kept, and the dials of the rules go on
// translating its addresses, for the capture that starts next, unless the engine stops or the fake ranges of the
// config are no longer its own, see dropIdleFakeIP.
func (e *Engine) closeFakeIP(f *liveFakeIP) {
	if f == nil {
		return
	}
	e.mu.Lock()
	ranges := e.fakeRanges
	e.mu.Unlock()
	shared := &e.sharedFake
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if shared.tun == f {
		shared.tun = nil
	}
	if shared.pool != f.pool {
		e.fakeIP.CompareAndSwap(f.pool, nil)
		return
	}
	if shared.refs--; shared.refs <= 0 {
		shared.refs = 0
		if e.halted.Load() || !slices.Equal(shared.ranges, ranges) {
			e.dropFakeIPLocked()
		}
	}
}

// dropIdleFakeIP drops the pool no capture holds unless ranges, the fake ranges of the config, are its own.
func (e *Engine) dropIdleFakeIP(ranges []netip.Prefix) {
	shared := &e.sharedFake
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if shared.pool != nil && shared.refs == 0 && !slices.Equal(shared.ranges, ranges) {
		e.dropFakeIPLocked()
	}
}

// dropFakeIPLocked drops the shared pool, whose addresses the dials of the rules then leave as they are; shared.mu is
// held.
func (e *Engine) dropFakeIPLocked() {
	shared := &e.sharedFake
	e.fakeIP.CompareAndSwap(shared.pool, nil)
	shared.pool, shared.ranges, shared.refs = nil, nil, 0
}

// set decides the flows to the fake addresses of f by rules and sets, those of its capture; a nil f does nothing.
func (f *liveFakeIP) set(rules []rule.Rule, sets rule.Sets) {
	if f != nil {
		f.rules.Store(rule.NewMatcher(fakeip.Rules(rules), sets))
	}
}

// options are the fake addresses of f as a capture serves them, the flows the rules let through relayed with direct
// and directUDP; none for a nil f.
func (f *liveFakeIP) options(direct netflow.Dialer, directUDP netflow.PacketListener) tunproxy.FakeIP {
	if f == nil {
		return tunproxy.FakeIP{}
	}
	return tunproxy.FakeIP{Pool: f.pool, Rules: f.rules.Load, Next: f.next, Direct: direct, DirectListenConfig: directUDP}
}

// fakeIPBase is base with its dials of tcp and udp to the fake addresses of the pool of the moment dialled to a real
// address of their domain, see fakeip.RealDialer: a program that resolves a name through the capture gets a fake
// address, which this machine, as a proxy client through a rule, may then dial. A base that is no localBase is left as it is.
func fakeIPBase(base permuteproxy.Network, pool func() *fakeip.Pool) permuteproxy.Network {
	local, ok := base.(localBase)
	if !ok {
		return base
	}
	local.dialer = fakeip.RealDialer(local.dialer, pool)
	return local
}

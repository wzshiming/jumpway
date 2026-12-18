package engine

import (
	"sync/atomic"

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
}

// openFakeIP opens the pool of the fake addresses of the capture of policy, whose flows to them rules and sets decide,
// and has the dials of every rule translate its addresses until closeFakeIP; nil when policy gives none.
func (e *Engine) openFakeIP(policy rulePolicy, rules []rule.Rule, sets rule.Sets) (*liveFakeIP, error) {
	if len(policy.fakeRanges) == 0 {
		return nil, nil
	}
	pool, err := fakeip.New(policy.fakeRanges, policy.fakeFilter)
	if err != nil {
		return nil, err
	}
	f := &liveFakeIP{pool: pool}
	f.set(rules, sets)
	e.fakeIP.Store(pool)
	return f, nil
}

// closeFakeIP has the dials of the rules leave the addresses of f, which its capture no longer serves, as they are.
func (e *Engine) closeFakeIP(f *liveFakeIP) {
	if f != nil {
		e.fakeIP.CompareAndSwap(f.pool, nil)
	}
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
	return tunproxy.FakeIP{Pool: f.pool, Rules: f.rules.Load, Direct: direct, DirectListenConfig: directUDP}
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

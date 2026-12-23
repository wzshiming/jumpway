package tunproxy

import (
	"context"
	"sync"

	"github.com/wzshiming/jumpway/fakeip"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/addrport"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/netflow/sniff"
)

// pool returns the Pool of f, for the translators of package fakeip.
func (f FakeIP) pool() *fakeip.Pool { return f.Pool }

// fakeIPHandler serves the flows to the fake addresses of its pool as the rules decide them by their domain, see
// FakeIP, and the other flows with other.
type fakeIPHandler struct {
	options FakeIP
	// captured serves the flows of the capture rules, direct those the rules let through, nil refusing them, and other
	// the flows to other addresses.
	captured, direct, other netflow.Handler

	sniffOnce sync.Once
	sniffer   *sniff.Handler
}

func newFakeIPHandler(options FakeIP, captured, other netflow.Handler) *fakeIPHandler {
	h := &fakeIPHandler{options: options, captured: captured, other: other}
	if options.Direct != nil && options.DirectListenConfig != nil {
		h.direct = DirectHandler(fakeip.RealDialer(options.Direct, options.pool), fakeip.PacketListener(options.DirectListenConfig, options.pool))
	}
	return h
}

// fakeTrafficKey is the key of the traffic of a flow being sniffed in its ctx, a fakeTraffic.
type fakeTrafficKey struct{}

// fakeTraffic is a flow to a fake address being sniffed: the rules it is decided by, those of Next, and its traffic
// but its protocol.
type fakeTraffic struct {
	m, next *rule.Matcher
	t       rule.Traffic
}

func (h *fakeIPHandler) ServeFlow(ctx context.Context, f netflow.Flow) {
	target := addrport.Unmap(f.Target())
	network := rule.Network(f.Network())
	if network != rule.TCP && network != rule.UDP || !h.options.Pool.Contains(target.Addr()) {
		h.other.ServeFlow(ctx, f)
		return
	}
	domain, ok := h.options.Pool.Domain(target.Addr())
	if !ok {
		// An address of an earlier run, or given to another domain since: its client is to ask for it again.
		f.Reject()
		return
	}
	ctx = netflow.WithDomain(ctx, domain)
	var m, next *rule.Matcher
	if h.options.Rules != nil {
		m = h.options.Rules()
	}
	if m == nil {
		h.captured.ServeFlow(ctx, f)
		return
	}
	if h.options.Next != nil {
		next = h.options.Next()
	}
	t := rule.Traffic{Network: network, Dst: target, Src: f.Client(), Domain: domain}
	if fakeip.SniffsProtocol(m) || next != nil && fakeip.SniffsProtocol(next) {
		h.sniff().ServeFlow(context.WithValue(ctx, fakeTrafficKey{}, fakeTraffic{m, next, t}), f)
		return
	}
	h.serve(ctx, f, m, next, t)
}

// serve serves f, of the traffic t, as the first rule of m that matches t decides, or else that of next: no rule
// lets it through.
func (h *fakeIPHandler) serve(ctx context.Context, f netflow.Flow, m, next *rule.Matcher, t rule.Traffic) {
	r, ok := m.First(t)
	if (!ok || r.Action == rule.Pass) && next != nil {
		r, ok = next.First(t)
	}
	switch {
	case ok && r.Action == rule.Reject:
		f.Reject()
	case ok && r.Action == rule.Capture:
		if r.Name != "" {
			ctx = rule.WithName(ctx, r.Name)
		}
		h.captured.ServeFlow(ctx, f)
	case h.direct != nil:
		h.direct.ServeFlow(ctx, f)
	default:
		f.Reject()
	}
}

// sniff returns the sniff.Handler that tells the protocol of a flow, then serves it by the rules with the domain of its
// fake address, which the domain the client sends, if any, does not replace.
func (h *fakeIPHandler) sniff() *sniff.Handler {
	h.sniffOnce.Do(func() {
		h.sniffer = &sniff.Handler{Timeout: h.options.SniffTimeout, Handler: netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) {
			s := ctx.Value(fakeTrafficKey{}).(fakeTraffic)
			s.t.Protocol = sniff.ProtocolOf(ctx)
			if s.t.Protocol == rule.AnyProtocol {
				// A flow that could not be read tells nothing either.
				s.t.Protocol = rule.Unknown
			}
			h.serve(netflow.WithDomain(ctx, s.t.Domain), f, s.m, s.next, s.t)
		})}
	})
	return h.sniffer
}

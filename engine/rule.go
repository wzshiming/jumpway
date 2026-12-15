package engine

import (
	"context"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/proxy"
)

// ruleRuntime is a running rule: its fingerprint tells whether a reload changed its definition, cancel stops it and
// done is closed once it exited.
type ruleRuntime struct {
	fingerprint string
	state       *ruleState
	cancel      context.CancelFunc
	done        chan struct{}
	// capture, unless nil, is the TUN or the TPROXY capture the rule serves.
	capture *liveCapture
}

// ruleState is what the engine knows of an enabled rule, running or not; Rule is its exported view.
type ruleState struct {
	name          string
	listenAddress string
	address       string
	tun           string
	// tproxy is the redirect backend while the rule's TPROXY half is up.
	tproxy  string
	target  string
	remote  bool
	virtual bool
	http    bool
	running bool
	attempt int
	err     error
}

// localProxy reports whether the rule is an HTTP proxy on this machine, usable as the system proxy.
func (r ruleState) localProxy() bool { return r.view().LocalProxy() }

// tunCapable reports whether the rule runs on this machine and so can serve the TUN or the TPROXY entry.
func (r ruleState) tunCapable() bool { return r.view().TUNCapable() }

// displayAddress is the bound address, or the configured one before the first bind, made dialable for local rules.
func (r ruleState) displayAddress() string { return r.view().DisplayAddress() }

func (r ruleState) view() Rule {
	return Rule{
		Name: r.name, ListenAddress: r.listenAddress, Address: r.address, Tun: r.tun, TProxy: r.tproxy, Target: r.target,
		Remote: r.remote, Virtual: r.virtual, HTTP: r.http, Running: r.running, Attempt: r.attempt, Err: r.err,
	}
}

// newRuleState is the state of rule before its first listen.
func newRuleState(rule config.Rule) *ruleState {
	address := rule.Listen.Address()
	return &ruleState{
		name:          rule.Name,
		listenAddress: address,
		address:       address,
		target:        rule.Forward.Target(),
		remote:        rule.Listen.Remote(),
		virtual:       rule.Listen.Virtual != "",
		http: rule.Forward.IsProxy() && slices.ContainsFunc(rule.Listen.Schemes(), func(protocol config.Protocol) bool {
			return protocol.Type == config.ProtocolHTTP
		}),
	}
}

// startRule registers the runtime of rule and serves it until the root context is cancelled.
// The returned channel yields the rule's first listen result; setup errors are delivered there too.
func (e *Engine) startRule(rule config.Rule, state *ruleState, fingerprint string, policy exit) <-chan error {
	ctx, cancel := context.WithCancel(e.root)
	done := make(chan struct{})
	var live *liveCapture
	if policy.tun || policy.tproxy {
		live = newLiveCapture(policy.plan)
	}
	e.runtimes[rule.Name] = &ruleRuntime{
		fingerprint: fingerprint,
		state:       state,
		cancel:      cancel,
		done:        done,
		capture:     live,
	}
	first := make(chan error, 1)
	report := e.ruleReporter(ctx, rule, state, first)
	built, err := e.buildRule(ctx, rule, policy)
	if err != nil {
		report(proxy.Event{Err: err})
		cancel()
		close(done)
		return first
	}
	capture := e.ruleCapture(rule, state, built.dialer, policy, live)
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		defer close(done)
		tcpCtx, stopTCP := context.WithCancel(ctx)
		defer stopTCP()
		tcpDone := make(chan struct{})
		// captures waits for the TUN or the TPROXY capture, whichever the rule serves.
		var captures sync.WaitGroup
		if capture != nil {
			captures.Go(func() { e.runCapture(ctx, cancel, rule.Name, capture, stopTCP, tcpDone, report) })
		}
		proxy.Serve(tcpCtx, built.listen, built.serve, report)
		close(tcpDone)
		captures.Wait()
	}()
	return first
}

// ruleCapture is the TUN or TPROXY capture rule serves, by policy, or nil if it serves neither. It runs on the actions
// worker so that replacing openTUN or runTPROXY between reloads cannot race.
func (e *Engine) ruleCapture(rule config.Rule, state *ruleState, dialer bridge.Dialer, policy exit, live *liveCapture) func(context.Context) error {
	if !policy.tun && !policy.tproxy {
		return nil
	}
	udpListen := newUDPListenConfig(rule, policy, dialer, e.metrics.Rule(rule.Name).WrapPacketConn, true)
	if policy.tun {
		open := e.openTUN
		return func(ctx context.Context) error {
			return e.serveTUN(ctx, open, rule, state, dialer, udpListen, policy, live)
		}
	}
	runTPROXY := e.runTPROXY
	return func(ctx context.Context) error {
		return e.serveTPROXY(ctx, runTPROXY, rule, state, dialer, udpListen, policy, live)
	}
}

// runCapture runs the capture of the named rule until it fails or ctx ends. A failure stops the rule's TCP half, with
// stopTCP, waits for tcpDone, reports the failure with its retry delay and cancels the rule.
func (e *Engine) runCapture(ctx context.Context, cancel context.CancelFunc, name string, capture func(context.Context) error, stopTCP context.CancelFunc, tcpDone <-chan struct{}, report func(proxy.Event)) {
	started := time.Now()
	err := capture(ctx)
	if ctx.Err() != nil {
		return
	}
	// The TCP half ends first so that a late listen event cannot mask the failure.
	stopTCP()
	<-tcpDone
	// A reload starts the rule again after the delay, unless the user declined the privileges or this
	// system cannot capture: then attempt 0, and nothing retries until the entry is re-selected or the
	// config reloaded.
	attempt, delay := e.retryCaptureAfter(name, err, time.Since(started))
	report(proxy.Event{Err: err, Attempt: attempt, Backoff: delay})
	cancel()
}

// ruleReporter records each listen event on state, logs it, and delivers the first one to first.
func (e *Engine) ruleReporter(ctx context.Context, rule config.Rule, state *ruleState, first chan<- error) func(proxy.Event) {
	target := rule.Forward.Target()
	var once sync.Once
	return func(event proxy.Event) {
		if ctx.Err() != nil && proxy.IsClosedConnError(event.Err) {
			return
		}
		e.mu.Lock()
		if event.Addr != nil {
			state.address = event.Addr.String()
			if !state.remote {
				state.address = formatAddress(state.address)
			}
			state.running, state.attempt, state.err = true, 0, nil
		} else {
			state.running, state.attempt, state.err = false, event.Attempt, event.Err
		}
		address := state.address
		e.mu.Unlock()
		if event.Addr != nil {
			if target == "" {
				log.Info(i18n.Listen(address), "rule", rule.Name)
			} else {
				log.Info(i18n.Listen(address), "rule", rule.Name, "target", target)
			}
		} else {
			logListenFailure(event.Err, address, event.Attempt, event.Backoff, "rule", rule.Name)
		}
		e.updateStatus()
		once.Do(func() { first <- event.Err })
	}
}

// logListenFailure logs the attempt-th failure in a row to listen on address, by whom keysAndValues name. Only the
// first failure of an outage alerts; retries stay in the log as warnings.
func logListenFailure(err error, address string, attempt int, backoff time.Duration, keysAndValues ...any) {
	if attempt <= 1 {
		log.Error(err, i18n.Listen(address), slices.Concat(keysAndValues, []any{"attempt", attempt, "backoff", backoff})...)
		return
	}
	log.Warn(i18n.Listen(address), slices.Concat([]any{"err", err}, keysAndValues, []any{"attempt", attempt, "backoff", backoff})...)
}

// builtRule is one rule assembled by buildRule: its entry listener, its connection handler and its outermost dialer.
type builtRule struct {
	listen func(context.Context) (net.Listener, error)
	serve  func(context.Context, net.Listener) error
	dialer bridge.Dialer
}

// buildRule assembles the entry listener, the connection handler and the outermost dialer of one rule.
func (e *Engine) buildRule(ctx context.Context, rule config.Rule, policy exit) (builtRule, error) {
	rs := e.metrics.Rule(rule.Name)
	listenConfig, err := proxy.NewListenConfig(ctx, policy.base, rule.Listen.Way, rs.HopWrapper(metrics.Listen))
	if err != nil {
		return builtRule{}, err
	}
	dialer, err := e.buildDialer(ctx, rule, rs, policy)
	if err != nil {
		return builtRule{}, err
	}
	listen := func(ctx context.Context) (net.Listener, error) {
		return listenConfig.Listen(ctx, "tcp", rule.Listen.Address())
	}
	if rule.Listen.Virtual != "" {
		listen = func(context.Context) (net.Listener, error) {
			return e.virtual.Listen(rule.Listen.Virtual)
		}
	}
	target := rule.Forward.Target()
	schemes := ruleSchemes(rule.Listen.Schemes())
	proxyDialer := dialer
	if target == "" && policy.udp.Mode != "" {
		// RunProxy takes each SOCKS5 UDP association's target socket from its dialer's ListenPacket.
		proxyDialer = proxy.PacketDialer{Dialer: dialer, ListenPacketConfig: newUDPListenConfig(rule, policy, dialer, rs.WrapPacketConn, false)}
	}
	serve := func(ctx context.Context, listener net.Listener) error {
		listener = rs.WrapListener(listener)
		if target == "" {
			return proxy.RunProxy(ctx, listener, proxyDialer, schemes)
		}
		return proxy.RunForward(ctx, listener, dialer, target)
	}
	return builtRule{listen: listen, serve: serve, dialer: dialer}, nil
}

// buildDialer is the exit side of a rule: the forward chain with retries, logging, no-proxy shunting and metrics.
// A nil rs, for a rule that is not running, leaves out the metrics.
func (e *Engine) buildDialer(ctx context.Context, rule config.Rule, rs *metrics.Rule, policy exit) (bridge.Dialer, error) {
	var hops proxy.HopWrapper
	if rs != nil {
		hops = rs.HopWrapper(metrics.Forward)
	}
	target := rule.Forward.Target()
	dialer := proxy.NewLogDialer(policy.base, func(ctx context.Context, network, address string) {
		log.Info(i18n.UseProxy(), "address", address, "rule", rule.Name)
	})
	if rule.Forward.Virtual != "" {
		dialer = virtualDialer{network: &e.virtual, name: rule.Forward.Virtual}
	}
	dialer, err := proxy.NewChainDialer(ctx, dialer, rule.Forward.Way, hops)
	if err != nil {
		return nil, err
	}
	if target == "" && len(rule.Forward.Way) > 0 {
		// chain.NewEnvDialer's shunts, direct through policy.base: its chain.Local would re-enter a TUN.
		if chain.OnlyProxy != nil {
			dialer = chain.NewShuntDialer(policy.base, dialer, chain.OnlyProxy)
		}
		if chain.NoProxy != nil {
			dialer = chain.NewShuntDialer(dialer, policy.base, chain.NoProxy)
		}
	}
	dialer = proxy.NewRetryDialer(dialer, proxy.DefaultDialRetries, proxy.DefaultDialBackoff, func(ctx context.Context, network, address string, attempt int, err error) {
		log.Info(i18n.Connect(), "proxy", true, "address", address, "rule", rule.Name, "attempt", attempt, "err", err)
	})
	dialer = proxy.NewLogDialer(dialer, func(ctx context.Context, network, address string) {
		log.Info(i18n.Connect(), "proxy", true, "address", address, "rule", rule.Name)
	})

	// Fixed targets must stay on their configured chain, including exit-node loopback addresses.
	if target == "" && len(policy.noProxy) != 0 {
		subDialer := proxy.NewLogDialer(policy.base, func(ctx context.Context, network, address string) {
			log.Info(i18n.Connect(), "proxy", false, "address", address, "rule", rule.Name)
		})
		dialer = chain.NewShuntDialer(dialer, subDialer, policy.matcher)
	}
	if rs == nil {
		return dialer, nil
	}
	return rs.WrapDialer(dialer), nil
}

// ruleSchemes are the proxy protocols a rule listens with.
func ruleSchemes(protocols []config.Protocol) []proxy.Scheme {
	schemes := make([]proxy.Scheme, len(protocols))
	for index, protocol := range protocols {
		schemes[index] = proxy.Scheme{Type: protocol.Type, User: protocol.User()}
	}
	return schemes
}

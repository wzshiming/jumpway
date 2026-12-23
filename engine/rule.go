package engine

import (
	"context"
	"errors"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/fakeip"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/proxy"
	"github.com/wzshiming/jumpway/resolver"
)

// ruleRuntime is a running rule: its fingerprint tells whether a reload changed its definition, cancel stops it and
// done is closed once it exited.
type ruleRuntime struct {
	fingerprint string
	state       *Rule
	cancel      context.CancelFunc
	done        chan struct{}
	// captures are the TUN and the TPROXY captures the rule serves, by mode, tun or tproxy.
	captures map[string]*liveCapture
}

// newRule is the state of rule before its first listen.
func newRule(rule config.Rule) *Rule {
	address := rule.Listen.Address()
	return &Rule{
		Name:          rule.Name,
		ListenAddress: address,
		Address:       address,
		Target:        rule.Forward.Target(),
		Remote:        rule.Listen.Remote(),
		Virtual:       rule.Listen.Virtual != "",
		HTTP: rule.Forward.IsProxy() && slices.ContainsFunc(rule.Listen.Schemes(), func(protocol config.Protocol) bool {
			return protocol.Type == config.ProtocolHTTP
		}),
		SOCKS: rule.Forward.IsProxy() && slices.ContainsFunc(rule.Listen.Schemes(), func(protocol config.Protocol) bool {
			return protocol.Type == config.ProtocolSOCKS5
		}),
	}
}

// startRule registers the runtime of rule and serves it until the root context is cancelled.
// The returned channel yields the rule's first listen result; setup errors are delivered there too.
func (e *Engine) startRule(rule config.Rule, state *Rule, fingerprint string, policy rulePolicy) <-chan error {
	ctx, cancel := context.WithCancel(e.root)
	done := make(chan struct{})
	var live map[string]*liveCapture
	if policy.carries {
		live = make(map[string]*liveCapture, len(policy.captures))
		for _, entry := range policy.captures {
			live[entry.kind.mode] = newLiveCapture(entry.plan)
		}
	}
	e.runtimes[rule.Name] = &ruleRuntime{
		fingerprint: fingerprint,
		state:       state,
		cancel:      cancel,
		done:        done,
		captures:    live,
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
	captures := e.ruleCaptures(rule, state, built.dialer, policy, live)
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		defer close(done)
		tcpCtx, stopTCP := context.WithCancel(ctx)
		defer stopTCP()
		tcpDone := make(chan struct{})
		// running waits for the TUN and the TPROXY captures the rule serves; the first to fail stops the rule.
		var running sync.WaitGroup
		var failed sync.Once
		for _, capture := range captures {
			running.Go(func() { e.runCapture(ctx, cancel, rule.Name, capture, stopTCP, tcpDone, report, &failed) })
		}
		proxy.Serve(tcpCtx, built.listen, built.serve, report)
		close(tcpDone)
		running.Wait()
	}()
	return first
}

// ruleCaptures are the TUN and the TPROXY captures rule serves, by policy, none if it serves neither. It runs on the
// actions worker so that replacing openTUN or runTPROXY between reloads cannot race.
func (e *Engine) ruleCaptures(rule config.Rule, state *Rule, dialer bridge.Dialer, policy rulePolicy, live map[string]*liveCapture) []func(context.Context) error {
	if !policy.carries {
		return nil
	}
	udpListen := newUDPListenConfig(rule, policy, dialer, accountPackets(e.metrics.Rule(rule.Name)), true)
	var captures []func(context.Context) error
	for _, entry := range policy.captures {
		forEntry, live := policy.forEntry(entry), live[entry.kind.mode]
		switch entry.kind.mode {
		case config.CaptureTUN:
			open := e.openTUN
			captures = append(captures, func(ctx context.Context) error {
				return e.serveTUN(ctx, open, rule, state, dialer, udpListen, forEntry, live)
			})
		case config.CaptureTPROXY:
			runTPROXY := e.runTPROXY
			captures = append(captures, func(ctx context.Context) error {
				return e.serveTPROXY(ctx, runTPROXY, rule, state, dialer, udpListen, forEntry, live)
			})
		}
	}
	return captures
}

// runCapture runs a capture of the named rule until it fails or ctx ends. The first failure of the captures of the
// rule, failed, stops the rule's TCP half, with stopTCP, waits for tcpDone, reports the failure with its retry delay
// and cancels the rule, which stops its other capture.
func (e *Engine) runCapture(ctx context.Context, cancel context.CancelFunc, name string, capture func(context.Context) error, stopTCP context.CancelFunc, tcpDone <-chan struct{}, report func(proxy.Event), failed *sync.Once) {
	started := time.Now()
	err := capture(ctx)
	if ctx.Err() != nil {
		return
	}
	first := false
	failed.Do(func() { first = true })
	if !first {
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
func (e *Engine) ruleReporter(ctx context.Context, rule config.Rule, state *Rule, first chan<- error) func(proxy.Event) {
	target := rule.Forward.Target()
	var once sync.Once
	return func(event proxy.Event) {
		if ctx.Err() != nil && proxy.IsClosedConnError(event.Err) {
			return
		}
		e.mu.Lock()
		if event.Addr != nil {
			state.Address = event.Addr.String()
			if !state.Remote {
				state.Address = formatAddress(state.Address)
			}
			state.Running, state.Attempt, state.Err = true, 0, nil
		} else {
			state.Running, state.Attempt, state.Err = false, event.Attempt, event.Err
		}
		address := state.Address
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
func (e *Engine) buildRule(ctx context.Context, rule config.Rule, policy rulePolicy) (builtRule, error) {
	rs := e.metrics.Rule(rule.Name)
	listenConfig, err := proxy.NewListenConfig(ctx, policy.base, rule.Listen.Way, rs.HopWrapper(metrics.Listen))
	if err != nil {
		return builtRule{}, err
	}
	dialer, err := e.buildDialer(ctx, rule, rs, policy, policy.dnsGroupOf(rule))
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
	if target == "" {
		// What a client of the listener sends first is sniffed where the routes need it, as a captured flow is.
		listened := e.sniffingDialer(dialer, rule.Forward.Routes)
		proxyDialer = listened
		if policy.udp.Mode != "" {
			// RunProxy takes each SOCKS5 UDP association's target socket from its dialer's ListenPacket.
			proxyDialer = proxy.PacketDialer{Dialer: listened, ListenPacketConfig: newUDPListenConfig(rule, policy, listened, accountPackets(rs), false)}
		}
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

// buildDialer is the exit side of a rule: the forward way with retries and logging, which the routes of a proxy rule
// fork, behind no-proxy shunting and metrics. A nil rs, for a rule that is not running, leaves out the metrics. A
// group, unless nil, resolves the domains of the targets dialled through the way, see buildWay: the rule's own clients
// have it resolve theirs, while what borrows the way of the rule, as the rule of a DNS does, dials its targets as they
// are.
func (e *Engine) buildDialer(ctx context.Context, rule config.Rule, rs *metrics.Rule, policy rulePolicy, group *dnsGroupWay) (bridge.Dialer, error) {
	direct := proxy.NewLogDialer(policy.base, func(ctx context.Context, network, address string) {
		log.Info(i18n.Connect(), "proxy", false, "address", address, "rule", rule.Name)
	})
	dialer, err := e.buildWay(ctx, rule, rs, policy, direct, group)
	if err != nil {
		return nil, err
	}
	// Fixed targets must stay on their configured chain, including exit-node loopback addresses. Before the routes:
	// what no_proxy names leaves from this machine whatever they say.
	if rule.Forward.Target() == "" && len(policy.noProxy) != 0 {
		dialer = chain.NewShuntDialer(dialer, direct, policy.matcher)
	}
	// A client that resolved its target through the capture, as many a SOCKS5 client does, asks for a fake address,
	// which only this machine can turn back into the domain.
	dialer = fakeip.DomainDialer(dialer, e.fakeIP.Load)
	if rs == nil {
		return dialer, nil
	}
	return rs.WrapDialer(dialer), nil
}

// buildWay is the forward way of rule as a dialer: its chain, with retries and logging, the traffic of its hops
// counted in rs unless nil. The routes of a proxy rule fork it: each connection then takes the path they give it
// through the tree of the way and of the ways of the routes, whose hops share those before them, through direct, or
// none. A group, unless nil, resolves the domains of the targets dialled through the hops of the tree, those the
// shunts of the environment leave to them, after the routes chose their path: the routes match a connection by its
// domain, and the hops it then leaves through are asked for the addresses in its place. What leaves through direct is
// dialled as it is.
func (e *Engine) buildWay(ctx context.Context, rule config.Rule, rs *metrics.Rule, policy rulePolicy, direct bridge.Dialer, group *dnsGroupWay) (bridge.Dialer, error) {
	base := proxy.NewLogDialer(policy.base, func(ctx context.Context, network, address string) {
		log.Info(i18n.UseProxy(), "address", address, "rule", rule.Name)
	})
	if rule.Forward.Virtual != "" {
		base = virtualDialer{network: &e.virtual, name: rule.Forward.Virtual}
	}
	builder := &wayBuilder{ctx: ctx, base: base, direct: direct, epoch: &e.captureEpoch}
	builder.rule = func(name string) (bridge.Dialer, error) {
		routed, ok := e.routedRule(name)
		if !ok {
			return nil, errors.New("is not a rule")
		}
		// Its connections counted where its own are.
		return e.buildDialer(ctx, routed, e.metrics.Rule(routed.Name), policy, policy.dnsGroupOf(routed))
	}
	if rs != nil {
		builder.hops = rs.HopWrapper(metrics.Forward)
	}
	// The resolver of a group that does not ask through the way that leaves, which the ways of the tree share.
	var shared *resolver.Resolver
	builder.finish = func(dialer bridge.Dialer, exit int, hops bool) (bridge.Dialer, error) {
		if group != nil {
			groupResolver := shared
			if groupResolver == nil {
				var err error
				// The queries that go through the way leave where its connections do.
				if groupResolver, err = e.dnsGroupResolver(ctx, rule, rs, policy, *group, exitDialer{Dialer: dialer, exit: exit}); err != nil {
					return nil, err
				}
				if !group.through(rule) {
					shared = groupResolver
				}
			}
			dialer = resolver.Dialer(dialer, groupResolver)
		}
		if rule.Forward.Target() == "" && hops {
			// chain.NewEnvDialer's shunts, direct through policy.base: its chain.Local would re-enter a TUN.
			if chain.OnlyProxy != nil {
				dialer = chain.NewShuntDialer(policy.base, dialer, chain.OnlyProxy)
			}
			if chain.NoProxy != nil {
				dialer = chain.NewShuntDialer(dialer, policy.base, chain.NoProxy)
			}
		}
		dialer = proxy.NewRetryDialer(dialer, proxy.DefaultDialRetries, proxy.DefaultDialBackoff, func(ctx context.Context, network, address string, attempt int, err error) {
			log.Info(i18n.Connect(), "proxy", true, "address", address, "attempt", attempt, "err", err, "rule", rule.Name)
		})
		return proxy.NewLogDialer(dialer, func(ctx context.Context, network, address string) {
			log.Info(i18n.Connect(), "proxy", true, "address", address, "rule", rule.Name)
		}), nil
	}
	trunk, own, exit, err := builder.way(base, -1, false, rule.Forward.Way)
	if err != nil {
		return nil, err
	}
	if rule.Forward.Target() != "" || len(rule.Forward.Routes) == 0 {
		return own, nil
	}
	root, err := forkOf(rule.Forward.Routes, nil)
	if err != nil {
		return nil, err
	}
	root.leave, root.exit = own, exit
	if err := builder.fork(root, rule.Forward.Routes, trunk, exit, len(rule.Forward.Way) != 0); err != nil {
		return nil, err
	}
	return &treeDialer{rule: rule.Name, env: e.routeEnv(), root: root}, nil
}

// ruleSchemes are the proxy protocols a rule listens with.
func ruleSchemes(protocols []config.Protocol) []proxy.Scheme {
	schemes := make([]proxy.Scheme, len(protocols))
	for index, protocol := range protocols {
		schemes[index] = proxy.Scheme{Type: protocol.Type, User: protocol.User()}
	}
	return schemes
}

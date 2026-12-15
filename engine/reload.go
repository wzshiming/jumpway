package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/hostmatcher"
	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/permuteproxy"
)

// firstEventTimeout bounds how long reload waits for new rules to report their first listen result.
const firstEventTimeout = 2 * time.Second

// exit is the outbound policy of one rule in a reload: the no-proxy list, its matcher, the first-hop base dialer, the
// destinations a TUN captures, how direct UDP leaves while a capture runs, and whether the rule serves the TUN or the TPROXY entry.
type exit struct {
	noProxy []string
	matcher hostmatcher.Matcher
	base    permuteproxy.Network
	// routes, unless nil, returns the destinations the TUN captures as they are now.
	routes func() netset.Prefixes
	// plan is what the capture the rule serves takes, see capturePlan.
	plan capturePlan
	// packet, unless nil, opens direct UDP sockets in place of newDirectUDP(routes).
	packet netflow.PacketListener
	// udp is how the TUN or TPROXY entry carries the UDP it captures and, once its mode is set, every SOCKS5 listener its associations.
	udp config.UDP
	// dns is how the TUN or TPROXY entry serves the DNS queries it captures, and dnsRule the rule dns.rule names, if any.
	dns     config.DNS
	dnsRule *config.Rule
	// ip is the IP families the traffic the TUN or TPROXY entry captures uses.
	ip config.IP
	// route, unless nil, decides where the proxy rules send what they dial.
	route *routePlan
	// liveRoute, unless nil, takes the routes of the rule being built, for reloads to change them in place.
	liveRoute *liveRoute
	// dnsRoute, unless nil, takes the routes of dns.rule for the DNS queries of the capture the rule being built
	// carries, for reloads to change them in place as those of the rule.
	dnsRoute *liveRoute
	tun      bool
	tproxy   bool
}

// reload applies the stored config: it restarts the rules whose definition changed, leaves the
// others running, and reports the first listen error of every started rule. Only the actions
// worker calls it, so a.runtimes needs no lock.
func (a *Engine) reload() error {
	log.Info(i18n.ReloadConfig())
	conf, err := a.store.Load()
	if err == nil {
		err = config.Validate(conf)
	}
	if err != nil {
		return a.failReload(err)
	}
	a.mu.Lock()
	if a.root == nil {
		a.root, a.cancel = context.WithCancel(context.Background())
		a.runtimes = make(map[string]*ruleRuntime)
	}
	a.lastErr = nil
	a.mu.Unlock()

	a.listenWebUI(conf.WebUI.String())
	noProxy := conf.NoProxy.GetList(a.store.Dir())
	a.mu.Lock()
	a.noProxy = noProxy
	a.mu.Unlock()
	policy := exit{noProxy: noProxy, matcher: hostmatcher.NewMatcher(noProxy), base: directBase, udp: conf.UDP, dns: conf.DNS, ip: conf.IP, route: newRoutePlan(conf, noProxy)}
	if rule, ok := conf.DNSRule(); ok {
		policy.dnsRule = &rule
	}
	tunRule, tproxyRule := a.syncCapture(conf.Capture, conf.Rules)
	captureRule, captureMode, label := "", "", ""
	var routes netset.Prefixes
	switch {
	case tunRule != "":
		policy.plan = tunPlan(noProxy, conf.TUN)
		routes = netset.PrefixesOf(policy.plan.tun.Routes...)
		// Until the TUN holds the new routes, the bypass keeps both the old and the new ones out of it.
		a.tunRoutes.store(a.tunRoutes.load().Union(routes))
		policy.routes = a.tunRoutes.load
		policy.base = bypassBase(policy.routes)
		captureRule, captureMode, label = tunRule, config.CaptureTUN, "TUN"
	case tproxyRule != "":
		policy.plan = tproxyPlan(noProxy, conf.TPROXY)
		policy.base, policy.packet = tproxyBase(&a.tproxyEscape)
		captureRule, captureMode, label = tproxyRule, config.CaptureTPROXY, "TPROXY"
	}
	enabled, fingerprints := enabledRules(conf.Rules, noProxy, conf.UDP, conf.DNS, conf.IP, captureRule, captureMode, captureSettings(captureMode, conf), func(rule config.Rule) string {
		return routeKey(policy.route, rule, rule.Name == captureRule)
	})
	if captureRule != "" {
		a.updateCapture(fingerprints, captureRule, label, policy.plan)
	}
	a.stopStaleRules(fingerprints)
	// The rules that keep running take the new routes in place.
	var routeFailures []error
	for _, rule := range enabled {
		runtime, ok := a.runtimes[rule.Name]
		if !ok {
			continue
		}
		if runtime.route != nil {
			if err := a.updateRoute(runtime.ctx, runtime.route, rule, policy); err != nil {
				routeFailures = append(routeFailures, fmt.Errorf("rule %q: %w", rule.Name, err))
			}
		}
		// A change of dns.rule itself restarts the rule carrying the capture: the routes of the same rule are left.
		if runtime.dnsRoute != nil && policy.dnsRule != nil {
			if err := a.updateRoute(runtime.ctx, runtime.dnsRoute, *policy.dnsRule, policy); err != nil {
				routeFailures = append(routeFailures, fmt.Errorf("rule %q: dns.rule %q: %w", rule.Name, policy.dnsRule.Name, err))
			}
		}
	}
	a.tunRoutes.store(routes)
	rules := a.syncRuleStates(enabled, tunRule, tunAddresses(conf.TUN))

	timer := time.NewTimer(firstEventTimeout)
	defer timer.Stop()
	firsts := make([]<-chan error, len(enabled))
	for index, rule := range enabled {
		if _, ok := a.runtimes[rule.Name]; ok {
			continue
		}
		rulePolicy := policy
		rulePolicy.tun = rule.Name == tunRule
		rulePolicy.tproxy = rule.Name == tproxyRule
		firsts[index] = a.startRule(rule, rules[index], fingerprints[rule.Name], rulePolicy)
	}
	failures := append(routeFailures, collectFirstErrors(enabled, firsts, timer.C)...)
	if err := a.configureGeo(conf, policy); err != nil {
		failures = append(failures, err)
	}

	a.mu.Lock()
	webErr := a.webErr
	a.mu.Unlock()
	if webErr != nil {
		failures = append(failures, fmt.Errorf("web_ui: %w", webErr))
	}
	if err := a.refresh(); err != nil {
		failures = append(failures, err)
	}
	a.updateStatus()
	return errors.Join(failures...)
}

// configError marks a reload that applied nothing because the stored config failed to load or validate.
type configError struct{ error }

func (e configError) Unwrap() error { return e.error }

// failReload records a config error and tells the observer while the previous rules keep running.
func (a *Engine) failReload(err error) error {
	log.Error(err, i18n.ReloadConfig())
	a.mu.Lock()
	a.lastErr = err
	a.mu.Unlock()
	if refreshErr := a.refresh(); refreshErr != nil {
		err = errors.Join(err, refreshErr)
	}
	a.updateStatus()
	return configError{err}
}

// enabledRules drops disabled rules and fingerprints the rest; proxy rules fold in the no-proxy
// list, what of the routes they cannot change in place, routeKey, and the udp options (their SOCKS5 listeners follow them) so that changing either restarts them too, and with a TUN or TPROXY rule (captureRule, of
// captureMode "tun" or "tproxy") selected every rule also folds in the mode, and the selected rule a marker of its mode
// with the settings of the capture that it cannot change while it runs, captureSettings. What the capture changes in
// place, its routes and rules, see capturePlan, restarts no rule: the bypass of every rule follows the routes.
func enabledRules(rules []config.Rule, noProxy []string, udp config.UDP, dns config.DNS, ip config.IP, captureRule, captureMode, captureSettings string, routeKey func(config.Rule) string) ([]config.Rule, map[string]string) {
	capture := captureRule != ""
	enabled := make([]config.Rule, 0, len(rules))
	fingerprints := make(map[string]string, len(rules))
	noProxyJSON, _ := json.Marshal(noProxy)
	udpJSON, _ := json.Marshal(udp)
	// The DNS queries go through the way of the rule dns.rule names, which changes with it.
	var dnsForward *config.Forward
	for _, rule := range rules {
		if dns.Rule != "" && rule.Name == dns.Rule {
			dnsForward = &rule.Forward
		}
	}
	dnsJSON, _ := json.Marshal(struct {
		DNS        config.DNS
		DNSForward *config.Forward
		IP         config.IP
	}{dns, dnsForward, ip})
	for _, rule := range rules {
		if rule.Disabled {
			continue
		}
		enabled = append(enabled, rule)
		ruleJSON, _ := json.Marshal(rule)
		fingerprint := string(ruleJSON)
		if rule.Forward.IsProxy() {
			fingerprint += string(noProxyJSON)
			if routeKey != nil {
				fingerprint += routeKey(rule)
			}
		}
		if rule.Forward.IsProxy() || rule.Name == captureRule {
			fingerprint += string(udpJSON)
		}
		if capture {
			fingerprint += captureMode
		}
		if rule.Name == captureRule {
			// The rule carrying the capture opens it with its settings and serves its UDP and DNS queries, by the IP families.
			fingerprint += captureMode + captureSettings + string(dnsJSON)
		}
		fingerprints[rule.Name] = fingerprint
	}
	return enabled, fingerprints
}

// stopStaleRules cancels every runtime whose rule vanished, changed or is not running, and waits for it to exit.
func (a *Engine) stopStaleRules(fingerprints map[string]string) {
	var stopped []*ruleRuntime
	for name, runtime := range a.runtimes {
		a.mu.Lock()
		running := runtime.state.running
		a.mu.Unlock()
		if fingerprint, ok := fingerprints[name]; ok && fingerprint == runtime.fingerprint && running {
			continue
		}
		runtime.cancel()
		stopped = append(stopped, runtime)
		delete(a.runtimes, name)
	}
	for _, runtime := range stopped {
		<-runtime.done
	}
}

// syncRuleStates publishes the state of every enabled rule, reusing the state of runtimes that survived.
func (a *Engine) syncRuleStates(enabled []config.Rule, tunRule string, addresses []netip.Prefix) []*ruleState {
	rules := make([]*ruleState, 0, len(enabled))
	for _, rule := range enabled {
		if runtime, ok := a.runtimes[rule.Name]; ok {
			rules = append(rules, runtime.state)
			continue
		}
		rules = append(rules, newRuleState(rule))
	}
	a.metrics.Sync(enabled, tunRule, addresses)
	a.mu.Lock()
	a.rules = rules
	a.mu.Unlock()
	return rules
}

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
func (a *Engine) startRule(rule config.Rule, state *ruleState, fingerprint string, policy exit) <-chan error {
	ctx, cancel := context.WithCancel(a.root)
	done := make(chan struct{})
	var live *liveCapture
	if policy.tun || policy.tproxy {
		live = newLiveCapture(policy.plan)
	}
	if rule.Forward.IsProxy() {
		policy.liveRoute = &liveRoute{}
	}
	// The capture opens later, as its authorization may wait for the user: the routes of dns.rule are taken now, so
	// that a reload meanwhile is not undone by the settings of this one.
	if (policy.tun || policy.tproxy) && policy.route != nil && !policy.dns.Direct && policy.dnsRule != nil && policy.dnsRule.Name != rule.Name {
		policy.dnsRoute = &liveRoute{}
		if err := a.updateRoute(ctx, policy.dnsRoute, *policy.dnsRule, policy); err != nil {
			log.Error(err, "dns.rule routes", "rule", rule.Name)
		}
	}
	a.runtimes[rule.Name] = &ruleRuntime{
		ctx:         ctx,
		route:       policy.liveRoute,
		dnsRoute:    policy.dnsRoute,
		fingerprint: fingerprint,
		state:       state,
		cancel:      cancel,
		done:        done,
		capture:     live,
	}
	first := make(chan error, 1)
	report := a.ruleReporter(ctx, rule, state, first)
	listen, serve, dialer, err := a.buildRule(ctx, rule, policy)
	var udpListen netflow.PacketListener
	if err == nil && (policy.tun || policy.tproxy) {
		udpListen = newUDPListenConfig(rule, policy, dialer, a.metrics.Rule(rule.Name).WrapPacketConn, true)
	}
	if err != nil {
		report(jumpway.Event{Err: err})
		cancel()
		close(done)
		return first
	}
	// Read on the actions worker so that replacing openTUN between reloads cannot race.
	open, runTPROXY := a.openTUN, a.runTPROXY
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer close(done)
		tcpCtx, stopTCP := context.WithCancel(ctx)
		defer stopTCP()
		tcpDone := make(chan struct{})
		var capture func() error
		switch {
		case policy.tun:
			capture = func() error { return a.serveTUN(ctx, open, rule, state, dialer, udpListen, policy, live) }
		case policy.tproxy:
			capture = func() error { return a.serveTPROXY(ctx, runTPROXY, rule, state, dialer, udpListen, policy, live) }
		}
		var tun sync.WaitGroup
		if capture != nil {
			tun.Go(func() {
				err := capture()
				if ctx.Err() != nil {
					return
				}
				// The TCP half ends first so that a late listen event cannot mask the failure.
				stopTCP()
				<-tcpDone
				// Attempt 0: nothing retries until the entry is re-selected or the config reloaded.
				report(jumpway.Event{Err: err, Attempt: 0})
				cancel()
			})
		}
		jumpway.Serve(tcpCtx, listen, serve, report)
		close(tcpDone)
		tun.Wait()
	}()
	return first
}

// ruleReporter records each listen event on state, logs it, and delivers the first one to first.
func (a *Engine) ruleReporter(ctx context.Context, rule config.Rule, state *ruleState, first chan<- error) func(jumpway.Event) {
	target := rule.Forward.Target()
	var once sync.Once
	return func(event jumpway.Event) {
		if ctx.Err() != nil && jumpway.IsClosedConnError(event.Err) {
			return
		}
		a.mu.Lock()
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
		a.mu.Unlock()
		if event.Addr != nil {
			if target == "" {
				log.Info(i18n.Listen(address), "rule", rule.Name)
			} else {
				log.Info(i18n.Listen(address), "rule", rule.Name, "target", target)
			}
		} else if event.Attempt <= 1 {
			log.Error(event.Err, i18n.Listen(address), "rule", rule.Name, "attempt", event.Attempt, "backoff", event.Backoff)
		} else {
			// Only the first failure of an outage alerts; retries stay in the log.
			log.Warn(i18n.Listen(address), "err", event.Err, "rule", rule.Name, "attempt", event.Attempt, "backoff", event.Backoff)
		}
		a.updateStatus()
		once.Do(func() { first <- event.Err })
	}
}

var runProxy = jumpway.RunProxy

// buildRule assembles the entry listener, the connection handler and the outermost dialer of one rule.
func (a *Engine) buildRule(ctx context.Context, rule config.Rule, policy exit) (listen func(context.Context) (net.Listener, error), serve func(context.Context, net.Listener) error, dialer bridge.Dialer, err error) {
	rs := a.metrics.Rule(rule.Name)
	listenConfig, err := jumpway.NewListenConfig(ctx, policy.base, rule.Listen.Way, rs.HopWrapper(metrics.Listen))
	if err != nil {
		return nil, nil, nil, err
	}
	dialer, err = a.buildDialer(ctx, rule, rs, policy)
	if err != nil {
		return nil, nil, nil, err
	}
	listen = func(ctx context.Context) (net.Listener, error) {
		return listenConfig.Listen(ctx, "tcp", rule.Listen.Address())
	}
	if rule.Listen.Virtual != "" {
		listen = func(context.Context) (net.Listener, error) {
			return a.virtual.Listen(rule.Listen.Virtual)
		}
	}
	target := rule.Forward.Target()
	schemes := ruleSchemes(rule.Listen.Schemes())
	proxyDialer := dialer
	if target == "" && policy.udp.Mode != "" {
		// RunProxy takes each SOCKS5 UDP association's target socket from its dialer's ListenPacket.
		proxyDialer = jumpway.PacketDialer{Dialer: dialer, ListenPacketConfig: newUDPListenConfig(rule, policy, dialer, rs.WrapPacketConn, false)}
	}
	serve = func(ctx context.Context, listener net.Listener) error {
		listener = rs.WrapListener(listener)
		if target == "" {
			return runProxy(ctx, listener, proxyDialer, schemes)
		}
		return jumpway.RunForward(ctx, listener, dialer, target)
	}
	return listen, serve, dialer, nil
}

// buildDialer is the exit side of a rule: the forward chain with retries, logging, no-proxy shunting and metrics.
// A nil rs, for a rule that is not running, leaves out the metrics.
func (a *Engine) buildDialer(ctx context.Context, rule config.Rule, rs *metrics.Rule, policy exit) (bridge.Dialer, error) {
	var hops jumpway.HopWrapper
	if rs != nil {
		hops = rs.HopWrapper(metrics.Forward)
	}
	target := rule.Forward.Target()
	dialer := jumpway.NewLogDialer(policy.base, func(ctx context.Context, network, address string) {
		log.Info(i18n.UseProxy(), "address", address, "rule", rule.Name)
	})
	if rule.Forward.Virtual != "" {
		dialer = virtualDialer{network: &a.virtual, name: rule.Forward.Virtual}
	}
	dialer, err := jumpway.NewChainDialer(ctx, dialer, rule.Forward.Way, hops)
	if err != nil {
		return nil, err
	}
	if target == "" && len(rule.Forward.Way) > 0 {
		// chain.NewEnvDialer's shunts, direct through policy.base: its chain.Local would re-enter a TUN.
		dialer = envShunts(dialer, policy.base)
	}
	dialer = jumpway.NewRetryDialer(dialer, jumpway.DefaultDialRetries, jumpway.DefaultDialBackoff, func(ctx context.Context, network, address string, attempt int, err error) {
		log.Info(i18n.Connect(), "proxy", true, "address", address, "rule", rule.Name, "attempt", attempt, "err", err)
	})
	dialer = jumpway.NewLogDialer(dialer, func(ctx context.Context, network, address string) {
		log.Info(i18n.Connect(), "proxy", true, "address", address, "rule", rule.Name)
	})

	// The routes choose, past no_proxy, between this way and the others; a reload changes them in place, see liveRoute.
	if target == "" && policy.route != nil {
		live := policy.liveRoute
		if live == nil {
			live = &liveRoute{}
		}
		// Routes taken already, as the startRule takes those of dns.rule, are a reload's to change.
		if live.state.Load() == nil {
			if err := a.updateRoute(ctx, live, rule, policy); err != nil {
				return nil, err
			}
		}
		dialer = &routeDialer{rule: rule.Name, live: live, proxy: dialer, direct: jumpway.NewLogDialer(policy.base, func(ctx context.Context, network, address string) {
			log.Info(i18n.Connect(), "proxy", false, "address", address, "rule", rule.Name)
		})}
	}

	// Fixed targets must stay on their configured chain, including exit-node loopback addresses.
	if target == "" && len(policy.noProxy) != 0 {
		subDialer := jumpway.NewLogDialer(policy.base, func(ctx context.Context, network, address string) {
			log.Info(i18n.Connect(), "proxy", false, "address", address, "rule", rule.Name)
		})
		dialer = chain.NewShuntDialer(dialer, subDialer, policy.matcher)
	}
	if rs == nil {
		return dialer, nil
	}
	return rs.WrapDialer(dialer), nil
}

func ruleSchemes(protocols []config.Protocol) []jumpway.Scheme {
	schemes := make([]jumpway.Scheme, len(protocols))
	for index, protocol := range protocols {
		schemes[index] = jumpway.Scheme{Type: protocol.Type, User: protocol.User()}
	}
	return schemes
}

// collectFirstErrors waits for each started rule's first listen result until deadline fires,
// after which only results already delivered are taken.
func collectFirstErrors(enabled []config.Rule, firsts []<-chan error, deadline <-chan time.Time) []error {
	var failures []error
	timedOut := false
	for index, first := range firsts {
		if first == nil {
			continue
		}
		var firstErr error
		if !timedOut {
			select {
			case firstErr = <-first:
			case <-deadline:
				timedOut = true
			}
		}
		if timedOut {
			select {
			case firstErr = <-first:
			default:
			}
		}
		if firstErr != nil {
			failures = append(failures, fmt.Errorf("rule %q: %w", enabled[index].Name, firstErr))
		}
	}
	return failures
}

// configureGeo points the resolver at the configured databases, cached under the config
// directory and downloaded through ip_location.download_rule. Unchanged settings keep the loaded
// databases; a changed download rule does not reload them either.
func (a *Engine) configureGeo(conf *config.Config, policy exit) error {
	a.geo.SetProxyHosts(conf.ProxyHosts())
	settings, err := conf.IPLocation.Settings(a.store.Dir())
	if err == nil {
		err = a.configureGeoDownload(conf, policy)
	}
	if err == nil {
		settings.Transport = a.geoDownload
		err = a.geo.Configure(settings)
	}
	if err != nil {
		return fmt.Errorf("ip_location: %w", err)
	}
	return nil
}

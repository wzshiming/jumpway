package supervisor

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/wzshiming/bored/client"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/probe"
	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/log"
)

// The probes of the diagnostics go out as the traffic of the runtime, whose captures leave its own connections alone: by
// proxies of it on loopback, one for each way out, with a password. The configuration has them from the first probe on,
// until none went through them for leaseFor.

// leaseFor is how long the proxies of the probes stay after the last use; a variable for the tests.
var leaseFor = 2 * time.Minute

// probeWait bounds how long a probe waits for its proxy.
const probeWait = 15 * time.Second

// leased counts the probes underway, and tells since when there are none.
type leased struct {
	mu    sync.Mutex
	users int
	since time.Time
}

// use counts a probe until ctx is done.
func (l *leased) use(ctx context.Context) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.since = time.Now()
	if ctx.Done() == nil {
		return
	}
	l.users++
	context.AfterFunc(ctx, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.users--
		l.since = time.Now()
	})
}

func (l *leased) expired() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.users == 0 && time.Since(l.since) > leaseFor
}

// ProbeVias implements api.Prober.
func (s *Supervisor) ProbeVias() api.ProbeVias {
	vias := api.ProbeVias{Rules: []string{}, Nodes: []string{}}
	conf := s.current().conf
	if conf == nil {
		return vias
	}
	for _, rule := range conf.Rules {
		if rule.Forward.IsProxy() {
			vias.Rules = append(vias.Rules, rule.Name)
		}
	}
	for _, node := range slices.Concat(conf.Nodes, conf.SSHNodes()) {
		vias.Nodes = append(vias.Nodes, node.Name)
	}
	return vias
}

// ProbeTransport implements api.Prober.
func (s *Supervisor) ProbeTransport(ctx context.Context, via api.ProbeVia) (http.RoundTripper, error) {
	proxy, err := s.probe(ctx, via, false)
	if err != nil {
		return nil, err
	}
	return proxy.Transport(), nil
}

// ProbePacket implements api.Prober.
func (s *Supervisor) ProbePacket(ctx context.Context, via api.ProbeVia) (net.PacketConn, error) {
	proxy, err := s.probe(ctx, via, true)
	if err != nil {
		return nil, err
	}
	return proxy.ListenPacket(ctx)
}

// checkVia fails for a via that is no way out of the configuration that runs.
func (s *Supervisor) checkVia(via api.ProbeVia) error {
	conf := s.current().conf
	if conf == nil {
		return errors.New("no config is applied yet")
	}
	switch {
	case via.Rule != "" && via.Node != "":
		return errors.New("give a rule or a node, only one of them")
	case via.Rule != "":
		rule, ok := conf.RuleNamed(via.Rule)
		if !ok {
			return fmt.Errorf("rule %q does not exist", via.Rule)
		}
		if !rule.Forward.IsProxy() {
			return fmt.Errorf("rule %q forwards a port to %s, it proxies nothing", via.Rule, rule.Forward.Target())
		}
	case via.Node != "":
		if _, ok := conf.NodeNamed(via.Node); !ok {
			return fmt.Errorf("node %q does not exist", via.Node)
		}
	}
	return nil
}

// probe is the proxy of the runtime that goes out via, for as long as ctx lasts, and a while longer.
func (s *Supervisor) probe(ctx context.Context, via api.ProbeVia, udp bool) (probe.Proxy, error) {
	if err := s.checkVia(via); err != nil {
		return probe.Proxy{}, err
	}
	waiting, cancel := context.WithTimeout(ctx, probeWait)
	defer cancel()
	s.leased.use(ctx)
	for {
		if s.work.TryLock() {
			proxy, err, ready := s.lease(via, udp)
			s.work.Unlock()
			if ready || err != nil {
				return proxy, err
			}
		}
		select {
		case <-waiting.Done():
			if err := ctx.Err(); err != nil {
				return probe.Proxy{}, err
			}
			return probe.Proxy{}, fmt.Errorf("%s: the runtime has no way for a test yet", via)
		case <-s.ctx.Done():
			return probe.Proxy{}, s.ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// lease is the proxy that goes out via once it is ready; it has the configuration have those of the probes, unless it does,
// as soon as no entry is starting, which would begin anew. work is held.
func (s *Supervisor) lease(via api.ProbeVia, udp bool) (_ probe.Proxy, err error, ready bool) {
	view := s.current()
	if view.live == nil || view.names == nil {
		return probe.Proxy{}, nil, false
	}
	entries := s.ask(view.live)
	rule, _ := view.conf.RuleNamed(via.Rule)
	if s.probes == nil || udp && !s.probes.UDP || rule.Disabled && !s.probes.Disabled[rule.Name] {
		if starting(entries) {
			return probe.Proxy{}, nil, false
		}
		before := s.probes
		if s.probes == nil {
			secret := make([]byte, 32)
			// It never fails.
			_, _ = rand.Read(secret)
			s.probes = &translate.Probes{Username: "probe", Password: base64.RawURLEncoding.EncodeToString(secret)}
		} else {
			s.probes = &translate.Probes{Username: before.Username, Password: before.Password, UDP: before.UDP, Disabled: maps.Clone(before.Disabled)}
		}
		s.probes.UDP = s.probes.UDP || udp
		if rule.Disabled {
			if s.probes.Disabled == nil {
				s.probes.Disabled = map[string]bool{}
			}
			s.probes.Disabled[rule.Name] = true
		}
		// What fails of the rest, as it did before, is no reason not to test.
		if err := s.run(view.conf, s.how); err != nil && s.current().live == nil {
			s.probes = before
			return probe.Proxy{}, err, false
		}
		view = s.current()
		entries = view.entries
	}
	for _, entry := range entries {
		if of, ok := view.names.Entry(entry.Name); ok && of.Kind == translate.KindProbe && of.Via == via {
			if entry.Running {
				return probe.Proxy{Address: entry.Address, Username: s.probes.Username, Password: s.probes.Password}, nil, true
			}
			if entry.Error != "" {
				return probe.Proxy{}, fmt.Errorf("%s: %s", via, view.names.Error(entry.Error)), false
			}
		}
	}
	return probe.Proxy{}, nil, false
}

// starting tells whether one of entries neither runs nor failed yet, or whether they are not known.
func starting(entries []client.Rule) bool {
	return entries == nil || slices.ContainsFunc(entries, func(e client.Rule) bool { return !e.Running && e.Error == "" })
}

// expireLease takes the proxies of the probes away once nothing needs them any more.
func (s *Supervisor) expireLease() {
	if !s.leased.expired() || !s.work.TryLock() {
		return
	}
	defer s.work.Unlock()
	view := s.current()
	if s.probes == nil || view.live == nil || view.names == nil || starting(view.entries) {
		return
	}
	s.probes = nil
	if err := s.run(view.conf, s.how); err != nil {
		log.Info("Take the proxies of the tests away", "err", err)
	}
}

// dropLease takes the proxies of the probes away as the app leaves the runtime, which it does not wait for.
func (s *Supervisor) dropLease() {
	s.work.Lock()
	defer s.work.Unlock()
	view := s.current()
	if s.probes == nil || view.live == nil || view.names == nil {
		return
	}
	s.probes = nil
	options := s.translation(view.conf, s.how)
	generated, _, err := translate.Config(view.conf, options)
	var hash string
	if err == nil {
		hash, err = s.generate(generated)
	}
	if err == nil {
		s.keepApplied(view.conf, hash)
	}
	if err == nil {
		err = s.place.nudge(context.Background(), s.how.elevated)
	}
	if err != nil {
		log.Warn("Take the proxies of the tests away", "err", err)
	}
}

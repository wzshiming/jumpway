package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/wzshiming/bored/client"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/lists"
	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings/config"
)

const (
	// The runtime is asked for its state every pollInterval, and every eagerInterval for eagerFor after it was told
	// something.
	pollInterval  = time.Second
	eagerInterval = 100 * time.Millisecond
	eagerFor      = 2 * time.Second
	// formatInterval is how often it is asked for the formats it told of the lists that name none.
	formatInterval = 5 * time.Second
)

// Snapshot is the state of the runtime as it last told. Without one, no rule runs, and while one is started for a
// capture, that is selected already.
func (s *Supervisor) Snapshot() api.Snapshot { return s.current().snapshot() }

func (v view) snapshot() api.Snapshot {
	if v.conf == nil {
		return api.Snapshot{}
	}
	snapshot := snapshotOf(v.conf, v.names, v.entries, v.down)
	snapshot.TUNRule, snapshot.TPROXYRule, snapshot.NoProxy = v.tunRule, v.tproxyRule, v.noProxy
	if v.denied != nil && v.down == nil {
		for i := range snapshot.Rules {
			if rule := &snapshot.Rules[i]; rule.Name == snapshot.TransparentRule() {
				rule.Err = errors.Join(rule.Err, v.denied)
			}
		}
	}
	return snapshot
}

// snapshotOf is the state of the rules of conf by entries, those of the runtime, whose names names has. The error of a
// capture is that of the rule that carries it. While the runtime is down no rule runs, and that is why.
func snapshotOf(conf *config.Config, names *translate.Names, entries []client.Rule, down error) api.Snapshot {
	var snapshot api.Snapshot
	at := map[string]int{}
	for _, rule := range conf.Rules {
		if rule.Disabled {
			continue
		}
		serves := func(protocol string) bool {
			return rule.Forward.IsProxy() && slices.ContainsFunc(rule.Listen.Schemes(), func(p config.Protocol) bool { return p.Type == protocol })
		}
		address := rule.Listen.Address()
		at[rule.Name] = len(snapshot.Rules)
		snapshot.Rules = append(snapshot.Rules, api.Rule{
			Name: rule.Name, ListenAddress: address, Address: address, Target: rule.Forward.Target(),
			Remote: rule.Listen.Remote(), Virtual: rule.Listen.Virtual != "",
			HTTP: serves(config.ProtocolHTTP), SOCKS: serves(config.ProtocolSOCKS5), Err: down,
		})
	}
	if down != nil || names == nil {
		return snapshot
	}
	for _, entry := range entries {
		of, ok := names.Entry(entry.Name)
		i, enabled := at[of.Rule]
		if !ok || !enabled || of.Kind == translate.KindProbe {
			continue
		}
		rule := &snapshot.Rules[i]
		var err error
		if entry.Error != "" {
			err = errors.New(names.Error(entry.Error))
		}
		switch of.Kind {
		case translate.KindTUN, translate.KindTPROXY:
			if entry.Running {
				rule.Tun, rule.TProxy = rule.Tun+entry.TUN, rule.TProxy+entry.TPROXY
			}
			if err != nil {
				rule.Err = errors.Join(rule.Err, captureError{entry.Name, err})
			}
		default:
			if entry.Address != "" {
				rule.Address = entry.Address
			}
			rule.Running, rule.Attempt = entry.Running, entry.Attempt
			rule.Err = errors.Join(err, rule.Err)
		}
	}
	return snapshot
}

// captureError is why the capture name does not run.
type captureError struct {
	name string
	error
}

func (e captureError) Error() string { return e.name + ": " + e.error.Error() }

// changed tells the observer when what Snapshot reports changed since it was told.
func (s *Supervisor) changed() {
	s.mu.Lock()
	snapshot := s.snapshot()
	changed := !sameSnapshot(s.shown, snapshot)
	s.shown = snapshot
	s.mu.Unlock()
	if changed {
		s.options.Observer.StatusChanged()
	}
}

func sameSnapshot(a, b api.Snapshot) bool {
	text := func(err error) string {
		if err == nil {
			return ""
		}
		return err.Error()
	}
	same := slices.EqualFunc(a.Rules, b.Rules, func(a, b api.Rule) bool {
		if text(a.Err) != text(b.Err) {
			return false
		}
		a.Err, b.Err = nil, nil
		return a == b
	})
	a.Rules, b.Rules = nil, nil
	return same && reflect.DeepEqual(a, b)
}

// follow sees to what the runtime does by itself, until the app stops or leaves it.
func (s *Supervisor) follow() {
	var formats time.Time
	found := map[string]bool{}
	var downloads string
	for {
		s.mu.Lock()
		wait := pollInterval
		if time.Now().Before(s.eager) {
			wait = eagerInterval
		}
		s.mu.Unlock()
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(wait):
		}
		// Whoever has it told the runtime to do something, and sees to it.
		if s.work.TryLock() {
			s.watch()
			s.followNoProxy(&downloads)
			s.work.Unlock()
		}
		l := s.current().live
		if l == nil {
			continue
		}
		s.ask(l)
		if time.Since(formats) >= formatInterval {
			formats = time.Now()
			s.detectFormats(l, found)
		}
		s.expireLease()
	}
}

// watch finds a runtime that ended, and the one the service manager started in its place. work is held.
func (s *Supervisor) watch() {
	view := s.current()
	if s.wanted == nil || view.names == nil || s.ctx.Err() != nil {
		return
	}
	now := s.place.look()
	if view.live != nil && now.held && now.pid == view.live.pid {
		return
	}
	if view.live != nil {
		err := errors.New("the runtime ended; the service that runs it starts it again")
		log.Error(err, "Run the rules")
		s.setDown(err)
	}
	if !now.serves() || !s.ours(now, s.how) {
		return
	}
	errs, unserved := s.problems(now.result)
	if unserved != nil {
		return
	}
	if s.serve(now) != nil {
		return
	}
	log.Info("The service started the runtime again", "pid", now.pid, "elevated", now.task.Elevated)
	s.options.Observer.Reapplied(errs)
}

// followNoProxy tells of the list of no_proxy again once the runtime downloaded some of it; before is what it found the
// last time. work is held.
func (s *Supervisor) followNoProxy(before *string) {
	view := s.current()
	if view.conf == nil || len(view.conf.NoProxy.URLs()) == 0 || s.ctx.Err() != nil {
		return
	}
	// Ahead of the files, for what comes meanwhile to be read the next time.
	now := stampOf(config.NoProxyCacheDir(s.options.Dir))
	if now == *before {
		return
	}
	*before = now
	noProxy := view.conf.NoProxy.GetList(s.options.Dir)
	if slices.Equal(noProxy, view.noProxy) {
		return
	}
	s.mu.Lock()
	s.noProxy = noProxy
	s.mu.Unlock()
	s.changed()
	s.options.Observer.Reapplied(nil)
}

// stampOf changes with the files of dir.
func stampOf(dir string) string {
	entries, _ := os.ReadDir(dir)
	var stamp strings.Builder
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil {
			fmt.Fprintln(&stamp, entry.Name(), info.Size(), info.ModTime().UnixNano())
		}
	}
	return stamp.String()
}

// ask asks l for the state of its entries.
func (s *Supervisor) ask(l *live) []client.Rule {
	ctx, cancel := context.WithTimeout(s.ctx, statusTimeout)
	defer cancel()
	status, err := l.client.Status(ctx)
	if err != nil {
		if s.ctx.Err() == nil && s.current().live == l && !l.silent.Swap(true) {
			log.Warn("Ask the runtime for its state", "pid", l.pid, "err", err)
		}
		return nil
	}
	l.silent.Store(false)
	entries := status.Rules
	for i := range entries {
		entries[i].Error = restore(l.files, entries[i].Error)
	}
	s.mu.Lock()
	if s.live == l {
		s.entries = entries
	}
	s.mu.Unlock()
	s.changed()
	return entries
}

// detectFormats tells the observer, once, of the formats that l told of the sources of the lists that name none; found
// are those it was told of.
func (s *Supervisor) detectFormats(l *live, found map[string]bool) {
	conf := s.current().conf
	if conf == nil {
		return
	}
	unnamed := func(source config.ListSource) bool { return source.Format == "" || source.Format == lists.FormatAuto }
	if !slices.ContainsFunc(conf.Lists, func(list config.List) bool { return slices.ContainsFunc(list.Sources, unnamed) }) {
		return
	}
	statuses := s.statuses(l, l.client.Lists)
	for _, list := range conf.Lists {
		i := slices.IndexFunc(statuses, func(status client.List) bool { return status.Name == list.Name })
		if i < 0 || len(statuses[i].Sources) != len(list.Sources) {
			continue
		}
		for j, source := range list.Sources {
			told := statuses[i].Sources[j]
			format := told.Format
			key := list.Name + "\n" + source.File + "\n" + source.URL
			// One without entries, as an empty file, may be of any format once it has some.
			if unnamed(source) && told.Entries != 0 && format != "" && format != lists.FormatAuto && !found[key] {
				found[key] = true
				s.options.Observer.ListFormatDetected(list.Name, j, source, format)
			}
		}
	}
}

// Package supervisor has a service run the runtime, a process of its own, which carries all the traffic: the app has it
// started, writes the configuration it generates of the settings and tells it to look again, by a signal, and asks it for
// its state, see package boredapi. The service manager, not the app, starts a runtime again that failed, see Keeper, and it
// then goes on with the configuration. They tell each other all else by files, see task and result.
//
// The runtime has no more privileges than the app, until the configuration has a rule carry the transparent proxy: it
// is then replaced with the privileged service, which has the administrator privileges the captures need, see package
// privileged, and replaced again once the transparent proxy is off. The connections of the rules end with each change,
// and their statistics begin anew.
//
// It does not end with the app: the next run finds the one that is left by its files, see Supervisor.Leave, and drives it
// unless it is of another build. Supervisor.Stop ends it.
package supervisor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/elevate"

	"github.com/wzshiming/bored/client"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/boredapi"
	"github.com/wzshiming/jumpway/app/explain"
	"github.com/wzshiming/jumpway/app/traffic"
	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
	"github.com/wzshiming/jumpway/settings/config"
)

// Observer is told what the runtime does by itself, and of what the Supervisor does.
type Observer interface {
	// StatusChanged follows every change of what Snapshot reports.
	StatusChanged()
	// Reapplied follows a configuration that was applied without an Apply, or by one that had returned, with its error.
	Reapplied(err error)
	// Stopped follows an end of the runtime that this app did not ask for and that is for good, as by `jumpway stop`.
	Stopped()
	// ListFormatDetected tells the format that the content of a source of the list name told, which names none.
	ListFormatDetected(name string, index int, source config.ListSource, format string)
}

// Options configure a Supervisor.
type Options struct {
	// Dir is the config directory.
	Dir string
	// Observer is told what the runtime does by itself, and of what the Supervisor does.
	Observer Observer
	// Privileged is the service that runs the runtime with administrator privileges when JumpWay has none; nil is that
	// of this machine.
	Privileged Privileged
	// Logs, unless it returns empty, is where the logs go, which those of the runtime go below.
	Logs func() string
}

// Privileged is privileged.Service.
type Privileged interface {
	// Prepare installs the service unless it is, which may put up the administrator prompt.
	Prepare(ctx context.Context) error
	// Dial connects to the service, which starts it.
	Dial(ctx context.Context) (net.Conn, error)
	// Pending tells whether the service runs, or will by itself.
	Pending() bool
}

const (
	// startTimeout bounds a call of the privileged service.
	startTimeout = 30 * time.Second
	// nudgeAgain is how long after it was told something the runtime is told again, if it did not answer.
	nudgeAgain = time.Second
	// stopTimeout is how long a runtime has to stop before the service manager ends it.
	stopTimeout = 15 * time.Second
	// maxRetryDelay bounds the wait before the start of a runtime that could not is tried again.
	maxRetryDelay = time.Minute
)

// A runtime that does not answer is shown as such after silentAfter, and ended for another one to start after hungAfter,
// which is longer than the watchdog of its own takes, see job.answers. Variables for the tests.
var (
	// applyTimeout bounds the time the runtime takes for a configuration.
	applyTimeout = 40 * time.Second
	// statusTimeout bounds a question to the runtime for its state, and hungTimeout one to a runtime that is shown not to
	// answer.
	statusTimeout = 5 * time.Second
	hungTimeout   = 20 * time.Second
	silentAfter   = 10 * time.Second
	hungAfter     = 3 * time.Minute
)

// errStopped is why no rule runs after the runtime ended for good, see Observer.Stopped.
var errStopped = errors.New("the rules were stopped, as by `jumpway stop`; apply the configuration again, or start JumpWay again, to start them")

// elevationGrace is how long Apply waits for a runtime with administrator privileges, which no prompt keeps, before it
// goes on without: then the rules serve in the meantime. A variable for the tests.
var elevationGrace = 2 * time.Second

// isElevated tells whether this process has administrator privileges; a variable for the tests.
var isElevated = elevate.IsElevated

// Supervisor is the runtime of the app, in another process.
type Supervisor struct {
	*explain.Explainer
	options Options
	place   place
	traffic *traffic.Source
	// elevated tells whether the app itself has administrator privileges, which the runtime then has as well.
	elevated bool
	build    string

	// ctx ends with Stop and with Leave.
	ctx  context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup

	// work is held while the runtime is started, replaced or has the configuration applied, one after another.
	work sync.Mutex
	// wanted is the configuration of the last Apply, nil before. Guarded by work, as what follows.
	wanted *config.Config
	// how is how the runtime that serves was told to run its configuration.
	how how
	// serial is that of the generated configuration.
	serial uint64
	// probes are the proxies of the tests, nil while there are none, see lease.
	probes *translate.Probes
	// elevation is the start of a runtime with administrator privileges underway.
	elevation *elevation
	// resumed tells that Init found the runtime of an earlier run of the app.
	resumed bool
	// replaces tells that it found one that serves, or is to be started again, but is to be replaced.
	replaces bool
	// restarts tells that the runtime failed, and the service that runs it is to start it again.
	restarts bool
	// late, unless nil, is the configuration that the runtime did not take in time.
	late *late
	// failures counts the starts in a row that failed.
	failures int

	// leased tells since when nothing goes through the probes, see lease.
	leased leased

	// mu guards what follows, and is held for no call.
	mu sync.Mutex
	view
	// eager is until when the state is asked for more often.
	eager time.Time
}

// how is how a runtime is to run the configuration: as the privileged service, and without the transparent proxy.
type how struct{ elevated, withoutCapture bool }

// late is conf, to run as as tells, whose generated configuration has hash. The runtime was told of it at nudged last.
type late struct {
	hash   string
	conf   *config.Config
	as     how
	nudged time.Time
}

// view is what Snapshot is made of.
type view struct {
	// conf is the configuration that runs, or is to, and names those of the one generated of it.
	conf    *config.Config
	names   *translate.Names
	noProxy []string
	// tunRule and tproxyRule are the rules selected for the transparent proxy, whether it runs already or not, and denied
	// is why it does not run at all.
	tunRule, tproxyRule string
	denied              error
	// live is the runtime that serves, nil while there is none, and down why, unless there was none yet.
	live *live
	down error
	// entries are what live told last.
	entries []client.Rule
	// shown is the last Snapshot the observer was told of.
	shown api.Snapshot
}

// live is a runtime that runs.
type live struct {
	pid    int
	files  map[string]string
	client *boredapi.Client
	// api and metrics are where client asks.
	api, metrics string
	// silent tells that it did not answer when it was asked last.
	silent atomic.Bool
	// silence is how long it has not answered, of which follow alone keeps count.
	silence time.Duration
}

// elevation is the preparation of the privileged service. err is set once done is closed.
type elevation struct {
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

var (
	_ api.Inspector = (*Supervisor)(nil)
	_ api.Prober    = (*Supervisor)(nil)
)

// New returns a Supervisor that starts nothing until Init.
func New(options Options) *Supervisor {
	if options.Privileged == nil {
		options.Privileged = privileged.Service{}
	}
	s := &Supervisor{
		options: options,
		place: place{path: savedPath(options.Dir), privileged: options.Privileged,
			keeper: sync.OnceValue(func() Keeper { return newKeeper(options.Dir) })},
		traffic:  traffic.NewSource(),
		elevated: isElevated(),
	}
	s.ctx, s.stop = context.WithCancel(context.Background())
	s.Explainer = explain.New(
		func() *config.Config {
			if conf := s.current().conf; conf != nil {
				return conf
			}
			return &config.Config{}
		},
		func() translate.Options { return translationOf(options.Dir) },
	)
	return s
}

// noProxyOf is the list of no_proxy of conf, as the runtime reads it.
func (s *Supervisor) noProxyOf(conf *config.Config) []string {
	section := translate.NoProxy(conf, translationOf(s.options.Dir))
	return bored.NoProxyList(section, s.options.Dir, func(err error, file string, line int) {
		if line == 0 {
			log.Warn(i18n.OpenFile(), "err", err, "file", file)
			return
		}
		log.Warn(i18n.OpenFile(), "err", err, "file", file, "line", line)
	})
}

// translationOf is how the settings of the config directory dir are translated, but for where the runtime serves.
func translationOf(dir string) translate.Options {
	home, _ := os.UserHomeDir()
	return translate.Options{ConfigDir: dir, Home: home, Getenv: os.Getenv}
}

// Check reports why conf, the settings of the config directory dir, are not to be saved or applied: they are not valid, or
// what is generated of them is not, or the transparent proxy could not run with them. It has the SSH nodes of conf loaded.
func Check(dir string, conf *config.Config) error {
	_, err := check(conf, translationOf(dir), isElevated())
	return err
}

func check(conf *config.Config, options translate.Options, elevated bool) (*boredconfig.Config, error) {
	if err := config.Validate(conf); err != nil {
		return nil, err
	}
	generated, names, err := translate.Config(conf, options)
	if err != nil {
		return nil, err
	}
	err = bored.Validate(generated)
	if err == nil && !elevated && captures(generated) {
		err = Refuse(generated)
	}
	if err != nil {
		return nil, errors.New(names.Error(err.Error()))
	}
	return generated, nil
}

// selectCaptures has Snapshot tell the rule of conf that carries the transparent proxy, as generated has it. mu is held.
func (s *Supervisor) selectCaptures(conf *config.Config, generated *boredconfig.Config) {
	s.tunRule, s.tproxyRule = "", ""
	if api.TUNSupported && generated.TUN.Enabled {
		s.tunRule = conf.Capture.Rule
	}
	if api.TPROXYSupported && generated.TPROXY.Enabled {
		s.tproxyRule = conf.Capture.Rule
	}
}

// captures tells whether conf has the transparent proxy on, where this system has one.
func captures(conf *boredconfig.Config) bool {
	return api.TUNSupported && conf.TUN.Enabled || api.TPROXYSupported && conf.TPROXY.Enabled
}

// Init takes up the runtime an earlier run of the app left, aside: Apply waits for it, and starts one otherwise.
func (s *Supervisor) Init() {
	s.work.Lock()
	s.wg.Go(func() {
		defer s.work.Unlock()
		var err error
		if s.build, err = buildOf(); err != nil {
			log.Warn("Tell the build of JumpWay", "err", err)
		}
		s.place.endEarlier()
		s.resume()
	})
	s.wg.Go(s.follow)
	if s.options.Logs != nil {
		s.wg.Go(func() { tail(s.ctx, func() string { return logsBelow(s.options.Logs()) }) })
	}
}

// ours tells whether the runtime of now is one the app has run its configuration, if as is as it is to. One that an app
// with administrator privileges started has them, and takes no signal of an app without; nor does the latter's do for the
// former.
func (s *Supervisor) ours(now state, as how) bool {
	return now.held && now.task.ID != "" && now.task.Build == s.build && now.task.Elevated == as.elevated && now.task.Admin == s.elevated
}

// resume finds the runtime an earlier run of the app left, if it can go on. work is held.
func (s *Supervisor) resume() {
	now := s.place.look()
	if !now.serves() {
		// One that failed is to be started again, until Apply starts another.
		s.replaces = now.task.ID != ""
		return
	}
	if !s.ours(now, how{elevated: now.task.Elevated}) {
		s.replaces = true
		return
	}
	s.how = how{elevated: now.task.Elevated}
	s.takeApplied(s.generated())
	if err := s.serve(now); err != nil {
		log.Warn("Take up the runtime left running", "err", err)
		return
	}
	s.resumed = true
	log.Info("Take up the runtime left running", "pid", now.pid, "elevated", now.task.Elevated)
}

// generated is the generated configuration as the last run of the app left it, an empty one when it cannot be read.
func (s *Supervisor) generated() *boredconfig.Config {
	data, err := readFile(nil, beside(s.place.path, generatedFile), maxConfig)
	if err == nil {
		if conf, err := boredconfig.Parse(data); err == nil {
			return conf
		}
	}
	return &boredconfig.Config{}
}

// Resumed waits for Init and tells whether the runtime is one an earlier run of the app left, which ran meanwhile.
func (s *Supervisor) Resumed() bool {
	s.work.Lock()
	defer s.work.Unlock()
	return s.resumed
}

// Replaces waits for Init and tells whether the runtime an earlier run of the app left serves, or is to be started again
// after it failed, until Apply replaces it, as one of another build.
func (s *Supervisor) Replaces() bool {
	s.work.Lock()
	defer s.work.Unlock()
	return s.replaces
}

// Serves tells whether a runtime serves by now, taken up or not.
func (s *Supervisor) Serves() bool { return s.place.look().serves() }

// Apply has the runtime run conf, the settings, which it checks and keeps. A capture that needs administrator privileges
// starts another runtime that has them; until it runs, which may take until the user answers a prompt, the rules serve
// without the capture.
func (s *Supervisor) Apply(conf *config.Config) error {
	s.work.Lock()
	defer s.work.Unlock()
	if s.ctx.Err() != nil {
		return nil
	}
	generated, err := check(conf, translationOf(s.options.Dir), s.elevated)
	if err != nil {
		return err
	}
	s.wanted, s.failures = conf, 0
	s.place.unmarkStopped()
	s.mu.Lock()
	s.denied = nil
	s.selectCaptures(conf, generated)
	s.mu.Unlock()
	defer s.changed()
	if s.elevated || !captures(generated) {
		s.dropElevation()
		return s.run(conf, how{})
	}
	if s.ours(s.place.look(), how{elevated: true}) {
		s.dropElevation()
		return s.runElevated()
	}
	return s.elevate()
}

// elevate prepares the privileged service, unless that is underway already, and has it take over; it goes on without once
// that takes longer than elevationGrace. work is held.
func (s *Supervisor) elevate() error {
	e := s.elevation
	if e == nil {
		ctx, cancel := context.WithCancel(s.ctx)
		e = &elevation{cancel: cancel, done: make(chan struct{})}
		s.elevation = e
		s.wg.Go(func() {
			defer close(e.done)
			e.err = s.options.Privileged.Prepare(ctx)
		})
	}
	select {
	case <-e.done:
		return s.takeOver(e)
	case <-time.After(elevationGrace):
	}
	s.wg.Go(func() {
		<-e.done
		s.work.Lock()
		defer s.work.Unlock()
		if s.elevation != e {
			// Another Apply dropped it, or took it over.
			return
		}
		err := s.takeOver(e)
		s.changed()
		if s.ctx.Err() == nil {
			s.options.Observer.Reapplied(err)
		}
	})
	return s.run(s.wanted, how{withoutCapture: true})
}

// takeOver has the privileged service that e prepared run the configuration in place of the runtime that serves, which
// serves on, without the transparent proxy, when e failed. work is held.
func (s *Supervisor) takeOver(e *elevation) error {
	s.elevation = nil
	e.cancel()
	if s.ctx.Err() != nil {
		return nil
	}
	if e.err == nil {
		return s.runElevated()
	}
	if errors.Is(e.err, elevate.ErrDenied) {
		log.Warn("Start the runtime with administrator privileges", "err", e.err)
		return s.deny(fmt.Errorf("%s: %w", s.deniedMessage(), e.err))
	}
	err := fmt.Errorf("start the runtime with administrator privileges: %w", e.err)
	return errors.Join(err, s.deny(err))
}

// deniedMessage tells that the user declined the privileges.
func (s *Supervisor) deniedMessage() string {
	if s.current().tunRule == "" {
		return i18n.TPROXYDenied()
	}
	return i18n.TUNDenied()
}

// deny has the rules serve without the transparent proxy, whose rule tells why. work is held.
func (s *Supervisor) deny(why error) error {
	s.mu.Lock()
	s.denied = why
	s.mu.Unlock()
	return s.run(s.wanted, how{withoutCapture: true})
}

// runElevated has the privileged service run the configuration, or else the rules serve without the transparent proxy. work
// is held.
func (s *Supervisor) runElevated() error {
	err := s.run(s.wanted, how{elevated: true})
	if err == nil || errors.Is(err, errStopped) || s.ctx.Err() != nil || s.current().live != nil {
		return err
	}
	return errors.Join(err, s.deny(err))
}

// dropElevation gives up the start of a runtime with administrator privileges underway. work is held.
func (s *Supervisor) dropElevation() {
	if e := s.elevation; e != nil {
		s.elevation = nil
		e.cancel()
	}
}

// run has a runtime run conf as as tells: the one that runs, or another in its place, which it starts. work is held.
func (s *Supervisor) run(conf *config.Config, as how) error {
	if s.ctx.Err() != nil {
		return nil
	}
	s.restarts, s.late = false, nil
	now := s.place.look()
	if !s.ours(now, as) && (now.held || now.task.ID != "") {
		s.setDown(nil)
		if err := s.place.end(); err != nil {
			return s.failed(err)
		}
		now = state{}
	}
	options := s.translation(conf, as)
	generated, names, err := translate.Config(conf, options)
	if err != nil {
		return err
	}
	before, _ := readFile(nil, beside(s.place.path, generatedFile), maxConfig)
	hash, err := s.generate(generated)
	if err != nil {
		return err
	}
	if !now.held {
		if err := s.start(as); err != nil {
			s.place.discard()
			if s.ctx.Err() != nil {
				return nil
			}
			return s.failed(err)
		}
	} else if err := s.place.nudge(s.ctx, as.elevated); err != nil {
		log.Warn("Tell the runtime of its configuration", "err", err)
	}
	now, err = s.await(hash, as.elevated)
	if s.ctx.Err() != nil {
		return nil
	}
	if errors.Is(err, errStopped) {
		s.stopped()
		return err
	}
	if err != nil {
		s.late = &late{hash, conf, as, time.Now()}
		return s.failed(err)
	}

	told := now.result
	if told.Refused {
		err := errors.New(names.Error(told.Error))
		if told.Down {
			return s.failed(err)
		}
		// The one before runs on, and is what one that goes on for it is to run.
		if len(before) != 0 {
			if err := writeFile(nil, beside(s.place.path, generatedFile), before); err != nil {
				log.Warn("Keep the configuration of the runtime", "err", err)
			}
		}
		return err
	}
	noProxy := s.noProxyOf(conf)
	s.mu.Lock()
	s.conf, s.names, s.noProxy = conf, names, noProxy
	s.mu.Unlock()
	s.keepApplied(conf, hash)
	s.how = as
	errs, unserved := s.problems(told)
	if told.Down || unserved != nil {
		return s.failed(fmt.Errorf("start the runtime: %w", errors.Join(unserved, errs)))
	}
	if err := s.serve(now); err != nil {
		return s.failed(err)
	}
	s.failures = 0
	return errs
}

// translation is how conf is translated for a runtime that runs it as as tells. One with administrator privileges has
// sockets of its own in the place of those named here. work is held.
func (s *Supervisor) translation(conf *config.Config, as how) translate.Options {
	options := translationOf(s.options.Dir)
	options.WithoutCapture, options.Probes = as.withoutCapture, s.probes
	sockets := socketsOf(s.place.path)
	options.API, options.Metrics = socketAt(sockets, apiSocket), socketAt(sockets, metricsSocket)
	if conf.Metrics.Port != 0 {
		options.Metrics = conf.Metrics.String()
	}
	return options
}

// generate writes conf for the runtime, and returns its hash. work is held.
func (s *Supervisor) generate(conf *boredconfig.Config) (string, error) {
	s.serial = max(s.serial+1, uint64(time.Now().UnixNano()))
	data, err := translate.Marshal(conf, s.serial)
	if err != nil {
		return "", err
	}
	// Before package atomicfile would, for others too.
	if err := os.MkdirAll(filepath.Dir(s.place.path), 0o700); err != nil {
		return "", err
	}
	return hashOf(data), writeFile(nil, beside(s.place.path, generatedFile), data)
}

// problems are what failed to start of the configuration that told is of, and why the runtime does not take calls. work
// is held.
func (s *Supervisor) problems(told result) (errs, unserved error) {
	var rest []string
	names := s.current().names
	for line := range strings.Lines(told.Error) {
		line = strings.TrimSuffix(line, "\n")
		if why, ok := strings.CutPrefix(line, "api: "); ok {
			unserved = errors.New(why)
		} else if line != "" {
			prefix := ""
			if name, why, ok := strings.Cut(line, ": "); ok {
				if of, known := names.Entry(name); known && (of.Kind == translate.KindProxy || of.Kind == translate.KindForward) {
					prefix, line = fmt.Sprintf("rule %q: ", of.Rule), why
				}
			}
			rest = append(rest, prefix+names.Error(line))
		}
	}
	if len(rest) != 0 {
		errs = errors.New(strings.Join(rest, "\n"))
	}
	return errs, unserved
}

// start has the keeper, or the privileged service, run the generated configuration. work is held.
func (s *Supervisor) start(as how) error {
	t := task{ID: newID(), Elevated: as.elevated, Admin: s.elevated, Dir: s.options.Dir, File: beside(s.place.path, generatedFile),
		Environ: os.Environ(), Build: s.build}
	t.WorkDir, _ = os.Getwd()
	if s.options.Logs != nil {
		t.Logs = logsBelow(s.options.Logs())
		t.Crashes = t.Logs
	}
	s.place.discard()
	if err := t.write(s.place.path); err != nil {
		return err
	}
	if as.elevated {
		return s.place.nudge(s.ctx, true)
	}
	return s.place.keeper().Start(s.ctx, s.place.path)
}

// await waits until the runtime told what became of the configuration of hash, and tells it again and again of that. work is
// held.
func (s *Supervisor) await(hash string, elevated bool) (state, error) {
	start, nudged := time.Now(), time.Now()
	for {
		now := s.place.look()
		if now.result.Config == hash && (now.result.Down || now.told()) {
			return now, nil
		}
		if !now.held && now.task.ID == "" {
			// It ended for good meanwhile.
			return now, errStopped
		}
		if time.Since(start) > applyTimeout {
			return now, fmt.Errorf("the runtime does not answer after %s", applyTimeout)
		}
		if time.Since(nudged) > nudgeAgain {
			nudged = time.Now()
			if err := s.place.nudge(s.ctx, elevated); err != nil && s.ctx.Err() == nil {
				log.Warn("Tell the runtime of its configuration", "err", err)
			}
		}
		select {
		case <-s.ctx.Done():
			return now, s.ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// serve has the Supervisor ask the runtime of now where it serves. work is held.
func (s *Supervisor) serve(now state) error {
	l := &live{pid: now.pid, files: now.result.Files, api: now.result.API, metrics: now.result.Metrics}
	before := s.current().live
	if before != nil && before.pid == l.pid && before.api == l.api && before.metrics == l.metrics {
		l.client = before.client
	} else {
		metrics := l.metrics
		if boredconfig.Address(metrics).Unix() == "" {
			metrics = api.DialableAddress(metrics)
		}
		var err error
		if l.client, err = boredapi.New(l.api, metrics); err != nil {
			return err
		}
		if before != nil {
			before.client.Close()
		}
	}
	s.mu.Lock()
	if s.live == nil || s.live.pid != l.pid {
		s.entries = nil
	}
	s.live, s.down = l, nil
	s.eager = time.Now().Add(eagerFor)
	names := s.names
	s.mu.Unlock()
	if l.metrics == "" || names == nil {
		s.traffic.Use(nil, nil)
	} else {
		s.traffic.Use(restoring{l.client, l.files}, names)
	}
	s.ask(l)
	return nil
}

// setDown tells that no runtime serves, and why, unless that is to be over soon.
func (s *Supervisor) setDown(err error) {
	s.mu.Lock()
	before := s.live
	s.live, s.down, s.entries = nil, err, nil
	s.mu.Unlock()
	if before != nil {
		before.client.Close()
	}
	s.traffic.Use(nil, nil)
	if err != nil {
		s.changed()
	}
}

// failed tells that the runtime cannot run, and has it tried again later. work is held.
func (s *Supervisor) failed(err error) error {
	s.mu.Lock()
	if s.conf == nil {
		// For the rules to be told down.
		s.conf = s.wanted
	}
	s.mu.Unlock()
	s.setDown(err)
	s.retryLater()
	return err
}

// stopped tells that the runtime ended for good, which stays so until the user has the configuration applied. work is held.
func (s *Supervisor) stopped() {
	s.restarts = false
	s.dropElevation()
	log.Info("The runtime was stopped")
	s.setDown(errStopped)
	s.options.Observer.Stopped()
}

// retryLater has a runtime run the configuration after a while where none could, longer after each failure in a row. work is
// held.
func (s *Supervisor) retryLater() {
	delay := min(time.Second<<min(s.failures, 10), maxRetryDelay)
	s.failures++
	wanted := s.wanted
	s.wg.Go(func() {
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(delay):
		}
		s.work.Lock()
		defer s.work.Unlock()
		if s.ctx.Err() != nil || s.wanted != wanted || s.current().live != nil {
			return
		}
		if s.place.markedStopped() {
			s.stopped()
			return
		}
		var err error
		if view := s.current(); s.elevated || view.tunRule == "" && view.tproxyRule == "" {
			err = s.run(wanted, how{})
		} else if view.denied != nil {
			err = s.run(wanted, how{withoutCapture: true})
		} else {
			err = s.elevate()
		}
		if err != nil {
			log.Warn("Start the runtime again", "err", err)
		}
		if s.current().live != nil {
			s.changed()
			s.options.Observer.Reapplied(err)
		}
	})
}

// current is what Snapshot is made of, by now.
func (s *Supervisor) current() view {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.view
}

// Traffic is the statistics of the runtime.
func (s *Supervisor) Traffic() *traffic.Source { return s.traffic }

// PID is the process the runtime runs in, 0 while there is none.
func (s *Supervisor) PID() int {
	if l := s.current().live; l != nil {
		return l.pid
	}
	return 0
}

// Stop has the runtime stop, for good; Wait waits for it.
func (s *Supervisor) Stop() {
	s.stop()
	s.wg.Go(func() {
		s.work.Lock()
		defer s.work.Unlock()
		if err := s.place.end(); err != nil {
			log.Warn("Stop the runtime", "err", err)
			return
		}
		s.setDown(nil)
	})
}

// Leave lets go of the runtime, which runs on with the configuration it has, for the next run of the app to take up.
// One that is being started for the transparent proxy is given up.
func (s *Supervisor) Leave() {
	s.stop()
	s.wg.Go(s.dropLease)
}

// Wait waits for what Stop stops.
func (s *Supervisor) Wait() { s.wg.Wait() }

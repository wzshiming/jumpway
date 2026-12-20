package privileged

import (
	"context"
	"errors"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/kardianos/service"
	"github.com/wzshiming/elevate/broker"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	tunelevated "github.com/wzshiming/tun/elevated"

	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
)

// helperCommands are the helpers the service starts.
var helperCommands = []string{tunelevated.Command, tproxyelevated.Command}

// program runs the broker as the OS service.
//
// A service started on demand, as on systemd, launchd and Windows, has idle set: it serves the socket the service manager
// hands it, or its own on Windows, and stops itself once it has been idle that long, no helper running, leaving no
// process behind once JumpWay quits. One that runs from boot, as with the other init systems of Linux, has idle zero and
// serves its own socket until the service manager stops it.
type program struct {
	server *broker.Server
	socket string
	// activated is the socket the service manager opened and handed the service, which then serves it in place of its
	// own; nil when it handed none.
	activated net.Listener
	// idle is how long the service may be idle before it stops itself; zero never.
	idle time.Duration
	// stopIdle asks the service manager to stop the service once it is idle; it must not wait for the stop.
	stopIdle func()

	cancel context.CancelFunc
	done   chan struct{}
	// runDir is where keepalive records whether the run ends cleanly, to back off from failures in a row.
	runDir string

	// idleOnce closes idleDone, which runWait returns on.
	idleOnce sync.Once
	idleDone chan struct{}
}

func (p *program) Start(service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.done = cancel, make(chan struct{})
	// A service started on demand has nothing to back off from: the service manager starts it for a connection, not
	// again after a failure.
	if p.idle > 0 {
		if err := p.listenAndServe(ctx); err != nil {
			cancel()
			close(p.done)
			return err
		}
		return nil
	}
	wait, err := keepalive.Begin(p.runDir)
	if err != nil {
		log.Warn("Record the run, to back off after failures in a row", "err", err)
	}
	if wait <= 0 {
		if err := p.listenAndServe(ctx); err != nil {
			cancel()
			close(p.done)
			return err
		}
		return nil
	}
	// The service reports that it runs at once, as Windows wants within seconds, and listens after the wait; until
	// then JumpWay starts the helpers through the privileged session.
	log.Warn("Wait before listening, after failures in a row", "wait", wait)
	go func() {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			close(p.done)
			return
		}
		// Start has returned: the service manager can no longer be told, so a failure to listen ends the process.
		if err := p.listenAndServe(ctx); err != nil {
			log.Error(err, "Privileged service")
			os.Exit(1)
		}
	}()
	return nil
}

// listenAndServe serves the broker in the background until ctx is done, on the socket the service manager handed the
// service or else on its own, which it listens on first. It returns a failure to listen, which Start returns to the
// service manager, or, after a wait, exits on.
func (p *program) listenAndServe(ctx context.Context) error {
	ln := p.activated
	if ln == nil {
		var err error
		if ln, err = p.listen(); err != nil {
			return err
		}
	}
	if p.idle > 0 {
		il := newIdleListener(ln)
		ln = il
		go p.watchIdle(ctx, il)
	}
	go p.serve(ctx, ln)
	return nil
}

// listen opens the socket, in its directory, which it makes when it is not there.
func (p *program) listen() (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(p.socket), 0o755); err != nil {
		return nil, err
	}
	return p.server.Listen(p.socket)
}

// serve serves the broker on ln until ctx is done, and exits with a failure if it fails.
func (p *program) serve(ctx context.Context, ln net.Listener) {
	defer close(p.done)
	if err := p.server.Serve(ctx, ln); err != nil && !errors.Is(err, context.Canceled) {
		log.Error(err, "Privileged service")
		os.Exit(1)
	}
}

// watchIdle has the service stopped once l has been idle for p.idle, until ctx is done.
func (p *program) watchIdle(ctx context.Context, l *idleListener) {
	tick := time.NewTicker(idleCheck)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if l.idleFor() >= p.idle {
			log.Info("No helper runs: the privileged service stops until JumpWay needs it again", "idle", p.idle)
			p.stopIdle()
			return
		}
	}
}

// endRunWait has runWait return, which stops the service where kardianos/service waits on it: everywhere but in a
// Windows service.
func (p *program) endRunWait() {
	p.idleOnce.Do(func() { close(p.idleDone) })
}

// runWait waits, as the OS service runs, for a signal to stop, or for endRunWait.
func (p *program) runWait() {
	sig := make(chan os.Signal, 3)
	signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
	defer signal.Stop(sig)
	select {
	case <-sig:
	case <-p.idleDone:
	}
}

func (p *program) Stop(service.Service) error {
	if p.cancel != nil {
		p.cancel()
		<-p.done
	}
	if err := keepalive.End(p.runDir); err != nil {
		log.Warn("Record the clean exit", "err", err)
	}
	return nil
}

// runBroker serves the broker for user, in this process, until the OS service stops, or, run from a terminal, an
// interrupt; a service started on demand also stops once it is idle.
func runBroker(user string) error {
	if user == "" {
		return errors.New("no user to start helpers for")
	}
	exe, err := selfExecutable()
	if err != nil {
		return err
	}
	socket, err := socketPath()
	if err != nil {
		return err
	}
	log.DisableAlerts()
	if dir := crashDirectory(); dir != "" {
		log.KeepCrashes(dir)
	}
	activated, err := activatedListener()
	if err != nil {
		return err
	}
	// The install directory of the service, where only administrators can write.
	runDir, err := installDir()
	if err != nil {
		runDir = filepath.Dir(exe)
	}
	p := &program{
		server:    &broker.Server{Executable: exe, Commands: helperCommands, Users: []string{user}},
		socket:    socket,
		activated: activated,
		runDir:    runDir,
		idleDone:  make(chan struct{}),
	}
	if startedOnDemand(activated != nil) {
		p.idle = idleTimeout
	}
	config := serviceConfig(exe, user)
	config.Option["RunWait"] = p.runWait
	svc, err := service.New(p, config)
	if err != nil {
		return err
	}
	p.stopIdle = func() { stopIdleService(p) }
	return svc.Run()
}

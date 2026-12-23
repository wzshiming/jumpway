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

	"github.com/wzshiming/jumpway/log"
)

// idleTimeout is how long a service started on demand waits for JumpWay to tell it what to run before it ends: the
// service manager, or JumpWay on Windows, starts it again for the next connection.
const idleTimeout = 10 * time.Second

// Host is what the service gives the runtime it runs.
type Host struct {
	// Listener takes the connections of JumpWay, which anyone may make: only those of User are to be served.
	Listener net.Listener
	// User is who the service was installed for: a user ID, or a SID on Windows.
	User string
	// StateDir is a directory, which only administrators can write to, and read the files of, for what the runtime needs
	// to go on after a failure, its StateFile above all. It does not outlast the boot, but on Windows.
	StateDir string
	// PrivateDir is a directory for administrators alone, which lasts, and goes with the service: what the runtime keeps
	// for User, and nobody else, with the privileges it has.
	PrivateDir string
	// SocketDir is a directory for sockets, which only administrators can write to and User can go through. It does not
	// outlast the boot, but on Windows.
	SocketDir string
	// Idle is how long to wait for a connection, zero for as long as it takes.
	Idle time.Duration
}

// program runs serve as the OS service. When serve returns nil the service is done: it stops until it is needed again,
// where the service manager starts it on demand, and otherwise begins anew. When serve fails, or the process does, the
// service manager starts it again.
type program struct {
	serve func(context.Context, Host) error
	host  Host
	// done is what follows a serve that returned nil; it must not wait for the stop.
	done func()

	cancel context.CancelFunc
	ended  chan struct{}

	// waitOnce closes waited, which runWait returns on.
	waitOnce sync.Once
	waited   chan struct{}
}

func (p *program) Start(service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.ended = cancel, make(chan struct{})
	go func() {
		defer close(p.ended)
		err := p.serve(ctx, p.host)
		if err != nil {
			log.Error(err, "Privileged service")
			os.Exit(1)
		}
		if ctx.Err() == nil {
			p.done()
		}
	}()
	return nil
}

func (p *program) Stop(service.Service) error {
	if p.cancel != nil {
		p.cancel()
		<-p.ended
	}
	return nil
}

// endRunWait has runWait return, which stops the service where kardianos/service waits on it: everywhere but in a
// Windows service.
func (p *program) endRunWait() {
	p.waitOnce.Do(func() { close(p.waited) })
}

// runWait waits, as the OS service runs, for a signal to stop, or for endRunWait.
func (p *program) runWait() {
	sig := make(chan os.Signal, 3)
	signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
	defer signal.Stop(sig)
	select {
	case <-sig:
	case <-p.waited:
	}
}

// runService has serve run the runtime for user, in this process, until it is done or the service is stopped.
func runService(user string, serve func(context.Context, Host) error) error {
	if user == "" {
		return errors.New("no user to run the runtime for")
	}
	if !isElevated() {
		return errors.New("the privileged service needs administrator privileges")
	}
	exe, err := selfExecutable()
	if err != nil {
		return err
	}
	log.DisableAlerts()
	if dir := crashDirectory(); dir != "" {
		log.KeepCrashes(dir)
	}
	// A run that begins anew does so as this one began.
	environ := os.Environ()
	listener, err := activatedListener()
	if err != nil {
		return err
	}
	onDemand := startedOnDemand(listener != nil)
	if listener == nil {
		socket, err := socketPath()
		if err != nil {
			return err
		}
		if listener, err = listen(socket, user); err != nil {
			return err
		}
	}
	state, err := stateDir()
	if err != nil {
		return err
	}
	if err := makeStateDir(state); err != nil {
		return err
	}
	private, err := privateDir()
	if err != nil {
		return err
	}
	// One for each user, as the service may be installed for another one later.
	private = filepath.Join(private, user)
	if err := makePrivateDir(private); err != nil {
		return err
	}
	sockets, err := socketDir()
	if err != nil {
		return err
	}
	if err := makeSocketDir(sockets, user); err != nil {
		return err
	}
	p := &program{serve: serve, waited: make(chan struct{}), host: Host{Listener: listener, User: user, StateDir: state, PrivateDir: private, SocketDir: sockets}}
	p.done = func() { beginAnew(exe, environ) }
	if onDemand {
		p.host.Idle = idleTimeout
		p.done = func() { stopService(p) }
	}
	config := serviceConfig(exe, user)
	config.Option["RunWait"] = p.runWait
	svc, err := service.New(p, config)
	if err != nil {
		return err
	}
	return svc.Run()
}

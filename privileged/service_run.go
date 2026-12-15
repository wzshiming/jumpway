package privileged

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/kardianos/service"
	"github.com/wzshiming/elevate/broker"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	tunelevated "github.com/wzshiming/tun/elevated"

	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/watchdog"
)

// helperCommands are the helpers the service starts.
var helperCommands = []string{tunelevated.Command, tproxyelevated.Command}

// program runs the broker as the OS service.
type program struct {
	server *broker.Server
	socket string
	cancel context.CancelFunc
	done   chan struct{}
	// runDir is where keepalive records whether the run ends cleanly, to back off from failures in a row.
	runDir string
}

func (p *program) Start(service.Service) error {
	wait, err := keepalive.Begin(p.runDir)
	if err != nil {
		log.Warn("Record the run, to back off after failures in a row", "err", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.done = cancel, make(chan struct{})
	// Tells systemd, where it watches the service, that the service is alive, during the wait too.
	go watchdog.Run(ctx)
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

// listenAndServe listens on the socket, then serves the broker on it in the background until ctx is done. It returns
// a failure to listen, which Start returns to the service manager, or, after a wait, exits on.
func (p *program) listenAndServe(ctx context.Context) error {
	ln, err := p.listen()
	if err != nil {
		return err
	}
	go p.serve(ctx, ln)
	return nil
}

// listen opens the socket, in its directory, which it makes when it is not there: on macOS /var/run starts empty at
// each boot.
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
// interrupt.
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
	p := &program{
		server: &broker.Server{Executable: exe, Commands: helperCommands, Users: []string{user}},
		socket: socket,
		// The directory of the service's copy of jumpway, where only administrators can write.
		runDir: filepath.Dir(exe),
	}
	svc, err := service.New(p, serviceConfig(exe, user))
	if err != nil {
		return err
	}
	return svc.Run()
}

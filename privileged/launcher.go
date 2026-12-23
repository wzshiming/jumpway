package privileged

import (
	"context"
	"sync"

	"github.com/wzshiming/elevate"
	"github.com/wzshiming/elevate/broker"

	"github.com/wzshiming/jumpway/log"
)

// Launcher starts the TUN and TPROXY helpers as roles of the one capture helper, see CaptureHelperCommand, which it
// starts through the service, and through the session, behind the administrator prompt the first time, when the
// service is not installed, runs another build or cannot start it. Once the session started it, the service is
// installed with this build through the session, which asks nothing more, so that later runs of JumpWay start the
// capture helper through it without the prompt, unless keep, asked each time, reports false.
func Launcher(keep func() bool) elevate.Launcher {
	return captureHelperLauncher(processLauncher(keep))
}

// processLauncher starts the capture helper, through the service or else the session, see Launcher.
func processLauncher(keep func() bool) elevate.Launcher {
	socket, err := socketPath()
	if err != nil {
		return defaultSession.Launch
	}
	l := &launcher{
		service: serviceLauncher(socket),
		session: defaultSession.Launch,
		keep:    keep,
		install: installServiceAside,
	}
	return l.Launch
}

// launcher starts helpers with service, and with session when service fails, and then installs the service once,
// unless keep reports false.
type launcher struct {
	service, session elevate.Launcher
	// keep tells whether the service is to be installed; nil is always.
	keep func() bool
	// install installs the service; it runs aside, once, after session started a helper.
	install     func()
	installOnce sync.Once
}

func (l *launcher) Launch(ctx context.Context, exe string, args []string) (elevate.Proc, error) {
	return elevate.Fallback(l.service, func(ctx context.Context, exe string, args []string) (elevate.Proc, error) {
		p, err := l.session(ctx, exe, args)
		if err == nil && (l.keep == nil || l.keep()) {
			l.installOnce.Do(func() { go l.install() })
		}
		return p, err
	})(ctx, exe, args)
}

// serviceLauncher starts helpers through the service listening on socket, which it starts first where JumpWay has to,
// as on Windows; elsewhere the service manager starts it when JumpWay connects.
func serviceLauncher(socket string) elevate.Launcher {
	client := broker.Client{Path: socket}
	return func(ctx context.Context, exe string, args []string) (elevate.Proc, error) {
		if err := startOnDemand(ctx, socket); err != nil && IsInstalled() {
			log.Info("Start the privileged service", "err", err)
		}
		p, err := client.Launch(ctx, exe, args)
		if err != nil && IsInstalled() {
			log.Info("The privileged service did not start the helper; starting it through the privileged session", "err", err)
		}
		return p, err
	}
}

// installServiceAside installs the service with this build, through the session that runs already.
func installServiceAside() {
	log.Info("Installing the privileged service, so that JumpWay asks for administrator authorization no more")
	if err := Install(context.Background()); err != nil {
		log.Warn("Install the privileged service; JumpWay asks for administrator authorization once per run", "err", err)
	}
}

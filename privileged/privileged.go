// Package privileged holds all that JumpWay does with administrator privileges: the subcommands that run with them
// (Dispatch), and how JumpWay gets them for those subcommands (Launcher).
//
// The TUN and TPROXY entries open through helpers, the jumpway executable run as `tun-helper` or `tproxy-elevated` with
// the privileges. Launcher starts them, without the prompt when it can:
//
//   - through the privileged service, which Install installs and which then starts them for the user who installed it,
//     across restarts of JumpWay, for the processes of that user that run the same build of jumpway;
//     the service runs its own copy of the jumpway executable, in a directory only administrators can write to, and
//     starts it through package github.com/wzshiming/elevate/broker;
//   - otherwise through the privileged session, the jumpway executable run as `privileged-session` behind the prompt the
//     first time JumpWay needs the privileges, which starts them over its connection to JumpWay until JumpWay quits:
//     turning the TUN and TPROXY entries on and off, or switching between them, asks once per run of JumpWay.
//
// JumpWay installs the service by itself, through the session, the first time the session starts a helper, and installs
// it again when it runs another build, as after an update; `jumpway privileged-service remove` removes it.
package privileged

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/kardianos/service"
	"github.com/wzshiming/elevate"
	"github.com/wzshiming/elevate/broker"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	tunelevated "github.com/wzshiming/tun/elevated"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/watchdog"
)

// Command is the subcommand of jumpway that manages and runs the service: `jumpway privileged-service install`,
// `remove`, `status`, and `run`, which the service itself runs.
const Command = "privileged-service"

// serviceName is the name of the OS service, apart from the JumpWay service that `jumpway install` installs.
const serviceName = jumpway.AppName + "Helper"

// helperCommands are the helpers the service starts.
var helperCommands = []string{tunelevated.Command, tproxyelevated.Command}

// Launcher starts the TUN and TPROXY helpers through the service, and through the session, behind the administrator
// prompt the first time, when the service is not installed, runs another build or cannot start them. Once the session
// started one, the service is installed with this build through the session, which asks nothing more, so that later
// runs of JumpWay start their helpers through it without the prompt, unless keep, asked each time, reports false.
func Launcher(keep func() bool) elevate.Launcher {
	socket, err := socketPath()
	if err != nil {
		return defaultSession.Launch
	}
	client := broker.Client{Path: socket}
	l := &launcher{
		service: func(ctx context.Context, exe string, args []string) (elevate.Proc, error) {
			p, err := client.Launch(ctx, exe, args)
			if err != nil && IsInstalled() {
				log.Info("The privileged service did not start the helper; starting it through the privileged session", "err", err)
			}
			return p, err
		},
		session: defaultSession.Launch,
		keep:    keep,
		install: installService,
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

// installService installs the service with this build, through the session that runs already.
func installService() {
	log.Info("Installing the privileged service, so that JumpWay asks for administrator authorization no more")
	if err := Install(context.Background()); err != nil {
		log.Warn("Install the privileged service; JumpWay asks for administrator authorization once per run", "err", err)
	}
}

// installedExecutable is the path of the service's copy of jumpway, in a directory of its own.
func installedExecutable() (string, error) {
	dir, err := installDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, executableName), nil
}

// IsInstalled reports whether the service's copy of jumpway is installed.
func IsInstalled() bool {
	exe, err := installedExecutable()
	if err != nil {
		return false
	}
	_, err = os.Stat(exe)
	return err == nil
}

// Install installs the service for the user running JumpWay, or reinstalls it with this build, through the session
// unless JumpWay has administrator privileges.
func Install(ctx context.Context) error {
	user, err := currentUser()
	if err != nil {
		return err
	}
	return asAdministrator(ctx, []string{"install", "-user", user})
}

// Remove stops and removes the service, through the session unless JumpWay has administrator privileges.
func Remove(ctx context.Context) error {
	return asAdministrator(ctx, []string{"remove"})
}

// asAdministrator runs `jumpway privileged-service args…` in this process when it has administrator privileges, and
// otherwise through the session, which puts up the prompt unless it runs already.
func asAdministrator(ctx context.Context, args []string) error {
	if elevate.IsElevated() {
		if code := Main(args); code != 0 {
			return fmt.Errorf("%s %s exited %d", Command, args[0], code)
		}
		return nil
	}
	exe, err := selfExecutable()
	if err != nil {
		return err
	}
	p, err := defaultSession.Launch(ctx, exe, append([]string{Command}, args...))
	if err != nil {
		return err
	}
	return p.Wait()
}

// Main runs `jumpway privileged-service args…` and returns its exit code.
func Main(args []string) int {
	if len(args) == 0 {
		usage(os.Stderr)
		return 2
	}
	var err error
	switch command, rest := args[0], args[1:]; command {
	case "install":
		fs := flag.NewFlagSet(Command+" install", flag.ContinueOnError)
		user := fs.String("user", "", "the user the service starts helpers for: a user ID, or a SID on Windows; by default the user who asked for administrator privileges")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		if *user == "" {
			*user, err = invokingUser()
		}
		if err == nil {
			err = install(*user)
		}
	case "remove":
		err = remove()
	case "status":
		err = status()
	case "run":
		fs := flag.NewFlagSet(Command+" run", flag.ContinueOnError)
		user := fs.String("user", "", "the user the service starts helpers for")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		err = run(*user)
	default:
		usage(os.Stderr)
		return 2
	}
	if err != nil {
		log.Error(err, Command+" "+args[0])
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	_, _ = fmt.Fprintf(w, "usage: jumpway %s install [-user ID] | remove | status\n", Command)
}

// serviceConfig is the OS service that runs `jumpway privileged-service run -user user` from exe.
func serviceConfig(exe, user string) *service.Config {
	option := service.KeyValue{
		"UserService": false,
		"RunAtLoad":   true,
		"KeepAlive":   true,
	}
	if dir := logDirectory(); dir != "" {
		option["LogDirectory"] = dir
	}
	return &service.Config{
		Name:        serviceName,
		DisplayName: jumpway.AppName + " Helper",
		Description: "Starts the TUN and TPROXY helpers of " + jumpway.AppName + " with administrator privileges for user " + user,
		Executable:  exe,
		Arguments:   []string{Command, "run", "-user", user},
		Option:      option,
	}
}

// install copies this executable to where the service runs it from and (re)installs and starts the service for user.
func install(user string) error {
	if user == "" {
		return errors.New("no user to start helpers for")
	}
	if !elevate.IsElevated() {
		return errors.New("installing the privileged service needs administrator privileges")
	}
	self, err := selfExecutable()
	if err != nil {
		return err
	}
	exe, err := installedExecutable()
	if err != nil {
		return err
	}
	// An earlier service stops first, so that its copy can be replaced.
	if svc, err := service.New(nil, serviceConfig(exe, user)); err == nil {
		if _, err := svc.Status(); err == nil {
			_ = svc.Stop()
			_ = svc.Uninstall()
		}
	}
	// This build starts afresh: the failures of the earlier one do not hold it back from listening.
	if err := keepalive.End(filepath.Dir(exe)); err != nil {
		log.Warn("Forget the failures of the earlier privileged service", "err", err)
	}
	if err := copyExecutable(self, exe); err != nil {
		return err
	}
	svc, err := service.New(nil, serviceConfig(exe, user))
	if err != nil {
		return err
	}
	if err := svc.Install(); err != nil {
		return fmt.Errorf("install the service: %w", err)
	}
	// Restart the service after it fails or crashes; without it, the helpers fall back to the privileged session.
	if _, err := keepalive.Apply(serviceName, false); err != nil {
		log.Warn("Keep the privileged service running after a failure", "err", err)
	}
	if err := svc.Start(); err != nil {
		return fmt.Errorf("start the service: %w", err)
	}
	if socket, err := socketPath(); err == nil && !waitAnswers(socket, installWait) {
		log.Warn("The privileged service does not answer yet", "socket", socket)
	}
	log.Info("Privileged service installed", "user", user, "executable", exe)
	return nil
}

// installWait bounds how long install waits for the service it started to answer, so that the status shown next is
// the one the service settles in.
const installWait = 5 * time.Second

// waitAnswers reports whether the service answers on socket within d.
func waitAnswers(socket string, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		if answers(socket) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// answers reports whether something listens on socket: a socket left by a service that ended, or none, refuses the
// connection. The broker drops a connection that sends no request.
func answers(socket string) bool {
	conn, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// remove stops and removes the service and its copy of the executable.
func remove() error {
	exe, err := installedExecutable()
	if err != nil {
		return err
	}
	svc, err := service.New(nil, serviceConfig(exe, ""))
	if err != nil {
		return err
	}
	_ = svc.Stop()
	if err := keepalive.Remove(serviceName); err != nil {
		log.Warn("Remove the restart settings of the privileged service", "err", err)
	}
	if err := svc.Uninstall(); err != nil && !errors.Is(err, service.ErrNotInstalled) {
		log.Warn("Uninstall the privileged service", "err", err)
	}
	// The directory is the service's own; a helper still running from it on Windows keeps its file until it exits.
	if err := os.RemoveAll(filepath.Dir(exe)); err != nil {
		log.Warn("Remove the privileged service's copy of JumpWay", "err", err)
	}
	log.Info("Privileged service removed")
	return nil
}

// State is what Status reports of the privileged service.
type State struct {
	// Supported tells whether this system has the service.
	Supported bool
	// Elevated tells whether JumpWay has administrator privileges itself, and needs neither the service nor the prompt.
	Elevated bool
	// Installed tells whether the service's copy of jumpway is installed.
	Installed bool
	// Listening tells whether the service answers on its socket, as it does while it runs.
	Listening bool
	// Socket is where the service listens.
	Socket string
}

// Status reports whether the service is installed and listening.
func Status() State {
	socket, err := socketPath()
	if err != nil {
		return State{Elevated: elevate.IsElevated()}
	}
	return State{Supported: true, Elevated: elevate.IsElevated(), Installed: IsInstalled(), Listening: answers(socket), Socket: socket}
}

// status logs whether the service is installed and answers.
func status() error {
	st := Status()
	if !st.Supported {
		_, err := socketPath()
		return err
	}
	log.Info("Privileged service status", "installed", st.Installed, "listening", st.Listening, "socket", st.Socket)
	return nil
}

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
		ln, err := p.listen()
		if err != nil {
			cancel()
			close(p.done)
			return err
		}
		go p.serve(ctx, ln)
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
		ln, err := p.listen()
		if err != nil {
			log.Error(err, "Privileged service")
			os.Exit(1)
		}
		p.serve(ctx, ln)
	}()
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

// run serves the broker for user until the OS service stops, or, run from a terminal, an interrupt.
func run(user string) error {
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

// selfExecutable is the path of this process's executable, its symlinks resolved.
func selfExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// copyExecutable copies src to dst, readable and executable by everyone and writable by its owner alone, replacing dst
// without overwriting it in place: a running copy keeps running from the file it started from.
func copyExecutable(src, dst string) error {
	if src == dst {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	tmp := dst + ".new"
	_ = os.Remove(tmp)
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o755)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	// Windows cannot replace a file that runs, but can rename it out of the way.
	old := dst + ".old"
	_ = os.Remove(old)
	if err := os.Rename(dst, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Rename(old, dst)
		return err
	}
	_ = os.Remove(old)
	return nil
}

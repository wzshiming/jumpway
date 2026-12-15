// Package privileged keeps JumpWay's administrator authorization: once installed, behind one administrator prompt, a
// service that runs with administrator privileges starts the TUN and TPROXY helpers for the user who installed it, so
// that opening the TUN or TPROXY entry asks for no authorization again, across restarts of JumpWay.
//
// The service runs its own copy of the jumpway executable, in a directory only administrators can write to, and starts
// it as `tun-helper` or `tproxy-elevated` alone, through package github.com/wzshiming/elevate/broker, for the processes of
// that user that run the same build of jumpway; a JumpWay of another build, as after an update, or one the service does
// not answer, prompts as before.
package privileged

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/kardianos/service"
	"github.com/wzshiming/elevate"
	"github.com/wzshiming/elevate/broker"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	tunelevated "github.com/wzshiming/tun/elevated"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/log"
)

// Command is the subcommand of jumpway that manages and runs the service: `jumpway privileged-service install`,
// `remove`, `status`, and `run`, which the service itself runs.
const Command = "privileged-service"

// serviceName is the name of the OS service, apart from the JumpWay service that `jumpway install` installs.
const serviceName = jumpway.AppName + "Helper"

// helperCommands are the helpers the service starts.
var helperCommands = []string{tunelevated.Command, tproxyelevated.Command}

// Launcher starts the TUN and TPROXY helpers through the service, and behind the administrator prompt when the
// service is not installed or cannot start them.
func Launcher() elevate.Launcher {
	socket, err := socketPath()
	if err != nil {
		return elevate.Prompt()
	}
	client := broker.Client{Path: socket}
	return elevate.Fallback(func(ctx context.Context, exe string, args []string) (elevate.Proc, error) {
		p, err := client.Launch(ctx, exe, args)
		if err != nil && IsInstalled() {
			if errors.Is(err, broker.ErrMismatch) {
				log.Warn("The privileged service runs another build of JumpWay; reinstall it to stop the prompts", "err", err)
			} else {
				log.Warn("The privileged service did not start the helper; prompting instead", "err", err)
			}
		}
		return p, err
	}, elevate.Prompt())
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

// Install installs the service for the user running JumpWay, or reinstalls it with this build, behind the
// administrator prompt unless JumpWay has administrator privileges.
func Install(ctx context.Context) error {
	user, err := currentUser()
	if err != nil {
		return err
	}
	return asAdministrator(ctx, []string{"install", "-user", user})
}

// Remove stops and removes the service, behind the administrator prompt unless JumpWay has administrator privileges.
func Remove(ctx context.Context) error {
	return asAdministrator(ctx, []string{"remove"})
}

// asAdministrator runs `jumpway privileged-service args…` in this process when it has administrator privileges, and
// otherwise in a child behind the prompt.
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
	p, err := elevate.Launch(ctx, exe, append([]string{Command}, args...), elevate.WithPrompt(jumpway.AppName+" wants to keep its administrator authorization for the TUN and TPROXY entries."))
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
	if err := svc.Start(); err != nil {
		return fmt.Errorf("start the service: %w", err)
	}
	log.Info("Privileged service installed", "user", user, "executable", exe)
	return nil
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

// status logs whether the service is installed and answers.
func status() error {
	socket, err := socketPath()
	if err != nil {
		return err
	}
	_, statErr := os.Stat(socket)
	log.Info("Privileged service status", "installed", IsInstalled(), "listening", statErr == nil, "socket", socket)
	return nil
}

// program runs the broker as the OS service.
type program struct {
	server *broker.Server
	socket string
	cancel context.CancelFunc
	done   chan struct{}
}

func (p *program) Start(service.Service) error {
	ln, err := p.server.Listen(p.socket)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.done = cancel, make(chan struct{})
	go func() {
		defer close(p.done)
		if err := p.server.Serve(ctx, ln); err != nil && !errors.Is(err, context.Canceled) {
			log.Error(err, "Privileged service")
			os.Exit(1)
		}
	}()
	return nil
}

func (p *program) Stop(service.Service) error {
	if p.cancel != nil {
		p.cancel()
		<-p.done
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
	p := &program{
		server: &broker.Server{Executable: exe, Commands: helperCommands, Users: []string{user}},
		socket: socket,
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

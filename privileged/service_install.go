package privileged

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/kardianos/service"
	"github.com/wzshiming/elevate"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
)

// serviceName is the name of the OS service, apart from the JumpWay service that `jumpway install` installs.
const serviceName = jumpway.AppName + "Helper"

// isElevated reports whether the process has administrator privileges; tests replace it.
var isElevated = elevate.IsElevated

// installedExecutable is the path of the service's copy of jumpway, in a directory of its own.
func installedExecutable() (string, error) {
	dir, err := installDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, executableName()), nil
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
	if isElevated() {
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

// installHere copies this executable to where the service runs it from and (re)installs and starts the service for
// user, in this process, which must have administrator privileges: Install asks for them.
func installHere(user string) error {
	if user == "" {
		return errors.New("no user to start helpers for")
	}
	if !isElevated() {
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

// installWait bounds how long installHere waits for the service it started to answer, so that the status shown next
// is the one the service settles in.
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

// removeHere stops and removes the service and its copy of the executable, in this process, which must have
// administrator privileges: Remove asks for them.
func removeHere() error {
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
		return State{Elevated: isElevated()}
	}
	return State{Supported: true, Elevated: isElevated(), Installed: IsInstalled(), Listening: answers(socket), Socket: socket}
}

// logStatus logs whether the service is installed and answers, for `jumpway privileged-service status`.
func logStatus() error {
	st := Status()
	if !st.Supported {
		_, err := socketPath()
		return err
	}
	log.Info("Privileged service status", "installed", st.Installed, "listening", st.Listening, "socket", st.Socket)
	return nil
}

package privileged

import (
	"context"
	"errors"
	"fmt"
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

// legacyExecutable is where earlier builds copied jumpway for the service to run, in its install directory: this build
// runs it where it is installed, and removes the copy.
func legacyExecutable() (string, error) {
	dir, err := installDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, executableName()), nil
}

// Install installs the service for the user running JumpWay, or reinstalls it, behind the administrator prompt unless
// JumpWay has the privileges.
func Install(ctx context.Context) error {
	user, err := currentUser()
	if err != nil {
		return err
	}
	return asAdministrator(ctx, "install", "-user", user)
}

// Remove stops and removes the service, behind the administrator prompt unless JumpWay has the privileges.
func Remove(ctx context.Context) error { return asAdministrator(ctx, "remove") }

// prompt starts this executable with administrator privileges, behind the prompt of the system.
var prompt = elevate.Prompt(elevate.WithPrompt(jumpway.AppName + " needs administrator privileges to install or remove the service that runs its transparent proxy."))

// asAdministrator runs `jumpway privileged-service args…` in this process when it has administrator privileges, and
// otherwise behind the prompt.
func asAdministrator(ctx context.Context, args ...string) error {
	if isElevated() {
		if code := Main(args, nil); code != 0 {
			return fmt.Errorf("%s %s exited %d", Command, args[0], code)
		}
		return nil
	}
	exe, err := selfExecutable()
	if err != nil {
		return err
	}
	p, err := prompt(ctx, exe, append([]string{Command}, args...))
	if err != nil {
		return err
	}
	return p.Wait()
}

// serviceConfig is the OS service that runs `jumpway privileged-service run -user user` from exe: as kardianos/service
// runs it everywhere, and installs it on the systems that start it from boot.
func serviceConfig(exe, user string) *service.Config {
	option := service.KeyValue{
		"UserService": false,
		"RunAtLoad":   true,
		"KeepAlive":   true,
		// Windows starts the service when JumpWay asks it to, see startOnDemand.
		"StartType": "manual",
	}
	if dir := logDirectory(); dir != "" {
		option["LogDirectory"] = dir
	}
	return &service.Config{
		Name:        serviceName,
		DisplayName: jumpway.AppName + " Helper",
		Description: serviceDescription(user),
		Executable:  exe,
		Arguments:   serviceArguments(user),
		Option:      option,
	}
}

// serviceDescription describes the service for user.
func serviceDescription(user string) string {
	return "Runs the transparent proxy of " + jumpway.AppName + " with administrator privileges for user " + user
}

// serviceArguments are the arguments of jumpway that run the service for user.
func serviceArguments(user string) []string {
	return []string{Command, "run", "-user", user}
}

// installHere (re)installs the service for user, which runs this executable where it is installed, in this process, which
// must have administrator privileges: Install asks for them. Where the service manager can, it starts the service on
// demand, when JumpWay connects to its socket or, on Windows, asks it to start; elsewhere it runs from boot.
func installHere(user string) error {
	if user == "" {
		return errors.New("no user to run the transparent proxy for")
	}
	if !isElevated() {
		return errors.New("installing the privileged service needs administrator privileges")
	}
	exe, err := selfExecutable()
	if err != nil {
		return err
	}
	dir, err := installDir()
	if err != nil {
		return err
	}
	// An earlier service stops first, as one this build replaces, or one an earlier build installed with a copy.
	uninstallService(exe)
	if legacy, err := legacyExecutable(); err == nil {
		removeLegacyExecutable(legacy)
	}
	// Nor does this one go on with what an earlier one was told.
	if state, err := stateDir(); err == nil {
		_ = os.RemoveAll(state)
	}
	// The install directory keeps what the service records, where only administrators can write.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := installService(exe, user); err != nil {
		return err
	}
	if err := writeRecord(record{Version: recordVersion, Executable: exe, User: user}); err != nil {
		return err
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

// waitAnswers reports whether the service answers on socket within d, starting it where JumpWay has to, as on Windows.
// Where the service starts on demand, it stops again soon.
func waitAnswers(socket string, d time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	if err := startOnDemand(ctx, socket); err != nil {
		log.Warn("Start the privileged service", "err", err)
	}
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

// removeHere stops and removes the service, its install directory and what it kept for its users, in this process, which must have administrator
// privileges: Remove asks for them. The executable it ran stays where it is installed.
func removeHere() error {
	exe, err := selfExecutable()
	if err != nil {
		return err
	}
	dir, err := installDir()
	if err != nil {
		return err
	}
	uninstallService(exe)
	// The directory is the service's own.
	if err := os.RemoveAll(dir); err != nil {
		log.Warn("Remove the install directory of the privileged service", "err", err)
	}
	if private, err := privateDir(); err == nil {
		if err := os.RemoveAll(private); err != nil {
			log.Warn("Remove what the privileged service kept", "err", err)
		}
	}
	log.Info("Privileged service removed")
	return nil
}

// installAlwaysRunning installs the service with kardianos/service, which has it run from boot, and starts it: where the
// service manager cannot start it on demand.
func installAlwaysRunning(exe, user string) error {
	svc, err := service.New(nil, serviceConfig(exe, user))
	if err != nil {
		return err
	}
	if err := svc.Install(); err != nil {
		return fmt.Errorf("install the service: %w", err)
	}
	// Restart the service after it fails or crashes.
	if _, err := keepalive.Apply(serviceName, false); err != nil {
		log.Warn("Keep the privileged service running after a failure", "err", err)
	}
	if err := svc.Start(); err != nil {
		return fmt.Errorf("start the service: %w", err)
	}
	return nil
}

// kardianosInstalled reports whether kardianos/service installed the service.
func kardianosInstalled() bool {
	svc, err := service.New(nil, serviceConfig("", ""))
	if err != nil {
		return false
	}
	_, err = svc.Status()
	return !errors.Is(err, service.ErrNotInstalled)
}

// uninstallKardianos stops and uninstalls the service that kardianos/service installed, if any.
func uninstallKardianos(exe string) {
	svc, err := service.New(nil, serviceConfig(exe, ""))
	if err != nil {
		return
	}
	if _, err := svc.Status(); errors.Is(err, service.ErrNotInstalled) {
		return
	}
	_ = svc.Stop()
	if err := keepalive.Remove(serviceName); err != nil {
		log.Warn("Remove the restart settings of the privileged service", "err", err)
	}
	if err := svc.Uninstall(); err != nil && !errors.Is(err, service.ErrNotInstalled) {
		log.Warn("Uninstall the privileged service", "err", err)
	}
}

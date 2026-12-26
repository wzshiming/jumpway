package privileged

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kardianos/service"

	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
)

// On Linux with systemd, systemd listens on the socket of the service from boot and starts the service when JumpWay
// connects to it, and again after it failed; the service stops itself once it is done. With another init system, the
// service runs from boot.

var (
	// systemdUnitDir is where the units of the service go.
	systemdUnitDir = "/etc/systemd/system"
	// isSystemd tells whether the service manager is systemd.
	isSystemd = func() bool {
		system := service.ChosenSystem()
		return system != nil && system.String() == "linux-systemd"
	}
	// systemctl runs systemctl with args.
	systemctl = func(args ...string) error {
		if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		}
		return nil
	}
)

// serviceInstalled reports whether the service is installed: its unit with systemd, and otherwise as kardianos/service
// installed it.
func serviceInstalled() bool {
	if !isSystemd() {
		return kardianosInstalled()
	}
	_, err := os.Stat(filepath.Join(systemdUnitDir, systemdServiceUnit))
	return err == nil
}

// listenFDsStart is the first descriptor systemd hands a service, see sd_listen_fds(3).
const listenFDsStart = 3

// activatedListener returns the socket systemd handed the service, or nil when it handed none, as when the service does
// not run under systemd.
func activatedListener() (net.Listener, error) {
	n := listenFDs(os.Getenv("LISTEN_PID"), os.Getenv("LISTEN_FDS"), os.Getpid())
	// The programs the service starts are not handed the socket.
	for _, name := range []string{"LISTEN_PID", "LISTEN_FDS", "LISTEN_FDNAMES"} {
		_ = os.Unsetenv(name)
	}
	if n == 0 {
		return nil, nil
	}
	for fd := listenFDsStart + 1; fd < listenFDsStart+n; fd++ {
		_ = os.NewFile(uintptr(fd), "").Close()
	}
	return fileListener(listenFDsStart)
}

// listenFDs returns how many sockets systemd handed the process pid, from LISTEN_PID and LISTEN_FDS.
func listenFDs(listenPID, listenFDs string, pid int) int {
	if listenPID != strconv.Itoa(pid) {
		return 0
	}
	n, err := strconv.Atoi(listenFDs)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// ready tells whether the service runs the runtime when asked: with systemd, whether systemd listens on the socket, which
// connecting to would start the service; otherwise, whether the service answers.
func ready(socket string) bool {
	if isSystemd() {
		return isSocket(socket)
	}
	return answers(socket)
}

// installService installs the service of exe for user: its socket and itself with systemd, which listens on the socket
// from then on, and otherwise the service alone, which runs from boot.
func installService(exe, user string) error {
	if !isSystemd() {
		return installAlwaysRunning(exe, user)
	}
	socket, err := socketPath()
	if err != nil {
		return err
	}
	socketUnit, err := systemdSocket(socket)
	if err != nil {
		return err
	}
	serviceUnit, err := systemdService(exe, user)
	if err != nil {
		return err
	}
	for name, unit := range map[string]string{systemdSocketUnit: socketUnit, systemdServiceUnit: serviceUnit} {
		if err := os.WriteFile(filepath.Join(systemdUnitDir, name), []byte(unit), 0o644); err != nil {
			return fmt.Errorf("install the service: %w", err)
		}
	}
	if err := systemctl("daemon-reload"); err != nil {
		return fmt.Errorf("install the service: %w", err)
	}
	if err := systemctl("enable", "--now", systemdSocketUnit); err != nil {
		return fmt.Errorf("start the socket of the service: %w", err)
	}
	return nil
}

// uninstallService stops and removes the service of exe and its socket, as this build or an earlier one installed them.
func uninstallService(exe string) {
	if !isSystemd() {
		uninstallKardianos(exe)
		return
	}
	if dir, err := stateDir(); err == nil {
		defer func() { _ = os.RemoveAll(dir) }()
	}
	socketPath := filepath.Join(systemdUnitDir, systemdSocketUnit)
	servicePath := filepath.Join(systemdUnitDir, systemdServiceUnit)
	_, socketErr := os.Stat(socketPath)
	_, serviceErr := os.Stat(servicePath)
	if errors.Is(socketErr, os.ErrNotExist) && errors.Is(serviceErr, os.ErrNotExist) {
		return
	}
	// One unit at a time, as systemctl gives up on all of them for one that is missing. An earlier build enabled the
	// service itself, to run from boot, and had no socket.
	_ = systemctl("disable", "--now", systemdSocketUnit)
	_ = systemctl("disable", "--now", systemdServiceUnit)
	_ = systemctl("stop", systemdServiceUnit)
	for _, path := range []string{socketPath, servicePath} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Warn("Remove a unit of the privileged service", "path", path, "err", err)
		}
	}
	// An earlier build had systemd restart the service after a failure, with a drop-in.
	if err := keepalive.Remove(serviceName); err != nil {
		log.Warn("Remove the restart settings of the privileged service", "err", err)
	}
	if err := systemctl("daemon-reload"); err != nil {
		log.Warn("Uninstall the privileged service", "err", err)
	}
	_ = systemctl("reset-failed", systemdSocketUnit, systemdServiceUnit)
}

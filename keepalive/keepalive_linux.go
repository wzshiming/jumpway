package keepalive

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/kardianos/service"
)

var (
	// systemdUnitDir is where kardianos/service writes the unit of a system service.
	systemdUnitDir = "/etc/systemd/system"
	// isSystemd tells whether the service manager is systemd; other init systems keep their own restart behaviour.
	isSystemd = func() bool {
		system := service.ChosenSystem()
		return system != nil && system.String() == "linux-systemd"
	}
	// daemonReload has systemd read the units again.
	daemonReload = func() error {
		if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl daemon-reload: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
)

func dropInPath(name string) string {
	return filepath.Join(systemdUnitDir, name+".service.d", systemdDropInName)
}

// Apply has the installed service name restart its program after a failure or crash, and end it when it no longer
// tells systemd that it is alive, as package watchdog does, and reports whether it changed the service's drop-in.
// systemd uses it from then on, for the running service too.
func Apply(name string, _ bool) (bool, error) { return applyDropIn(name, systemdDropIn) }

// ApplyWithoutWatchdog is Apply for a program that does not run package watchdog: systemd restarts it after a failure
// or crash, and does not wait to be told that it is alive, which would end it every WatchdogSec. It replaces the
// drop-in of Apply, of a service installed by an earlier JumpWay.
func ApplyWithoutWatchdog(name string, _ bool) (bool, error) {
	return applyDropIn(name, systemdRestartDropIn)
}

// applyDropIn writes content as the drop-in of the installed service name unless it is already, and reports whether
// it did.
func applyDropIn(name, content string) (bool, error) {
	if !isSystemd() {
		return false, nil
	}
	if _, err := os.Stat(filepath.Join(systemdUnitDir, name+".service")); err != nil {
		return false, err
	}
	path := dropInPath(name)
	if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, []byte(content)) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return false, err
	}
	return true, daemonReload()
}

// Remove removes the drop-in of the service name, to be called before the service is uninstalled.
func Remove(name string) error {
	if !isSystemd() {
		return nil
	}
	path := dropInPath(name)
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	// The directory is left when it holds drop-ins of someone else.
	_ = os.Remove(filepath.Dir(path))
	return daemonReload()
}

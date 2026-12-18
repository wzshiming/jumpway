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

// Apply has the installed service name restart its program after a failure or crash, and reports whether it changed
// the service's drop-in. systemd uses it from then on, for the running service too.
func Apply(name string, _ bool) (bool, error) {
	if !isSystemd() {
		return false, nil
	}
	if _, err := os.Stat(filepath.Join(systemdUnitDir, name+".service")); err != nil {
		return false, err
	}
	path := dropInPath(name)
	if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, []byte(systemdDropIn)) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, []byte(systemdDropIn), 0o644); err != nil {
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

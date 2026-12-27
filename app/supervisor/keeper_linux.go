package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"github.com/wzshiming/jumpway/privileged"
)

// systemd runs the runtime as a transient unit, which is gone once it stops: of the user, or of the system for root.
type systemd struct{ unit string }

// systemKeeper is the systemd of the user, nil when there is none, or one that may end before the app, as the last
// session of the user does: an app that was left running by a shell, without lingering, is no reason for it to stay.
func systemKeeper(name, _ string) Keeper {
	for _, program := range []string{"systemctl", "systemd-run"} {
		if _, err := exec.LookPath(program); err != nil {
			return nil
		}
	}
	k := systemd{unit: name + ".service"}
	if os.Geteuid() != 0 && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" && !lingers() {
		return nil
	}
	if k.run(context.Background(), "systemctl", "show", "--property=Version") != nil {
		return nil
	}
	return k
}

// lingers tells whether the systemd of the user runs without a session of theirs.
func lingers() bool {
	current, err := user.Current()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join("/var/lib/systemd/linger", current.Username))
	return err == nil
}

// managerTimeout bounds each question to the service manager.
const managerTimeout = 20 * time.Second

func (k systemd) run(ctx context.Context, program string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, managerTimeout)
	defer cancel()
	if os.Geteuid() != 0 {
		args = append([]string{"--user"}, args...)
	}
	if out, err := exec.CommandContext(ctx, program, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", program, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (k systemd) Start(ctx context.Context, path string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	_ = k.Stop(ctx)
	return k.run(ctx, "systemd-run", k.arguments(exe, path)...)
}

// arguments are those of systemd-run. At the end of the session it stops ahead of what the settings of the desktop are
// changed by, and is killed where it hangs.
func (k systemd) arguments(exe, path string) []string {
	return []string{"--quiet", "--collect", "--unit=" + k.unit, "--description=Rules of JumpWay",
		"--property=Restart=on-failure", "--property=RestartSec=1", "--property=StartLimitIntervalSec=0",
		"--property=After=dbus.service dconf.service", fmt.Sprintf("--property=TimeoutStopSec=%d", int(stopTimeout.Seconds())),
		"--", exe, privileged.RuntimeCommand, path}
}

// notLoaded is the exit code of systemctl for a unit that is gone.
const notLoaded = 5

func (k systemd) Stop(ctx context.Context) error {
	err := k.run(ctx, "systemctl", "stop", k.unit)
	_ = k.run(ctx, "systemctl", "reset-failed", k.unit)
	if failed, ok := errors.AsType[*exec.ExitError](err); ok && failed.ExitCode() == notLoaded {
		return nil
	}
	return err
}

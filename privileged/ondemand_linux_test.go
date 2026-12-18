package privileged

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestListenFDsAreForThisProcessAlone(t *testing.T) {
	for _, tc := range []struct {
		pid, fds string
		want     int
	}{
		{"42", "1", 1},
		{"42", "2", 2},
		{"43", "1", 0},
		{"", "1", 0},
		{"42", "", 0},
		{"42", "-1", 0},
		{"42", "x", 0},
	} {
		if got := listenFDs(tc.pid, tc.fds, 42); got != tc.want {
			t.Errorf("listenFDs(%q, %q, 42) = %d, want %d", tc.pid, tc.fds, got, tc.want)
		}
	}
}

func TestActivatedListenerWithoutSystemd(t *testing.T) {
	t.Setenv("LISTEN_PID", "1")
	t.Setenv("LISTEN_FDS", "1")
	ln, err := activatedListener()
	if ln != nil || err != nil {
		t.Fatalf("activatedListener() = %v, %v; want none for another process", ln, err)
	}
	if v, ok := os.LookupEnv("LISTEN_FDS"); ok {
		t.Errorf("LISTEN_FDS = %q is left for the helpers", v)
	}
}

// fakeSystemd has the systemd functions use dir for the units and record the systemctl commands.
func fakeSystemd(t *testing.T) (dir string, commands *[]string) {
	t.Helper()
	dir = t.TempDir()
	commands = new([]string)
	oldDir, oldIs, oldCtl := systemdUnitDir, isSystemd, systemctl
	t.Cleanup(func() { systemdUnitDir, isSystemd, systemctl = oldDir, oldIs, oldCtl })
	systemdUnitDir = dir
	isSystemd = func() bool { return true }
	systemctl = func(args ...string) error {
		*commands = append(*commands, strings.Join(args, " "))
		return nil
	}
	return dir, commands
}

func TestInstallServiceWithSystemdListensOnTheSocket(t *testing.T) {
	dir, commands := fakeSystemd(t)
	if err := installService("/usr/local/libexec/jumpway-helper/jumpway", "1000"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{systemdSocketUnit, systemdServiceUnit} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s not written: %v", name, err)
		}
	}
	if want := []string{"daemon-reload", "enable --now " + systemdSocketUnit}; !slices.Equal(*commands, want) {
		t.Errorf("systemctl %q, want %q", *commands, want)
	}

	*commands = nil
	uninstallService("/usr/local/libexec/jumpway-helper/jumpway")
	for _, name := range []string{systemdSocketUnit, systemdServiceUnit} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s left: %v", name, err)
		}
	}
	if !slices.Contains(*commands, "disable --now "+systemdSocketUnit) || !slices.Contains(*commands, "daemon-reload") {
		t.Errorf("systemctl %q, want the socket disabled and stopped, and the units reloaded", *commands)
	}

	*commands = nil
	uninstallService("/usr/local/libexec/jumpway-helper/jumpway")
	if len(*commands) != 0 {
		t.Errorf("systemctl %q with nothing installed, want nothing", *commands)
	}
}

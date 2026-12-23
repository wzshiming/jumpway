//go:build e2e

package bored

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestE2EService has the service manager of this system run a proxy: of the user, or of the system on Windows, whose
// runner has administrator privileges. It starts again once it is killed, and is gone once it is removed.
func TestE2EService(t *testing.T) {
	jumpway := os.Getenv("JUMPWAY_BORED_E2E")
	if jumpway == "" {
		t.Skip("installs a service on this machine; set JUMPWAY_BORED_E2E to the jumpway to run")
	}
	dir := serviceDir(t)
	if runtime.GOOS == "windows" {
		// Where only administrators can change it.
		content, err := os.ReadFile(jumpway)
		if err != nil {
			t.Fatal(err)
		}
		jumpway = filepath.Join(dir, filepath.Base(jumpway))
		if err := os.WriteFile(jumpway, content, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	at := address(t)
	write(t, filepath.Join(dir, "config.yaml"), fmt.Sprintf("proxies:\n- {name: a, listen: '%s'}\n", at))
	command := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(jumpway, append([]string{Command, "-d", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("jumpway bored %q: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	eventually := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(30 * time.Second); !ok(); time.Sleep(100 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("never %s", what)
			}
		}
	}
	if got := command("status"); got != "not installed" {
		t.Fatalf("status = %q before the install", got)
	}
	t.Cleanup(func() { _ = exec.Command(jumpway, Command, "-d", dir, "remove").Run() })
	command("install")
	eventually("runs", func() bool { return listens(at) })
	if got := command("status"); got != "running" {
		t.Errorf("status = %q once it runs", got)
	}
	// Again, as after an update.
	command("install")
	eventually("runs once installed again", func() bool { return listens(at) })

	// The process that listens is another one once it does again.
	before := processes(t, jumpway)
	if len(before) != 1 {
		t.Fatalf("processes of the service = %v, want one", before)
	}
	process, err := os.FindProcess(before[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Kill(); err != nil {
		t.Fatal(err)
	}
	eventually("runs again after it was killed", func() bool {
		now := processes(t, jumpway)
		return len(now) == 1 && now[0] != before[0] && listens(at)
	})

	command("stop")
	eventually("stops", func() bool { return !listens(at) })
	command("start")
	eventually("starts", func() bool { return listens(at) })
	command("remove")
	eventually("ends with its removal", func() bool { return !listens(at) })
	if got := command("status"); got != "not installed" {
		t.Errorf("status = %q after the removal", got)
	}
	if runtime.GOOS == "windows" {
		if logs, _ := filepath.Glob(filepath.Join(dir, "logs", "*.log")); len(logs) == 0 {
			t.Error("the service kept no log")
		}
	}
}

// processes are the IDs of those that run the executable jumpway, whose name is of this test alone.
func processes(t *testing.T, jumpway string) []int {
	t.Helper()
	name := filepath.Base(jumpway)
	cmd := exec.Command("pgrep", "-f", name+" bored .* service$")
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell", "-NoProfile", "-Command",
			"Get-Process -Name '"+strings.TrimSuffix(name, ".exe")+"' -ErrorAction SilentlyContinue | ForEach-Object Id")
	}
	// It fails when there is none.
	out, _ := cmd.Output()
	var ids []int
	for _, field := range strings.Fields(string(out)) {
		id, err := strconv.Atoi(field)
		if err != nil {
			t.Fatalf("%s: %v", out, err)
		}
		ids = append(ids, id)
	}
	return ids
}

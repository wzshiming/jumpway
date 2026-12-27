//go:build e2e

package supervisor

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/privileged"
)

// sudoService is the privileged service of this machine, which sudo installs in place of the prompt.
type sudoService struct{ privileged.Service }

func (sudoService) Prepare(ctx context.Context) error {
	if privileged.IsInstalled() {
		return nil
	}
	return sudo(ctx, "install", "-user", fmt.Sprint(os.Getuid()))
}

// sudo runs `privileged-service args…` with administrator privileges.
func sudo(ctx context.Context, args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "sudo", append([]string{"-n", exe, privileged.Command}, args...)...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

// TestE2ETransparentProxyOfTheApp turns the transparent proxy on and off as the app does, which runs as a user without
// administrator privileges but on Windows, whose runner has them: the runtime with them captures a connection of this
// process and carries it through the rule, whose cmd: hop it still runs as the user. The privileged service is that of this machine,
// which starts again once it is killed.
func TestE2ETransparentProxyOfTheApp(t *testing.T) {
	if os.Getenv("JUMPWAY_RUNTIME_E2E") != "1" {
		t.Skip("captures traffic of this host; set JUMPWAY_RUNTIME_E2E=1 to run")
	}
	if runtime.GOOS != "windows" && isElevated() {
		t.Fatal("run it as a user without administrator privileges who may use sudo without a password")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		t.Cleanup(func() {
			if err := sudo(context.Background(), "remove"); err != nil {
				t.Errorf("remove the privileged service: %v", err)
			}
		})
	}
	// Addresses for documentation, which nothing answers but the hop.
	const target = "192.0.2.10:80"
	for _, mode := range []struct {
		name string
		up   func(api.Rule) bool
	}{
		{"tun", func(r api.Rule) bool { return r.Tun != "" }},
		{"tproxy", func(r api.Rule) bool { return r.TProxy != "" }},
	} {
		t.Run(mode.name, func(t *testing.T) {
			a := newApp(t, sudoService{})
			port := freePort()
			off := fmt.Sprintf(`
rules:
- name: alpha
  listen:
    host: 127.0.0.1
    port: %d
  forward:
    way:
    - lb: [%q]
tun:
  rules: ["tcp->192.0.2.0/24"]
tproxy:
  rules: ["tcp->192.0.2.0/24"]
`, port, "cmd:'"+exe+"' "+whoami)
			a.apply(off)
			a.waitRunning()
			plain := a.PID()
			a.apply(off + "capture:\n  mode: " + mode.name + "\n  rule: alpha\n")
			captures := func(than int) {
				t.Helper()
				start := time.Now()
				for {
					pid := a.PID()
					rule, _ := a.Snapshot().Rule("alpha")
					next := pid != 0 && pid != than && a.PID() == pid
					if next && rule.Running && mode.up(rule) {
						return
					}
					if next && rule.Err != nil || time.Since(start) > 90*time.Second {
						t.Fatalf("alpha = %+v, want it to capture", rule)
					}
					time.Sleep(50 * time.Millisecond)
				}
			}
			captures(0)
			// An app with administrator privileges needs no service for them.
			if !isElevated() && !a.runtimeElevated() {
				t.Error("the runtime that captures has no administrator privileges")
			}
			if runtime.GOOS != "windows" && a.PID() == plain {
				t.Error("the runtime without administrator privileges captures")
			}

			carries := func() {
				t.Helper()
				conn, err := net.DialTimeout("tcp", target, 20*time.Second)
				if err != nil {
					t.Fatalf("dial through the capture: %v", err)
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
				line, err := bufio.NewReader(conn).ReadString('\n')
				if want := fmt.Sprint(os.Getuid()); err != nil || strings.TrimSpace(line) != want {
					t.Errorf("the hop of the rule runs as %q, %v; want %s", line, err, want)
				}
				if live := a.Traffic().LiveClients(); len(live) != 1 || live[0].Rule != "alpha" || live[0].Target != target {
					t.Errorf("live clients = %+v, want the one captured", live)
				}
			}
			carries()

			// The service manager starts it again, which goes on without being told.
			pid := a.PID()
			if runtime.GOOS == "windows" {
				kill(t, pid)
			} else if out, err := exec.Command("sudo", "-n", "kill", "-9", fmt.Sprint(pid)).CombinedOutput(); err != nil {
				t.Fatalf("kill the runtime: %v: %s", err, out)
			}
			captures(pid)
			carries()

			if runtime.GOOS != "windows" {
				// A client that is there to the end does not keep the runtime of the user off the port.
				client, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
				if err != nil {
					t.Fatal(err)
				}
				defer client.Close()
			}
			a.apply(off)
			a.waitRunning()
			if rule, _ := a.Snapshot().Rule("alpha"); mode.up(rule) || runtime.GOOS != "windows" && a.runtimeElevated() {
				t.Errorf("alpha = %+v, elevated %v once the transparent proxy is off", rule, a.runtimeElevated())
			}
		})
	}
}

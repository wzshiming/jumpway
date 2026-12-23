package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/elevate"
	"gopkg.in/yaml.v3"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
	"github.com/wzshiming/jumpway/privileged/asuser"
	"github.com/wzshiming/jumpway/settings/config"

	_ "github.com/wzshiming/permuteproxy/protocols/all"
)

// service is the argument that has this executable be the privileged service of a fakeService, and take itself for one
// with administrator privileges.
const service = "test-service"

// whoami is the argument that has this executable tell its user, and then wait for the end of its input.
const whoami = "test-whoami"

// TestMain runs the runtime as well, which the tests start as a process of this executable, and what that starts.
func TestMain(m *testing.M) {
	if path := os.Getenv(testProxy); path != "" {
		proxySystem = fileProxy{path}
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case privileged.RuntimeCommand:
			os.Exit(Main(os.Args[2:]))
		case service:
			isElevated = func() bool { return true }
			user := ""
			if len(os.Args) > 3 {
				user = os.Args[3]
			} else {
				// Its directory is that of the user of the tests.
				guard = func(string) error { return nil }
			}
			os.Exit(serveAsService(os.Args[2], user))
		case asuser.Command, privileged.Command:
			code, _ := privileged.Dispatch(os.Args[1:], Serve)
			os.Exit(code)
		case whoami:
			fmt.Println(os.Getuid())
			_, _ = io.Copy(io.Discard, os.Stdin)
			os.Exit(0)
		}
	}
	if os.Getenv("JUMPWAY_KEEPER_E2E") == "1" {
		// The service manager of this machine, or none.
		newKeeper = func(dir string) Keeper {
			k := systemKeeper(keeperName(dir), dir)
			if k == nil {
				panic("this machine has no service manager for the user")
			}
			return k
		}
	} else {
		WithoutServiceManager()
	}
	os.Exit(m.Run())
}

// freePort is a port nothing listens at.
func freePort() uint32 {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	defer listener.Close()
	return uint32(listener.Addr().(*net.TCPAddr).Port)
}

type testObserver struct {
	reapplied chan error
	// stopped are the ends of the runtime for good.
	stopped chan struct{}
	// formats are those detected, each after the name of its list.
	formats chan string
}

func (testObserver) StatusChanged()        {}
func (o testObserver) Reapplied(err error) { o.reapplied <- err }
func (o testObserver) Stopped()            { o.stopped <- struct{}{} }
func (o testObserver) ListFormatDetected(name string, _ int, _ config.ListSource, format string) {
	o.formats <- name + " " + format
}

// app is the app of the tests: a Supervisor and the file it applies.
type app struct {
	*Supervisor
	t    *testing.T
	told testObserver
}

func newApp(t *testing.T, privileged Privileged) *app {
	t.Helper()
	return newAppIn(t, t.TempDir(), privileged)
}

// newAppIn is newApp with the config directory dir, as another run of the app has it.
func newAppIn(t *testing.T, dir string, privileged Privileged) *app {
	t.Helper()
	log.DisableAlerts()
	told := testObserver{make(chan error, 16), make(chan struct{}, 16), make(chan string, 16)}
	s := New(Options{Dir: dir, Observer: told, Privileged: privileged})
	a := &app{Supervisor: s, t: t, told: told}
	t.Cleanup(func() {
		a.Stop()
		a.Wait()
	})
	s.Init()
	return a
}

// apply applies text, a configuration.
func (a *app) apply(text string) {
	a.t.Helper()
	if err := a.Apply(parse(a.t, text)); err != nil {
		a.t.Fatalf("Apply: %v", err)
	}
}

// capture applies captured. The runtime the tests start in place of the one with administrator privileges has none, and
// tells that it cannot open the TUN.
func (a *app) capture() {
	a.t.Helper()
	if err := a.Apply(parse(a.t, captured)); err != nil && !strings.HasPrefix(err.Error(), "tun: TUN denied") {
		a.t.Fatalf("Apply: %v", err)
	}
}

// parse reads text, a configuration.
func parse(t *testing.T, text string) *config.Config {
	t.Helper()
	var conf config.Config
	if err := yaml.Unmarshal([]byte(text), &conf); err != nil {
		t.Fatal(err)
	}
	return &conf
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !done(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// waitRunning waits for alpha to serve, and returns the address it does at.
func (a *app) waitRunning() string {
	a.t.Helper()
	var rule api.Rule
	waitFor(a.t, "alpha to run", func() bool {
		rule, _ = a.Snapshot().Rule("alpha")
		return rule.Running
	})
	conn, err := net.Dial("tcp", rule.Address)
	if err != nil {
		a.t.Fatal(err)
	}
	_ = conn.Close()
	return rule.Address
}

const alpha = `
rules:
- name: alpha
  listen:
    host: 127.0.0.1
`

const captured = alpha + `
capture:
  mode: tun
  rule: alpha
`

func TestTheRulesRunInAnotherProcess(t *testing.T) {
	a := newApp(t, nil)
	a.apply(alpha)
	a.waitRunning()
	pid := a.PID()
	if pid == 0 || pid == os.Getpid() {
		t.Fatalf("the runtime runs in process %d, this is %d", pid, os.Getpid())
	}
	a.apply(alpha)
	if a.PID() != pid {
		t.Error("a reload started another runtime")
	}
	a.Stop()
	a.Wait()
	if a.PID() != 0 {
		t.Errorf("process %d is left after Stop", a.PID())
	}
}

func TestARuntimeThatDiesIsStartedAgain(t *testing.T) {
	a := newApp(t, nil)
	a.apply(alpha)
	a.waitRunning()
	pid := a.PID()
	process, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Kill(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "alpha to be told down", func() bool {
		rule, ok := a.Snapshot().Rule("alpha")
		return ok && !rule.Running && rule.Err != nil
	})
	select {
	case err := <-a.told.reapplied:
		if err != nil {
			t.Fatalf("Reapplied(%v)", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the runtime was not started again")
	}
	a.waitRunning()
	if a.PID() == pid || a.PID() == 0 {
		t.Errorf("the runtime runs in process %d again", a.PID())
	}
}

// requireUnelevated skips a test that selects the transparent proxy where the runtime could open it for real.
func requireUnelevated(t *testing.T) {
	t.Helper()
	if isElevated() {
		t.Skip("has administrator privileges, with which the runtime would capture the traffic of this machine")
	}
	if !api.TUNSupported {
		t.Skip("no transparent proxy on this system")
	}
}

// fakeService is a privileged service of a directory, whose processes have the privileges of the tests alone.
type fakeService struct {
	t   *testing.T
	dir string
	// release has Prepare return, and declined with elevate.ErrDenied.
	release  <-chan struct{}
	declined bool
	prepared atomic.Int32
	// user, unless empty, is another than that of the tests, who are root then.
	user string

	mu      sync.Mutex
	running bool
}

// newFakeService is a service whose prompt waits for release, unless nil.
func newFakeService(t *testing.T, release <-chan struct{}) *fakeService {
	t.Helper()
	// Under the temporary directory of the system: the path of a Unix socket is limited to 104 bytes on macOS.
	base := ""
	if runtime.GOOS != "windows" {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "jw")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeService{t: t, dir: dir, release: release}
	t.Cleanup(func() {
		waitFor(t, "the privileged service to be done", func() bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return !f.running
		})
		_ = os.RemoveAll(dir)
	})
	return f
}

func (f *fakeService) Prepare(ctx context.Context) error {
	if f.declined {
		return elevate.ErrDenied
	}
	f.prepared.Add(1)
	if f.release == nil {
		return nil
	}
	select {
	case <-f.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *fakeService) socket() string { return filepath.Join(f.dir, "s") }

func (f *fakeService) Dial(ctx context.Context) (net.Conn, error) {
	for {
		f.mu.Lock()
		if !f.running {
			f.running = true
			go f.manage()
		}
		f.mu.Unlock()
		conn, err := net.Dial("unix", f.socket())
		if err == nil {
			return conn, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// manage runs the service, again after it failed, as a service manager does.
func (f *fakeService) manage() {
	exe, err := os.Executable()
	for err == nil {
		args := []string{service, f.dir}
		if f.user != "" {
			args = append(args, f.user)
		}
		cmd := exec.Command(exe, args...)
		cmd.Stderr = os.Stderr
		if cmd.Run() == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = false
}

func (f *fakeService) Pending() bool {
	_, err := os.Stat(filepath.Join(f.dir, privileged.StateFile))
	return err == nil
}

// serveAsService is the service for user, that of the tests when empty.
func serveAsService(dir, user string) int {
	log.DisableAlerts()
	socket := filepath.Join(dir, "s")
	_ = os.Remove(socket)
	listener, err := net.Listen("unix", socket)
	if err == nil {
		if err = os.Chmod(socket, 0o666); user == "" {
			user, err = testUser()
		}
		sockets := filepath.Join(dir, "sockets")
		if err == nil {
			err = os.MkdirAll(sockets, 0o711)
		}
		if err == nil {
			err = Serve(context.Background(), privileged.Host{Listener: listener, User: user, StateDir: dir, PrivateDir: filepath.Join(dir, "private"), SocketDir: sockets, Idle: 5 * time.Second})
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, service+":", err)
		return 1
	}
	return 0
}

// testUser is the user of this process, as told by a connection to itself.
func testUser() (string, error) {
	dir, err := os.MkdirTemp("", "jw")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	listener, err := net.Listen("unix", filepath.Join(dir, "u"))
	if err != nil {
		return "", err
	}
	defer listener.Close()
	conn, err := net.Dial("unix", listener.Addr().String())
	if err != nil {
		return "", err
	}
	defer conn.Close()
	other, err := listener.Accept()
	if err != nil {
		return "", err
	}
	defer func() { _ = other.Close() }()
	return asuser.Peer(other)
}

func (a *app) runtimeElevated() bool {
	now := a.place.look()
	return a.PID() != 0 && now.pid == a.PID() && now.result.Elevated
}

func TestTheTransparentProxyHasAnElevatedRuntimeTakeOver(t *testing.T) {
	requireUnelevated(t)
	previous := elevationGrace
	elevationGrace = 100 * time.Millisecond
	t.Cleanup(func() { elevationGrace = previous })
	release := make(chan struct{})
	service := newFakeService(t, release)
	a := newApp(t, service)
	a.apply(alpha)
	a.waitRunning()
	plain := a.PID()

	// The rule serves on while the prompt waits, the transparent proxy shown as selected.
	a.capture()
	if a.PID() != plain || a.Snapshot().TUNRule != "alpha" {
		t.Fatalf("process %d, TUN rule %q while the prompt waits, want %d and alpha", a.PID(), a.Snapshot().TUNRule, plain)
	}
	a.waitRunning()
	close(release)
	select {
	case <-a.told.reapplied:
	case <-time.After(20 * time.Second):
		t.Fatal("the runtime with administrator privileges did not take over")
	}
	if !a.runtimeElevated() || a.PID() == plain || service.prepared.Load() != 1 {
		t.Fatalf("elevated %v in process %d after %d starts", a.runtimeElevated(), a.PID(), service.prepared.Load())
	}
	waitFor(t, "the runtime before to be gone", func() bool { return !alive(plain) })
	elevated := a.PID()
	a.capture()
	if a.PID() != elevated {
		t.Error("a reload replaced the runtime with administrator privileges")
	}

	// Once it is off, the runtime has no more privileges than the app.
	a.apply(alpha)
	a.waitRunning()
	if a.runtimeElevated() || a.Snapshot().TUNRule != "" {
		t.Errorf("elevated %v with the TUN rule %q once the transparent proxy is off", a.runtimeElevated(), a.Snapshot().TUNRule)
	}
}

func TestDeclinedPrivilegesLeaveTheRulesRunning(t *testing.T) {
	requireUnelevated(t)
	a := newApp(t, &fakeService{t: t, dir: t.TempDir(), declined: true})
	a.capture()
	waitFor(t, "alpha to tell the privileges are missing", func() bool {
		rule, ok := a.Snapshot().Rule("alpha")
		return ok && rule.Err != nil
	})
	rule, _ := a.Snapshot().Rule("alpha")
	if !strings.Contains(rule.Err.Error(), "privileges") || a.runtimeElevated() {
		t.Errorf("alpha = %+v, elevated %v", rule, a.runtimeElevated())
	}
	a.apply(alpha)
	a.waitRunning()
}

func TestTurningTheTransparentProxyOffDropsThePrompt(t *testing.T) {
	requireUnelevated(t)
	previous := elevationGrace
	elevationGrace = 50 * time.Millisecond
	t.Cleanup(func() { elevationGrace = previous })
	a := newApp(t, newFakeService(t, make(chan struct{})))
	a.capture()
	a.apply(alpha)
	a.waitRunning()
	if rule := a.Snapshot().TUNRule; rule != "" {
		t.Errorf("TUN rule = %q once it is off", rule)
	}
}

// quit has the app quit, its runtime left running.
func (a *app) quit() {
	a.t.Helper()
	a.Leave()
	a.Wait()
}

func TestTheRuntimeRunsOnWithoutTheApp(t *testing.T) {
	first := newApp(t, nil)
	first.apply(alpha)
	address := first.waitRunning()
	pid, dir := first.PID(), first.options.Dir
	if first.Resumed() {
		t.Error("the runtime of the first app is one of an earlier app")
	}
	conn, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	first.quit()
	if again, err := net.Dial("tcp", address); err != nil {
		t.Fatalf("the rule no longer serves without the app: %v", err)
	} else {
		_ = again.Close()
	}

	// The next run takes it up, and the connections go on.
	second := newAppIn(t, dir, nil)
	if !second.Resumed() || second.PID() != pid {
		t.Fatalf("resumed %v in process %d, want %d", second.Resumed(), second.PID(), pid)
	}
	second.apply(alpha)
	if got := second.waitRunning(); got != address {
		t.Errorf("alpha serves at %s, want %s as before", got, address)
	}
	_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, err := conn.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("the connection from before = %v, want it open", err)
	}
	second.Stop()
	second.Wait()
	waitFor(t, "the runtime to be gone", func() bool { return second.PID() == 0 })
	if _, err := net.Dial("tcp", address); err == nil {
		t.Error("the rule serves after Stop")
	}
	if now := second.place.look(); now.held || now.task.ID != "" {
		t.Errorf("process %d, task %q are left after Stop", now.pid, now.task.ID)
	}
}

func TestARuntimeOfAnotherBuildIsReplaced(t *testing.T) {
	first := newApp(t, nil)
	first.apply(alpha)
	first.waitRunning()
	pid := first.PID()
	first.quit()
	previous := buildOf
	buildOf = func() (string, error) { return "another", nil }
	t.Cleanup(func() { buildOf = previous })
	second := newAppIn(t, first.options.Dir, nil)
	second.apply(alpha)
	second.waitRunning()
	if second.Resumed() || second.PID() == pid {
		t.Errorf("resumed %v in process %d of another build", second.Resumed(), second.PID())
	}
}

func TestARuntimeThatIsGoneIsStartedAgain(t *testing.T) {
	first := newApp(t, nil)
	first.apply(alpha)
	first.waitRunning()
	pid := first.PID()
	first.quit()
	process, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Kill(); err != nil {
		t.Fatal(err)
	}
	second := newAppIn(t, first.options.Dir, nil)
	second.apply(alpha)
	second.waitRunning()
	if second.Resumed() || second.PID() == pid {
		t.Errorf("resumed %v in process %d", second.Resumed(), second.PID())
	}
}

func TestStopRunning(t *testing.T) {
	a := newApp(t, nil)
	a.apply(alpha)
	address := a.waitRunning()
	a.quit()
	if found, err := StopRunning(a.options.Dir); !found || err != nil {
		t.Fatalf("StopRunning = %v, %v", found, err)
	}
	if _, err := net.Dial("tcp", address); err == nil {
		t.Error("the rule serves after StopRunning")
	}
	if found, err := StopRunning(a.options.Dir); found || err != nil {
		t.Errorf("StopRunning again = %v, %v; want none to stop", found, err)
	}
}

// TestTheRuntimeListensForItsUser has the runtime of each config directory serve at unix sockets of its own, for this user
// alone, also where a killed one left them, and its metrics at the port the settings name.
func TestTheRuntimeListensForItsUser(t *testing.T) {
	first, second := newApp(t, nil), newAppIn(t, filepath.Join(t.TempDir(), strings.Repeat("long", 25)), nil)
	for _, a := range []*app{first, second} {
		a.apply(alpha)
		a.waitRunning()
		at := a.current().live
		for _, address := range []string{at.api, at.metrics} {
			path := boredconfig.Address(address).Unix()
			if path == "" || len(path) > maxSocketPath {
				t.Fatalf("it serves at %q", address)
			}
			if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
				t.Errorf("%s: %v, %v", path, info, err)
			}
		}
	}
	if dir := filepath.Dir(boredconfig.Address(second.current().live.api).Unix()); dir == filepath.Dir(second.place.path) {
		t.Errorf("the sockets of a long path are in %s", dir)
	}

	pid, port := first.PID(), freePort()
	first.apply(alpha + fmt.Sprintf("metrics: {port: %d}\n", port))
	first.waitRunning()
	if address := fmt.Sprintf("127.0.0.1:%d", port); first.PID() != pid || first.current().live.metrics != address || !listens(address) {
		t.Errorf("the metrics of process %d are at %s, want %s of %d", first.PID(), first.current().live.metrics, address, pid)
	}
	if text, err := first.current().live.client.Metrics(t.Context(), "bored_rule_running"); err != nil || len(text) == 0 {
		t.Errorf("Metrics() = %s, %v", text, err)
	}
	first.apply(alpha)
	if at := first.current().live.metrics; boredconfig.Address(at).Unix() == "" {
		t.Errorf("the metrics are at %s once the settings name no port", at)
	}

	kill(t, pid)
	waitFor(t, "the runtime to be started again", func() bool { return first.PID() != 0 && first.PID() != pid })
	first.waitRunning()

	if runtime.GOOS != "windows" {
		// The next app finds the config directory by a short path, and the one after it by the long one: the runtime moves.
		short := filepath.Join(t.TempDir(), "s")
		if err := os.Symlink(second.options.Dir, short); err != nil {
			t.Fatal(err)
		}
		pid, long := second.PID(), second.options.Dir
		for _, dir := range []string{short, long} {
			second.quit()
			second = newAppIn(t, dir, nil)
			second.apply(alpha)
			second.waitRunning()
			if second.PID() != pid {
				t.Errorf("process %d serves by %s, want %d", second.PID(), dir, pid)
			}
		}
	}

	// The directory made for the sockets goes with them.
	dir := filepath.Dir(boredconfig.Address(second.current().live.api).Unix())
	second.Stop()
	waitFor(t, "the directory of the sockets to go", func() bool { _, err := os.Stat(dir); return errors.Is(err, os.ErrNotExist) })
}

// TestTheRuntimeWaitsForItsSockets has a runtime that cannot serve at a socket not run, and one do once it can.
func TestTheRuntimeWaitsForItsSockets(t *testing.T) {
	for _, name := range []string{apiSocket, metricsSocket} {
		a := newApp(t, nil)
		dir := socketsOf(a.place.path)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		taken := put(t, filepath.Join(dir, name), "a file")
		if err := a.Apply(parse(t, alpha)); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("Apply = %v, want an error of %s", err, name)
		}
		if got := content(t, taken); got != "a file" {
			t.Errorf("the file at %s has %q", name, got)
		}
		if err := os.Remove(taken); err != nil {
			t.Fatal(err)
		}
		a.waitRunning()
		waitFor(t, "the statistics", func() bool { return !a.Traffic().Since().IsZero() })
	}
}

// TestARuntimeWithPrivilegesRunsOn has the next app take up the one with administrator privileges without asking for
// them again, and replace it once the transparent proxy is off.
func TestARuntimeWithPrivilegesRunsOn(t *testing.T) {
	requireUnelevated(t)
	service := newFakeService(t, nil)
	first := newApp(t, service)
	first.apply(alpha)
	first.capture()
	waitFor(t, "the runtime with administrator privileges", first.runtimeElevated)
	pid := first.PID()
	first.quit()

	second := newAppIn(t, first.options.Dir, service)
	second.capture()
	if second.PID() != pid || service.prepared.Load() != 1 {
		t.Fatalf("process %d after %d starts, want %d after one", second.PID(), service.prepared.Load(), pid)
	}
	second.apply(alpha)
	second.waitRunning()
	if second.runtimeElevated() || second.PID() == pid {
		t.Errorf("elevated %v in process %d once the transparent proxy is off", second.runtimeElevated(), second.PID())
	}
}

// kill ends the process pid as a crash does.
func kill(t *testing.T, pid int) {
	t.Helper()
	process, err := os.FindProcess(pid)
	if err == nil {
		err = process.Kill()
	}
	if err != nil {
		t.Fatal(err)
	}
}

// TestARuntimeThatFailsGoesOnWithoutTheApp has the rules of a runtime that dies serve again with no app to see to it, and
// stay away once they are stopped.
func TestARuntimeThatFailsGoesOnWithoutTheApp(t *testing.T) {
	first := newApp(t, nil)
	port := freePort()
	first.apply(alpha + fmt.Sprintf("    port: %d\n", port))
	address := first.waitRunning()
	pid := first.PID()
	first.quit()
	kill(t, pid)
	serves := func() bool {
		conn, err := net.Dial("tcp", address)
		if err == nil {
			_ = conn.Close()
		}
		return err == nil
	}
	waitFor(t, "the rule to be gone", func() bool { return !serves() })
	waitFor(t, "the rule to serve again", serves)
	if found, err := StopRunning(first.options.Dir); !found || err != nil {
		t.Fatalf("StopRunning = %v, %v", found, err)
	}
	time.Sleep(2 * keepDelay)
	if serves() {
		t.Error("the rule serves after StopRunning")
	}
}

// TestStoppedWhileTheRuntimeIsDown has none come back that failed just before.
func TestStoppedWhileTheRuntimeIsDown(t *testing.T) {
	a := newApp(t, nil)
	a.apply(alpha)
	a.waitRunning()
	kill(t, a.PID())
	waitFor(t, "the runtime to be down", func() bool { return a.PID() == 0 })
	a.Stop()
	a.Wait()
	time.Sleep(2 * keepDelay)
	if now := a.place.look(); now.held {
		t.Errorf("process %d came back after Stop", now.pid)
	}
}

// TestThePrivilegedServiceGoesOn has the service that fails go on without the app, which takes it up again, and end once
// the transparent proxy is off.
func TestThePrivilegedServiceGoesOn(t *testing.T) {
	requireUnelevated(t)
	service := newFakeService(t, nil)
	a := newApp(t, service)
	a.apply(alpha)
	a.capture()
	waitFor(t, "the runtime with administrator privileges", a.runtimeElevated)
	pid := a.PID()
	kill(t, pid)
	select {
	case <-a.told.reapplied:
	case <-time.After(20 * time.Second):
		t.Fatal("the service did not go on")
	}
	if !a.runtimeElevated() || a.PID() == pid || service.prepared.Load() != 1 {
		t.Fatalf("elevated %v in process %d, prepared %d times", a.runtimeElevated(), a.PID(), service.prepared.Load())
	}
	a.apply(alpha)
	a.waitRunning()
	if a.runtimeElevated() || service.Pending() {
		t.Errorf("elevated %v, service pending %v once the transparent proxy is off", a.runtimeElevated(), service.Pending())
	}
}

// TestTheTransparentProxyTurnedOffWhileTheServiceIsDown has a service that failed not come back.
func TestTheTransparentProxyTurnedOffWhileTheServiceIsDown(t *testing.T) {
	requireUnelevated(t)
	service := newFakeService(t, nil)
	a := newApp(t, service)
	a.capture()
	waitFor(t, "the runtime with administrator privileges", a.runtimeElevated)
	kill(t, a.PID())
	a.apply(alpha)
	a.waitRunning()
	time.Sleep(time.Second)
	if a.runtimeElevated() || service.Pending() {
		t.Errorf("elevated %v, service pending %v", a.runtimeElevated(), service.Pending())
	}
}

// earlierKeeper is the Keeper of the runtime of an earlier JumpWay, which listened until it is stopped.
type earlierKeeper struct {
	Keeper
	net.Listener
}

func (k earlierKeeper) Stop(context.Context) error { return k.Close() }

// TestTheRuntimeOfAnEarlierJumpWayIsStopped checks that what an update finds ends, and its task goes.
func TestTheRuntimeOfAnEarlierJumpWayIsStopped(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	path := savedPath(t.TempDir())
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := os.WriteFile(path, fmt.Appendf(nil, `{"address": %q, "secret": "s", "file": "/config.yaml"}`, address), 0o600); err != nil {
		t.Fatal(err)
	}
	p := place{path: path, privileged: &fakeService{dir: t.TempDir()}, keeper: func() Keeper { return earlierKeeper{Listener: listener} }}
	p.endEarlier()
	if listens(address) {
		t.Error("the runtime still listens")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("its task: %v, want it gone", err)
	}
}

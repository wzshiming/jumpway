package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/wzshiming/sysproxy"

	"github.com/wzshiming/jumpway/app/systemproxy"
)

// testProxy names the variable of the environment that has a process of the tests take a file for the system proxy.
const testProxy = "JUMPWAY_TEST_SYSTEM_PROXY"

// fileProxy is a system whose proxy settings are in a file.
type fileProxy struct{ path string }

func (f fileProxy) Get() (s sysproxy.Settings, err error) {
	data, err := os.ReadFile(f.path)
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	return s, err
}

func (f fileProxy) Set(s sysproxy.Settings) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(f.path, data, 0o600)
}

func (fileProxy) Each(sysproxy.Settings, bool) error { return errors.New("not one by one") }

// useSystemProxy has this process, and those it starts, take a file for the system proxy, and pointAt sets that as JumpWay
// does.
func useSystemProxy(t *testing.T) (system fileProxy, pointAt func(dir string)) {
	t.Helper()
	system = fileProxy{filepath.Join(t.TempDir(), "proxy.json")}
	t.Setenv(testProxy, system.path)
	previous := proxySystem
	proxySystem = system
	t.Cleanup(func() { proxySystem = previous })
	return system, func(dir string) {
		t.Helper()
		ours := sysproxy.Settings{HTTP: "127.0.0.1:1"}
		if err := system.Set(ours); err != nil {
			t.Fatal(err)
		}
		if err := systemproxy.Write(dir, systemproxy.Left{Rule: "alpha", Address: ours.HTTP, Saved: &sysproxy.Settings{HTTP: "before:1"}, Now: &ours}); err != nil {
			t.Fatal(err)
		}
	}
}

func (f fileProxy) wants(t *testing.T, when, want string) {
	t.Helper()
	if now, err := f.Get(); err != nil || now.HTTP != want {
		t.Errorf("%s: the system proxy is %q, %v; want %q", when, now.HTTP, err, want)
	}
}

const ours, before = "127.0.0.1:1", "before:1"

// TestTheSystemProxyIsPutBackByTheRuntime has the runtime end with nobody else left, and by an app that sees to it itself.
func TestTheSystemProxyIsPutBackByTheRuntime(t *testing.T) {
	system, pointAt := useSystemProxy(t)
	good := proxyAt("127.0.0.1:0")

	t.Run("the app has it end", func(t *testing.T) {
		p, task := taskOf(t, "a", good)
		pointAt(task.Dir)
		runtime := startRuntime(t, p.path)
		p.tells(t, good)
		p.discard()
		if err := p.nudge(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		runtime.code(t)
		system.wants(t, "replaced by the app", ours)
	})
	t.Run("refused as it is started again", func(t *testing.T) {
		p, task := taskOf(t, "a", "proxies: [{name: a, listen: nowhere}]")
		pointAt(task.Dir)
		startRuntime(t, p.path).code(t)
		system.wants(t, "an app waits for it", ours)
		if err := task.write(p.path); err != nil {
			t.Fatal(err)
		}
		startRuntime(t, p.path).code(t)
		system.wants(t, "it goes on for one that failed", before)
	})
	t.Run("the session ends", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("no signal ends it")
		}
		p, task := taskOf(t, "a", good)
		pointAt(task.Dir)
		runtime := startRuntime(t, p.path)
		p.tells(t, good)
		if err := runtime.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		runtime.code(t)
		system.wants(t, "crashed", ours)
		runtime = startRuntime(t, p.path)
		waitFor(t, "the runtime to go on", func() bool { now := p.look(); return now.serves() })
		system.wants(t, "gone on", ours)
		if err := runtime.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if code := runtime.code(t); code != 0 {
			t.Errorf("exit code %d", code)
		}
		system.wants(t, "at the end of the session", before)
		if now := p.look(); now.task.ID != "" {
			t.Error("the task is left")
		}
	})
}

// TestStoppedInATerminal has the rules of an app that runs stop for good by StopRunning, and start again by the user alone.
func TestStoppedInATerminal(t *testing.T) {
	system, pointAt := useSystemProxy(t)
	a := newApp(t, nil)
	a.apply(alpha)
	address := a.waitRunning()
	pointAt(a.options.Dir)
	if found, err := StopRunning(a.options.Dir); !found || err != nil {
		t.Fatalf("StopRunning = %v, %v", found, err)
	}
	system.wants(t, "after StopRunning", before)
	select {
	case <-a.told.stopped:
	case <-time.After(20 * time.Second):
		t.Fatal("the app is not told")
	}
	time.Sleep(3 * keepDelay)
	if rule, _ := a.Snapshot().Rule("alpha"); rule.Running || !errors.Is(rule.Err, errStopped) || listens(address) {
		t.Errorf("alpha = %+v, want it stopped", rule)
	}
	if now := a.place.look(); now.held || now.task.ID != "" {
		t.Errorf("found %+v after StopRunning", now)
	}
	a.apply(alpha)
	a.waitRunning()

	// It fails, and is stopped before the service starts it again.
	kill(t, a.PID())
	waitFor(t, "the runtime to be down", func() bool { return a.PID() == 0 })
	if _, err := StopRunning(a.options.Dir); err != nil {
		t.Fatal(err)
	}
	select {
	case <-a.told.stopped:
	case <-time.After(20 * time.Second):
		t.Fatal("the app is not told of the second")
	}
}

// TestAServingRuntimeThatIsReplacedIsTold is of an update, whose app keeps the system proxy.
func TestAServingRuntimeThatIsReplacedIsTold(t *testing.T) {
	first := newApp(t, nil)
	if first.Replaces() {
		t.Error("the first app replaces a runtime")
	}
	first.apply(alpha)
	first.waitRunning()
	first.quit()
	previous := buildOf
	buildOf = func() (string, error) { return "another", nil }
	t.Cleanup(func() { buildOf = previous })
	if second := newAppIn(t, first.options.Dir, nil); !second.Replaces() || second.Resumed() {
		t.Errorf("replaces %v, resumed %v; want it replaced", second.Replaces(), second.Resumed())
	}
}

// TestTheRuntimeChecksItself is of the check of its watchdog.
func TestTheRuntimeChecksItself(t *testing.T) {
	a := newApp(t, nil)
	a.apply(alpha)
	a.waitRunning()
	j := &job{}
	j.asked.Store(new(a.current().live.api))
	if err := j.answers(t.Context()); err != nil {
		t.Errorf("answers() = %v of one that runs", err)
	}
	// It takes the connection alone.
	hung, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer hung.Close()
	j.asked.Store(new(hung.Addr().String()))
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if err := j.answers(ctx); err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Errorf("answers() = %v of one that hangs", err)
	}
}

// TestARuntimeThatFailedIsReplaced has the next app start before the keeper started the runtime again that failed.
func TestARuntimeThatFailedIsReplaced(t *testing.T) {
	first := newApp(t, nil)
	first.apply(alpha)
	first.waitRunning()
	pid := first.PID()
	first.quit()
	kill(t, pid)
	waitFor(t, "the runtime to be gone", func() bool { return !first.Serves() })
	second := newAppIn(t, first.options.Dir, nil)
	if !second.Replaces() || second.Resumed() {
		t.Errorf("replaces %v, resumed %v; want it replaced", second.Replaces(), second.Resumed())
	}
	second.apply(alpha)
	second.waitRunning()
	if !second.Serves() {
		t.Error("alpha runs, and no runtime serves")
	}
}

// TestStoppedWhileAStartIsTriedAgain has the rules stop for good where no runtime runs, and so none has a task.
func TestStoppedWhileAStartIsTriedAgain(t *testing.T) {
	a := newApp(t, nil)
	a.apply(alpha)
	a.waitRunning()
	a.work.Lock()
	err := a.place.end()
	a.failures = 1
	_ = a.failed(errors.New("cannot start"))
	a.work.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := StopRunning(a.options.Dir); err != nil {
		t.Fatal(err)
	}
	select {
	case <-a.told.stopped:
	case <-time.After(20 * time.Second):
		t.Fatal("the app is not told")
	}
	if rule, _ := a.Snapshot().Rule("alpha"); rule.Running || !errors.Is(rule.Err, errStopped) || a.Serves() {
		t.Errorf("alpha = %+v, want it stopped", rule)
	}
	a.apply(alpha)
	a.waitRunning()
	if a.place.markedStopped() {
		t.Error("the rules are told stopped once they were started again")
	}
}

package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/bored/client"
	boredconfig "github.com/wzshiming/bored/config"

	"github.com/wzshiming/jumpway/app/api"
	headless "github.com/wzshiming/jumpway/app/bored"
	"github.com/wzshiming/jumpway/app/boredapi"
	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
)

// process is a runtime the tests start themselves, in place of a keeper.
type process struct {
	*exec.Cmd
	ended  chan struct{}
	stderr bytes.Buffer
}

func startRuntime(t *testing.T, path string) *process {
	t.Helper()
	p := &process{Cmd: exec.Command(os.Args[0], privileged.RuntimeCommand, path), ended: make(chan struct{})}
	p.Stderr = &p.stderr
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(p.ended)
		_ = p.Wait()
	}()
	t.Cleanup(func() {
		_ = p.Process.Kill()
		<-p.ended
	})
	return p
}

// code waits for the process to end, and is its exit code.
func (p *process) code(t *testing.T) int {
	t.Helper()
	select {
	case <-p.ended:
		return p.ProcessState.ExitCode()
	case <-time.After(20 * time.Second):
		t.Fatalf("the runtime runs on:\n%s", p.stderr.String())
		return 0
	}
}

// taskOf is a place with a task whose generated configuration is text.
func taskOf(t *testing.T, id, text string) (place, task) {
	t.Helper()
	dir := t.TempDir()
	p := place{path: savedPath(dir), privileged: &fakeService{dir: t.TempDir()}}
	task := task{ID: id, Dir: dir, File: beside(p.path, generatedFile), Environ: os.Environ(), WorkDir: dir}
	put(t, task.File, text)
	if err := task.write(p.path); err != nil {
		t.Fatal(err)
	}
	return p, task
}

// tells waits for the result of text.
func (p place) tells(t *testing.T, text string) result {
	t.Helper()
	var now state
	waitFor(t, "the result", func() bool {
		now = p.look()
		return now.result.Config == hashOf([]byte(text))
	})
	return now.result
}

// change has the runtime take text.
func (p place) change(t *testing.T, text string) result {
	t.Helper()
	put(t, beside(p.path, generatedFile), text)
	if err := p.nudge(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	return p.tells(t, text)
}

func proxyAt(address string) string {
	return "proxies: [{name: a, listen: '" + address + "'}]\n"
}

func TestTheRuntimeTellsWhatBecameOfTheConfiguration(t *testing.T) {
	good := proxyAt("127.0.0.1:0")
	p, task := taskOf(t, "a", good)
	runtime := startRuntime(t, p.path)
	r := p.tells(t, good)
	if r.ID != task.ID || r.PID != runtime.Process.Pid || r.Refused || r.Down || r.Error != "" {
		t.Errorf("told %+v of process %d", r, runtime.Process.Pid)
	}
	if now := p.look(); !now.serves() || now.pid != runtime.Process.Pid {
		t.Errorf("found %+v", now)
	}

	// Two of a home directory never run at once.
	second := startRuntime(t, p.path)
	if code := second.code(t); code == 0 || !strings.Contains(second.stderr.String(), errLocked.Error()) {
		t.Errorf("a second runtime ends with %d: %s", code, second.stderr.String())
	}

	// One that is refused leaves the one before.
	if r := p.change(t, "proxies: [{name: a, listen: nowhere}]"); !r.Refused || r.Down || r.Error == "" {
		t.Errorf("told %+v of one that is refused", r)
	}
	// What fails of one is told, and the rest runs.
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	if r := p.change(t, proxyAt(taken.Addr().String())); r.Refused || r.Down || !strings.Contains(r.Error, "a: ") {
		t.Errorf("told %+v of an address that is taken", r)
	}

	// The same settings are written with another serial, and told of again.
	again := good + "# 2\n"
	if r := p.change(t, again); r.Error != "" {
		t.Errorf("told %+v", r)
	}

	// It ends once its task is gone and it is told to look.
	p.discard()
	if err := p.nudge(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if code := runtime.code(t); code != 0 {
		t.Errorf("the runtime ends with %d: %s", code, runtime.stderr.String())
	}
	if now := p.look(); now.held {
		t.Error("the lock is held by a runtime that ended")
	}
}

func TestARuntimeThatHasNothingToDoEnds(t *testing.T) {
	t.Run("the first configuration is refused", func(t *testing.T) {
		const text = "proxies: [{name: a, listen: nowhere}]"
		p, _ := taskOf(t, "a", text)
		if code := startRuntime(t, p.path).code(t); code != 0 {
			t.Errorf("exit code %d, want 0, as it would be refused again", code)
		}
		if r := p.tells(t, text); !r.Refused || !r.Down {
			t.Errorf("told %+v", r)
		}
		if now := p.look(); now.task.ID != "" {
			t.Error("the task is left")
		}
	})
	t.Run("the task is for the privileged service", func(t *testing.T) {
		p, task := taskOf(t, "a", proxyAt("127.0.0.1:0"))
		task.Elevated = true
		if err := task.write(p.path); err != nil {
			t.Fatal(err)
		}
		if code := startRuntime(t, p.path).code(t); code != 0 {
			t.Errorf("exit code %d", code)
		}
		if now := p.look(); now.task.ID != "a" || now.result.ID != "" {
			t.Errorf("found %+v, want the task left alone", now)
		}
	})
	t.Run("there is no task", func(t *testing.T) {
		if code := startRuntime(t, savedPath(t.TempDir())).code(t); code != 0 {
			t.Errorf("exit code %d", code)
		}
	})
}

// TestTheConfigurationIsTakenOnce has Start not followed by a Reload of the same file, and one that is written meanwhile
// not missed.
func TestTheConfigurationIsTakenOnce(t *testing.T) {
	p, task := taskOf(t, "a", "# 1\n")
	j := &job{path: p.path, task: task}
	calls := 0
	count := func(*boredconfig.Config) error { calls++; return nil }
	if _, taken := j.apply(count); calls != 1 || !taken {
		t.Errorf("taken %d times, want once", calls)
	}
	if _, taken := j.apply(count); calls != 1 || taken {
		t.Errorf("taken %d times after a needless signal, want once", calls)
	}
	put(t, task.File, "# 2\n")
	calls = 0
	r, _ := j.apply(func(*boredconfig.Config) error {
		if calls++; calls == 1 {
			put(t, task.File, "# 3\n")
		}
		return nil
	})
	if calls != 2 || r.Config != hashOf([]byte("# 3\n")) {
		t.Errorf("taken %d times, told of %s; want the one written meanwhile", calls, r.Config)
	}
}

// TestNoOtherProcessIsSignalled has the process ID of a result be used again.
func TestNoOtherProcessIsSignalled(t *testing.T) {
	signals, stop, err := headless.NotifyReloads()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	quiet := func(what string, p place) {
		t.Helper()
		if err := p.nudge(context.Background(), false); err != nil {
			t.Error(err)
		}
		select {
		case <-signals:
			t.Errorf("this process is signalled with %s", what)
		case <-time.After(100 * time.Millisecond):
		}
	}
	p, _ := taskOf(t, "a", "")
	if err := (result{ID: "a", PID: os.Getpid()}).write(nil, p.path); err != nil {
		t.Fatal(err)
	}
	quiet("no runtime there", p)
	if now := p.look(); now.held || now.serves() {
		t.Errorf("found %+v by a stale result", now)
	}
	release, err := takeLock(nil, beside(p.path, lockFile))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := (result{ID: "a", PID: os.Getpid() + 1}).write(nil, p.path); err != nil {
		t.Fatal(err)
	}
	quiet("the result of another process", p)
	if err := (result{ID: "a", PID: os.Getpid()}).write(nil, p.path); err != nil {
		t.Fatal(err)
	}
	if err := p.nudge(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-signals:
	case <-time.After(10 * time.Second):
		t.Error("the runtime is not signalled")
	}
}

// TestThePrivilegedServiceRefusesAnotherConfiguration has a second home directory ask the service while it runs.
func TestThePrivilegedServiceRefusesAnotherConfiguration(t *testing.T) {
	service := newFakeService(t, nil)
	var places []place
	for _, id := range []string{"a", "b"} {
		p, task := taskOf(t, id, "")
		put(t, task.File, "# "+id+"\n")
		task.Elevated = true
		if err := task.write(p.path); err != nil {
			t.Fatal(err)
		}
		p.privileged = service
		places = append(places, p)
	}
	if err := places[0].nudge(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if r := places[0].tells(t, "# a\n"); !r.Elevated || r.Refused || r.Error != "" {
		t.Fatalf("told %+v", r)
	}
	if err := places[1].nudge(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if r := places[1].tells(t, "# b\n"); !r.Refused || !r.Down || !strings.Contains(r.Error, "another configuration") {
		t.Errorf("told %+v", r)
	}
	// A connection that tells nothing, or what an earlier JumpWay does, is none.
	for _, line := range []string{"", `{"forget":true}`} {
		if err := places[0].greet(context.Background(), line); err != nil {
			t.Error(err)
		}
	}
	if now := places[0].look(); !now.serves() || !now.elevated() {
		t.Errorf("found %+v", now)
	}
	places[1].discard()
	if err := places[0].end(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the service to have nothing to go on with", func() bool { return !service.Pending() })
}

func TestTheTestsGoThroughTheRuntime(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "here") }))
	defer server.Close()
	previous := leaseFor
	leaseFor = 500 * time.Millisecond
	t.Cleanup(func() { leaseFor = previous })
	a := newApp(t, nil)
	if _, err := a.ProbeTransport(t.Context(), api.ProbeVia{Rule: "alpha"}); err == nil {
		t.Error("a test goes through a rule before any is applied")
	}
	a.apply(alpha + "- name: beta\n  listen: {host: 127.0.0.1}\n  forward: {host: 127.0.0.1, port: 1}\n- name: off\n  disabled: true\n  listen: {host: 127.0.0.1}\n")
	address, pid := a.waitRunning(), a.PID()
	probes := func() (n int) {
		view := a.current()
		for _, entry := range view.entries {
			if of, ok := view.names.Entry(entry.Name); ok && of.Kind == translate.KindProbe {
				n++
			}
		}
		return n
	}
	for _, via := range []api.ProbeVia{{}, {Rule: "alpha"}, {Rule: "off"}} {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		transport, err := a.ProbeTransport(ctx, via)
		if err != nil {
			t.Fatalf("%+v: %v", via, err)
		}
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
		response, err := transport.RoundTrip(request)
		if err != nil {
			t.Fatalf("%+v: %v", via, err)
		}
		if body, _ := io.ReadAll(response.Body); string(body) != "here" {
			t.Errorf("%+v answers %q", via, body)
		}
		_ = response.Body.Close()
		if probes() == 0 {
			t.Errorf("%+v went through no proxy of the runtime", via)
		}
		// Not before its own test: its way may have the runtime download databases.
		if view := a.current(); view.names != nil {
			_, runs := a.probes.Disabled["off"]
			if runs != (via.Rule == "off" || via.Process) {
				t.Errorf("%+v: the way of the disabled rule is there: %v", via, runs)
			}
		}
		cancel()
	}
	echo, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		b := make([]byte, 100)
		for {
			n, from, err := echo.ReadFrom(b)
			if err != nil {
				return
			}
			_, _ = echo.WriteTo(b[:n], from)
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	conn, err := a.ProbePacket(ctx, api.ProbeVia{Rule: "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = conn.WriteTo([]byte("ping"), echo.LocalAddr())
	b := make([]byte, 100)
	if n, _, err := conn.ReadFrom(b); err != nil || string(b[:n]) != "ping" {
		t.Errorf("read %q, %v", b[:n], err)
	}
	_ = conn.Close()
	cancel()

	for via, want := range map[api.ProbeVia]string{
		{Rule: "gamma"}:                `rule "gamma" does not exist`,
		{Rule: "beta"}:                 "forwards a port",
		{Node: "gamma"}:                `node "gamma" does not exist`,
		{Rule: "alpha", Node: "gamma"}: "only one of them",
	} {
		if _, err := a.ProbeTransport(t.Context(), via); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v = %v, want %q", via, err, want)
		}
	}
	if len(a.Snapshot().Rules) != 2 {
		t.Errorf("the state tells of the proxies of the tests: %+v", a.Snapshot().Rules)
	}
	waitFor(t, "the proxies of the tests to go", func() bool { return a.current().live != nil && len(a.current().entries) != 0 && probes() == 0 })
	if got := a.waitRunning(); got != address || a.PID() != pid {
		t.Errorf("alpha serves at %s in process %d, want %s in %d as before", got, a.PID(), address, pid)
	}
}

func TestTheRuntimeAnswersForTheSettings(t *testing.T) {
	a := newApp(t, nil)
	if len(a.Lists()) != 0 || a.RefreshList("l") == nil {
		t.Error("lists are told of with no runtime")
	}
	put(t, filepath.Join(a.options.Dir, "l.txt"), "a.example\n")
	a.apply(alpha + `
lists: [{name: l, sources: [{file: ./l.txt, format: text}, {file: ./gone.txt, format: text}]}]
`)
	a.waitRunning()
	waitFor(t, "the list to be read", func() bool { return len(a.Lists()) == 1 && a.Lists()[0].Entries == 1 })
	put(t, filepath.Join(a.options.Dir, "l.txt"), "a.example\nb.example\n")
	if err := a.RefreshList("l"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the list to be read again", func() bool { return a.Lists()[0].Entries == 2 })
	if source := a.Lists()[0].Sources[1]; !strings.Contains(source.Error, "gone.txt") {
		t.Errorf("the source that is not there tells %+v", source)
	}
	if err := a.RefreshList("none"); err == nil {
		t.Error("a list that is none is read")
	}
	if trace, err := a.TraceRoute(t.Context(), nil, "tcp", "a.example:443", "tls"); err != nil || trace.Domain != "a.example" {
		t.Errorf("TraceRoute = %+v, %v", trace, err)
	}
}

// TestAddressesAreLocated has the databases downloaded through a rule whose proxy is not there, which goes on trying.
func TestAddressesAreLocated(t *testing.T) {
	a := newApp(t, nil)
	pending := client.Located{Status: client.LocatedPending, NamesPending: true}
	if got := a.Locate([]string{"8.8.8.8"}); !reflect.DeepEqual(got, map[string]client.Located{"8.8.8.8": pending}) || a.GeoIP() != (client.GeoIP{State: client.GeoIPIdle}) {
		t.Errorf("before a configuration is applied, Locate = %+v and the databases are %+v", got, a.GeoIP())
	}
	const settings = `
rules:
- {name: alpha, listen: {host: 127.0.0.1}}
- {name: gone, listen: {host: 127.0.0.1}, forward: {way: [{lb: ["socks5://localhost:1"]}]}}
ip_location: {resolve_domains: false, download_rule: gone}
`
	a.apply(settings)
	a.waitRunning()
	if a.GeoIP().State != client.GeoIPIdle {
		t.Errorf("the databases are %+v before a public address is asked for", a.GeoIP())
	}
	addresses := []string{"8.8.8.8", "10.0.0.1", "localhost", "other.example", "none of these"}
	var got map[string]client.Located
	waitFor(t, "the addresses", func() bool {
		got = a.Locate(addresses)
		return got["localhost"].Status == client.LocatedFound && a.GeoIP() == (client.GeoIP{State: client.GeoIPLoading})
	})
	if len(got) != 3 || got["8.8.8.8"].Status != client.LocatedPending || !got["10.0.0.1"].Private || got["10.0.0.1"].NamesPending || !slices.Contains(got["localhost"].Resolved, got["localhost"].IP) {
		t.Errorf("Locate = %+v", got)
	}

	a.apply(settings[:strings.Index(settings, "ip_location")] + "ip_location: {disabled: true}\n")
	if got := a.Locate(addresses); len(got) != 0 || a.GeoIP() != (client.GeoIP{State: client.GeoIPDisabled}) {
		t.Errorf("while it is off, Locate = %+v and the databases are %+v", got, a.GeoIP())
	}

	a.apply(settings)
	a.Stop()
	a.Wait()
	want := map[string]client.Located{"10.0.0.1": {Status: client.LocatedPending}, "localhost": {Status: client.LocatedPending}}
	if got := a.Locate([]string{"10.0.0.1", "localhost", "other.example"}); !reflect.DeepEqual(got, want) || a.GeoIP().State != client.GeoIPIdle {
		t.Errorf("while no runtime runs, Locate = %+v and the databases are %+v", got, a.GeoIP())
	}
}

func TestSnapshotOf(t *testing.T) {
	conf := parse(t, alpha+`- name: off
  disabled: true
  listen: {host: 127.0.0.1}
- name: beta
  listen: {host: 127.0.0.1, port: 81}
  forward: {host: a.example, port: 80}
capture: {mode: tun, rule: alpha}
`)
	generated, names, err := translate.Config(conf, translate.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !captures(generated) && api.TUNSupported {
		t.Error("the transparent proxy is not on")
	}
	snapshot := snapshotOf(conf, names, []client.Rule{
		{Name: "alpha", Address: "127.0.0.1:8080", Running: true},
		{Name: "tun", Error: "no privileges"},
		{Name: "beta", Address: "127.0.0.1:81", Attempt: 2, Error: "in use"},
		{Name: "another", Running: true},
	}, nil)
	if len(snapshot.Rules) != 2 {
		t.Fatalf("rules = %+v", snapshot.Rules)
	}
	one, two := snapshot.Rules[0], snapshot.Rules[1]
	if !one.Running || one.Address != "127.0.0.1:8080" || !one.HTTP || !one.SOCKS || one.Err == nil || !strings.Contains(one.Err.Error(), "no privileges") {
		t.Errorf("alpha = %+v, want it to run, and to tell why the capture does not", one)
	}
	if two.Running || two.Attempt != 2 || two.HTTP || two.Target != "a.example:80" || two.Err == nil {
		t.Errorf("beta = %+v", two)
	}
	down := errors.New("down")
	for _, rule := range snapshotOf(conf, names, []client.Rule{{Name: "alpha", Running: true}}, down).Rules {
		if rule.Running || !errors.Is(rule.Err, down) {
			t.Errorf("%+v while the runtime is down", rule)
		}
	}
}

func TestTheLogIsFollowed(t *testing.T) {
	logs := t.TempDir()
	if _, err := log.RedirectDir(logs); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = log.Close() })
	dir := t.TempDir()
	first := filepath.Join(dir, "2026_01_01_00_00_00.log")
	second := filepath.Join(dir, "2026_01_02_00_00_00.log")
	put(t, first, "from before\n")
	var follow tailer
	follow.skip(dir)
	add := func(path, text string) {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = file.WriteString(text)
		_ = file.Close()
		follow.read(dir)
	}
	add(first, "one\ntw")
	add(first, "o\n")
	add(second, "three\n")
	add(second, "four\n")
	got := content(t, log.Path())
	if !strings.HasSuffix(got, "one\ntwo\nthree\nfour\n") || strings.Contains(got, "before") {
		t.Errorf("the log of the app has %q", got)
	}

	for line, want := range map[string]string{
		`time=x level=ERROR msg="Listen it" err="a \"b\" level=INFO" rule=a`: `Listen it: a "b" level=INFO`,
		`time=x level=ERROR msg=Capture`:                                     "Capture: <nil>",
		`time=x level=INFO msg="a level=ERROR b"`:                            ": <nil>",
		"another": ": <nil>",
	} {
		message, err := errorOf(line + "\n")
		if got := fmt.Sprintf("%s: %v", message, err); got != want {
			t.Errorf("errorOf(%s) = %q, want %q", line, got, want)
		}
	}
}

// TestATestWaitsForNoOtherRule has a test go through a rule while another listens by a server that does not answer.
func TestATestWaitsForNoOtherRule(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	a := newApp(t, nil)
	a.apply(alpha + "- name: remote\n  listen:\n    host: 127.0.0.1\n    way: [{lb: ['ssh://u:p@" + silent.Addr().String() + "']}]\n")
	address := a.waitRunning()
	underway := func() bool {
		rule, ok := a.Snapshot().Rule("remote")
		return ok && !rule.Running && rule.Err == nil
	}
	if !underway() {
		t.Fatalf("the rules are %+v", a.Snapshot().Rules)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	if _, err := a.ProbeTransport(ctx, api.ProbeVia{Rule: "alpha"}); err != nil {
		t.Fatal(err)
	}
	if got := a.waitRunning(); got != address || !underway() {
		t.Errorf("alpha serves at %s, want %s as before; the rules are %+v", got, address, a.Snapshot().Rules)
	}
}

// TestATestTellsWhatItWaitedFor has the error of a test in vain name what kept it.
func TestATestTellsWhatItWaitedFor(t *testing.T) {
	a := newApp(t, nil)
	a.apply(alpha)
	a.waitRunning()
	test := func() string {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		_, err := a.ProbeTransport(ctx, api.ProbeVia{Rule: "alpha"})
		return fmt.Sprint(err)
	}
	a.work.Lock()
	if got := test(); !strings.Contains(got, "rule alpha") || !strings.Contains(got, "to take its configuration") {
		t.Errorf("while the runtime is told something: %s", got)
	}
	live := a.current().live
	a.setDown(errors.New("no such file"))
	a.leased.use(t.Context())
	_, waits, err := a.lease(api.ProbeVia{Rule: "alpha"}, false)
	if err != nil || !strings.Contains(waits, "to start (no such file)") {
		t.Errorf("without a runtime it waits for %q, %v", waits, err)
	}
	a.mu.Lock()
	a.live, a.down = live, nil
	a.mu.Unlock()
	a.work.Unlock()
}

// TestATestWaitsForTheTransparentProxy has a test change no configuration while a capture opens, which it would end.
func TestATestWaitsForTheTransparentProxy(t *testing.T) {
	entry := client.Rule{Name: "tun", Kind: client.KindTUN}
	runtime := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(client.Status{Rules: []client.Rule{entry}})
	}))
	defer runtime.Close()
	asks, err := boredapi.New(runtime.Listener.Addr().String(), "")
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t, nil)
	a.work.Lock()
	defer a.work.Unlock()
	conf := parse(t, captured)
	_, names, err := translate.Config(conf, a.translation(conf, how{}))
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.conf, a.names, a.live = conf, names, &live{client: asks}
	a.mu.Unlock()
	if _, waits, err := a.lease(api.ProbeVia{Rule: "alpha"}, false); err != nil || waits != "the transparent proxy to start" || a.probes != nil {
		t.Errorf("it waits for %q, %v, with the proxies %+v", waits, err, a.probes)
	}
	for _, entry := range []client.Rule{{Name: "tun", Running: true}, {Name: "tun", Error: "denied"}, {Name: "p"}} {
		if capturing([]client.Rule{entry}, names) {
			t.Errorf("%+v is told to start", entry)
		}
	}
}

// TestAConfigurationIsToldOfAgain has the runtime miss that it was told of one, as one that hung may, after the app gave it
// up.
func TestAConfigurationIsToldOfAgain(t *testing.T) {
	a := newApp(t, nil)
	a.apply(alpha)
	a.waitRunning()
	pid := a.PID()
	conf := parse(t, alpha+"- name: beta\n  listen:\n    host: 127.0.0.1\n")
	a.work.Lock()
	generated, _, err := translate.Config(conf, a.translation(conf, how{}))
	if err != nil {
		t.Fatal(err)
	}
	hash, err := a.generate(generated)
	if err != nil {
		t.Fatal(err)
	}
	a.late = &late{hash: hash, conf: conf}
	a.work.Unlock()
	waitFor(t, "beta to be shown running", func() bool {
		rule, _ := a.Snapshot().Rule("beta")
		return rule.Running
	})
	if a.PID() != pid {
		t.Errorf("process %d serves, want %d as before", a.PID(), pid)
	}
}

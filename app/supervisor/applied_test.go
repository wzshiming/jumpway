package supervisor

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/wzshiming/jumpway/app/lists"
	"github.com/wzshiming/jumpway/settings/config"
)

// TestARuntimeTakenUpIsShown has the next run of the app show what the runtime runs before any Apply, as while the
// settings do not load, and see to it that a runtime that dies is followed.
func TestARuntimeTakenUpIsShown(t *testing.T) {
	first := newApp(t, nil)
	first.apply(alpha + "no_proxy: {list: [bypass.example]}\n")
	address, dir := first.waitRunning(), first.options.Dir
	kept := beside(savedPath(dir), settingsFile)
	if info, err := os.Stat(kept); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the settings are kept as %v, %v; want them the user's alone", info, err)
	}
	first.quit()

	second := newAppIn(t, dir, nil)
	if !second.Resumed() {
		t.Fatal("the runtime is not taken up")
	}
	if got := second.waitRunning(); got != address {
		t.Errorf("alpha is shown at %s, want %s", got, address)
	}
	if got := second.Snapshot().NoProxy; !slices.Equal(got, []string{"bypass.example"}) {
		t.Errorf("no_proxy is shown as %q", got)
	}
	pid := second.PID()
	kill(t, pid)
	select {
	case <-second.told.reapplied:
	case <-time.After(20 * time.Second):
		t.Fatal("the runtime started again is not taken up")
	}
	second.waitRunning()
	if second.PID() == pid {
		t.Errorf("process %d is shown, which died", pid)
	}
	second.quit()

	// Those of another configuration than the runtime has tell nothing of it, nor do any that are damaged.
	for _, text := range []string{strings.Replace(content(t, kept), "generated: ", "generated: 0", 1), "settings: ["} {
		put(t, kept, text)
		next := newAppIn(t, dir, nil)
		if !next.Resumed() || len(next.Snapshot().Rules) != 0 {
			t.Errorf("resumed %v with %+v by %q", next.Resumed(), next.Snapshot().Rules, text)
		}
		next.apply(alpha)
		next.waitRunning()
		next.quit()
	}
}

// TestARuntimeTakenUpWithoutTheTransparentProxy has one that serves without it, as the user declined the privileges, not
// be shown as one that captures, nor be given a configuration that does.
func TestARuntimeTakenUpWithoutTheTransparentProxy(t *testing.T) {
	requireUnelevated(t)
	service := &fakeService{t: t, dir: t.TempDir(), declined: true}
	first := newApp(t, service)
	first.capture()
	first.waitRunning()
	first.quit()
	second := newAppIn(t, first.options.Dir, service)
	if !second.Resumed() {
		t.Fatal("the runtime is not taken up")
	}
	second.waitRunning()
	if second.Snapshot().TUNRule != "" || !second.how.withoutCapture {
		t.Errorf("the TUN rule is %q, how %+v", second.Snapshot().TUNRule, second.how)
	}
}

// TestARuntimeOfOtherPrivilegesIsReplaced has an app without administrator privileges find a runtime that one with them
// started, which it could not signal, and the other way round.
func TestARuntimeOfOtherPrivilegesIsReplaced(t *testing.T) {
	previous := isElevated
	t.Cleanup(func() { isElevated = previous })
	for name, elevated := range map[string]bool{"without": true, "with": false} {
		t.Run("an app "+name+" administrator privileges", func(t *testing.T) {
			isElevated = func() bool { return elevated }
			first := newApp(t, nil)
			first.apply(alpha)
			first.waitRunning()
			pid := first.PID()
			first.quit()
			isElevated = func() bool { return !elevated }
			second := newAppIn(t, first.options.Dir, nil)
			second.apply(alpha)
			second.waitRunning()
			if second.Resumed() || second.PID() == pid {
				t.Errorf("resumed %v in process %d of the other", second.Resumed(), second.PID())
			}
		})
	}
}

// waitNoProxy waits for the list of no_proxy the app shows to be want, and for the observer to be told.
func (a *app) waitNoProxy(want ...string) {
	a.t.Helper()
	waitFor(a.t, "no_proxy to be "+strings.Join(want, ","), func() bool { return slices.Equal(a.Snapshot().NoProxy, want) })
	select {
	case err := <-a.told.reapplied:
		if err != nil {
			a.t.Errorf("Reapplied(%v)", err)
		}
	case <-time.After(20 * time.Second):
		a.t.Error("the observer is not told of no_proxy")
	}
}

// TestNoProxyFollowsItsDownload has a list of no_proxy come after the configuration was applied.
func TestNoProxyFollowsItsDownload(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
			_, _ = io.WriteString(w, "late.example\n")
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	a := newApp(t, nil)
	a.apply(alpha + "no_proxy: {list: [early.example], from_file: ['" + server.URL + "']}\n")
	if got := a.Snapshot().NoProxy; !slices.Equal(got, []string{"early.example"}) {
		t.Fatalf("no_proxy is %q before the download", got)
	}
	close(release)
	a.waitNoProxy("early.example", "late.example")
	// Another download, as the runtime has one after a while.
	files, err := filepath.Glob(filepath.Join(config.NoProxyCacheDir(a.options.Dir), "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("the downloads are %q, %v", files, err)
	}
	for _, file := range files {
		put(t, file, "another.example\n")
	}
	a.waitNoProxy("another.example", "early.example")
}

// TestTheFormatOfAnEmptyListIsNotTold has a list source be empty at first: any format fits that, as text does.
func TestTheFormatOfAnEmptyListIsNotTold(t *testing.T) {
	a := newApp(t, nil)
	dir := a.options.Dir
	put(t, filepath.Join(dir, "empty.yaml"), "# nothing yet\n")
	put(t, filepath.Join(dir, "ads.txt"), "[Adblock Plus 2.0]\n||ads.example^\n")
	a.apply(alpha + "lists: [{name: empty, sources: [{file: ./empty.yaml}]}, {name: ads, sources: [{file: ./ads.txt}]}]\n")
	told := func(want string) {
		t.Helper()
		select {
		case got := <-a.told.formats:
			if got != want {
				t.Fatalf("told %q, want %q", got, want)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("not told %q", want)
		}
	}
	// The one that is empty comes first, were it told of.
	told("ads " + lists.FormatABP)
	put(t, filepath.Join(dir, "empty.yaml"), "payload:\n- '+.a.example'\n- '+.b.example'\n")
	if err := a.RefreshList("empty"); err != nil {
		t.Fatal(err)
	}
	told("empty " + lists.FormatClash)
}

// TestNoUnixSocketsWithAdministratorPrivileges has an SSH client of a rule of the privileged service ask for them.
func TestNoUnixSocketsWithAdministratorPrivileges(t *testing.T) {
	service := newFakeService(t, nil)
	p, task := taskOf(t, "a", "")
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(freePort())))
	text := proxyAt(address)
	put(t, task.File, text)
	task.Elevated = true
	if err := task.write(p.path); err != nil {
		t.Fatal(err)
	}
	p.privileged = service
	t.Cleanup(func() {
		if err := p.end(); err != nil {
			t.Error(err)
		}
	})
	if err := p.nudge(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if r := p.tells(t, text); !r.Elevated || r.Error != "" {
		t.Fatalf("told %+v", r)
	}
	refused := sshClient(t, address)
	// Those of the tests are short enough for macOS.
	asked := filepath.Join(service.dir, "asked")
	listener, err := net.Listen("unix", asked)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	conn, err := refused.Dial("unix", asked)
	var open *ssh.OpenChannelError
	if err == nil {
		_ = conn.Close()
	}
	if !errors.As(err, &open) || open.Reason != ssh.Prohibited {
		t.Errorf("a socket is dialled: %v, want it prohibited", err)
	}
	made := filepath.Join(service.dir, "made")
	if l, err := refused.ListenUnix(made); err == nil {
		_ = l.Close()
		t.Error("a socket is listened at")
	}
	if _, err := os.Lstat(made); !os.IsNotExist(err) {
		t.Errorf("a socket is made: %v", err)
	}

	// The rest of SSH serves.
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	if conn, err := refused.Dial("tcp", server.Listener.Addr().String()); err != nil {
		t.Errorf("dial by TCP: %v", err)
	} else {
		_ = conn.Close()
	}
	if l, err := refused.Listen("tcp", "127.0.0.1:0"); err != nil {
		t.Errorf("listen by TCP: %v", err)
	} else {
		_ = l.Close()
	}

	// A runtime without administrator privileges leaves them to the user it runs as.
	a := newApp(t, nil)
	a.apply(alpha)
	if conn, err := sshClient(t, a.waitRunning()).Dial("unix", asked); err != nil {
		t.Errorf("dial a socket as the user: %v", err)
	} else {
		_ = conn.Close()
	}
}

// sshClient is a client of the SSH server of the rule at address.
func sshClient(t *testing.T, address string) *ssh.Client {
	t.Helper()
	client, err := ssh.Dial("tcp", address, &ssh.ClientConfig{User: "u", HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

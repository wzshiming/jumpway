//go:build unix

package supervisor

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/wzshiming/bored/client"
	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/jumpway/privileged"
	"github.com/wzshiming/jumpway/privileged/asuser"
)

// soon fails the test unless f returns before long.
func soon(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s hangs", what)
	}
}

func fifo(t *testing.T, path string) {
	t.Helper()
	_ = os.Remove(path)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestAFIFOHangsNothing has a list, the generated configuration, the task and the lock be one that nobody writes to.
func TestAFIFOHangsNothing(t *testing.T) {
	j, dir := privateJob(t, "lists: [{name: a, sources: [{file: ./a, format: abp}]}]")
	fifo(t, filepath.Join(dir, "a"))
	soon(t, "a list", func() {
		if conf, r := took(t, j); conf == nil || !strings.Contains(r.Error, filepath.Join(dir, "a")) {
			t.Errorf("told %+v", r)
		}
	})
	fifo(t, j.File)
	soon(t, "the generated configuration", func() {
		if conf, r := took(t, j); conf != nil || r.Error == "" {
			t.Errorf("told %+v", r)
		}
	})
	fifo(t, j.path)
	soon(t, "the task", func() {
		if _, err := readTask(nil, j.path); err == nil {
			t.Error("the task is read")
		}
	})
	fifo(t, beside(j.path, lockFile))
	soon(t, "the lock", func() {
		if release, err := takeLock(nil, beside(j.path, lockFile)); err == nil {
			release()
			t.Error("a FIFO is locked")
		}
	})
}

// TestTheFilesAreReadAsTheUser has root copy the files of a user, those alone that the user can read.
func TestTheFilesAreReadAsTheUser(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	const uid = 65534
	user, err := asuser.Again("65534,65534", "65534")
	if err != nil {
		t.Fatal(err)
	}
	// Where the user can go, unlike the directories of the test.
	home, err := os.MkdirTemp("/tmp", "jw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	own := func(path string) string {
		if err := os.Lchown(path, uid, uid); err != nil {
			t.Fatal(err)
		}
		return path
	}
	own(home)
	if err := os.Mkdir(filepath.Join(home, "runtime"), 0o700); err != nil {
		t.Fatal(err)
	}
	own(filepath.Join(home, "runtime"))
	secret := put(t, filepath.Join(t.TempDir(), "secret"), "||secret.example^\n")
	rootsOwn := put(t, filepath.Join(home, "roots"), "||secret.example^\n")
	own(put(t, filepath.Join(home, "own"), "||own.example^\n"))
	link := filepath.Join(home, "link")
	if err := os.Symlink(rootsOwn, link); err != nil {
		t.Fatal(err)
	}
	own(link)

	j := &job{path: savedPath(home), private: t.TempDir(), user: user}
	j.task = task{ID: "a", Elevated: true, Dir: home, File: beside(j.path, generatedFile)}
	j.files = copies{user: user, dir: filepath.Join(j.private, "files"), base: home}
	own(put(t, j.File, "lists: [{name: a, sources: [{file: ./own, format: abp}, {file: ./roots, format: abp}, {file: ./link, format: abp}, {file: "+secret+", format: abp}]}]"))
	conf, r := took(t, j)
	if conf == nil {
		t.Fatalf("refused: %s", r.Error)
	}
	sources := conf.Lists[0].Sources
	if got := content(t, sources[0].File); got != "||own.example^\n" {
		t.Errorf("the file of the user has %q", got)
	}
	for i, path := range []string{rootsOwn, link, secret} {
		if _, err := os.Stat(sources[i+1].File); !os.IsNotExist(err) || !strings.Contains(r.Error, path) {
			t.Errorf("%s, which the user cannot read, has the copy %s: %v; error %q", path, sources[i+1].File, err, r.Error)
		}
	}
	info, err := os.Stat(beside(j.path, resultFile))
	if err != nil || info.Sys().(*syscall.Stat_t).Uid != uid || info.Mode().Perm() != 0o600 {
		t.Errorf("the result is %v, %v, want it the user's alone", info, err)
	}
	release, err := takeLock(user, beside(j.path, lockFile))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if info, err := os.Stat(beside(j.path, lockFile)); err != nil || info.Sys().(*syscall.Stat_t).Uid != uid {
		t.Errorf("the lock is %v, %v, want it the user's", info, err)
	}
	// Nor is another file locked, and written to, by a link in its place.
	aside := filepath.Join(home, "runtime", "aside")
	if err := os.Symlink(secret, aside); err != nil {
		t.Fatal(err)
	}
	if release, err := takeLock(user, aside); err == nil {
		release()
		t.Error("a link is locked")
	}
}

// userService is a fakeService that is root's, dialled as the user.
type userService struct {
	*fakeService
	as *asuser.User
}

func (s userService) Dial(ctx context.Context) (net.Conn, error) {
	conn, err := s.fakeService.Dial(ctx)
	if err != nil {
		return nil, err
	}
	// One that tells nothing, which had the service start.
	_ = conn.Close()
	return asuser.Do(s.as, func() (net.Conn, error) { return net.Dial("unix", s.socket()) })
}

var _ Privileged = userService{}

// TestTheServiceOfRootRunsForAUser has a service with administrator privileges take its task, its configuration and its
// files of a user, go on after a failure, and leave nothing.
func TestTheServiceOfRootRunsForAUser(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	user, err := asuser.Again("65534,65534", "65534")
	if err != nil {
		t.Fatal(err)
	}
	service := newFakeService(t, nil)
	service.user = "65534"
	if err := os.Chmod(service.dir, 0o711); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(service.dir, "private"), 0o700); err != nil {
		t.Fatal(err)
	}
	home, err := os.MkdirTemp("/tmp", "jw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	if err := os.Chown(home, 65534, 65534); err != nil {
		t.Fatal(err)
	}
	as := func(f func() error) {
		t.Helper()
		if _, err := asuser.Do(user, func() (struct{}, error) { return struct{}{}, f() }); err != nil {
			t.Fatal(err)
		}
	}

	p := place{path: savedPath(home), privileged: userService{service, user}}
	j := task{ID: "a", Elevated: true, Dir: home, File: beside(p.path, generatedFile), WorkDir: home, Logs: filepath.Join(home, "logs"),
		Environ: []string{"HOME=" + home, "PATH=/nowhere"}}
	const text = "admin: {api: {listen: 'unix:///etc/a', endpoints: [status, geoip]}, metrics: {listen: 'unix:///etc/m'}}\ngeoip: {country: iptoasn-ip2asn-country, asn: iptoasn-ip2asn-asn}\nproxies: [{name: a, listen: '127.0.0.1:0'}]\nlists: [{name: l, sources: [{file: ~/l.txt, format: text}, {file: /etc/shadow, format: text}]}]\n"
	as(func() error {
		// What the user downloaded before is taken over, by the names of its URLs.
		databases := filepath.Join(home, "cache", "iplocation-downloads")
		if err := os.MkdirAll(databases, 0o700); err != nil {
			return err
		}
		for url, lines := range map[string]string{
			"https://iptoasn.com/data/ip2asn-v4.tsv.gz": "8.8.8.0\t8.8.8.255\t15169\tUS\tGOOGLE\n",
			"https://iptoasn.com/data/ip2asn-v6.tsv.gz": "2001:4860::\t2001:4860:ffff:ffff:ffff:ffff:ffff:ffff\t15169\tUS\tGOOGLE\n",
		} {
			var packed bytes.Buffer
			w := gzip.NewWriter(&packed)
			_, _ = w.Write([]byte(lines))
			_ = w.Close()
			sum := sha256.Sum256([]byte(url))
			if err := os.WriteFile(filepath.Join(databases, hex.EncodeToString(sum[:16])), packed.Bytes(), 0o600); err != nil {
				return err
			}
		}
		return errors.Join(os.Mkdir(filepath.Dir(p.path), 0o700), os.WriteFile(filepath.Join(home, "l.txt"), []byte("a.example\n"), 0o600),
			os.WriteFile(j.File, []byte(text), 0o600), j.write(p.path))
	})
	if err := p.nudge(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	r := p.tells(t, text)
	if !r.Elevated || r.Refused || r.Down || !strings.Contains(r.Error, "/etc/shadow") {
		t.Fatalf("told %+v", r)
	}
	// It serves where only administrators can put a socket, and this user alone may connect.
	other, err := asuser.Again("65533,65533", "65533")
	if err != nil {
		t.Fatal(err)
	}
	for address, name := range map[string]string{r.API: apiSocket, r.Metrics: metricsSocket} {
		if address != socketAt(filepath.Join(service.dir, "sockets"), name) {
			t.Errorf("it serves at %q", address)
		}
		dial := func() (struct{}, error) {
			conn, err := net.Dial("unix", boredconfig.Address(address).Unix())
			if err == nil {
				_ = conn.Close()
			}
			return struct{}{}, err
		}
		if _, err := asuser.Do(user, dial); err != nil {
			t.Errorf("the user cannot connect: %v", err)
		}
		if _, err := asuser.Do(other, dial); !errors.Is(err, os.ErrPermission) {
			t.Errorf("another user connects: %v", err)
		}
	}
	asks, err := client.New(boredconfig.Address(r.API), "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the location of an address", func() bool {
		located, err := asks.Locate(context.Background(), client.LocateRequest{Addresses: []string{"8.8.8.8"}})
		got := located["8.8.8.8"]
		return err == nil && got.Status == client.LocatedFound && got.Country == "US" && got.ASN == 15169 && got.Org == "GOOGLE"
	})
	logs, _ := os.ReadDir(j.Logs)
	if len(logs) != 1 {
		t.Fatalf("%d logs", len(logs))
	}
	for _, path := range []string{beside(p.path, resultFile), beside(p.path, lockFile), j.Logs, filepath.Join(j.Logs, logs[0].Name())} {
		if info, err := os.Stat(path); err != nil || info.Sys().(*syscall.Stat_t).Uid != 65534 {
			t.Errorf("%s is not the user's: %v", path, err)
		}
	}
	if _, err := asuser.Do(user, func() ([]byte, error) { return os.ReadFile(filepath.Join(service.dir, "private", generatedFile)) }); err == nil {
		t.Error("the user reads the private configuration")
	}

	kill(t, r.PID)
	waitFor(t, "the service to go on", func() bool { now := p.look(); return now.serves() && now.pid != r.PID })
	if err := p.end(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the service to have nothing to go on with", func() bool {
		_, err := os.Stat(filepath.Join(service.dir, privileged.StateFile))
		return os.IsNotExist(err)
	})
}

// TestTheSettingsAreKeptAsTheUser has an app with administrator privileges keep the settings in a directory of a user, and
// read them there, as that user.
func TestTheSettingsAreKeptAsTheUser(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	home, err := os.MkdirTemp("/tmp", "jw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	dir := filepath.Join(home, "runtime")
	if err := errors.Join(os.Mkdir(dir, 0o700), os.Chown(home, 65534, 65534), os.Chown(dir, 65534, 65534)); err != nil {
		t.Fatal(err)
	}
	s := New(Options{Dir: home})
	generated := put(t, beside(s.place.path, generatedFile), "")
	conf := parse(t, alpha)
	s.keepApplied(conf, hashOf(nil))
	kept := beside(s.place.path, settingsFile)
	info, err := os.Stat(kept)
	if err != nil || info.Sys().(*syscall.Stat_t).Uid != 65534 || info.Mode().Perm() != 0o600 {
		t.Fatalf("the settings are %v, %v, want them the user's alone", info, err)
	}
	s.takeApplied(s.generated())
	if s.wanted == nil {
		t.Fatalf("the settings beside %s are not taken", generated)
	}

	// Nor is a file read by a link that the user cannot read.
	secret := filepath.Join(t.TempDir(), "secret")
	if err := errors.Join(os.Rename(kept, secret), os.Chown(secret, 0, 0), os.Symlink(secret, kept)); err != nil {
		t.Fatal(err)
	}
	s.wanted = nil
	if s.takeApplied(s.generated()); s.wanted != nil {
		t.Error("the settings are read as root")
	}
}

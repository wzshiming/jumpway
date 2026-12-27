package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/sshd"
	"golang.org/x/crypto/ssh"
	"gopkg.in/yaml.v3"

	headless "github.com/wzshiming/jumpway/app/bored"
	"github.com/wzshiming/jumpway/app/boredapi"
	"github.com/wzshiming/jumpway/app/systemproxy"
	"github.com/wzshiming/jumpway/atomicfile"
	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
	"github.com/wzshiming/jumpway/privileged/asuser"
	"github.com/wzshiming/jumpway/watchdog"
)

// keepArgument has Main run and restart the runtime rather than be it, see processKeeper.
const keepArgument = "-keep"

// Main runs the runtime with the privileges of the user as `jumpway runtime <file>`, see privileged.RuntimeCommand, with
// args, those past the subcommand, and returns its exit code. It does what file tells, see task, whatever becomes of
// the app, until an app has it stop or the system does, and then stops what runs. It fails otherwise, for what started it
// to start it again.
func Main(args []string) int {
	run := runSaved
	if len(args) == 2 && args[0] == keepArgument {
		run, args = keep, args[1:]
		// Only the runtime itself is told to look at its configuration.
		signal.Ignore(syscall.SIGHUP)
	}
	if len(args) != 1 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: jumpway "+privileged.RuntimeCommand+" ["+keepArgument+"] <file>")
		return 2
	}
	// The app says when to stop, not its terminal. What reads the standard error may go with the app, which is no reason
	// to end either.
	signal.Ignore(os.Interrupt, syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	log.DisableAlerts()
	if err := run(ctx, args[0]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, privileged.RuntimeCommand+":", err)
		return 1
	}
	return 0
}

// runSaved runs what path has saved.
func runSaved(ctx context.Context, path string) error {
	// First thing, as SIGHUP ends a process that does not ask for it.
	reloads, stop, err := headless.NotifyReloads()
	if err != nil {
		return err
	}
	defer stop()
	t, err := readTask(nil, path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	// Without the lock: an app that has it done anew need not wait.
	select {
	case <-ctx.Done():
		t.leave(path)
		t.forget(nil, path)
		return nil
	case <-reloads:
	case <-time.After(backOff(filepath.Dir(path))):
	}
	if !t.current(nil, path) {
		return nil
	}
	return (&job{path: path, reloads: reloads}).run(ctx)
}

// backOff is how long to wait, as keepalive.Begin has it from what it keeps in dir, after failures in a row.
func backOff(dir string) time.Duration {
	wait, err := keepalive.Begin(dir)
	if err != nil {
		log.Warn("Record the run, to back off after failures in a row", "err", err)
	}
	if wait > 0 {
		log.Warn("Wait before running the rules, after failures in a row", "wait", wait)
	}
	return wait
}

// putBackSystemProxy has the system proxy be what it was before it was pointed at a rule of t, which the rest of its
// environment tells how to change.
func (t task) putBackSystemProxy() error {
	setEnviron(t.Environ, everything)
	if err := systemproxy.PutBack(t.Dir, proxySystem); err != nil {
		return fmt.Errorf("put the system proxy back: %w", err)
	}
	return nil
}

// proxySystem has the system proxy; a variable for the tests.
var proxySystem systemproxy.System = systemproxy.OS{}

// leave is for a process of the user that does no more of t, of path, for good, as at the end of the session: unless the
// app told it to, who then sees to it, no rule serves the system proxy any more.
func (t task) leave(path string) {
	if !t.current(nil, path) {
		return
	}
	if err := t.putBackSystemProxy(); err != nil {
		log.Warn("Leave the rules", "err", err)
	}
}

// job is a task that a process runs.
type job struct {
	task
	path string
	// reloads tell to look at path, and at the configuration, again.
	reloads <-chan struct{}
	// private is the directory of a runtime with administrator privileges, which alone has one, and user who it does all
	// for that needs none, nil when there is nobody to tell apart.
	private string
	user    *asuser.User
	files   copies
	// sockets is the directory for the sockets of a runtime with administrator privileges.
	sockets string
	// asked is api for answers, which runs meanwhile.
	asked atomic.Pointer[string]
	// api and metrics are where the configuration taken last has them served.
	api, metrics string

	// taken is the hash of the configuration taken last, and up tells that one runs.
	taken string
	up    bool
}

// guard checks that others than administrators cannot change a file; a variable for the tests.
var guard = headless.Guard

// refused begins the error of bored for a configuration it does not take, which it has no name for; a test pins it.
const refused = "the configuration is refused"

// run runs the task that path holds, if it is for this process, until path no longer holds it, or ctx ends, which has it
// forgotten. It fails for what started this process to start it again.
func (j *job) run(ctx context.Context) error {
	release, err := takeLock(j.user, beside(j.path, lockFile))
	if errors.Is(err, os.ErrNotExist) {
		// Nor is there a directory with a task.
		return nil
	}
	if err != nil {
		return err
	}
	defer release()
	j.task, err = readTask(j.user, j.path)
	if errors.Is(err, os.ErrNotExist) || err == nil && j.Elevated != (j.private != "") {
		return nil
	}
	if err != nil {
		return err
	}
	if err := j.settle(); err != nil {
		// Or the app would wait for it.
		data, _ := readFile(j.user, j.File, maxConfig)
		j.tell(result{ID: j.ID, PID: os.Getpid(), Build: j.Build, Elevated: j.Elevated, Config: hashOf(data), Down: true, Error: err.Error()})
		return err
	}

	config, dir := j.File, j.Dir
	if j.private != "" {
		config, dir = filepath.Join(j.private, generatedFile), j.private
	}
	// again tells that it goes on for one of the user that failed, and not for an app that waits for it.
	again := false
	if j.private == "" {
		before, _ := readResult(j.path)
		again = before.ID == j.ID
	}
	handler := headless.WithStartError(log.Handler())
	var running *bored.Runtime
	last, taken := j.apply(func(conf *boredconfig.Config) (err error) {
		if running != nil {
			// The app wrote another one while it was started.
			return j.reload(running, conf)
		}
		if err := j.socketDirs(conf); err != nil {
			// The app could not tell that this one runs.
			return downError{fmt.Errorf("api: %w", err)}
		}
		if running, err = bored.Start(bored.Options{Dir: dir, Config: config, Log: handler}); err != nil {
			return err
		}
		if err = handler.Err(); err != nil && unasked(conf, err) {
			// The app could not ask this one, which is started again.
			running.Stop()
			running = nil
			return downError{err}
		}
		return err
	})
	if running == nil {
		if last.Refused {
			// It would be again.
			log.Warn("Apply the configuration", "file", j.File, "err", last.Error)
			if again {
				j.leave(j.path)
			}
			j.forget(j.user, j.path)
			return nil
		}
		return errors.New(last.Error)
	}
	defer j.dropSockets()
	watched, unwatch := context.WithCancel(context.Background())
	// Not before it stopped, which it may hang at as well.
	defer unwatch()
	go watchdog.Run(watched, watchdog.Probe{Name: "REST API", Check: j.answers})
	defer running.Stop()
	var copying <-chan time.Time
	if j.private != "" {
		ticker := time.NewTicker(copyInterval)
		defer ticker.Stop()
		copying = ticker.C
	}
	for {
		if !j.current(j.user, j.path) {
			return nil
		}
		switch {
		case taken && last.Error != "":
			log.Warn("Apply the configuration", "file", j.File, "err", last.Error)
		case taken:
			log.Info("Apply the configuration", "file", j.File)
		}
		for told := false; !told; {
			select {
			case <-ctx.Done():
				if j.private == "" {
					j.leave(j.path)
				}
				j.forget(j.user, j.path)
				return nil
			case <-copying:
				j.files.again()
			case <-j.reloads:
				told = true
			}
		}
		if j.current(j.user, j.path) {
			last, taken = j.apply(func(conf *boredconfig.Config) error { return j.reload(running, conf) })
		}
	}
}

// answers is the check of package watchdog: that the runtime answers at its REST API, as the app asks it.
func (j *job) answers(ctx context.Context) error {
	c, err := boredapi.New(*j.asked.Load(), "")
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = c.Status(ctx)
	return err
}

// unasked tells whether err, with which the runtime started on conf, is that it does not serve at a socket the app asks.
func unasked(conf *boredconfig.Config, err error) bool {
	return slices.ContainsFunc(strings.Split(err.Error(), "\n"), func(line string) bool {
		return strings.HasPrefix(line, "api: ") || conf.Metrics.Listen.Unix() != "" && strings.HasPrefix(line, "metrics: ")
	})
}

// reload has running take conf, which is in its file.
func (j *job) reload(running *bored.Runtime, conf *boredconfig.Config) error {
	if err := j.socketDirs(conf); err != nil {
		return fmt.Errorf("api: %w", err)
	}
	return running.Reload()
}

// settle makes this process one that does the task.
func (j *job) settle() error {
	if j.private != "" {
		if err := guard(j.private); err != nil {
			return err
		}
		refuseSockets()
		if j.user != nil {
			if err := j.user.RunCommands(j.Environ); err != nil {
				return err
			}
		}
		setEnviron(j.Environ, takesOver)
		if runtime.GOOS == "windows" {
			// Where the driver of WinDivert is unpacked.
			tmp := filepath.Join(j.private, "tmp")
			if err := os.MkdirAll(tmp, 0o700); err != nil {
				return err
			}
			setEnviron([]string{"TMP=" + tmp, "TEMP=" + tmp}, everything)
		}
	} else {
		setEnviron(j.Environ, everything)
	}
	if j.WorkDir != "" && (j.private == "" || runtime.GOOS != "windows") {
		// The relative paths of the configuration, those of Unix sockets for one.
		if _, err := asuser.Do(j.user, func() (struct{}, error) { return struct{}{}, os.Chdir(j.WorkDir) }); err != nil {
			log.Warn("Change to the working directory of JumpWay", "err", err)
		}
	}
	if j.Logs != "" {
		_, err := log.RedirectDirAs(j.Logs, func(f func() error) error {
			_, err := asuser.Do(j.user, func() (struct{}, error) { return struct{}{}, f() })
			return err
		})
		if err != nil {
			log.Warn("Log to a file", "err", err)
		}
	}
	if j.Crashes != "" && j.private == "" {
		log.KeepCrashes(j.Crashes)
	}
	if os.Getenv("GOGC") == "" {
		// Twice as eager as Go's default: what a burst of traffic left in the heap otherwise lets it grow to twice that
		// before it is collected. It saves about a fifth of the peak memory of a UDP flood after bulk transfers, for no
		// more processor time than the measurements vary by.
		debug.SetGCPercent(50)
	}
	if j.private != "" {
		seed(j.user, j.Dir, j.private)
		home, _ := os.UserHomeDir()
		j.files = copies{user: j.user, dir: filepath.Join(j.private, "files"), base: j.Dir, home: home, workDir: j.WorkDir}
	}
	return nil
}

// refuseSockets has the SSH servers of this process, for good, not connect to and not listen at the Unix sockets their
// clients name: they would with administrator privileges, for whoever reaches a rule.
func refuseSockets() {
	sshd.RegistryHandleChannel("direct-streamlocal@openssh.com", func(_ context.Context, channel ssh.NewChannel, _ *sshd.ServerConn) {
		_ = channel.Reject(ssh.Prohibited, "Unix sockets are not available with administrator privileges")
	})
	sshd.RegistryHandleRequest("streamlocal-forward@openssh.com", func(_ context.Context, request *ssh.Request, _ *sshd.ServerConn) {
		_ = request.Reply(false, nil)
	})
}

// downError is why the runtime does not run, though its configuration is not refused.
type downError struct{ error }

// apply has run take the configuration the app generated, unless it is the one taken last, which is false then, and tells
// the app what became of it.
func (j *job) apply(run func(*boredconfig.Config) error) (result, bool) {
	var r result
	for {
		data, err := readFile(j.user, j.File, maxConfig)
		hash := hashOf(data)
		if hash == j.taken {
			// The app told of it twice, or while it was taken.
			return r, r.Config != ""
		}
		r = result{ID: j.ID, PID: os.Getpid(), Build: j.Build, Elevated: j.Elevated, Config: hash}
		var conf *boredconfig.Config
		if err == nil {
			conf, err = boredconfig.Parse(data)
		}
		if err == nil && j.private != "" {
			err = j.takePrivate(conf)
		}
		if err != nil {
			err = fmt.Errorf("%s: %w", refused, err)
		} else {
			err = run(conf)
			if given := j.giveSockets(conf); given != nil {
				err = errors.Join(err, fmt.Errorf("api: %w", given))
			}
		}
		if err != nil {
			r.Error = err.Error()
			r.Refused = strings.HasPrefix(r.Error, refused)
		}
		if !r.Refused {
			j.api, j.metrics = string(conf.API.Listen), string(conf.Metrics.Listen)
			j.asked.Store(new(j.api))
		}
		r.API, r.Metrics = j.api, j.metrics
		if j.private != "" {
			if !r.Refused {
				j.files.prune()
			}
			for _, failed := range j.files.failed {
				r.Error = strings.TrimPrefix(r.Error+"\n"+failed.Error(), "\n")
			}
			r.Files = j.files.named
			r.Error = restore(r.Files, strings.ReplaceAll(r.Error, filepath.Join(j.private, generatedFile), j.File))
		}
		j.taken = hash
		j.up = j.up || !r.Refused && !errors.As(err, new(downError))
		r.Down = !j.up
		j.tell(r)
		if j.private != "" {
			return r, true
		}
		// The runtime read the file itself, maybe one that came since. Again it is taken only when it did.
	}
}

// tell tells the app r.
func (j *job) tell(r result) {
	if err := r.write(j.user, j.path); err != nil {
		log.Warn("Tell JumpWay what became of the configuration", "err", err)
	}
}

// takePrivate writes the configuration of the runtime with administrator privileges after conf, what the user wrote.
func (j *job) takePrivate(conf *boredconfig.Config) error {
	j.files.failed = nil
	if err := Refuse(conf); err != nil {
		return err
	}
	// Not where the user tells: they could have another file in the place of the socket.
	if conf.API.Listen.Unix() != "" {
		conf.API.Listen = boredconfig.Address(socketAt(j.sockets, apiSocket))
	}
	if conf.Metrics.Listen.Unix() != "" {
		conf.Metrics.Listen = boredconfig.Address(socketAt(j.sockets, metricsSocket))
	}
	if err := j.files.take(conf); err != nil {
		return err
	}
	if err := checkFiles(conf, j.files.dir); err != nil {
		return err
	}
	if err := bored.Validate(conf); err != nil {
		return err
	}
	data, err := yaml.Marshal(conf)
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(j.private, generatedFile), data, 0o600)
}

// setEnviron takes over the variables of environ that takes tells to.
func setEnviron(environ []string, takes func(name string) bool) {
	for _, variable := range environ {
		// Windows has some whose name begins with "=".
		if name, value, ok := strings.Cut(variable, "="); ok && name != "" && takes(name) {
			if err := os.Setenv(name, value); err != nil {
				log.Warn("Take over the environment of JumpWay", "variable", name, "err", err)
			}
		}
	}
}

func everything(string) bool { return true }

// takesOver tells the variables of the user's environment that the configuration is read by: where the home directory
// is, and the proxies and what goes without them. Any other could have a program this process starts load what the user
// likes.
func takesOver(name string) bool {
	upper := strings.ToUpper(name)
	return slices.Contains([]string{"HOME", "USERPROFILE", "GOGC"}, upper) || strings.HasSuffix(upper, "_PROXY")
}

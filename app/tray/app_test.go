package tray

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/settings"
)

func TestQuitEndsTheController(test *testing.T) {
	app := NewApp(settings.NewStore(test.TempDir()))
	app.Quit()
	if !app.control.Stopped() {
		test.Fatal("Quit left the controller running")
	}
	app.Quit()
}

func TestSIGTERMQueuesQuit(test *testing.T) {
	if os.Getenv("JUMPWAY_TEST_SIGTERM_CHILD") != "" {
		app := NewApp(settings.NewStore(test.TempDir()))
		app.control.Init()
		entered, release := make(chan struct{}), make(chan struct{})
		finished := make(chan bool)
		app.do(func() {
			close(entered)
			<-release
			finished <- app.control.Stopped()
		})
		<-entered
		delivered := make(chan os.Signal, 1)
		signal.Notify(delivered, syscall.SIGTERM)
		process, err := os.FindProcess(os.Getpid())
		if err != nil {
			test.Fatal(err)
		}
		if err := process.Signal(syscall.SIGTERM); err != nil {
			test.Fatal(err)
		}
		<-delivered
		close(release)
		if <-finished {
			test.Fatal("Quit ran while another action was in flight")
		}
		deadline := time.Now().Add(5 * time.Second)
		for !app.control.Stopped() {
			if time.Now().After(deadline) {
				test.Fatal("SIGTERM did not queue Quit behind the in-flight action")
			}
			time.Sleep(10 * time.Millisecond)
		}
		return
	}
	if runtime.GOOS == "windows" {
		test.Skip("Process.Signal(SIGTERM) is not supported on Windows")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+test.Name()+"$", "-test.count=1", "-test.timeout=20s")
	command.WaitDelay = time.Second
	command.Env = append(os.Environ(), "JUMPWAY_TEST_SIGTERM_CHILD=1")
	if output, err := command.CombinedOutput(); err != nil {
		test.Fatalf("SIGTERM child: %v\n%s", err, output)
	}
}

package control

import (
	"net"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// ttFastRetries has the web UI retry within milliseconds. It is called before the app is made, so that the delays are
// back only once the app has stopped.
func ttFastRetries(test *testing.T) {
	previous := []time.Duration{webRetryFirst, webRetryMax}
	webRetryFirst, webRetryMax = 10*time.Millisecond, 40*time.Millisecond
	test.Cleanup(func() { webRetryFirst, webRetryMax = previous[0], previous[1] })
}

func TestRetryDelay(test *testing.T) {
	for attempt, want := range []time.Duration{time.Second, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second} {
		if got := retryDelay(attempt, time.Second, time.Minute); got != want {
			test.Errorf("retryDelay(%d) = %v, want %v", attempt, got, want)
		}
	}
	if got := retryDelay(1000, time.Second, time.Minute); got != time.Minute {
		test.Errorf("retryDelay(1000) = %v, want a minute", got)
	}
}

func TestWebUIListensAgainOnceItsPortIsFree(test *testing.T) {
	ttFastRetries(test)
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	port := uint32(occupied.Addr().(*net.TCPAddr).Port)
	app := newTestApp(test, &settings.Settings{WebUI: config.Address{Host: "127.0.0.1", Port: port}})
	if err := app.Reload(); err == nil && app.Status().Running {
		test.Fatal("the web UI listens on a port in use")
	}
	// Retries fail while the port is in use.
	ttWaitUntil(test, "a few retries", func() bool {
		app.mu.Lock()
		defer app.mu.Unlock()
		return app.webAttempt >= 3
	})
	if app.Status().Running {
		test.Fatal("the web UI runs on a port in use")
	}
	_ = occupied.Close()
	status := ttWaitStatus(test, app, func(status appapi.Status) bool { return status.Running && status.Error == "" })
	if status.Address != occupied.Addr().String() {
		test.Fatalf("web UI on %s, want %s", status.Address, occupied.Addr())
	}
	app.mu.Lock()
	attempt := app.webAttempt
	app.mu.Unlock()
	if attempt != 0 {
		test.Fatalf("failures counted once it listens = %d, want 0", attempt)
	}
}

// A retry under way when Stop comes leaves no web UI listening, whatever the order: Stop closes what it finds, and
// the retry what it opens after.
func TestWebUIListenAfterStopLeavesNothingListening(test *testing.T) {
	app := newTestApp(test, &settings.Settings{})
	app.Stop()
	app.listenWebUI("127.0.0.1:0")
	if status := app.Status(); status.Running {
		test.Fatalf("status = %+v, want the web UI not listening after Stop", status)
	}
	app.mu.Lock()
	listener := app.webListener
	app.mu.Unlock()
	if listener != nil {
		test.Fatalf("a listener on %v is left after Stop", listener.Addr())
	}
}

func TestStopEndsTheRetries(test *testing.T) {
	ttFastRetries(test)
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	port := uint32(occupied.Addr().(*net.TCPAddr).Port)
	app := newTestApp(test, &settings.Settings{WebUI: config.Address{Host: "127.0.0.1", Port: port}})
	_ = app.Reload()
	app.Stop()
	_ = occupied.Close()
	time.Sleep(200 * time.Millisecond)
	if app.Status().Running {
		test.Fatal("the web UI listens again after Stop")
	}
}

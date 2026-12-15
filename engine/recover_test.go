package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/tunproxy"
	tunelevated "github.com/wzshiming/tun/elevated"
)

// ttFastRetries has the capture and the web UI retry within milliseconds. It is called before the app is made, so that
// the delays are back only once the app has stopped.
func ttFastRetries(test *testing.T) {
	previous := []time.Duration{captureRetryFirst, captureRetryMax, captureStable, webRetryFirst, webRetryMax}
	captureRetryFirst, captureRetryMax, captureStable = 10*time.Millisecond, 40*time.Millisecond, time.Minute
	webRetryFirst, webRetryMax = 10*time.Millisecond, 40*time.Millisecond
	test.Cleanup(func() {
		captureRetryFirst, captureRetryMax, captureStable, webRetryFirst, webRetryMax = previous[0], previous[1], previous[2], previous[3], previous[4]
	})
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

func TestRetryCaptureAfterCountsFailuresInARow(test *testing.T) {
	ttFastRetries(test)
	app := newTestApp(test, &config.Config{})
	failed := errors.New("tt open failed")
	for want := 1; want <= 3; want++ {
		if attempt, delay := app.retryCaptureAfter("alpha", failed, time.Millisecond); attempt != want || delay != retryDelay(want, captureRetryFirst, captureRetryMax) {
			test.Fatalf("attempt %d, delay %v; want attempt %d", attempt, delay, want)
		}
	}
	if attempt, _ := app.retryCaptureAfter("alpha", failed, captureStable); attempt != 1 {
		test.Fatalf("attempt after a capture that ran long = %d, want 1", attempt)
	}
	for _, err := range []error{fmt.Errorf("tt: %w", tunelevated.ErrDenied), errors.ErrUnsupported} {
		if attempt, delay := app.retryCaptureAfter("alpha", err, time.Millisecond); attempt != 0 || delay != 0 {
			test.Fatalf("%v: attempt %d, delay %v; want no retry", err, attempt, delay)
		}
	}
	if attempt, _ := app.retryCaptureAfter("alpha", failed, time.Millisecond); attempt != 1 {
		test.Fatalf("attempt after a capture that does not retry = %d, want the count started over", attempt)
	}
}

func TestTUNThatFailsToOpenStartsAgain(test *testing.T) {
	ttFastRetries(test)
	opener := &ttTUNOpener{err: errors.New("tt no route yet"), failures: 2}
	app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}, opener)
	ttStart(test, app)
	app.selectTUN("alpha")
	// The first failure shows, with its attempt, until the retry 10 ms later.
	rule := ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Error != "" }).Rules[0]
	if rule.Running || rule.Attempt < 1 || !strings.HasPrefix(rule.Error, i18n.TUNFailed()+": ") || !strings.Contains(rule.Error, "tt no route yet") {
		test.Fatalf("status after a failed open = %+v, want a retry of %q", rule, i18n.TUNFailed())
	}
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" })
	if calls := opener.calls.Load(); calls != 3 {
		test.Fatalf("open calls = %d, want 3: two that failed and the one that worked", calls)
	}
	if rule := app.Status().Rules[0]; rule.Attempt != 0 || rule.Error != "" {
		test.Fatalf("status once up = %+v, want no error", rule)
	}
}

func TestTUNThatDiesStartsAgain(test *testing.T) {
	ttFastRetries(test)
	die := make(chan struct{})
	var serves atomic.Int32
	previous := serveTUNDevice
	test.Cleanup(func() { serveTUNDevice = previous })
	serveTUNDevice = func(ctx context.Context, opts tunproxy.Options) error {
		if serves.Add(1) > 1 {
			return previous(ctx, opts)
		}
		inner, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- previous(inner, opts) }()
		select {
		case <-die:
		case <-ctx.Done():
		}
		cancel()
		<-done
		return errors.New("tt device gone")
	}
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}, opener)
	ttStart(test, app)
	app.selectTUN("alpha")
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" })
	close(die)
	ttWaitUntil(test, "the TUN to be opened again", func() bool { return opener.calls.Load() >= 2 })
	ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Running && status.Rules[0].Tun == "utun9" && status.Rules[0].Error == ""
	})
	if selected := ttSelectedTUN(app); selected != "alpha" {
		test.Fatalf("TUN selection = %q, want alpha kept", selected)
	}
}

func TestWebUIListensAgainOnceItsPortIsFree(test *testing.T) {
	ttFastRetries(test)
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	port := uint32(occupied.Addr().(*net.TCPAddr).Port)
	app := newTestApp(test, &config.Config{WebUI: config.Address{Host: "127.0.0.1", Port: port}})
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
	status := ttWaitStatus(test, app, func(status api.Status) bool { return status.Running && status.Error == "" })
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
	app := newTestApp(test, &config.Config{})
	app.stop()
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
	app := newTestApp(test, &config.Config{WebUI: config.Address{Host: "127.0.0.1", Port: port}})
	_ = app.Reload()
	app.stop()
	_ = occupied.Close()
	time.Sleep(200 * time.Millisecond)
	if app.Status().Running {
		test.Fatal("the web UI listens again after Stop")
	}
}

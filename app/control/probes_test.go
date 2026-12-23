package control

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// ttProbeWithin runs probe with d to answer in.
func ttProbeWithin(probe func(context.Context) error, d time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return probe(ctx)
}

func TestPingWorker(test *testing.T) {
	app := newTestApp(test, &settings.Settings{})
	if err := ttProbeWithin(app.pingWorker, time.Second); err != nil {
		test.Fatalf("pingWorker = %v", err)
	}
	busy, release := make(chan struct{}), make(chan struct{})
	app.do(func() {
		close(busy)
		<-release
	})
	<-busy
	err := ttProbeWithin(app.pingWorker, 50*time.Millisecond)
	close(release)
	if err == nil {
		test.Fatal("pingWorker of a worker that is stuck = nil")
	}
	if err := ttProbeWithin(app.pingWorker, time.Second); err != nil {
		test.Fatalf("pingWorker after the worker got free = %v", err)
	}
}

func TestProbeWebUI(test *testing.T) {
	app := newTestApp(test, &settings.Settings{WebUI: config.Address{Host: "127.0.0.1"}})
	if err := ttProbeWithin(app.probeWebUI, time.Second); err != nil {
		test.Fatalf("probeWebUI before the web UI listens = %v, want nil", err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if !app.Status().Running {
		test.Fatalf("status = %+v, want the web UI running", app.Status())
	}
	if err := ttProbeWithin(app.probeWebUI, time.Second); err != nil {
		test.Fatalf("probeWebUI = %v", err)
	}
}

func TestProbeWebUIThatHangs(test *testing.T) {
	app := newTestApp(test, &settings.Settings{WebUI: config.Address{Host: "127.0.0.1"}})
	release := make(chan struct{})
	test.Cleanup(func() { close(release) })
	app.web = http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release })
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if err := ttProbeWithin(app.probeWebUI, 100*time.Millisecond); err == nil {
		test.Fatal("probeWebUI of a web UI that does not answer = nil")
	}
}

func TestProbesNameTheirParts(test *testing.T) {
	app := newTestApp(test, &settings.Settings{})
	probes := app.Probes()
	if len(probes) != 2 || probes[0].Name != "actions worker" || probes[1].Name != "web UI" {
		test.Fatalf("probes = %+v", probes)
	}
}

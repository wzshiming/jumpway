package boot

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine"
	"github.com/wzshiming/jumpway/log"
)

func TestStartWithoutLogDir(test *testing.T) {
	store := config.NewStore(test.TempDir())
	e := engine.New(store, engine.Options{NoSystemProxy: true})
	logPath, stopWatchdog, err := Start(store, e, "")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(e.Stop)
	if logPath != "" || stopWatchdog == nil {
		test.Fatalf("Start = %q, %v; want no log file and a watchdog to stop", logPath, stopWatchdog)
	}
	stopWatchdog()
	if _, err := os.Stat(filepath.Join(store.Dir(), "config.yaml")); err != nil {
		test.Fatalf("Start did not create the config: %v", err)
	}
}

func TestStartFailsWhenTheConfigCannotBeCreated(test *testing.T) {
	// The failure is logged as an error, which must not show a desktop alert.
	log.DisableAlerts()
	file := filepath.Join(test.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		test.Fatal(err)
	}
	store := config.NewStore(filepath.Join(file, "config"))
	e := engine.New(store, engine.Options{NoSystemProxy: true})
	logPath, stopWatchdog, err := Start(store, e, "")
	if err == nil || logPath != "" || stopWatchdog != nil {
		test.Fatalf("Start = %q, %v, %v; want an error and no watchdog", logPath, stopWatchdog != nil, err)
	}
}

package headless

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"

	// The local network the rules and the web UI listen on, as cmd/jumpway registers it.
	_ "github.com/wzshiming/permuteproxy/protocols/all"
)

func TestStopDoesNotWaitForeverForTheRules(test *testing.T) {
	server := New(settings.NewStore(test.TempDir()))
	server.logDir = ""
	stuck := make(chan struct{})
	test.Cleanup(func() { close(stuck) })
	server.waitRules = func() { <-stuck }
	previous := stopTimeout
	stopTimeout = 50 * time.Millisecond
	test.Cleanup(func() { stopTimeout = previous })

	stopped := make(chan struct{})
	go func() {
		server.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		test.Fatal("Stop waits for a rule that does not exit")
	}
}

func TestStartWaitsAfterFailuresInARow(test *testing.T) {
	store := settings.NewStore(test.TempDir())
	if err := store.Save(&settings.Settings{Rules: []config.Rule{{Name: "alpha", Listen: config.Listen{Host: "127.0.0.1"}}}}); err != nil {
		test.Fatal(err)
	}
	// Five runs in a row failed, the last just now: this one waits 16 seconds.
	state := fmt.Sprintf(`{"started":%q,"failures":5}`, time.Now().Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(store.Dir(), "run.json"), []byte(state), 0o644); err != nil {
		test.Fatal(err)
	}
	server := New(store)
	server.logDir = ""
	if err := server.Start(); err != nil {
		test.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if status := server.control.Status(); status.Running || len(status.Rules) != 0 {
		test.Fatalf("status = %+v, want nothing started during the wait", status)
	}
	server.Stop()
	time.Sleep(50 * time.Millisecond)
	if status := server.control.Status(); status.Running || len(status.Rules) != 0 {
		test.Fatalf("status after Stop = %+v", status)
	}
	if _, err := os.Stat(filepath.Join(store.Dir(), "run.json")); !os.IsNotExist(err) {
		test.Fatalf("a clean stop during the wait left the record: %v", err)
	}
}

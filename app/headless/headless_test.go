package headless

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"

	// The local network the rules and the web UI listen on, as cmd/jumpway registers it.
	_ "github.com/wzshiming/permuteproxy/protocols/all"
)

func TestServerServesTheRulesAndTheWebUI(test *testing.T) {
	store := config.NewStore(test.TempDir())
	if err := store.Save(&config.Config{Rules: []config.Rule{{Name: "alpha", Listen: config.Listen{Host: "127.0.0.1"}}}}); err != nil {
		test.Fatal(err)
	}
	server := New(store, nil)
	server.logDir = test.TempDir()
	if err := server.Start(); err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	stopped := false
	test.Cleanup(func() {
		if !stopped {
			server.Stop()
		}
	})
	var status api.Status
	deadline := time.Now().Add(10 * time.Second)
	for {
		status = server.Engine().Status()
		if status.Running && len(status.Rules) == 1 && status.Rules[0].Running {
			break
		}
		if time.Now().After(deadline) {
			test.Fatalf("status = %+v, want the web UI and alpha running", status)
		}
		time.Sleep(10 * time.Millisecond)
	}
	response, err := http.Get("http://" + status.Address + "/apis/configs/status")
	if err != nil {
		test.Fatal(err)
	}
	var served api.Status
	err = json.NewDecoder(response.Body).Decode(&served)
	response.Body.Close()
	if err != nil || response.StatusCode != http.StatusOK || len(served.Rules) != 1 || served.Rules[0].Name != "alpha" {
		test.Fatalf("GET status = %d, %+v, %v; want alpha", response.StatusCode, served, err)
	}
	entries, err := os.ReadDir(server.logDir)
	if err != nil || len(entries) != 2 || !strings.HasSuffix(entries[0].Name(), ".log") || entries[1].Name() != "crash.log" {
		test.Fatalf("log directory = %v, %v; want one log file and crash.log", entries, err)
	}
	if info, err := entries[1].Info(); err != nil || info.Size() != 0 {
		test.Fatalf("crash.log of a run that did not crash: %v, %v", info, err)
	}

	if _, err := os.Stat(filepath.Join(store.Dir(), "run.json")); err != nil {
		test.Fatalf("no record of the run: %v", err)
	}

	server.Stop()
	stopped = true
	if !server.Engine().Stopped() {
		test.Fatal("Stop left the engine running")
	}
	if _, err := os.Stat(filepath.Join(store.Dir(), "run.json")); !os.IsNotExist(err) {
		test.Fatalf("the record of a run that stopped cleanly is left: %v", err)
	}
	if _, err := http.Get("http://" + status.Address + "/apis/configs/status"); err == nil {
		test.Fatal("the web UI still serves after Stop")
	}
}

func TestStopDoesNotWaitForeverForTheRules(test *testing.T) {
	server := New(config.NewStore(test.TempDir()), nil)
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
	store := config.NewStore(test.TempDir())
	if err := store.Save(&config.Config{Rules: []config.Rule{{Name: "alpha", Listen: config.Listen{Host: "127.0.0.1"}}}}); err != nil {
		test.Fatal(err)
	}
	// Five runs in a row failed, the last just now: this one waits 16 seconds.
	state := fmt.Sprintf(`{"started":%q,"failures":5}`, time.Now().Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(store.Dir(), "run.json"), []byte(state), 0o644); err != nil {
		test.Fatal(err)
	}
	server := New(store, nil)
	server.logDir = ""
	if err := server.Start(); err != nil {
		test.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if status := server.Engine().Status(); status.Running || len(status.Rules) != 0 {
		test.Fatalf("status = %+v, want nothing started during the wait", status)
	}
	server.Stop()
	time.Sleep(50 * time.Millisecond)
	if status := server.Engine().Status(); status.Running || len(status.Rules) != 0 {
		test.Fatalf("status after Stop = %+v", status)
	}
	if _, err := os.Stat(filepath.Join(store.Dir(), "run.json")); !os.IsNotExist(err) {
		test.Fatalf("a clean stop during the wait left the record: %v", err)
	}
}

package headless

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"

	// The local network the rules and the web UI listen on, as cmd/jumpway registers it.
	_ "github.com/wzshiming/permuteproxy/protocols/all"
)

func TestServerServesTheRulesAndTheWebUI(test *testing.T) {
	store := settings.NewStore(test.TempDir())
	if err := store.Save(&settings.Settings{Rules: []config.Rule{{Name: "alpha", Listen: config.Listen{Host: "127.0.0.1"}}}}); err != nil {
		test.Fatal(err)
	}
	server := New(store)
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
	var status appapi.Status
	deadline := time.Now().Add(10 * time.Second)
	for {
		status = server.control.Status()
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
	var served appapi.Status
	err = json.NewDecoder(response.Body).Decode(&served)
	response.Body.Close()
	if err != nil || response.StatusCode != http.StatusOK || len(served.Rules) != 1 || served.Rules[0].Name != "alpha" {
		test.Fatalf("GET status = %d, %+v, %v; want alpha", response.StatusCode, served, err)
	}
	entries, err := os.ReadDir(server.logDir)
	if err != nil || len(entries) != 3 || !strings.HasSuffix(entries[0].Name(), ".log") || entries[1].Name() != "crash.log" || entries[2].Name() != "runtime" {
		test.Fatalf("log directory = %v, %v; want one log file, crash.log and that of the runtime", entries, err)
	}
	if info, err := entries[1].Info(); err != nil || info.Size() != 0 {
		test.Fatalf("crash.log of a run that did not crash: %v, %v", info, err)
	}

	if _, err := os.Stat(filepath.Join(store.Dir(), "run.json")); err != nil {
		test.Fatalf("no record of the run: %v", err)
	}

	server.Stop()
	stopped = true
	if !server.control.Stopped() {
		test.Fatal("Stop left the runtime running")
	}
	if _, err := os.Stat(filepath.Join(store.Dir(), "run.json")); !os.IsNotExist(err) {
		test.Fatalf("the record of a run that stopped cleanly is left: %v", err)
	}
	if _, err := http.Get("http://" + status.Address + "/apis/configs/status"); err == nil {
		test.Fatal("the web UI still serves after Stop")
	}
}

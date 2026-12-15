package headless

import (
	"encoding/json"
	"net/http"
	"os"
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
	if entries, err := os.ReadDir(server.logDir); err != nil || len(entries) != 1 {
		test.Fatalf("log directory = %v, %v; want one log file", entries, err)
	}

	server.Stop()
	stopped = true
	if !server.Engine().Stopped() {
		test.Fatal("Stop left the engine running")
	}
	if _, err := http.Get("http://" + status.Address + "/apis/configs/status"); err == nil {
		test.Fatal("the web UI still serves after Stop")
	}
}

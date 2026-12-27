package boredapi

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"gopkg.in/yaml.v3"
)

// TestRuntime asks a real runtime for its state and its metrics, at unix sockets and at ports.
func TestRuntime(t *testing.T) {
	free := func() string {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		return listener.Addr().String()
	}
	// Short enough for the path of a socket, which t.TempDir may exceed on macOS.
	dir, err := os.MkdirTemp("", "jw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := func(name string) string { return boredconfig.UnixScheme + filepath.Join(dir, name) }
	for name, at := range map[string][2]string{
		"sockets": {socket("a"), socket("m")},
		"ports":   {free(), free()},
	} {
		t.Run(name, func(t *testing.T) {
			conf := boredconfig.Default()
			conf.Proxies = []boredconfig.Proxy{{Name: "main", Listen: "127.0.0.1:0"}}
			conf.Admin.API = boredconfig.API{Endpoint: boredconfig.Endpoint{Listen: boredconfig.Address(at[0])}, Endpoints: boredconfig.AllEndpoints}
			conf.Admin.Metrics.Listen = boredconfig.Address(at[1])
			text, err := yaml.Marshal(conf)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "config.yaml"), text, 0o600); err != nil {
				t.Fatal(err)
			}
			runtime, err := bored.Start(bored.Options{Dir: dir, Log: slog.NewTextHandler(io.Discard, nil)})
			if err != nil {
				t.Fatal(err)
			}
			defer runtime.Stop()
			c, err := New(at[0], at[1])
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()

			if status, err := c.Status(t.Context()); err != nil || len(status.Rules) != 1 || !status.Rules[0].Running {
				t.Errorf("Status() = %+v, %v", status, err)
			}
			if metrics, err := c.Metrics(t.Context()); err != nil || !strings.Contains(string(metrics), "go_goroutines") {
				t.Errorf("Metrics() = %s, %v", metrics, err)
			}
			metrics, err := c.Metrics(t.Context(), "bored_rule_running")
			if text := string(metrics); err != nil || strings.Count(text, "# TYPE") != 1 || !strings.Contains(text, `bored_rule_running{rule="main"} 1`) {
				t.Errorf("Metrics() of one family = %s, %v", metrics, err)
			}
			if err := c.Disconnect(t.Context(), 9); err == nil || Reason(err).Error() != "connection 9 not found" {
				t.Errorf("Disconnect() of none = %v", err)
			}
		})
	}
}

func TestMetricsRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "nothing here", http.StatusForbidden) }))
	defer server.Close()
	at := server.Listener.Addr().String()
	c, err := New(at, at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Metrics(t.Context()); err == nil || !strings.Contains(err.Error(), "nothing here") {
		t.Errorf("Metrics() = %v", err)
	}
	if c, err = New(at, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Metrics(t.Context()); err == nil {
		t.Error("Metrics() of a runtime that serves none")
	}
	if _, err := New("nowhere", ""); err == nil {
		t.Error("New() of no address")
	}
	if err := errors.New("x"); Reason(err) != err {
		t.Error("Reason() of another error")
	}
}

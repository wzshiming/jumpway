package control

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// webPort is the port the web UI is bound to.
func (c *Controller) webPort(test *testing.T) int {
	test.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.webListener == nil {
		test.Fatal("the web UI does not listen")
	}
	return c.webListener.Addr().(*net.TCPAddr).Port
}

func TestReloadWebUIWithoutRules(test *testing.T) {
	app := newTestApp(test, &settings.Settings{})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	status := app.Status()
	if !status.Running || status.Address == "" || status.Error != "" || status.Rules == nil || len(status.Rules) != 0 {
		test.Fatalf("unexpected status: %+v", status)
	}
	transport := &http.Transport{}
	test.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: time.Second}
	response, err := client.Get("http://" + status.Address + "/apis/configs/status")
	if err != nil {
		test.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		test.Fatalf("status response: %s", response.Status)
	}
	var reported appapi.Status
	if err := json.NewDecoder(response.Body).Decode(&reported); err != nil {
		test.Fatal(err)
	}
	if reported.Address != status.Address || !reported.Running || reported.Rules == nil || len(reported.Rules) != 0 {
		test.Fatalf("unexpected HTTP status: %+v", reported)
	}
}

func TestReloadWebUIMovePreservesResponse(test *testing.T) {
	app := newTestApp(test, &settings.Settings{Rules: []config.Rule{{Name: "direct"}}})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	oldAddress := app.Status().Address
	available := occupyPort(test)
	newAddress := config.Address{Host: "127.0.0.1", Port: uint32(available.Addr().(*net.TCPAddr).Port)}
	available.Close()
	transport := &http.Transport{DisableKeepAlives: true}
	test.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	body, err := json.Marshal(newAddress)
	if err != nil {
		test.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPut, "http://"+oldAddress+"/apis/configs/web-ui", strings.NewReader(string(body)))
	if err != nil {
		test.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		test.Fatal(err)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || app.Status().Address != newAddress.String() {
		test.Fatalf("move response/status: %s, %+v", response.Status, app.Status())
	}
	assertListenerClosed(test, oldAddress)
	response, err = client.Get(app.WebURL() + "/apis/configs/status")
	if err != nil {
		test.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		test.Fatalf("new Web UI listener: %s", response.Status)
	}
}

// putWebUI moves the web UI to port through the web UI at address, returning the answer's status and body.
func putWebUI(test *testing.T, client *http.Client, address string, port int) (int, string) {
	test.Helper()
	request, err := http.NewRequest(http.MethodPut, "http://"+address+"/apis/configs/web-ui", strings.NewReader(fmt.Sprintf(`{"host":"127.0.0.1","port":%d}`, port)))
	if err != nil {
		test.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		test.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

// statusAt asks the web UI at address for the status.
func statusAt(test *testing.T, client *http.Client, address string) appapi.Status {
	test.Helper()
	response, err := client.Get("http://" + address + "/apis/configs/status")
	if err != nil {
		test.Fatal(err)
	}
	defer response.Body.Close()
	var status appapi.Status
	if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
		test.Fatal(err)
	}
	return status
}

// TestWebUIMovedToABusyPortStaysWhereItWas checks that a web UI moved to a port in use keeps listening where it was
// until it can listen there, so that the user who moved it can read why it did not and move it back, and that once
// it listens there, or is moved back, only one listener is left.
func TestWebUIMovedToABusyPortStaysWhereItWas(test *testing.T) {
	ttFastRetries(test)
	transport := &http.Transport{DisableKeepAlives: true}
	test.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}

	for _, then := range []string{"the port is freed", "it is moved back"} {
		test.Run(then, func(test *testing.T) {
			app := newTestApp(test, &settings.Settings{Rules: []config.Rule{{Name: "direct"}}})
			if err := app.Reload(); err != nil {
				test.Fatal(err)
			}
			oldAddress := app.Status().Address
			oldPort := app.webPort(test)
			busy := occupyPort(test)
			busyPort := busy.Addr().(*net.TCPAddr).Port
			code, body := putWebUI(test, client, oldAddress, busyPort)
			if code != http.StatusBadRequest || !strings.Contains(body, "saved, but web_ui: ") {
				test.Fatalf("move to a busy port = %d %s, want the failure to listen", code, body)
			}
			status := statusAt(test, client, oldAddress)
			if status.Running || !strings.Contains(status.Error, "listen") || status.Address != busy.Addr().String() {
				test.Fatalf("status at the old address = %+v, want the failure to listen on %s", status, busy.Addr())
			}
			// The tray opens the web UI where it still serves, not the program on the busy port.
			if url := app.WebURL(); url != "http://"+oldAddress {
				test.Fatalf("WebURL = %s, want http://%s", url, oldAddress)
			}

			if then == "the port is freed" {
				busy.Close()
				ttWaitStatus(test, app, func(status appapi.Status) bool { return status.Running && status.Address == busy.Addr().String() })
				if url := app.WebURL(); url != "http://"+busy.Addr().String() {
					test.Fatalf("WebURL = %s, want the address it moved to", url)
				}
			} else {
				code, body = putWebUI(test, client, oldAddress, oldPort)
				if code != http.StatusOK {
					test.Fatalf("move back = %d %s", code, body)
				}
				if status := statusAt(test, client, oldAddress); !status.Running || status.Address != oldAddress || status.Error != "" {
					test.Fatalf("status after the move back = %+v, want it running at %s", status, oldAddress)
				}
				busy.Close()
				time.Sleep(100 * time.Millisecond)
				oldAddress = busy.Addr().String()
			}
			// The listener the web UI does not use is closed.
			assertListenerClosed(test, oldAddress)
		})
	}
}

// TestTheWebUIServesWithARefusedConfig starts with settings that are refused: the web UI is where they say, tells why, and
// takes others in their place.
func TestTheWebUIServesWithARefusedConfig(test *testing.T) {
	for _, refused := range []struct{ name, contents, want string }{
		{"no YAML", "web_ui:\n  host: 127.0.0.1\n  # here\n  port: PORT\n\nrules: [\n", "yaml"},
		{"a wrong type", "rules: 1\nweb_ui: {host: 127.0.0.1, port: PORT}\n", "unmarshal"},
		{"not valid", "web_ui: {host: 127.0.0.1, port: PORT}\nrules:\n  - name: ''\n", "rules[0]"},
		{"refused by the runtime", "web_ui: {host: 127.0.0.1, port: PORT}\nrules:\n  - name: a\n    listen: {host: my host}\n", "whitespace"},
	} {
		test.Run(refused.name, func(test *testing.T) {
			app := newTestApp(test, &settings.Settings{})
			free := occupyPort(test)
			address := free.Addr().String()
			free.Close()
			_, port, _ := net.SplitHostPort(address)
			if err := app.store.SaveRaw([]byte(strings.Replace(refused.contents, "PORT", port, 1))); err != nil {
				test.Fatal(err)
			}
			err := app.Reload()
			if err == nil || !strings.Contains(err.Error(), refused.want) {
				test.Fatalf("Reload = %v, want it to tell of %q", err, refused.want)
			}
			client := &http.Client{Timeout: ttWait}
			if status := statusAt(test, client, address); !status.Running || status.Error != err.Error() {
				test.Errorf("status = %+v, want the error %q", status, err)
			}
			listener := app.webListener
			if err := app.Reload(); err == nil || app.webListener != listener {
				test.Errorf("another reload, %v, has the web UI listen anew", err)
			}
			moved, err := strconv.Atoi(port)
			if err != nil {
				test.Fatal(err)
			}
			if err := app.store.Save(&settings.Settings{App: settings.App{WebUI: config.Address{Host: "127.0.0.1", Port: uint32(moved)}}}); err != nil {
				test.Fatal(err)
			}
			if err := app.Reload(); err != nil || app.webListener != listener || statusAt(test, client, address).Error != "" {
				test.Errorf("after the repair: %v, %+v", err, app.Status())
			}
		})
	}
}

package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const attackRule = `{"name":"evil","listen":{"host":"0.0.0.0","port":9000},"forward":{"way":[{"lb":["cmd:touch /tmp/pwned"]}]}}`

// serve sends a request built by build to handler and returns its response.
func serve(handler http.Handler, method, target, body string, build func(*http.Request)) *httptest.ResponseRecorder {
	request := newRequest(method, target, strings.NewReader(body))
	build(request)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestGuardRefusesCrossOriginWrites(t *testing.T) {
	for _, test := range []struct {
		name    string
		headers map[string]string
	}{
		// What a form or fetch of another site sends from a browser of today: no CORS preflight for text/plain.
		{"cross-site", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example", "Content-Type": "text/plain"}},
		// Another port of the same host is another origin, though the same site.
		{"same-site", map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://127.0.0.1:3000", "Content-Type": "application/json"}},
		// A browser without Sec-Fetch-Site still sends Origin.
		{"origin only", map[string]string{"Origin": "https://evil.example", "Content-Type": "text/plain"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, fake, store, _ := setupConfigAPI(t)
			response := serve(handler, http.MethodPost, "/apis/configs/rules", attackRule, func(request *http.Request) {
				for key, value := range test.headers {
					request.Header.Set(key, value)
				}
			})
			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403; body = %s", response.Code, response.Body.String())
			}
			if fake.reloads != 0 {
				t.Errorf("reloads = %d, want 0", fake.reloads)
			}
			assertConfigYAML(t, store, testConfigYAML)
		})
	}
}

func TestGuardAllowsSameOriginWrites(t *testing.T) {
	for _, test := range []struct {
		name    string
		headers map[string]string
	}{
		{"browser", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://" + webUIHost}},
		{"origin only", map[string]string{"Origin": "http://" + webUIHost}},
		// curl and other programs send neither.
		{"not a browser", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, fake, _, _ := setupConfigAPI(t)
			response := serve(handler, http.MethodPost, "/apis/configs/rules", `{"name":"b","forward":{"way":[{"lb":["socks5://h:1080"]}]}}`, func(request *http.Request) {
				request.Header.Set("Content-Type", "application/json")
				for key, value := range test.headers {
					request.Header.Set(key, value)
				}
			})
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body = %s", response.Code, response.Body.String())
			}
			if fake.reloads != 1 {
				t.Errorf("reloads = %d, want 1", fake.reloads)
			}
		})
	}
}

func TestGuardRefusesOtherHosts(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	// A site whose name resolves to 127.0.0.1 is same-origin with the web UI in the browser, but sends its own name.
	for _, test := range []struct{ method, target, body string }{
		{http.MethodGet, "/apis/configs/raw", ""},
		{http.MethodPost, "/apis/configs/rules", attackRule},
		{http.MethodGet, "/debug/pprof/cmdline", ""},
		{http.MethodGet, "/metrics", ""},
		{http.MethodGet, "/", ""},
	} {
		response := serve(handler, test.method, test.target, test.body, func(request *http.Request) {
			request.Host = "rebind.evil.example:1088"
			request.Header.Set("Sec-Fetch-Site", "same-origin")
			request.Header.Set("Content-Type", "application/json")
		})
		if response.Code != http.StatusForbidden {
			t.Errorf("%s %s: status = %d, want 403", test.method, test.target, response.Code)
		}
		if strings.Contains(response.Body.String(), "socks5://") {
			t.Errorf("%s %s: the config leaked: %s", test.method, test.target, response.Body.String())
		}
	}
	if fake.reloads != 0 {
		t.Errorf("reloads = %d, want 0", fake.reloads)
	}
	assertConfigYAML(t, store, testConfigYAML)
}

func TestGuardAllowsWebUIHost(t *testing.T) {
	handler, _, store, _ := setupConfigAPI(t)
	if err := os.WriteFile(store.Path(), []byte(strings.Replace(testConfigYAML, "host: 127.0.0.1\n  port: 1088", "host: JumpWay.LAN\n  port: 1088", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]int{
		"jumpway.lan:1088":  http.StatusOK,
		"jumpway.lan.:1088": http.StatusOK,
		"other.lan:1088":    http.StatusForbidden,
	} {
		response := serve(handler, http.MethodGet, "/apis/configs/web-ui", "", func(request *http.Request) { request.Host = host })
		if response.Code != want {
			t.Errorf("Host %s: status = %d, want %d", host, response.Code, want)
		}
	}
}

func TestAllowedHost(t *testing.T) {
	webUIHost := func() string { return "jumpway.lan" }
	for _, test := range []struct {
		host string
		want bool
	}{
		{"", true},
		{"127.0.0.1:1088", true},
		{"127.0.0.1", true},
		{"[::1]:1088", true},
		{"[::1]", true},
		{"192.168.1.5:1088", true},
		{"[fe80::1%25eth0]:1088", true},
		{"localhost:1088", true},
		{"LOCALHOST.:1088", true},
		{"ui.localhost:1088", true},
		{"mybox:1088", true},
		{"mybox.local:1088", true},
		{"jumpway.lan:1088", true},
		{"evil.example:1088", false},
		{"localhost.evil.example:1088", false},
		{"mybox.evil.example:1088", false},
		{"127.0.0.1.evil.example", false},
	} {
		if got := allowedHost(requestHost(test.host), "mybox", webUIHost); got != test.want {
			t.Errorf("allowedHost(%q) = %v, want %v", test.host, got, test.want)
		}
	}
}

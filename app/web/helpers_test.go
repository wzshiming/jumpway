package web

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/app/web/services/authorization"
	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/app/web/services/diagnostics"
	"github.com/wzshiming/jumpway/app/web/services/geo"
	"github.com/wzshiming/jumpway/app/web/services/processes"
	"github.com/wzshiming/jumpway/app/web/services/stats"
	"github.com/wzshiming/jumpway/config"
)

const testConfigYAML = "web_ui:\n" +
	"  host: 127.0.0.1\n" +
	"  port: 1088\n" +
	"rules:\n" +
	"  - name: a\n" +
	"    listen:\n" +
	"      host: 127.0.0.1\n" +
	"      port: 1087\n" +
	"    forward:\n" +
	"      way:\n" +
	"        - lb:\n" +
	"            - socks5://127.0.0.1:1080\n" +
	"# keep me\n"

func setupConfigAPI(t *testing.T) (http.Handler, *fakeRuntime, *config.Store, *fakeSource) {
	t.Helper()
	store := config.NewStore(t.TempDir())
	fake := &fakeRuntime{}
	source := &fakeSource{}
	if err := os.WriteFile(store.Path(), []byte(testConfigYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	metricsHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "# stub metrics\n")
	})
	return NewHandler(configs.NewConfigsService(store, fake), stats.NewStatsService(source), processes.NewProcessesService(source), geo.NewGeoService(fakeGeo{}), authorization.NewPrivilegedService(store, &fakePrivileged{}), diagnostics.NewDiagnosticsService(&fakeProber{}), metricsHandler), fake, store, source
}

// webUIHost is the Host the tests' requests carry: the web UI's own, as a browser that opened it sends.
const webUIHost = "127.0.0.1:1088"

// newRequest is httptest.NewRequest for the web UI's own host; httptest's example.com is refused, see guard.
func newRequest(method, target string, body io.Reader) *http.Request {
	request := httptest.NewRequest(method, target, body)
	request.Host = webUIHost
	return request
}

func requestAPI(t *testing.T, handler http.Handler, method, target, body string, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	return requestEncoded(t, handler, method, target, body, "", wantStatus)
}

func requestEncoded(t *testing.T, handler http.Handler, method, target, body, acceptEncoding string, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	request := newRequest(method, target, strings.NewReader(body))
	if method == http.MethodPut || method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
	}
	if acceptEncoding != "" {
		request.Header.Set("Accept-Encoding", acceptEncoding)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != wantStatus {
		t.Fatalf("%s %s: status = %d, want %d; body = %s", method, target, response.Code, wantStatus, response.Body.String())
	}
	return response
}

func gunzip(t *testing.T, response *httptest.ResponseRecorder) []byte {
	t.Helper()
	if encoding := response.Header().Values("Content-Encoding"); !slices.Equal(encoding, []string{"gzip"}) {
		t.Fatalf("Content-Encoding = %q, want [gzip]", encoding)
	}
	reader, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func assertConfigYAML(t *testing.T, store *config.Store, want string) {
	t.Helper()
	data, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("config.yaml = %q, want %q", data, want)
	}
}

func listRulesAPI(t *testing.T, handler http.Handler) []config.Rule {
	t.Helper()
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/rules", "", http.StatusOK)
	var rules []config.Rule
	if err := json.Unmarshal(response.Body.Bytes(), &rules); err != nil {
		t.Fatal(err)
	}
	if rules == nil {
		t.Fatal("rules = null, want a JSON array")
	}
	return rules
}

func mediaTypeOf(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	mediaType, _, err := mime.ParseMediaType(response.Header().Get("Content-Type"))
	if err != nil {
		t.Fatalf("Content-Type = %q: %v", response.Header().Get("Content-Type"), err)
	}
	return mediaType
}

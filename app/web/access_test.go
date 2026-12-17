package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/log"
)

// The API logs what changes something and what fails, with the message of the failure even when the answer is
// compressed, but not the reads the web UI polls with.
func TestLogRequestsLogsChangesAndFailures(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	logfile := filepath.Join(t.TempDir(), "jumpway.log")
	if err := log.Redirect(logfile); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = log.Close() })

	requestAPI(t, handler, http.MethodGet, "/apis/configs", "", http.StatusOK)
	requestAPI(t, handler, http.MethodPost, "/apis/geo", `{"addresses":["8.8.8.8"]}`, http.StatusOK)
	requestEncoded(t, handler, http.MethodGet, "/apis/nope", "", "gzip", http.StatusNotFound)
	requestAPI(t, handler, http.MethodPost, "/apis/geo", "null", http.StatusBadRequest)
	// Last, as it moves the web UI to another port, which the guard then expects in the Host of a request.
	requestAPI(t, handler, http.MethodPut, "/apis/configs", `{"web_ui":{"port":1098}}`, http.StatusOK)

	data, err := os.ReadFile(logfile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{
		`level=WARN msg="API request failed" method=GET path=/apis/nope status=404`,
		`level=WARN msg="API request failed" method=POST path=/apis/geo status=400`,
		`level=INFO msg="API request" method=PUT path=/apis/configs status=200`,
	}
	if len(lines) != len(want) {
		t.Fatalf("log =\n%s\nwant %d lines", data, len(want))
	}
	for i, line := range lines {
		if !strings.Contains(line, want[i]) {
			t.Errorf("line %d = %s, want it to contain %s", i, line, want[i])
		}
	}
	if !strings.Contains(lines[0], `err="Not found 'GET /nope'"`) {
		t.Errorf("line 0 = %s, want the message of the 404", lines[0])
	}
}

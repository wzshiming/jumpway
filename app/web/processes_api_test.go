package web

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/wzshiming/jumpway/app/web/services/processes"
)

func TestProcessesGet(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/processes", "", http.StatusOK)
	var report processes.Report
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatalf("body = %q: %v", response.Body.String(), err)
	}
	if report.Processes == nil {
		t.Fatalf("processes is null in %q", response.Body.String())
	}
}

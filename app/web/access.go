package web

import (
	"net/http"
	"strings"
	"time"

	"github.com/wzshiming/jumpway/log"
)

// readOnlyPosts are the API's POSTs that only read: the web UI sends them as often as it polls, so they are not
// logged unless they fail.
var readOnlyPosts = map[string]bool{
	"/apis/geo":                    true,
	"/apis/configs/tun/explain":    true,
	"/apis/configs/tproxy/explain": true,
}

// maxLoggedError is how much of a failed request's answer logRequests keeps: enough for the message http.Error writes.
const maxLoggedError = 512

// logRequests logs, to the log of jumpway, the API requests that change something and those that fail, with the
// message of the failure. The others, the polling of the web UI, are not logged, so that an open web UI does not
// fill the log.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		failed := rec.status >= http.StatusBadRequest
		if !failed && !changes(r) {
			return
		}
		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start),
		}
		if failed {
			log.Warn("API request failed", append(attrs, "err", strings.TrimSpace(string(rec.body)))...)
			return
		}
		log.Info("API request", attrs...)
	})
}

// changes tells whether r is one that changes something.
func changes(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	case http.MethodPost:
		return !readOnlyPosts[r.URL.Path]
	}
	return true
}

// statusRecorder keeps the status of the answer, and the start of its body when it is an error.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	body        []byte
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	s.wroteHeader = true
	if s.status >= http.StatusBadRequest && len(s.body) < maxLoggedError {
		s.body = append(s.body, p[:min(len(p), maxLoggedError-len(s.body))]...)
	}
	return s.ResponseWriter.Write(p)
}

// Unwrap lets http.ResponseController reach the writer underneath.
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}

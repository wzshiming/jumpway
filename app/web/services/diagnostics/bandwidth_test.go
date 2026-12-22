package diagnostics

import (
	"io"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/engine/api"
)

// serveSpeed points the bandwidth tests at a server that sends the bytes asked for and reads any body.
func serveSpeed(t *testing.T) (*fakeProber, *int64) {
	var received int64
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			n, _ := io.Copy(io.Discard, r.Body)
			received = n
			return
		}
		size, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
		_, _ = w.Write(make([]byte, size))
	})
	down, up := DownloadURL, UploadURL
	DownloadURL, UploadURL = "https://speed.example.com/__down?bytes=%d", "https://speed.example.com/__up"
	t.Cleanup(func() { DownloadURL, UploadURL = down, up })
	return prober, &received
}

func TestBandwidthDownload(t *testing.T) {
	prober, _ := serveSpeed(t)
	result, err := NewDiagnosticsService(prober).TestBandwidth(t.Context(), &BandwidthRequest{Via: api.ProbeVia{Rule: "office"}, Direction: "download", Bytes: 4 << 20})
	if err != nil {
		t.Fatal(err)
	}
	// The first read is not counted, as nothing timed it.
	if result.Error != "" || result.Bytes <= 0 || result.Bytes > 4<<20 || result.Seconds <= 0 || result.Mbps <= 0 || result.Limited {
		t.Fatalf("result = %#v", result)
	}
}

func TestBandwidthUpload(t *testing.T) {
	prober, received := serveSpeed(t)
	result, err := NewDiagnosticsService(prober).TestBandwidth(t.Context(), &BandwidthRequest{Direction: "upload", Bytes: 3 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if result.Error != "" || result.Bytes != 3<<20 || *received != 3<<20 || result.Mbps <= 0 {
		t.Fatalf("result = %#v, received %d", result, *received)
	}
}

func TestBandwidthRequests(t *testing.T) {
	prober, _ := serveSpeed(t)
	s := NewDiagnosticsService(prober)
	for _, bad := range []*BandwidthRequest{nil, {Direction: "sideways"}, {Direction: "download", Bytes: -1}, {Direction: "upload", Bytes: maxBandwidthBytes + 1}} {
		if _, err := s.TestBandwidth(t.Context(), bad); err == nil {
			t.Errorf("%#v: no error", bad)
		}
	}
}

// An upload whose time is up ends early, and counts what it sent.
func TestTimedBody(t *testing.T) {
	body := &timedBody{remaining: 1 << 30, limit: 20 * time.Millisecond}
	buf := make([]byte, 1024)
	for {
		if _, err := body.Read(buf); err == io.EOF {
			break
		}
		time.Sleep(time.Millisecond)
	}
	sent, start, limited := body.sent()
	if !limited || sent <= 0 || sent >= 1<<30 || start.IsZero() {
		t.Fatalf("sent %d, limited %v", sent, limited)
	}
}

package diagnostics

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/wzshiming/jumpway/engine/api"
)

const (
	// DefaultDownloadBytes and DefaultUploadBytes are how much a bandwidth test moves unless it runs out of time first.
	DefaultDownloadBytes = 50 << 20
	DefaultUploadBytes   = 20 << 20
	// maxBandwidthBytes bounds what a request may ask to move.
	maxBandwidthBytes = 500 << 20
	// transferTime bounds the transfer of a bandwidth test, which then counts what it moved by then.
	transferTime = 10 * time.Second
	// bandwidthTimeout bounds a whole bandwidth test: the dial of the way, the transfer and the answer.
	bandwidthTimeout = 25 * time.Second
)

// DownloadURL, with %d the bytes asked for, answers that many bytes; UploadURL takes a body of any size.
var (
	DownloadURL = "https://speed.cloudflare.com/__down?bytes=%d"
	UploadURL   = "https://speed.cloudflare.com/__up"
)

// BandwidthRequest is a bandwidth test through Via.
type BandwidthRequest struct {
	Via api.ProbeVia `json:"via"`
	// Direction is download or upload.
	Direction string `json:"direction"`
	// Bytes is how much to move at most; 0 moves DefaultDownloadBytes or DefaultUploadBytes.
	Bytes int64 `json:"bytes,omitempty"`
	// URL is a file to download instead of DownloadURL, of a speed test server of a provider and a region; a download
	// reads at most Bytes of it. Uploads go to UploadURL alone.
	URL string `json:"url,omitempty"`
}

// Bandwidth is what a bandwidth test moved and how fast.
type Bandwidth struct {
	Via       api.ProbeVia `json:"via"`
	Direction string       `json:"direction"`
	// URL is what was downloaded or uploaded to.
	URL string `json:"url,omitempty"`
	// Bytes are those moved, of the body alone.
	Bytes int64 `json:"bytes"`
	// Seconds are those the body took, from its first byte: the dial and the handshakes are left out.
	Seconds float64 `json:"seconds"`
	// Mbps is Bytes over Seconds, in megabits a second.
	Mbps float64 `json:"mbps"`
	// Limited tells that the test ran out of time before it moved all it asked for, and measured what it did.
	Limited bool `json:"limited,omitempty"`
	// Error is why the test failed.
	Error string `json:"error,omitempty"`
}

// TestBandwidth measures how fast a download or an upload goes through the way of a rule, a node or directly,
// moving at most the bytes asked for within ten seconds
// #route:"POST /bandwidth"#
func (s *DiagnosticsService) TestBandwidth(ctx context.Context, request *BandwidthRequest) (bandwidth *Bandwidth, err error) {
	if request == nil {
		return nil, errors.New("no bandwidth test requested")
	}
	size := request.Bytes
	switch request.Direction {
	case "download":
		if size == 0 {
			size = DefaultDownloadBytes
		}
	case "upload":
		if size == 0 {
			size = DefaultUploadBytes
		}
	default:
		return nil, fmt.Errorf("direction %q is neither download nor upload", request.Direction)
	}
	source := fmt.Sprintf(DownloadURL, size)
	if request.URL != "" {
		if request.Direction != "download" {
			return nil, errors.New("an upload goes to its own server, it takes no url")
		}
		if err := checkURL(request.URL); err != nil {
			return nil, err
		}
		source = request.URL
	}
	if size < 0 || size > maxBandwidthBytes {
		return nil, fmt.Errorf("bytes %d is not between 1 and %d", size, maxBandwidthBytes)
	}
	ctx, cancel := context.WithTimeout(ctx, bandwidthTimeout)
	defer cancel()
	result := &Bandwidth{Via: request.Via, Direction: request.Direction, URL: source}
	if request.Direction == "upload" {
		result.URL = UploadURL
	}
	transport, err := s.prober.ProbeTransport(ctx, request.Via)
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	if request.Direction == "download" {
		err = download(ctx, transport, source, size, result)
	} else {
		err = upload(ctx, transport, size, result)
	}
	if err != nil {
		result.Error = probeError(ctx, err)
	}
	if result.Seconds > 0 {
		result.Mbps = float64(result.Bytes) * 8 / result.Seconds / 1e6
	}
	return result, nil
}

// download reads size bytes of source, or what comes within transferTime of the first.
func download(ctx context.Context, transport http.RoundTripper, source string, size int64, result *Bandwidth) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", probeAgent)
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("answered %s", resp.Status)
	}
	buf := make([]byte, 64<<10)
	var start time.Time
	for result.Bytes < size {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if start.IsZero() {
				// Timed from the first byte; what it brought is not counted, as no time was measured for it.
				start = time.Now()
			} else {
				result.Bytes += int64(n)
			}
		}
		if !start.IsZero() {
			result.Seconds = time.Since(start).Seconds()
			if result.Seconds >= transferTime.Seconds() {
				result.Limited = result.Bytes < size
				return nil
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// upload sends size bytes to UploadURL, or what goes within transferTime of the first, and times them until the answer,
// which comes once the server read them all.
func upload(ctx context.Context, transport http.RoundTripper, size int64, result *Bandwidth) error {
	body := &timedBody{remaining: size, limit: transferTime}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, UploadURL, body)
	if err != nil {
		return err
	}
	// Chunked: the body may end before size, when its time is up.
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("User-Agent", probeAgent)
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return err
	}
	done := time.Now()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("answered %s", resp.Status)
	}
	sent, start, limited := body.sent()
	if start.IsZero() {
		return errors.New("nothing was sent")
	}
	result.Bytes, result.Seconds, result.Limited = sent, done.Sub(start).Seconds(), limited
	return nil
}

// timedBody is a body of zeros of remaining bytes, which ends early once limit passed since it was first read.
type timedBody struct {
	mu        sync.Mutex
	remaining int64
	limit     time.Duration
	start     time.Time
	total     int64
	limited   bool
}

func (b *timedBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.start.IsZero() {
		b.start = time.Now()
	} else if time.Since(b.start) >= b.limit {
		b.limited = b.remaining > 0
		return 0, io.EOF
	}
	if b.remaining <= 0 {
		return 0, io.EOF
	}
	n := min(int64(len(p)), b.remaining)
	clear(p[:n])
	b.remaining -= n
	b.total += n
	return int(n), nil
}

func (b *timedBody) sent() (int64, time.Time, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.total, b.start, b.limited
}

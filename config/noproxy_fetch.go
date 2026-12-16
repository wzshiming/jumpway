package config

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wzshiming/httpcache"
)

// openSource opens a from_file source of no_proxy: an http(s) URL, downloaded through a cache under configDir,
// or a local file, whose leading "~" is replaced by the home directory and leading "." by configDir.
func openSource(configDir, filePath string) (io.ReadCloser, error) {
	u, err := url.Parse(filePath)
	if err != nil {
		return nil, err
	}

	switch u.Scheme {
	case "http", "https":
		req, err := http.NewRequest(http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		client := *httpCli
		client.Timeout = fetchTimeout
		client.Transport = httpcache.NewRoundTripper(limitBody{client.Transport, maxSourceSize},
			httpcache.WithKeyer(httpcache.KeyerFunc(func(req *http.Request) string {
				return fileSafeKey(cacheKeyer.Key(req))
			})),
			httpcache.WithStorer(httpcache.DirectoryStorer(filepath.Join(configDir, "cache"))),
		)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("unexpected status %s for %s", resp.Status, u)
		}
		return resp.Body, nil
	case "file", "":
		file := u.Path
		if strings.HasPrefix(file, "~") {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			file = filepath.Join(home, file[1:])
		} else if strings.HasPrefix(file, ".") {
			file = filepath.Join(configDir, file[1:])
		}
		body, err := os.OpenFile(file, os.O_RDONLY, 0)
		if err != nil {
			return nil, err
		}
		return body, nil
	default:
		return nil, fmt.Errorf("unknown scheme %s", u.Scheme)
	}
}

// The default httpcache host/path key, kept so existing caches stay valid.
var cacheKeyer = httpcache.JointKeyer(httpcache.HostKeyer(), httpcache.PathKeyer())

// fetchTimeout bounds a download of a no_proxy source, its body included: a reload waits for it, and with it every
// change the actions worker carries out, such as a tray selection. A source downloaded once is read from the cache
// from then on, see openSource, so this bounds a first download, or one tried again after it failed.
var fetchTimeout = 30 * time.Second

// maxSourceSize is the most bytes a downloaded no_proxy source may have; a longer one fails, and is not cached.
var maxSourceSize int64 = 32 << 20

// limitBody fails the body of a response past max bytes, as the cache reads it whole.
type limitBody struct {
	http.RoundTripper
	max int64
}

func (l limitBody) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := l.RoundTripper.RoundTrip(req)
	if err == nil {
		resp.Body = http.MaxBytesReader(nil, resp.Body, l.max)
	}
	return resp, err
}

// httpCli downloads the no_proxy sources; it bounds the dial and the TLS handshake, and openSource the whole download.
var httpCli = &http.Client{
	Transport: &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 5 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	},
}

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
		client.Transport = httpcache.NewRoundTripper(client.Transport,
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
			return nil, fmt.Errorf("unexpected status %s for %s", resp.Status, u.String())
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
		return nil, fmt.Errorf("unknown scheme %v", u.Scheme)
	}
}

// The default httpcache host/path key, kept so existing caches stay valid.
var cacheKeyer = httpcache.JointKeyer(httpcache.HostKeyer(), httpcache.PathKeyer())

// httpCli downloads the no_proxy sources; it bounds the dial and the TLS handshake, not the response.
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

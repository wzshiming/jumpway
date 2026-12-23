// Package probe dials through the proxies that the runtime serves on loopback, as the latency and leak tests do.
package probe

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// connectTimeout bounds a connection through a proxy, the dial of the runtime included.
const connectTimeout = 30 * time.Second

// Proxy is a proxy of the runtime on this machine.
type Proxy struct{ Address, Username, Password string }

// Transport sends requests through p by HTTP CONNECT, each over a connection of its own. The names of the hosts go to p
// as they are, so that its way resolves them.
func (p Proxy) Transport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DisableKeepAlives = true
	transport.DialContext = p.connect
	return transport
}

// connect is a connection to address through p.
func (p Proxy) connect(ctx context.Context, _, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	conn, err := p.dial(ctx)
	if err != nil {
		return nil, err
	}
	var reader *bufio.Reader
	err = during(ctx, conn, func() error {
		request := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: address}, Host: address, Header: http.Header{}}
		if p.Username != "" {
			request.SetBasicAuth(p.Username, p.Password)
			request.Header["Proxy-Authorization"] = request.Header["Authorization"]
			request.Header.Del("Authorization")
		}
		if err := request.Write(conn); err != nil {
			return err
		}
		reader = bufio.NewReader(conn)
		response, err := http.ReadResponse(reader, request)
		if err != nil {
			return err
		}
		if response.StatusCode == http.StatusOK {
			return nil
		}
		// The body tells why, as that the host refused.
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4<<10))
		if text := strings.TrimSpace(string(body)); text != "" {
			return errors.New(text)
		}
		return fmt.Errorf("the proxy answered %s", response.Status)
	})
	if err != nil {
		return nil, err
	}
	return &bufferedConn{Conn: conn, reader: reader}, nil
}

// dial connects to p itself.
func (p Proxy) dial(ctx context.Context) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "tcp", p.Address)
}

// during runs exchange on conn, which it closes when that fails or ctx ends before it is done.
func during(ctx context.Context, conn net.Conn, exchange func() error) error {
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	err := exchange()
	if !stop() {
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
	}
	return err
}

// bufferedConn reads what came right behind the answer of the proxy first.
type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(b []byte) (int, error) { return c.reader.Read(b) }

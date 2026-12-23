// Package boredapi asks the runtime, package bored, for what it does: its REST API by the client of bored, and its metrics,
// which that client leaves out.
package boredapi

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/wzshiming/bored/client"
	boredconfig "github.com/wzshiming/bored/config"
)

// maxMetrics bounds the metrics that are read.
const maxMetrics = 64 << 20

// Client asks one runtime.
type Client struct {
	*client.Client
	metrics *http.Client
	at      string
}

// New is the client of the runtime that serves its REST API at api and its metrics at metrics, each a host:port or
// unix://PATH; without metrics there are none to ask for. It goes through no proxy.
func New(api, metrics string) (*Client, error) {
	asks, err := client.New(boredconfig.Address(api), "")
	if err != nil {
		return nil, err
	}
	c := &Client{Client: asks, at: metrics}
	transport := &http.Transport{}
	if path := boredconfig.Address(metrics).Unix(); path != "" {
		c.at = "localhost"
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", path)
		}
	}
	c.metrics = &http.Client{Transport: transport}
	return c, nil
}

// Close closes the connections that are kept for the next question.
func (c *Client) Close() {
	c.Client.Close()
	c.metrics.CloseIdleConnections()
}

// Metrics are the metrics in the text format of Prometheus, those of families alone when there are any.
func (c *Client) Metrics(ctx context.Context, families ...string) ([]byte, error) {
	if c.at == "" {
		return nil, errors.New("the runtime serves no metrics")
	}
	at := url.URL{Scheme: "http", Host: c.at, Path: "/metrics", RawQuery: url.Values{"name[]": families}.Encode()}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, at.String(), nil)
	if err != nil {
		return nil, err
	}
	response, err := c.metrics.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	text, err := io.ReadAll(io.LimitReader(response.Body, maxMetrics))
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the metrics: %s", cmp.Or(strings.TrimSpace(string(text)), response.Status))
	}
	return text, nil
}

// Reason is err as the runtime tells it, without that the API did.
func Reason(err error) error {
	if told, ok := errors.AsType[*client.Error](err); ok {
		return errors.New(told.Message)
	}
	return err
}

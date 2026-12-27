// Package boredapi asks the runtime, package bored, for what it does: its REST API and its metrics, each where it serves
// them, by the client of bored.
package boredapi

import (
	"context"
	"errors"

	"github.com/wzshiming/bored/client"
	boredconfig "github.com/wzshiming/bored/config"
)

// Client asks one runtime.
type Client struct {
	*client.Client
	// metrics asks where the metrics are served, nil when they are not.
	metrics *client.Client
}

// New is the client of the runtime that serves its REST API at api and its metrics at metrics, each a host:port or
// unix://PATH; without metrics there are none to ask for. It goes through no proxy.
func New(api, metrics string) (*Client, error) {
	asks, err := client.New(boredconfig.Address(api), "")
	if err != nil {
		return nil, err
	}
	c := &Client{Client: asks}
	if metrics != "" {
		if c.metrics, err = client.New(boredconfig.Address(metrics), ""); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// Close closes the connections that are kept for the next question.
func (c *Client) Close() {
	c.Client.Close()
	if c.metrics != nil {
		c.metrics.Close()
	}
}

// Metrics are the metrics in the text format of Prometheus, those of families alone when there are any.
func (c *Client) Metrics(ctx context.Context, families ...string) ([]byte, error) {
	if c.metrics == nil {
		return nil, errors.New("the runtime serves no metrics")
	}
	return c.metrics.Metrics(ctx, families...)
}

// Reason is err as the runtime tells it, without that the API did.
func Reason(err error) error {
	if told, ok := errors.AsType[*client.Error](err); ok {
		return errors.New(told.Message)
	}
	return err
}

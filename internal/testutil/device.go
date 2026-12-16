package testutil

import (
	"os"
	"sync"

	wgtun "golang.zx2c4.com/wireguard/tun"
)

// Device is a TUN that reads the packets sent on Inbound, or fails with ReadErr, and drops every packet written. Without
// either, Read blocks until Close.
type Device struct {
	// Inbound carries the packets Read returns, one each.
	Inbound chan []byte
	// ReadErr, unless nil, is what every Read fails with.
	ReadErr error
	// Reads is closed by the first Read.
	Reads chan struct{}

	name     string
	events   chan wgtun.Event
	readOnce sync.Once
	done     chan struct{}
	once     sync.Once
}

var _ wgtun.Device = (*Device)(nil)

// NewDevice is an open Device named name.
func NewDevice(name string) *Device {
	return &Device{Inbound: make(chan []byte), Reads: make(chan struct{}), name: name, events: make(chan wgtun.Event), done: make(chan struct{})}
}

func (device *Device) File() *os.File                               { return nil }
func (device *Device) Write(bufs [][]byte, offset int) (int, error) { return len(bufs), nil }
func (device *Device) MTU() (int, error)                            { return 1500, nil }
func (device *Device) Name() (string, error)                        { return device.name, nil }
func (device *Device) Events() <-chan wgtun.Event                   { return device.events }
func (device *Device) BatchSize() int                               { return 1 }

func (device *Device) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	device.readOnce.Do(func() { close(device.Reads) })
	if device.ReadErr != nil {
		return 0, device.ReadErr
	}
	select {
	case packet := <-device.Inbound:
		sizes[0] = copy(bufs[0][offset:], packet)
		return 1, nil
	case <-device.done:
		return 0, os.ErrClosed
	}
}

func (device *Device) Close() error {
	device.once.Do(func() {
		close(device.done)
		close(device.events)
	})
	return nil
}

// Closed is whether Close was called.
func (device *Device) Closed() bool {
	select {
	case <-device.done:
		return true
	default:
		return false
	}
}

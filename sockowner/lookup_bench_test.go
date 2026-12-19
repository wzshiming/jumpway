package sockowner

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

// lookupBenchCrowd is how many other open sockets are around the one the benchmark looks up.
const lookupBenchCrowd = 2000

// openCrowd opens n loopback TCP sockets, as n/2 connections to a listener of this process, which stay open until the
// benchmark ends.
func openCrowd(b *testing.B, n int) {
	b.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { listener.Close() })
	accepted := make(chan error, 1)
	go func() {
		for range n / 2 {
			conn, err := listener.Accept()
			if err != nil {
				accepted <- err
				return
			}
			b.Cleanup(func() { conn.Close() })
		}
		accepted <- nil
	}()
	for range n / 2 {
		conn, err := net.Dial("tcp4", listener.Addr().String())
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() { conn.Close() })
	}
	if err := <-accepted; err != nil {
		b.Fatal(err)
	}
}

// BenchmarkLookup looks up the owner of one socket of a listener of this process, the accepted end of a connection
// to it, with lookupBenchCrowd other sockets open around it, as Lookup is asked for each new connection.
func BenchmarkLookup(b *testing.B) {
	_, server := dialSelf(b, "tcp4")
	openCrowd(b, lookupBenchCrowd)
	socket := Socket{"tcp", addrPort(b, server.LocalAddr())}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	b.ResetTimer()
	for b.Loop() {
		owners, err := Lookup(ctx, []Socket{socket})
		if errors.Is(err, ErrUnsupported) {
			b.Skip(err)
		}
		if err != nil {
			b.Fatal(err)
		}
		if owners[socket].PID != os.Getpid() {
			b.Fatalf("owners = %+v, want %+v owned by this process", owners, socket)
		}
	}
}

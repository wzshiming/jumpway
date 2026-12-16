package testutil

import (
	"io"
	"net"
	"net/netip"
	"testing"
)

// UDPEcho serves a UDP echo on IPv4 loopback until the test ends and returns its address.
func UDPEcho(t testing.TB) *net.UDPAddr {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, source, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			conn.WriteTo(buf[:n], source)
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr)
}

// TCPEcho serves a TCP echo on IPv4 loopback, to any number of connections, until the test ends and returns its address.
func TCPEcho(t testing.TB) netip.AddrPort {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				io.Copy(conn, conn)
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).AddrPort()
}

// ListenUDPAndTCP binds UDP and TCP to the same loopback port and keeps both open, so no other
// process can take the port between the two binds. A free UDP port can be taken over TCP, so it
// tries fresh ports until both binds succeed. Both close when t ends.
func ListenUDPAndTCP(t testing.TB) (net.PacketConn, net.Listener) {
	t.Helper()
	var last error
	for range 20 {
		packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		stream, err := net.Listen("tcp4", packet.LocalAddr().String())
		if err != nil {
			packet.Close()
			last = err
			continue
		}
		t.Cleanup(func() {
			stream.Close()
			packet.Close()
		})
		return packet, stream
	}
	t.Fatalf("no loopback port free over both UDP and TCP: %v", last)
	return nil, nil
}

// ReservePort returns a loopback address whose port was free over TCP and UDP a moment ago.
func ReservePort(t testing.TB) string {
	t.Helper()
	for range 10 {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := listener.Addr().String()
		packet, err := net.ListenPacket("udp", address)
		listener.Close()
		if err == nil {
			packet.Close()
			return address
		}
	}
	t.Fatal("no port free over both TCP and UDP")
	return ""
}

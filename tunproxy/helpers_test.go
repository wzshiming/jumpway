package tunproxy

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"net"
	"net/netip"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/capture"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tun"
	"golang.org/x/net/dns/dnsmessage"
	wgtun "golang.zx2c4.com/wireguard/tun"
)

// ttWait bounds every wait for something that must happen.
const ttWait = 5 * time.Second

// ttConfig is the device config every Serve test opens.
var ttConfig = tun.Config{Name: "tt", Addresses: []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30")}, MTU: 1500}

// ttClientAddr is the client of the flows and sessions the tests make.
var ttClientAddr = netip.MustParseAddrPort("198.18.0.2:50000")

// ttWithin receives from ch, failing the test when nothing comes within ttWait.
func ttWithin[T any](test *testing.T, ch <-chan T, what string) T {
	test.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(ttWait):
		test.Fatalf("%s did not come within %v", what, ttWait)
		var zero T
		return zero
	}
}

// ttServeFlow serves flow with handler until cancel or the end of the test; done is closed once ServeFlow returns.
func ttServeFlow(test *testing.T, handler netflow.Handler, flow *ttFlow) (cancel context.CancelFunc, done <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan struct{})
	go func() {
		defer close(served)
		handler.ServeFlow(ctx, flow.typed())
	}()
	test.Cleanup(func() {
		cancel()
		select {
		case <-served:
		case <-time.After(ttWait):
			test.Errorf("the flow of %v still served %v after its ctx ended", flow.client, ttWait)
		}
	})
	return cancel, served
}

// ttAsk sends query in a DNS flow over network from client through handler, and returns the reply.
func ttAsk(test *testing.T, handler netflow.Handler, network string, client netip.AddrPort, query []byte) []byte {
	test.Helper()
	flow := ttNewFlow(network, "192.0.2.1:53")
	flow.client = client
	if network == "udp" {
		flow.query, flow.replies = query, make(chan []byte, 1)
		ttServeFlow(test, handler, flow)
		return ttWithin(test, flow.replies, "the DNS reply")
	}
	far, conn := net.Pipe()
	flow.conn = conn
	ttServeFlow(test, handler, flow)
	test.Cleanup(func() { far.Close() })
	far.SetDeadline(time.Now().Add(ttWait))
	if _, err := far.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(query))), query...)); err != nil {
		test.Fatal(err)
	}
	var size [2]byte
	if _, err := io.ReadFull(far, size[:]); err != nil {
		test.Fatalf("no reply over TCP: %v", err)
	}
	reply := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(far, reply); err != nil {
		test.Fatal(err)
	}
	return reply
}

// ttUDPPacket is an IPv4 UDP datagram from source to target, without a UDP checksum.
func ttUDPPacket(source, target netip.AddrPort, payload []byte) []byte {
	packet := make([]byte, 28+len(payload))
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:], uint16(len(packet)))
	packet[8] = 64
	packet[9] = 17
	from, to := source.Addr().As4(), target.Addr().As4()
	copy(packet[12:16], from[:])
	copy(packet[16:20], to[:])
	var sum uint32
	for index := 0; index < 20; index += 2 {
		sum += uint32(binary.BigEndian.Uint16(packet[index:]))
	}
	for sum>>16 != 0 {
		sum = sum&0xffff + sum>>16
	}
	binary.BigEndian.PutUint16(packet[10:], ^uint16(sum))
	binary.BigEndian.PutUint16(packet[20:], source.Port())
	binary.BigEndian.PutUint16(packet[22:], target.Port())
	binary.BigEndian.PutUint16(packet[24:], uint16(8+len(payload)))
	copy(packet[28:], payload)
	return packet
}

// ttDNSMessages are a query for example.com of qtype under id, and the reply answering it with one record of TTL 300.
func ttDNSMessages(id uint16, qtype dnsmessage.Type) (query, reply []byte) {
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("example.com."), Type: qtype, Class: dnsmessage.ClassINET}
	answer := dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: question.Name, Type: qtype, Class: dnsmessage.ClassINET, TTL: 300}}
	if qtype == dnsmessage.TypeAAAA {
		answer.Body = &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2001:db8::80").As16()}
	} else {
		answer.Body = &dnsmessage.AResource{A: [4]byte{192, 0, 2, 80}}
	}
	query, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: id, RecursionDesired: true}, Questions: []dnsmessage.Question{question}}).Pack()
	if err != nil {
		panic(err)
	}
	reply, err = (&dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id, Response: true, RecursionDesired: true, RecursionAvailable: true},
		Questions: []dnsmessage.Question{question},
		Answers:   []dnsmessage.Resource{answer},
	}).Pack()
	if err != nil {
		panic(err)
	}
	return query, reply
}

// ttDNSQuery is a well-formed DNS query for example.com A, which the DNS handler asks upstream; one that does not parse
// it answers itself.
func ttDNSQuery() []byte {
	query, _ := ttDNSMessages(0x4242, dnsmessage.TypeA)
	return query
}

// ttTimeless renders message, a DNS message, with the TTLs of its answers zeroed, or the error it fails to unpack with.
func ttTimeless(message []byte) string {
	var parsed dnsmessage.Message
	if err := parsed.Unpack(message); err != nil {
		return err.Error()
	}
	for index := range parsed.Answers {
		parsed.Answers[index].Header.TTL = 0
	}
	return parsed.GoString()
}

// ttDevice is a TUN that reads the packets sent on inbound, or fails with readErr, and drops every packet written.
type ttDevice struct {
	inbound  chan []byte
	readErr  error
	events   chan wgtun.Event
	read     chan struct{}
	readOnce sync.Once
	done     chan struct{}
	once     sync.Once
}

func ttNewDevice() *ttDevice {
	return &ttDevice{inbound: make(chan []byte), events: make(chan wgtun.Event), read: make(chan struct{}), done: make(chan struct{})}
}

func (device *ttDevice) File() *os.File                               { return nil }
func (device *ttDevice) Write(bufs [][]byte, offset int) (int, error) { return len(bufs), nil }
func (device *ttDevice) MTU() (int, error)                            { return 1500, nil }
func (device *ttDevice) Name() (string, error)                        { return "tt9", nil }
func (device *ttDevice) Events() <-chan wgtun.Event                   { return device.events }
func (device *ttDevice) BatchSize() int                               { return 1 }

func (device *ttDevice) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	device.readOnce.Do(func() { close(device.read) })
	if device.readErr != nil {
		return 0, device.readErr
	}
	select {
	case packet := <-device.inbound:
		sizes[0] = copy(bufs[0][offset:], packet)
		return 1, nil
	case <-device.done:
		return 0, os.ErrClosed
	}
}

func (device *ttDevice) Close() error {
	device.once.Do(func() {
		close(device.done)
		close(device.events)
	})
	return nil
}

func (device *ttDevice) isClosed() bool {
	select {
	case <-device.done:
		return true
	default:
		return false
	}
}

type ttDial struct{ network, address, client string }

// ttRecordingDialer sends each dial, with the captured flow's client, to its channel unless full, and fails it.
type ttRecordingDialer chan ttDial

func (dials ttRecordingDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	select {
	case dials <- ttDial{network: network, address: address, client: ttClient(ctx)}:
	default:
	}
	return nil, errors.New("refused")
}

// ttRecordingListenConfig sends each packet listen, with the captured session's client, to its channel and fails it.
type ttRecordingListenConfig chan ttDial

func (listens ttRecordingListenConfig) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	return nil, errors.ErrUnsupported
}

func (listens ttRecordingListenConfig) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	_, err := ttRecordingDialer(listens).DialContext(ctx, network, address)
	return nil, err
}

// ttClient is the captured flow's client in ctx, or empty.
func ttClient(ctx context.Context) string {
	if client := netflow.ClientAddr(ctx); client != nil {
		return client.String()
	}
	return ""
}

// ttFlow is a captured flow recording its answer. Accept fails when refuse; else it sends to accepted, if any, and
// returns conn, or without conn a pipe for tcp, and for udp a session sending query to the target once and handing each
// datagram sent back to replies.
type ttFlow struct {
	network        string
	target, client netip.AddrPort
	refuse         bool
	conn           net.Conn
	query          []byte
	replies        chan []byte
	accepted       chan net.Conn
	rejected       atomic.Bool
}

func ttNewFlow(network, target string) *ttFlow {
	return &ttFlow{network: network, target: netip.MustParseAddrPort(target), client: ttClientAddr, query: ttDNSQuery()}
}

func (flow *ttFlow) accept() (net.Conn, error) {
	if flow.refuse {
		return nil, errors.ErrUnsupported
	}
	conn := flow.conn
	switch {
	case conn != nil:
	case flow.network == "tcp":
		conn, _ = net.Pipe()
	default:
		conn = &ttSessionConn{flow: flow, closed: make(chan struct{})}
	}
	select {
	case flow.accepted <- conn:
	default:
	}
	return conn, nil
}

// typed is the flow as the TCPFlow or UDPFlow of its network, which the handlers take a flow as.
func (flow *ttFlow) typed() netflow.Flow {
	return capture.NewFlow(flow.network, flow.target, flow.client, flow.accept, capture.Refuse{Reject: func() { flow.rejected.Store(true) }}).Served()
}

// ttSessionConn is the UDP session of a ttFlow: it reads the flow's query once, then blocks until closed.
type ttSessionConn struct {
	net.Conn
	flow      *ttFlow
	sent      atomic.Bool
	closed    chan struct{}
	closeOnce sync.Once
}

func (conn *ttSessionConn) ReadFrom(b []byte) (int, net.Addr, error) {
	if !conn.sent.Swap(true) {
		return copy(b, conn.flow.query), net.UDPAddrFromAddrPort(conn.flow.target), nil
	}
	<-conn.closed
	return 0, nil, net.ErrClosed
}

func (conn *ttSessionConn) WriteTo(b []byte, _ net.Addr) (int, error) {
	if conn.flow.replies == nil {
		return len(b), nil
	}
	select {
	case conn.flow.replies <- bytes.Clone(b):
		return len(b), nil
	case <-conn.closed:
		return 0, net.ErrClosed
	}
}

func (conn *ttSessionConn) Close() error {
	conn.closeOnce.Do(func() { close(conn.closed) })
	return nil
}

// ttPipeDialer connects every dial to a pipe whose far end reads and drops what is sent, answering nothing.
type ttPipeDialer struct{}

func (ttPipeDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	conn, far := net.Pipe()
	go func() {
		defer far.Close()
		io.Copy(io.Discard, far)
	}()
	return conn, nil
}

// ttDNSServer connects every dial to a pipe whose far end answers each length-framed message with reply under the
// message's ID, counting dials and frames.
type ttDNSServer struct {
	reply         []byte
	dials, frames atomic.Int32
}

func (server *ttDNSServer) DialContext(context.Context, string, string) (net.Conn, error) {
	server.dials.Add(1)
	conn, far := net.Pipe()
	go server.serve(far)
	return conn, nil
}

// serve answers each frame read from conn until conn fails.
func (server *ttDNSServer) serve(conn net.Conn) {
	defer conn.Close()
	var size [2]byte
	for {
		if _, err := io.ReadFull(conn, size[:]); err != nil {
			return
		}
		message := make([]byte, binary.BigEndian.Uint16(size[:]))
		if _, err := io.ReadFull(conn, message); err != nil || len(message) < 2 {
			return
		}
		server.frames.Add(1)
		answer := append(binary.BigEndian.AppendUint16(nil, uint16(len(server.reply))), server.reply...)
		copy(answer[2:4], message[:2])
		if _, err := conn.Write(answer); err != nil {
			return
		}
	}
}

// ttWraps is a WrapConn recording each conn it wraps.
type ttWraps struct {
	mu      sync.Mutex
	wrapped []*ttWrappedConn
}

func (wraps *ttWraps) wrap(inner net.Conn) net.Conn {
	wraps.mu.Lock()
	defer wraps.mu.Unlock()
	wrapped := &ttWrappedConn{Conn: inner}
	wraps.wrapped = append(wraps.wrapped, wrapped)
	return wrapped
}

func (wraps *ttWraps) all() []*ttWrappedConn {
	wraps.mu.Lock()
	defer wraps.mu.Unlock()
	return slices.Clone(wraps.wrapped)
}

// ttWrappedConn is the conn ttWraps returns: the accepted conn with its datagram methods, recording Close.
type ttWrappedConn struct {
	net.Conn
	closed atomic.Bool
}

func (conn *ttWrappedConn) ReadFrom(b []byte) (int, net.Addr, error) {
	return conn.Conn.(net.PacketConn).ReadFrom(b)
}

func (conn *ttWrappedConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	return conn.Conn.(net.PacketConn).WriteTo(b, addr)
}

func (conn *ttWrappedConn) Close() error {
	conn.closed.Store(true)
	return conn.Conn.Close()
}

// ttCertificate is a self-signed certificate for name and the pool that trusts it.
func ttCertificate(test *testing.T, name string) (tls.Certificate, *x509.CertPool) {
	test.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		test.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: name},
		DNSNames:              []string{name},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		test.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		test.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: parsed}, roots
}

// ttTCPEcho is a loopback TCP echo server.
func ttTCPEcho(test *testing.T) netip.AddrPort {
	test.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { ln.Close() })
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

// ttRules parses each of texts as a rule.
func ttRules(test *testing.T, texts ...string) []rule.Rule {
	test.Helper()
	rules := make([]rule.Rule, len(texts))
	for i, text := range texts {
		r, err := rule.Parse(text)
		if err != nil {
			test.Fatal(err)
		}
		rules[i] = r
	}
	return rules
}

// ttUDPEcho serves a UDP echo on IPv4 loopback until the test ends and returns its address.
func ttUDPEcho(test *testing.T) *net.UDPAddr {
	test.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { conn.Close() })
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

package tunproxy

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"io"
	"math/big"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/netflow"
	"golang.org/x/net/dns/dnsmessage"
)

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

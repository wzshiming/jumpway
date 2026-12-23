package probe

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
)

// What SOCKS5 calls these, see RFC 1928 and RFC 1929.
const (
	socksVersion   = 5
	socksPassword  = 2
	socksAssociate = 3
	socksIPv4      = 1
	socksName      = 3
	socksIPv6      = 4
	// socksHeader is the longest header of a datagram without a name.
	socksHeader = 3 + 1 + 16 + 2
)

// ListenPacket returns a packet connection through p, by the UDP ASSOCIATE of SOCKS5. It sends to IP addresses alone.
func (p Proxy) ListenPacket(ctx context.Context) (net.PacketConn, error) {
	control, err := p.dial(ctx)
	if err != nil {
		return nil, err
	}
	var relay netip.AddrPort
	if err := during(ctx, control, func() (err error) {
		relay, err = p.associate(control)
		return err
	}); err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, net.UDPAddrFromAddrPort(relay))
	if err != nil {
		control.Close()
		return nil, err
	}
	c := &packetConn{UDPConn: conn, control: control}
	// The association ends with the connection that asked for it.
	go func() {
		_, _ = io.Copy(io.Discard, control)
		c.Close()
	}()
	return c, nil
}

// associate asks for a relay over control, and returns its address.
func (p Proxy) associate(control io.ReadWriter) (netip.AddrPort, error) {
	if len(p.Username) > 255 || len(p.Password) > 255 {
		return netip.AddrPort{}, errors.New("the credentials are too long for SOCKS5")
	}
	method := byte(0)
	if p.Username != "" {
		method = socksPassword
	}
	var answer [3]byte
	if _, err := control.Write([]byte{socksVersion, 1, method}); err != nil {
		return netip.AddrPort{}, err
	}
	if _, err := io.ReadFull(control, answer[:2]); err != nil {
		return netip.AddrPort{}, err
	}
	if answer[0] != socksVersion || answer[1] != method {
		return netip.AddrPort{}, errors.New("the proxy does not take the credentials by SOCKS5")
	}
	if method == socksPassword {
		login := append([]byte{1, byte(len(p.Username))}, p.Username...)
		login = append(append(login, byte(len(p.Password))), p.Password...)
		if _, err := control.Write(login); err != nil {
			return netip.AddrPort{}, err
		}
		if _, err := io.ReadFull(control, answer[:2]); err != nil {
			return netip.AddrPort{}, err
		}
		if answer[1] != 0 {
			return netip.AddrPort{}, errors.New("the proxy refused the credentials")
		}
	}
	// The relay listens where it is asked to: on loopback, not on every address.
	request := appendAddress([]byte{socksVersion, socksAssociate, 0}, netip.MustParseAddrPort("127.0.0.1:0"))
	if _, err := control.Write(request); err != nil {
		return netip.AddrPort{}, err
	}
	if _, err := io.ReadFull(control, answer[:]); err != nil {
		return netip.AddrPort{}, err
	}
	if answer[1] != 0 {
		return netip.AddrPort{}, fmt.Errorf("the proxy refused to relay UDP, SOCKS5 reply %d", answer[1])
	}
	return readAddress(control)
}

// appendAddress appends address to b as SOCKS5 writes it.
func appendAddress(b []byte, address netip.AddrPort) []byte {
	kind, ip := byte(socksIPv4), address.Addr().Unmap()
	if ip.Is6() {
		kind = socksIPv6
	}
	b = append(append(b, kind), ip.AsSlice()...)
	return binary.BigEndian.AppendUint16(b, address.Port())
}

// readAddress reads what appendAddress wrote. The address of a name, which is read as well, is not valid.
func readAddress(r io.Reader) (netip.AddrPort, error) {
	var kind [1]byte
	if _, err := io.ReadFull(r, kind[:]); err != nil {
		return netip.AddrPort{}, err
	}
	var size int
	switch kind[0] {
	case socksIPv4:
		size = 4
	case socksIPv6:
		size = 16
	case socksName:
		if _, err := io.ReadFull(r, kind[:]); err != nil {
			return netip.AddrPort{}, err
		}
		if _, err := io.CopyN(io.Discard, r, int64(kind[0])+2); err != nil {
			return netip.AddrPort{}, err
		}
		return netip.AddrPort{}, nil
	default:
		return netip.AddrPort{}, fmt.Errorf("unknown SOCKS5 address type %d", kind[0])
	}
	var b [16 + 2]byte
	if _, err := io.ReadFull(r, b[:size+2]); err != nil {
		return netip.AddrPort{}, err
	}
	ip, _ := netip.AddrFromSlice(b[:size])
	return netip.AddrPortFrom(ip.Unmap(), binary.BigEndian.Uint16(b[size:])), nil
}

// packetConn sends and receives through a relay, which it is connected to, until it or control closes.
type packetConn struct {
	*net.UDPConn
	control net.Conn
}

func (c *packetConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	target, err := netip.ParseAddrPort(addr.String())
	if err != nil {
		return 0, err
	}
	datagram := append(appendAddress(make([]byte, 3, socksHeader+len(p)), target), p...)
	if _, err := c.UDPConn.Write(datagram); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *packetConn) ReadFrom(p []byte) (int, net.Addr, error) {
	b := make([]byte, socksHeader+len(p))
	for {
		n, err := c.UDPConn.Read(b)
		if err != nil {
			return 0, nil, err
		}
		if n < 3 {
			continue
		}
		datagram := bytes.NewReader(b[3:n])
		from, err := readAddress(datagram)
		if err != nil {
			continue
		}
		n, _ = datagram.Read(p)
		return n, net.UDPAddrFromAddrPort(from), nil
	}
}

func (c *packetConn) Close() error {
	c.control.Close()
	return c.UDPConn.Close()
}

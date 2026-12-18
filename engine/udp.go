package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/udp"
)

// newUDPListenConfig opens the sockets of rule's UDP sessions by policy's udp options: through dialer, its TCP
// dialer, for mode proxy; from policy's base for mode direct or without a way, accounted by account unless nil; or none.
// captured tells the sessions a TUN or TPROXY entry captures from those of the rule's SOCKS5 listener.
func newUDPListenConfig(rule config.Rule, policy rulePolicy, dialer bridge.Dialer, account func(context.Context, net.PacketConn) net.PacketConn, captured bool) netflow.PacketListener {
	options := policy.udp
	idle := time.Duration(options.Idle) * time.Second
	switch {
	case options.Mode == config.UDPModeBlock:
		return udpBlocked(rule.Name)
	case options.Mode == config.UDPModeDirect || rule.Forward.Target() == "" && len(rule.Forward.Way) == 0 && len(rule.Forward.Routes) == 0:
		if options.NAT == config.NATSymmetric {
			return udpListenConfig{PacketListener: udp.Proxied(policy.base, udp.ProxiedOptions{Symmetric: true, IdleTimeout: idle}), account: account}
		}
		return udpListenConfig{PacketListener: policy.directUDP(), account: account}
	case rule.Forward.Target() != "":
		return udpUnsupported(rule.Name)
	}
	// buildDialer shunts these rules per destination, so by default their UDP stays symmetric to follow it. Any
	// no_proxy entry can match the destination of a SOCKS5 association, a domain as an IP; a captured flow's is an IP.
	shunted := len(policy.noProxy) != 0
	if captured {
		shunted = noProxyMatchesCaptured(policy.noProxy)
	}
	// The routes of the rule decide each destination, whatever udp.nat: one socket through one way could not follow them.
	if len(rule.Forward.Routes) != 0 {
		return udpListenConfig{PacketListener: udp.Proxied(dialer, udp.ProxiedOptions{Symmetric: true, IdleTimeout: idle})}
	}
	symmetric := options.NAT == config.NATSymmetric ||
		options.NAT == "" && (chain.OnlyProxy != nil || chain.NoProxy != nil || shunted)
	return udpListenConfig{PacketListener: udp.Proxied(dialer, udp.ProxiedOptions{Symmetric: symmetric, IdleTimeout: idle})}
}

// accountPackets accounts the UDP sockets of a rule in rs; nil, for a rule that is not running, accounts none.
func accountPackets(rs *metrics.Rule) func(context.Context, net.PacketConn) net.PacketConn {
	if rs == nil {
		return nil
	}
	return rs.WrapPacketConn
}

// noProxyMatchesCaptured reports whether a "*" or IP:port no_proxy entry can match a captured address.
func noProxyMatchesCaptured(list []string) bool {
	return slices.ContainsFunc(list, func(entry string) bool {
		entry = strings.TrimSpace(entry)
		if entry == "*" {
			return true
		}
		if strings.Contains(entry, "/") {
			return false
		}
		host, _, err := net.SplitHostPort(entry)
		if err != nil {
			return false
		}
		_, err = netip.ParseAddr(host)
		return err == nil
	})
}

// udpListenConfig gives each UDP session of a rule one socket from PacketListener, accounted by account unless nil.
type udpListenConfig struct {
	netflow.PacketListener
	account func(context.Context, net.PacketConn) net.PacketConn
}

// ListenPacket opens the socket of a session with PacketListener, its ctx carrying the client of the session, as
// netflow.ClientAddr reads it, for metrics to attribute it to its process, and accounts it.
func (l udpListenConfig) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	conn, err := l.PacketListener.ListenPacket(ctx, network, address)
	if err != nil || l.account == nil {
		return conn, err
	}
	return l.account(ctx, conn), nil
}

// udpUnsupported refuses the UDP sessions of the named rule, whose way cannot carry them.
type udpUnsupported string

func (name udpUnsupported) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return nil, fmt.Errorf("rule %q cannot carry UDP sessions: %w", string(name), errors.ErrUnsupported)
}

// udpBlocked refuses the UDP sessions of the named rule, whose udp.mode is block, opening nothing.
type udpBlocked string

func (name udpBlocked) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return nil, fmt.Errorf("rule %q blocks UDP", string(name))
}

package tunproxy

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tproxy/bypass"
	"github.com/wzshiming/tproxy/elevated"
)

// TProxyOptions configure ServeTProxy.
type TProxyOptions struct {
	// Config is the capture to open.
	Config tproxy.Config
	// Run runs the capture side, RunTProxy with the arguments it is given; nil means elevated.Run, which prompts for administrator privileges and runs it in a child with them unless JumpWay has them.
	Run func(ctx context.Context, args []string, out io.Writer, run elevated.RunFunc) error
	// Escape, unless nil, opens JumpWay's own sockets through the capture side while it is up.
	Escape *Escape
	// Up, unless nil, is called once with the backend of the capture once it is open.
	Up func(backend string)
	// Log, unless nil, is called with each line the capture side logs.
	Log func(line string)
	// Flows handle the captured flows as for a TUN; their Config, Open and Up are unused.
	Flows Options
}

// The lines the capture side says to ServeTProxy among those it logs.
const (
	// helloLine, the address of its socket service and its secret in hex, comes first.
	helloLine = "jumpway-tproxy-relay"
	// upLine, the backend of the capture, comes once the capture is open.
	upLine = "jumpway-tproxy-up"
)

// ServeTProxy runs the packet filter capture with Run and serves its flows with Handler(opts.Flows) until ctx ends or the capture stops.
// The capture side relays each flow to JumpWay over loopback, so the flows are served here whether the capture runs in a child with administrator privileges or in this process.
// It returns ctx.Err() once ctx ends, and otherwise why the capture stopped, elevated.ErrDenied when the prompt for the privileges was refused.
func ServeTProxy(ctx context.Context, opts TProxyOptions) error {
	run := opts.Run
	if run == nil {
		run = elevated.Run
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("tunproxy: listen for the TPROXY flows: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	server := &flowServer{ln: ln, handler: Handler(opts.Flows), ready: make(chan struct{})}
	var served sync.WaitGroup
	served.Go(func() { server.serve(ctx) })
	defer func() {
		cancel()
		ln.Close()
		served.Wait()
	}()

	var gen uint64
	escape := opts.Escape
	if escape == nil {
		escape = &Escape{}
	}
	var last string
	// line runs under out's lock, which guards gen and last.
	out := &lineWriter{}
	defer func() {
		out.mu.Lock()
		defer out.mu.Unlock()
		escape.clear(gen)
	}()
	out.line = func(line string) {
		fields := strings.Fields(line)
		switch {
		case len(fields) == 3 && fields[0] == helloLine:
			secret, err := parseSecret(fields[2])
			if err != nil {
				last = err.Error()
				return
			}
			server.setSecret(secret)
			gen = escape.set(fields[1], secret)
		case len(fields) == 2 && fields[0] == upLine:
			if opts.Up != nil {
				opts.Up(fields[1])
			}
		default:
			last = line
			if opts.Log != nil {
				opts.Log(line)
			}
		}
	}
	err = run(ctx, tproxyArgs(ln.Addr().String(), opts.Config), out, RunTProxy)
	out.Flush()
	out.mu.Lock()
	said := last
	out.mu.Unlock()
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err == nil:
		return errors.New("tunproxy: the TPROXY capture stopped")
	}
	if _, ok := errors.AsType[*elevated.ExitError](err); ok && said != "" {
		// The child said why already.
		return fmt.Errorf("%s (%w)", said, err)
	}
	return err
}

// lineWriter calls line with each line written to it.
type lineWriter struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	line func(string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for {
		i := bytes.IndexByte(w.buf.Bytes(), '\n')
		if i < 0 {
			return len(p), nil
		}
		line := strings.TrimRight(string(w.buf.Next(i+1)), "\r\n")
		if line != "" {
			w.line(line)
		}
	}
}

// Flush calls line with what is left without a newline.
func (w *lineWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if line := strings.TrimSpace(w.buf.String()); line != "" {
		w.line(line)
	}
	w.buf.Reset()
}

// flowServer serves the flows the capture side relays.
type flowServer struct {
	ln      net.Listener
	handler netflow.Handler

	once   sync.Once
	ready  chan struct{}
	secret []byte
}

func (s *flowServer) setSecret(secret []byte) {
	s.once.Do(func() {
		s.secret = secret
		close(s.ready)
	})
}

func (s *flowServer) serve(ctx context.Context) {
	var flows sync.WaitGroup
	defer flows.Wait()
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		flows.Go(func() { s.serveConn(ctx, conn) })
	}
}

func (s *flowServer) serveConn(ctx context.Context, conn net.Conn) {
	// The capture side relays flows only once it said hello, which may reach here after its first flow.
	select {
	case <-s.ready:
	case <-ctx.Done():
		conn.Close()
		return
	case <-time.After(headerTimeout):
		conn.Close()
		return
	}
	conn.SetDeadline(time.Now().Add(headerTimeout))
	op, fields, err := readHeader(conn, s.secret, 3)
	if err != nil || op != opFlow {
		conn.Close()
		return
	}
	conn.SetDeadline(time.Time{})
	target, err1 := netip.ParseAddrPort(fields[1])
	client, err2 := netip.ParseAddrPort(fields[2])
	if err1 != nil || err2 != nil {
		conn.Close()
		return
	}
	f := &relayedFlow{conn: conn, network: fields[0], target: target, client: client}
	switch f.network {
	case "tcp":
		s.handler.ServeFlow(ctx, relayedTCPFlow{f})
	case "udp":
		s.handler.ServeFlow(ctx, relayedUDPFlow{f})
	}
	f.Reject()
}

// relayedFlow is a flow the capture side relayed; its answer goes back to it.
type relayedFlow struct {
	conn    net.Conn
	network string
	target  netip.AddrPort
	client  netip.AddrPort

	mu       sync.Mutex
	answered bool
}

func (f *relayedFlow) Network() string        { return f.network }
func (f *relayedFlow) Target() netip.AddrPort { return f.target }
func (f *relayedFlow) Client() netip.AddrPort { return f.client }

func (f *relayedFlow) answer() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.answered {
		return false
	}
	f.answered = true
	return true
}

// accept tells the capture side the flow is taken.
func (f *relayedFlow) accept() error {
	if !f.answer() {
		return errors.New("tunproxy: flow answered already")
	}
	if _, err := f.conn.Write([]byte{statusOK}); err != nil {
		f.conn.Close()
		return err
	}
	return nil
}

// relayedTCPFlow is a relayed flow of TCP; the capture side answers its client as the conn does.
type relayedTCPFlow struct{ *relayedFlow }

func (f relayedTCPFlow) AcceptTCP() (netflow.TCPConn, error) {
	if err := f.accept(); err != nil {
		return nil, err
	}
	return relayedTCPConn{f.conn}, nil
}

// Drop and RejectICMP reject the flow: the capture side resets the client of a flow it was refused.
func (f relayedTCPFlow) Drop()                        { f.Reject() }
func (f relayedTCPFlow) RejectICMP(netflow.ICMPError) { f.Reject() }

// relayedTCPConn is the stream of a relayed TCP flow, whose half-close the capture side passes on to the client.
type relayedTCPConn struct{ net.Conn }

func (c relayedTCPConn) CloseWrite() error {
	if closer, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return errors.ErrUnsupported
}

// Reset closes the conn: the relay has no reset to pass on.
func (c relayedTCPConn) Reset() error { return c.Close() }

// relayedUDPFlow is a relayed flow of UDP, whose datagrams go in frames over the stream.
type relayedUDPFlow struct{ *relayedFlow }

func (f relayedUDPFlow) AcceptUDP() (netflow.UDPConn, error) {
	if err := f.accept(); err != nil {
		return nil, err
	}
	return relayedUDPConn{newFrameConn(f.conn, net.UDPAddrFromAddrPort(f.target), net.UDPAddrFromAddrPort(f.client))}, nil
}

func (f relayedUDPFlow) RejectICMP(netflow.ICMPError) { f.Reject() }

// relayedUDPConn is the session of a relayed UDP flow, which carries no ICMP errors back.
type relayedUDPConn struct{ *frameConn }

func (relayedUDPConn) WriteICMPTo(netflow.ICMPError, netip.AddrPort) error {
	return errors.ErrUnsupported
}

func (f *relayedFlow) Reject() {
	if !f.answer() {
		return
	}
	f.conn.Write([]byte{statusFailed})
	f.conn.Close()
}

// tproxyArgs are the arguments of RunTProxy: where to relay the flows, and cfg, its rules in their text and each set as name=networks.
func tproxyArgs(flows string, cfg tproxy.Config) []string {
	args := []string{"-flows=" + flows}
	if cfg.Backend != "" {
		args = append(args, "-backend="+cfg.Backend)
	}
	if cfg.Listen != "" {
		args = append(args, "-listen="+cfg.Listen)
	}
	for _, rule := range cfg.Rules {
		args = append(args, "-rule="+rule.String())
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.Sets)) {
		args = append(args, "-set="+name+"="+joinPrefixes(cfg.Sets[name]))
	}
	return args
}

func joinPrefixes(prefixes []netip.Prefix) string {
	s := make([]string, len(prefixes))
	for i, prefix := range prefixes {
		s[i] = prefix.String()
	}
	return strings.Join(s, ",")
}

// parseTProxyArgs reads what tproxyArgs wrote.
func parseTProxyArgs(args []string) (flows string, cfg tproxy.Config, err error) {
	fs := flag.NewFlagSet(elevated.Command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&flows, "flows", "", "")
	fs.StringVar(&cfg.Backend, "backend", "", "")
	fs.StringVar(&cfg.Listen, "listen", "", "")
	fs.Func("rule", "", func(text string) error {
		rule, err := tproxy.ParseRule(text)
		if err != nil {
			return err
		}
		cfg.Rules = append(cfg.Rules, rule)
		return nil
	})
	fs.Func("set", "", func(text string) error {
		name, list, ok := strings.Cut(text, "=")
		if !ok {
			return fmt.Errorf("set %q has no =", text)
		}
		prefixes, err := splitPrefixes(list)
		if err != nil {
			return err
		}
		if cfg.Sets == nil {
			cfg.Sets = tproxy.Sets{}
		}
		cfg.Sets[name] = prefixes
		return nil
	})
	if err := fs.Parse(args); err != nil {
		return "", cfg, fmt.Errorf("tunproxy: TPROXY arguments: %w", err)
	}
	if fs.NArg() != 0 || flows == "" {
		return "", cfg, fmt.Errorf("tunproxy: TPROXY arguments %q", args)
	}
	return flows, cfg, nil
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func splitPrefixes(s string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for _, field := range splitList(s) {
		prefix, err := netip.ParsePrefix(field)
		if err != nil {
			return nil, fmt.Errorf("tunproxy: TPROXY prefix %q: %w", field, err)
		}
		prefixes = append(prefixes, prefix)
	}
	return prefixes, nil
}

// withoutUDPRelay returns the rules less what needs the backend to tell where a datagram was sent: the capture of UDP to more than one port.
// A rule that captures both networks keeps TCP; a UDP rule of a single port, such as udp->53 of the DNS queries, stays.
// It reports whether it changed anything.
func withoutUDPRelay(rules []tproxy.Rule) ([]tproxy.Rule, bool) {
	kept := make([]tproxy.Rule, 0, len(rules))
	changed := false
	for _, rule := range rules {
		single := len(rule.Ports) == 1 && rule.Ports[0].First == rule.Ports[0].Last
		if rule.Action != tproxy.ActionCapture || rule.Network == tproxy.TCP || single {
			kept = append(kept, rule)
			continue
		}
		changed = true
		if rule.Network == tproxy.AnyNetwork {
			rule.Network = tproxy.TCP
			kept = append(kept, rule)
		}
	}
	return kept, changed
}

// RunTProxy is the capture side of ServeTProxy, which needs administrator privileges: a program dispatches elevated.Command to elevated.Helper with it.
func RunTProxy(ctx context.Context, args []string, out io.Writer) error {
	return TProxyCapturer{}.Run(ctx, args, out)
}

// TProxyCapturer is the capture side of ServeTProxy; its zero value is that of RunTProxy, and tests replace its parts.
type TProxyCapturer struct {
	// Open opens the capture; nil means tproxy.Open.
	Open func(context.Context, tproxy.Config) (*tproxy.Capture, error)
	// Serve serves the capture with the handler; nil means tproxy.Serve.
	Serve func(context.Context, *tproxy.Capture, netflow.Handler) error
	// Dialer and PacketListener open the sockets the capture leaves alone; nil means those of package bypass.
	Dialer         netflow.Dialer
	PacketListener netflow.PacketListener
}

// Run opens the capture args describe, relays its flows to where they say, and opens JumpWay's sockets out of the capture, until ctx ends.
// It says the address of its socket service and its secret, and then the backend of the capture once it is open, to out.
func (c TProxyCapturer) Run(ctx context.Context, args []string, out io.Writer) error {
	flows, cfg, err := parseTProxyArgs(args)
	if err != nil {
		return err
	}
	open, serve := c.Open, c.Serve
	if open == nil {
		open = tproxy.Open
	}
	if serve == nil {
		serve = func(ctx context.Context, capture *tproxy.Capture, handler netflow.Handler) error {
			return tproxy.Serve(ctx, capture, handler, tproxy.Options{})
		}
	}
	dialer, listen := c.Dialer, c.PacketListener
	if dialer == nil {
		dialer = bypass.NewDialer()
	}
	if listen == nil {
		listen = bypass.NewListenConfig()
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("tunproxy: listen for JumpWay's sockets: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	secret := newSecret()
	service := &socketService{secret: secret, dialer: dialer, listen: listen}
	var served sync.WaitGroup
	served.Go(func() { service.serve(ctx, ln) })
	defer func() {
		cancel()
		ln.Close()
		served.Wait()
	}()
	if _, err := fmt.Fprintf(out, "%s %s %s\n", helloLine, ln.Addr(), hex.EncodeToString(secret)); err != nil {
		return err
	}

	capture, err := open(ctx, cfg)
	if errors.Is(err, errors.ErrUnsupported) {
		// A machine that cannot tell where a datagram was sent, as a Linux kernel without nf_conntrack_netlink, still captures TCP and the UDP of single ports, DNS among them.
		if rules, changed := withoutUDPRelay(cfg.Rules); changed {
			fmt.Fprintf(out, "TPROXY captures TCP and the UDP of single ports only: %v\n", err)
			cfg.Rules = rules
			capture, err = open(ctx, cfg)
		}
	}
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "%s %s\n", upLine, capture.Backend); err != nil {
		capture.Close()
		return err
	}
	err = serve(ctx, capture, &flowRelay{addr: flows, secret: secret})
	if ctx.Err() != nil {
		return nil
	}
	return err
}

// flowRelay is the handler of the capture side: it relays each flow to JumpWay at addr.
type flowRelay struct {
	addr   string
	secret []byte
}

func (r *flowRelay) ServeFlow(ctx context.Context, f netflow.Flow) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", r.addr)
	if err != nil {
		f.Reject()
		return
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	var status [1]byte
	err = writeHeader(conn, r.secret, opFlow, f.Network(), f.Target().String(), f.Client().String())
	if err == nil {
		_, err = io.ReadFull(conn, status[:])
	}
	if err != nil || status[0] != statusOK {
		conn.Close()
		f.Reject()
		return
	}
	local, err := netflow.Accept(f)
	if err != nil {
		conn.Close()
		return
	}
	if f.Network() == "udp" {
		session, ok := local.(net.PacketConn)
		if !ok {
			local.Close()
			conn.Close()
			return
		}
		remote := newFrameConn(conn, nil, net.UDPAddrFromAddrPort(f.Target()))
		pumpPackets(session, remote, sameAddr, sameAddr)
		return
	}
	pipe(local, conn)
}

// socketService opens JumpWay's sockets out of the capture.
type socketService struct {
	secret []byte
	dialer netflow.Dialer
	listen netflow.PacketListener
}

func (s *socketService) serve(ctx context.Context, ln net.Listener) {
	var conns sync.WaitGroup
	defer conns.Wait()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		conns.Go(func() { s.serveConn(ctx, conn) })
	}
}

func (s *socketService) serveConn(ctx context.Context, conn net.Conn) {
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(headerTimeout))
	op, fields, err := readHeader(conn, s.secret, 2)
	if err != nil {
		conn.Close()
		return
	}
	conn.SetDeadline(time.Time{})
	network, address := fields[0], fields[1]
	switch op {
	case opDial:
		out, err := s.dialer.DialContext(ctx, network, address)
		if err != nil {
			writeAnswer(conn, nil, nil, err)
			conn.Close()
			return
		}
		if err := writeAnswer(conn, out.LocalAddr(), out.RemoteAddr(), nil); err != nil {
			out.Close()
			conn.Close()
			return
		}
		if isUDP(network) {
			connected, ok := out.(net.PacketConn)
			if !ok {
				out.Close()
				conn.Close()
				return
			}
			// A connected socket sends to its peer whatever the address.
			pumpPackets(newFrameConn(conn, nil, nil), connectedPacketConn{connected, out}, sameAddr, sameAddr)
			return
		}
		pipe(conn, out)
	case opListen:
		out, err := s.listen.ListenPacket(ctx, network, address)
		if err != nil {
			writeAnswer(conn, nil, nil, err)
			conn.Close()
			return
		}
		if err := writeAnswer(conn, out.LocalAddr(), nil, nil); err != nil {
			out.Close()
			conn.Close()
			return
		}
		pumpPackets(newFrameConn(conn, nil, nil), out, resolveUDP, sameAddr)
	default:
		conn.Close()
	}
}

// connectedPacketConn sends each datagram to the peer of a connected socket.
type connectedPacketConn struct {
	net.PacketConn
	conn net.Conn
}

func (c connectedPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) { return c.conn.Write(p) }

func (c connectedPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	n, err := c.conn.Read(p)
	return n, c.conn.RemoteAddr(), err
}

// resolveUDP returns addr as a *net.UDPAddr a socket can send to, resolving a name.
func resolveUDP(addr net.Addr) net.Addr {
	if _, ok := addr.(*net.UDPAddr); ok || addr == nil {
		return addr
	}
	resolved, err := net.ResolveUDPAddr("udp", addr.String())
	if err != nil {
		return addr
	}
	return resolved
}

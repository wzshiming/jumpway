package metrics

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// tcpPair is two TCP conns of one loopback connection: the dialed one and the accepted one.
func tcpPair(t *testing.T) (*net.TCPConn, *net.TCPConn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	dialed, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := listener.Accept()
	if err != nil {
		dialed.Close()
		t.Fatal(err)
	}
	closeOnCleanup(t, dialed)
	closeOnCleanup(t, accepted)
	setDeadlines(t, dialed, accepted)
	return dialed.(*net.TCPConn), accepted.(*net.TCPConn)
}

// relay is a relay as the forward makes one: client, which writes to and reads from the conn a listener of the rule
// accepts, and target, which reads from and writes to the conn the rule dials; front and back are those two conns, as
// the counters in, and in and out count them.
type relay struct {
	client, target *net.TCPConn
	front, back    *conn
	in, out        *counter
}

// newRelay is a relay over TCP, its front and back conns wrapped as the listener and the dialer of a rule wrap theirs.
func newRelay(t *testing.T) *relay {
	t.Helper()
	client, front := tcpPair(t)
	back, target := tcpPair(t)
	r := &relay{client: client, target: target, in: &counter{}, out: &counter{}}
	r.front = newConn(front, r.in, true)
	r.back = newConn(back, r.out, false)
	return r
}

// payload is size bytes that differ from one offset to the next.
func payload(size int) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i*7 + i/251)
	}
	return data
}

// sendAndClose writes data to conn, then half-closes it, reporting any error on done.
func sendAndClose(conn *net.TCPConn, data []byte, done chan<- error) {
	if _, err := conn.Write(data); err != nil {
		done <- err
		return
	}
	done <- conn.CloseWrite()
}

func TestConnCopyCounts(t *testing.T) {
	const size = 3<<20 + 123
	for _, test := range []struct {
		name string
		// copyUp copies the client's data from front to back, as the forward does, or another way.
		copyUp func(r *relay) (int64, error)
		// copyDown copies the target's data from back to front.
		copyDown func(r *relay) (int64, error)
	}{
		{
			name:     "io.Copy",
			copyUp:   func(r *relay) (int64, error) { return io.Copy(r.back, r.front) },
			copyDown: func(r *relay) (int64, error) { return io.Copy(r.front, r.back) },
		},
		{
			name:     "ReadFrom",
			copyUp:   func(r *relay) (int64, error) { return r.back.ReadFrom(r.front) },
			copyDown: func(r *relay) (int64, error) { return r.front.ReadFrom(r.back) },
		},
		{
			name:     "exposed",
			copyUp:   func(r *relay) (int64, error) { return io.Copy(r.back.exposed(), r.front.exposed()) },
			copyDown: func(r *relay) (int64, error) { return io.Copy(r.front.exposed(), r.back.exposed()) },
		},
		{
			// The conns of the other end count nothing: each side counts its own conn alone.
			name:     "plain other end",
			copyUp:   func(r *relay) (int64, error) { return io.Copy(r.back.Conn, r.front) },
			copyDown: func(r *relay) (int64, error) { return io.Copy(r.front, r.back.Conn) },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newRelay(t)
			up, down := payload(size), payload(size/3)
			plain := test.name == "plain other end"

			sent := make(chan error, 1)
			go sendAndClose(r.client, up, sent)
			received := make(chan []byte, 1)
			go func() {
				data, _ := io.ReadAll(r.target)
				received <- data
			}()
			if n, err := test.copyUp(r); err != nil || n != size {
				t.Fatalf("copy up = %d, %v, want %d", n, err, size)
			}
			if err := <-sent; err != nil {
				t.Fatal(err)
			}
			if err := r.back.CloseWrite(); err != nil {
				t.Fatalf("CloseWrite after the copy: %v", err)
			}
			if got := <-received; !bytes.Equal(got, up) {
				t.Fatalf("target received %d bytes, not what the client sent", len(got))
			}

			go sendAndClose(r.target, down, sent)
			go func() {
				data, _ := io.ReadAll(r.client)
				received <- data
			}()
			if n, err := test.copyDown(r); err != nil || n != int64(len(down)) {
				t.Fatalf("copy down = %d, %v, want %d", n, err, len(down))
			}
			if err := <-sent; err != nil {
				t.Fatal(err)
			}
			if err := r.front.CloseWrite(); err != nil {
				t.Fatalf("CloseWrite after the copy: %v", err)
			}
			if got := <-received; !bytes.Equal(got, down) {
				t.Fatalf("client received %d bytes, not what the target sent", len(got))
			}

			if got, want := r.in.up.Load(), int64(size); got != want {
				t.Errorf("accepted conn up = %d, want %d", got, want)
			}
			if got, want := r.in.down.Load(), int64(len(down)); got != want {
				t.Errorf("accepted conn down = %d, want %d", got, want)
			}
			wantUp, wantDown := int64(size), int64(len(down))
			if plain {
				// Here back is written and read past its wrapper in one direction each: io.Copy(back.Conn, front)
				// and io.Copy(front, back.Conn) leave out its counts.
				wantUp, wantDown = 0, 0
			}
			if got := r.out.up.Load(); got != wantUp {
				t.Errorf("dialed conn up = %d, want %d", got, wantUp)
			}
			if got := r.out.down.Load(); got != wantDown {
				t.Errorf("dialed conn down = %d, want %d", got, wantDown)
			}

			for _, c := range []*conn{r.front, r.back} {
				if err := c.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if r.in.active.Load() != 0 || r.out.active.Load() != 0 {
				t.Fatal("closed conns still active")
			}
		})
	}
}

// TestConnCopyCountsAsItGoes checks that a long copy counts what it moved while it is still going: the stats show the
// rates of a transfer as it goes, not at its end.
func TestConnCopyCountsAsItGoes(t *testing.T) {
	r := newRelay(t)
	copied := make(chan error, 1)
	go func() {
		_, err := io.Copy(r.back, r.front)
		copied <- err
	}()
	go io.Copy(io.Discard, r.target)

	total := int64(0)
	for _, size := range []int{4 << 20, 10, 1 << 20, 3} {
		if _, err := r.client.Write(payload(size)); err != nil {
			t.Fatal(err)
		}
		total += int64(size)
		deadline := time.Now().Add(5 * time.Second)
		for r.in.up.Load() != total || r.out.up.Load() != total {
			if time.Now().After(deadline) {
				t.Fatalf("after %d bytes sent, counted (%d, %d) while the copy goes on", total, r.in.up.Load(),
					r.out.up.Load())
			}
			time.Sleep(time.Millisecond)
		}
	}
	select {
	case err := <-copied:
		t.Fatalf("copy ended before the client did: %v", err)
	default:
	}
	if err := r.client.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if err := <-copied; err != nil {
		t.Fatal(err)
	}
	if r.in.up.Load() != total || r.out.up.Load() != total {
		t.Fatalf("counted (%d, %d), want %d", r.in.up.Load(), r.out.up.Load(), total)
	}
}

// TestConnCopyCloseStops checks that closing a conn ends a copy of it, and that what was copied before stays counted.
func TestConnCopyCloseStops(t *testing.T) {
	r := newRelay(t)
	copied := make(chan error, 1)
	go func() {
		_, err := io.Copy(r.back, r.front)
		copied <- err
	}()
	go io.Copy(io.Discard, r.target)
	if _, err := r.client.Write(payload(1 << 20)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for r.in.up.Load() != 1<<20 {
		if time.Now().After(deadline) {
			t.Fatalf("counted %d", r.in.up.Load())
		}
		time.Sleep(time.Millisecond)
	}
	if err := r.front.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-copied; !errors.Is(err, net.ErrClosed) {
		t.Fatalf("copy of a closed conn = %v, want net.ErrClosed", err)
	}
	if r.in.up.Load() != 1<<20 || r.out.up.Load() != 1<<20 || r.in.active.Load() != 0 {
		t.Fatalf("counts after close: up (%d, %d), active %d", r.in.up.Load(), r.out.up.Load(), r.in.active.Load())
	}
}

// onlyReader and onlyWriter hide every method but Read and Write.
type onlyReader struct{ io.Reader }
type onlyWriter struct{ io.Writer }

// TestConnCopyBuffered checks the copies of a conn whose own conn cannot splice, net.Pipe's: they copy through a
// buffer, counting as Read and Write do.
func TestConnCopyBuffered(t *testing.T) {
	for _, accepted := range []bool{true, false} {
		inner, peer := net.Pipe()
		closeOnCleanup(t, peer)
		count := &counter{}
		wrapped := newConn(inner, count, accepted)
		closeOnCleanup(t, wrapped)
		setDeadlines(t, inner, peer)

		data := strings.Repeat("jumpway ", 20000)
		received := make(chan string, 1)
		go func() {
			got, _ := io.ReadAll(peer)
			received <- string(got)
		}()
		// io.Copy hands the conn a reader without WriteTo, and ReadFrom must copy, not call io.Copy back.
		n, err := io.Copy(wrapped, onlyReader{strings.NewReader(data)})
		if err != nil || n != int64(len(data)) {
			t.Fatalf("ReadFrom = %d, %v, want %d", n, err, len(data))
		}
		if err := wrapped.CloseWrite(); !errors.Is(err, errors.ErrUnsupported) {
			t.Fatalf("CloseWrite of a pipe = %v, want errors.ErrUnsupported", err)
		}
		wrapped.Conn.Close()
		if got := <-received; got != data {
			t.Fatalf("peer received %d bytes, want %d", len(got), len(data))
		}

		inner, peer = net.Pipe()
		closeOnCleanup(t, peer)
		wrapped2 := newConn(inner, count, accepted)
		closeOnCleanup(t, wrapped2)
		go func() {
			peer.Write([]byte(data))
			peer.Close()
		}()
		var out bytes.Buffer
		n, err = io.Copy(onlyWriter{&out}, wrapped2)
		if err != nil || n != int64(len(data)) || out.String() != data {
			t.Fatalf("WriteTo = %d, %v, want %d", n, err, len(data))
		}

		up, down := count.up.Load(), count.down.Load()
		if !accepted {
			up, down = down, up
		}
		// What an accepted conn writes goes down, what it reads up; a dialed one the other way.
		if down != int64(len(data)) || up != int64(len(data)) {
			t.Fatalf("accepted %v: counted up %d, down %d, want %d each", accepted, up, down, len(data))
		}
	}
}

// readerFromFunc is an io.Writer whose ReadFrom calls readFrom.
type readerFromFunc func(io.Reader) (int64, error)

func (f readerFromFunc) Write(p []byte) (int, error)         { return len(p), nil }
func (f readerFromFunc) ReadFrom(r io.Reader) (int64, error) { return f(r) }

// TestSplices checks which readers countedCopy lets a *net.TCPConn splice from: those its ReadFrom splices from,
// which on Linux include the reader a *net.TCPConn hands to the ReadFrom of its WriteTo's writer.
func TestSplices(t *testing.T) {
	client, _ := tcpPair(t)
	if !splices(client) {
		t.Fatal("a *net.TCPConn does not splice")
	}
	var handed io.Reader
	client.SetReadDeadline(time.Now().Add(-time.Second))
	client.WriteTo(readerFromFunc(func(r io.Reader) (int64, error) {
		handed = r
		return 0, nil
	}))
	if handed == nil {
		t.Skip("WriteTo of a *net.TCPConn hands its writer no reader here")
	}
	if !splices(handed) {
		t.Fatalf("the %T a *net.TCPConn hands to ReadFrom does not splice", handed)
	}
	inner, peer := net.Pipe()
	defer inner.Close()
	defer peer.Close()
	for _, src := range []io.Reader{inner, strings.NewReader("x"), onlyReader{client}} {
		if splices(src) {
			t.Fatalf("%T splices", src)
		}
	}
}

// TestFullConeConnCopies checks that a conn that addresses datagrams keeps its net.PacketConn methods, which a
// ReadFrom and WriteTo of io.ReaderFrom and io.WriterTo would hide.
func TestFullConeConnCopies(t *testing.T) {
	inner, peer := net.Pipe()
	defer peer.Close()
	count := &counter{}
	exposed := newConn(&ttAddressedConn{Conn: inner, read: "abc"}, count, true).exposed()
	defer exposed.Close()
	packet, ok := exposed.(net.PacketConn)
	if !ok {
		t.Fatal("not a net.PacketConn")
	}
	if _, ok := exposed.(io.ReaderFrom); ok {
		t.Fatal("a net.PacketConn with io.ReaderFrom's ReadFrom")
	}
	if n, _, err := packet.ReadFrom(make([]byte, 8)); n != 3 || err != nil {
		t.Fatalf("ReadFrom = %d, %v", n, err)
	}
	if count.up.Load() != 3 {
		t.Fatalf("up = %d, want 3", count.up.Load())
	}
}

// relayConn passes everything on to its conn, as it tells, like the wrappers of netflow and the conns of the TUN.
type relayConn struct{ net.Conn }

func (c relayConn) RelayConn() net.Conn { return c.Conn }

// TestUnwrap checks that the copy finds the socket below the conns of a rule and of its hop and the wrappers between
// them, which it can then splice, and every conn to count on the way, but looks through no other wrapper.
func TestUnwrap(t *testing.T) {
	socket, _ := tcpPair(t)
	hop := newConn(relayConn{socket}, &counter{}, false)
	rule := newConn(hop, &counter{}, false)
	check := func(name string, got conns, below any, want conns, inner any) {
		t.Helper()
		if !slices.Equal(got, want) || below != inner {
			t.Errorf("%s: %d conns above %T, want %d above %T", name, len(got), below, len(want), inner)
		}
	}
	got, reader := unwrap(io.Reader(relayConn{rule}))
	check("reader", got, reader, conns{rule, hop}, socket)
	got, writer := unwrap(io.Writer(relayConn{rule}))
	check("writer", got, writer, conns{rule, hop}, socket)
	hidden := onlyReader{rule}
	got, reader = unwrap(io.Reader(hidden))
	check("hidden", got, reader, nil, hidden)
}

// TestConnCopyCountsEveryConn copies between conns wrapped more than once, in bulk and in small pieces, and checks that
// each counts all of it, and that a read deadline stops the copy with no byte lost, as the TCP handler of netflow does.
func TestConnCopyCountsEveryConn(t *testing.T) {
	r := newRelay(t)
	outer := &counter{}
	src, dst := relayConn{newConn(relayConn{r.front}, outer, true)}, relayConn{r.back}

	data := payload(5<<20 + 77)
	received := make(chan []byte, 1)
	go func() {
		got, _ := io.ReadAll(r.target)
		received <- got
	}()
	sent := make(chan error, 1)
	go sendAndClose(r.client, data, sent)

	total := int64(0)
	for {
		if err := src.SetReadDeadline(time.Now().Add(time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(dst, src.Conn)
		total += n
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatal(err)
		}
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	r.back.CloseWrite()
	if got := <-received; !bytes.Equal(got, data) {
		t.Fatalf("target received %d bytes, not the %d the client sent", len(got), len(data))
	}
	for name, count := range map[string]int64{"copied": total, "outer": outer.up.Load(), "accepted": r.in.up.Load(), "dialed": r.out.up.Load()} {
		if count != int64(len(data)) {
			t.Errorf("%s = %d, want %d", name, count, len(data))
		}
	}
}

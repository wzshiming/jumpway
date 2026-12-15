package watchdog

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func listenNotify(t *testing.T) (string, *net.UnixConn) {
	path := filepath.Join(t.TempDir(), "notify")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return path, conn
}

func received(conn *net.UnixConn) string {
	_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	if err != nil {
		return ""
	}
	return string(buf[:n])
}

func TestNotifyAlive(t *testing.T) {
	path, conn := listenNotify(t)
	t.Setenv("NOTIFY_SOCKET", path)

	t.Setenv("WATCHDOG_USEC", "")
	notifyAlive()
	if got := received(conn); got != "" {
		t.Fatalf("told %q without a systemd watchdog", got)
	}

	t.Setenv("WATCHDOG_USEC", "300000000")
	t.Setenv("WATCHDOG_PID", strconv.Itoa(os.Getpid()+1))
	notifyAlive()
	if got := received(conn); got != "" {
		t.Fatalf("told %q for a watchdog of another process", got)
	}

	t.Setenv("WATCHDOG_PID", strconv.Itoa(os.Getpid()))
	notifyAlive()
	if got := received(conn); got != "WATCHDOG=1" {
		t.Fatalf("told %q, want WATCHDOG=1", got)
	}
}

func TestSdNotifyAbstractSocket(t *testing.T) {
	name := "jumpway-test-" + strconv.Itoa(os.Getpid())
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: "\x00" + name, Net: "unixgram"})
	if err != nil {
		t.Skip("no abstract sockets:", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := sdNotify("@"+name, "WATCHDOG=1"); err != nil {
		t.Fatal(err)
	}
	if got := received(conn); got != "WATCHDOG=1" {
		t.Fatalf("told %q", got)
	}
}

package metrics

import (
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"testing"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/proxy"
)

// This benchmark uses only the exported API, so that CI runs it on the base of a pull request as well, to compare.

// benchBusyMachine starts processes holding sockets, as a desktop has, which every socket owner lookup that reads
// all the processes' descriptors goes through: 200 processes with 40 sockets each. Windows reads the owners from
// tables instead, and cannot hand a child descriptors, so there it starts none.
func benchBusyMachine(b *testing.B) {
	b.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	var files []*os.File
	for range 40 {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			b.Fatal(err)
		}
		file, err := listener.(*net.TCPListener).File()
		listener.Close()
		if err != nil {
			b.Fatal(err)
		}
		files = append(files, file)
	}
	defer func() {
		for _, file := range files {
			file.Close()
		}
	}()
	for range 200 {
		cmd := exec.Command("sleep", "3600")
		cmd.ExtraFiles = files
		if err := cmd.Start(); err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() {
			cmd.Process.Kill()
			cmd.Wait()
		})
	}
}

// BenchmarkSnapshotResolvesProcess is a stats request that finds the process of a new local connection.
func BenchmarkSnapshotResolvesProcess(b *testing.B) {
	benchBusyMachine(b)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			// Held until the client closes it, so that the client's socket stays established until then.
			go func() {
				io.Copy(io.Discard, conn)
				conn.Close()
			}()
		}
	}()
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	var resolved int
	for b.Loop() {
		b.StopTimer()
		client, err := net.Dial("tcp", listener.Addr().String())
		if err != nil {
			b.Fatal(err)
		}
		ctx := proxy.WithClientAddr(context.Background(), client.LocalAddr())
		conn, err := registry.Rule("rule").WrapDialer(bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
			return client, nil
		})).DialContext(ctx, "tcp", "example.com:443")
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		for _, connection := range registry.Snapshot().Rules[0].Connections {
			if connection.Process != nil && connection.Process.PID == os.Getpid() {
				resolved++
			}
		}
		b.StopTimer()
		conn.Close()
		b.StartTimer()
	}
	if resolved == 0 {
		b.Fatal("no snapshot found this process as the owner of its connection")
	}
}

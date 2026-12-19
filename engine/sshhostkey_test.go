package engine

import (
	"bytes"
	"os"
	"testing"

	"github.com/wzshiming/jumpway/config"
)

// TestInitKeepsTheSSHHostKey checks that Init makes the host key of the SSH servers in the config directory, and
// that a later Init, as at the next start, keeps it.
func TestInitKeepsTheSSHHostKey(test *testing.T) {
	dir := test.TempDir()
	path := config.SSHHostKeyPath(dir)
	var keys [][]byte
	for range 2 {
		store := config.NewStore(dir)
		if err := store.Save(&config.Config{}); err != nil {
			test.Fatal(err)
		}
		e := New(store, Options{NoSystemProxy: true})
		if err := e.Init(); err != nil {
			test.Fatal(err)
		}
		e.Stop()
		e.Wait()
		key, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		keys = append(keys, key)
	}
	if !bytes.Equal(keys[0], keys[1]) {
		test.Fatal("the second start replaced the SSH host key")
	}
}

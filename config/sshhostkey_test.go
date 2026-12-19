package config

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/crypto/ssh"
)

// TestLoadSSHHostKeyPersists checks that the first load makes an ed25519 key and writes it, creating the directory,
// with mode 0600 where modes apply, and that the next load returns that key.
func TestLoadSSHHostKeyPersists(t *testing.T) {
	path := SSHHostKeyPath(filepath.Join(t.TempDir(), "config"))
	first, err := LoadSSHHostKey(path)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(first)
	if err != nil {
		t.Fatal(err)
	}
	if got := signer.PublicKey().Type(); got != ssh.KeyAlgoED25519 {
		t.Fatalf("key type = %q, want %q", got, ssh.KeyAlgoED25519)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", fi.Mode().Perm())
	}
	second, err := LoadSSHHostKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("the second load returned another key")
	}
	if matches, _ := filepath.Glob(path + ".*.tmp"); len(matches) != 0 {
		t.Fatalf("temporary files left: %v", matches)
	}
}

// TestLoadSSHHostKeyCorrupt checks that a file that is no key is reported and replaced by a new key, which the next
// load returns without error.
func TestLoadSSHHostKeyCorrupt(t *testing.T) {
	path := SSHHostKeyPath(t.TempDir())
	if err := os.WriteFile(path, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := LoadSSHHostKey(path)
	if err == nil {
		t.Fatal("LoadSSHHostKey() of a corrupt file returned no error")
	}
	if _, perr := ssh.ParsePrivateKey(key); perr != nil {
		t.Fatalf("returned key: %v", perr)
	}
	again, err := LoadSSHHostKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(key, again) {
		t.Fatal("the replaced key was not written")
	}
}

// TestLoadSSHHostKeyUnwritable checks that a key that cannot be written is still returned, with the error.
func TestLoadSSHHostKeyUnwritable(t *testing.T) {
	// A directory where the file should be: it can be neither read as a key nor replaced.
	path := SSHHostKeyPath(t.TempDir())
	if err := os.MkdirAll(filepath.Join(path, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	key, err := LoadSSHHostKey(path)
	if err == nil {
		t.Fatal("LoadSSHHostKey() returned no error")
	}
	if _, perr := ssh.ParsePrivateKey(key); perr != nil {
		t.Fatalf("returned key: %v", perr)
	}
}

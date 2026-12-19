package proxy

import (
	"bytes"
	"net"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/config"
	"golang.org/x/crypto/ssh"
)

// resetSSHHostKey makes the test start without a key set by SetSSHHostKey and puts back the one before it after.
func resetSSHHostKey(t *testing.T) {
	t.Helper()
	old := sshHostKeyQuery.Swap(nil)
	t.Cleanup(func() { sshHostKeyQuery.Store(old) })
}

// sshHostKeyOf connects an SSH client to address, offering only algorithms, all when empty, and returns the host
// key the server presented, nil when the handshake failed before.
func sshHostKeyOf(t *testing.T, address string, algorithms ...string) (ssh.PublicKey, error) {
	t.Helper()
	var got ssh.PublicKey
	client, err := ssh.Dial("tcp", address, &ssh.ClientConfig{
		User: "u",
		Auth: []ssh.AuthMethod{ssh.Password("p")},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			got = key
			return nil
		},
		HostKeyAlgorithms: algorithms,
		Timeout:           5 * time.Second,
	})
	if err == nil {
		client.Close()
	}
	return got, err
}

// TestSSHListenerUsesSetHostKey checks that the SSH server of a listener presents the key SetSSHHostKey set, as the
// engine sets the key of the config directory.
func TestSSHListenerUsesSetHostKey(t *testing.T) {
	resetSSHHostKey(t)
	key, err := config.LoadSSHHostKey(config.SSHHostKeyPath(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetSSHHostKey(key); err != nil {
		t.Fatal(err)
	}
	address, _ := startProxy(t, []Scheme{{Type: "socks5"}, {Type: "ssh"}})
	got, err := sshHostKeyOf(t, address)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Marshal(), signer.PublicKey().Marshal()) {
		t.Fatalf("host key = %s, want %s", ssh.FingerprintSHA256(got), ssh.FingerprintSHA256(signer.PublicKey()))
	}
}

// TestSSHListenerProcessHostKey checks that without SetSSHHostKey every SSH listener presents one ed25519 key, made
// once for the process, and no RSA key, which sshproxy would otherwise make for each.
func TestSSHListenerProcessHostKey(t *testing.T) {
	resetSSHHostKey(t)
	first, _ := startProxy(t, []Scheme{{Type: "ssh"}})
	second, _ := startProxy(t, []Scheme{{Type: "ssh"}})
	firstKey, err := sshHostKeyOf(t, first)
	if err != nil {
		t.Fatal(err)
	}
	secondKey, err := sshHostKeyOf(t, second)
	if err != nil {
		t.Fatal(err)
	}
	if firstKey.Type() != ssh.KeyAlgoED25519 {
		t.Fatalf("host key type = %q, want %q", firstKey.Type(), ssh.KeyAlgoED25519)
	}
	if !bytes.Equal(firstKey.Marshal(), secondKey.Marshal()) {
		t.Fatal("two listeners presented different host keys")
	}
	if _, err := sshHostKeyOf(t, first, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSA); err == nil {
		t.Fatal("the server has an RSA host key")
	}
}

// TestSetSSHHostKeyInvalid checks that SetSSHHostKey refuses what is not a private key and keeps the key before.
func TestSetSSHHostKeyInvalid(t *testing.T) {
	resetSSHHostKey(t)
	if err := SetSSHHostKey([]byte("not a key")); err == nil {
		t.Fatal("SetSSHHostKey() accepted an invalid key")
	}
	if sshHostKeyQuery.Load() != nil {
		t.Fatal("an invalid key was set")
	}
}

// TestHasHostKey checks which queries of a listener give the SSH server its own host keys.
func TestHasHostKey(t *testing.T) {
	for _, test := range []struct {
		queries []string
		want    bool
	}{
		{nil, false},
		{[]string{""}, false},
		{[]string{"authorized_file=keys"}, false},
		{[]string{"", "hostkey_file=%2Fetc%2Fssh%2Fkey"}, true},
		{[]string{"hostkey_data=abc&x=1"}, true},
		{[]string{"hostkey_other=1"}, false},
	} {
		if got := hasHostKey(test.queries); got != test.want {
			t.Errorf("hasHostKey(%q) = %v, want %v", test.queries, got, test.want)
		}
	}
}

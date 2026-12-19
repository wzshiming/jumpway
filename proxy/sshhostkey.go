package proxy

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/crypto/ssh"
)

// sshHostKeyQuery is the hostkey_data query, as sshproxy reads it, of the host key SetSSHHostKey set; nil until then.
var sshHostKeyQuery atomic.Pointer[string]

// SetSSHHostKey makes key, the PEM of a private key as config.LoadSSHHostKey returns it, the host key of the SSH
// servers of the listeners started from now on, in place of the key made for the process; see sshHostKey.
func SetSSHHostKey(key []byte) error {
	if _, err := ssh.ParsePrivateKey(key); err != nil {
		return err
	}
	query := hostKeyQuery(key)
	sshHostKeyQuery.Store(&query)
	return nil
}

// processSSHHostKeyQuery is the hostkey_data query of an ed25519 key made once per process, the host key of the SSH
// servers while SetSSHHostKey has not been called, as for virtual listeners and tests that have no config directory.
var processSSHHostKeyQuery = sync.OnceValues(func() (string, error) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		return "", err
	}
	return hostKeyQuery(pem.EncodeToMemory(block)), nil
})

// sshHostKey is the hostkey_data query of the host key of a new SSH server: the one SetSSHHostKey set, else the
// one of the process.
func sshHostKey() (string, error) {
	if query := sshHostKeyQuery.Load(); query != nil {
		return *query, nil
	}
	return processSSHHostKeyQuery()
}

// hostKeyQuery is the hostkey_data query of key, in the base64 sshproxy decodes.
func hostKeyQuery(key []byte) string {
	return "hostkey_data=" + base64.RawURLEncoding.EncodeToString(key)
}

// hasHostKey reports whether one of the queries of a listener already gives the SSH server its host keys, which
// are then left as they are.
func hasHostKey(rawQueries []string) bool {
	for _, raw := range rawQueries {
		if raw == "" || !strings.Contains(raw, "hostkey_") {
			continue
		}
		query, err := url.ParseQuery(raw)
		if err != nil {
			// sshproxy fails on it too, and says why.
			return true
		}
		if query.Has("hostkey_data") || query.Has("hostkey_file") {
			return true
		}
	}
	return false
}

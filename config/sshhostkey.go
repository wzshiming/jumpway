package config

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
)

// SSHHostKeyPath is the file of the host key the SSH servers of the rules present, under the config directory.
func SSHHostKeyPath(configDir string) string {
	return filepath.Join(configDir, "ssh_host_ed25519_key")
}

// sshHostKeyMode is the mode of the host key file, a private key: only its owner may read it.
const sshHostKeyMode = 0o600

// LoadSSHHostKey reads the PEM of the private key at path, or makes a new ed25519 key and writes it there with mode
// 0600 when there is none, so that the SSH servers of the rules keep their host key from one start to the next. A
// file it cannot read or parse is replaced by a new key. The key it returns is usable even when err is not nil: err
// then tells, for the caller to log, what was wrong with the file or that the new key could not be written, in which
// case the key lasts as long as the process. Only a failure to make a key at all returns no key.
func LoadSSHHostKey(path string) ([]byte, error) {
	data, err := readFile(path)
	if err == nil {
		_, err = ssh.ParsePrivateKey(data)
		if err == nil {
			return data, nil
		}
		err = fmt.Errorf("parse %s: %w", path, err)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	data, genErr := NewSSHHostKey()
	if genErr != nil {
		return nil, errors.Join(err, genErr)
	}
	return data, errors.Join(err, writeSSHHostKey(path, data))
}

// NewSSHHostKey makes a new ed25519 private key, as the PEM of its OpenSSH encoding.
func NewSSHHostKey() ([]byte, error) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(block), nil
}

// writeSSHHostKey writes data to path with sshHostKeyMode through a temporary file, so that a key is never seen half
// written, creating the config directory when missing.
func writeSSHHostKey(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmpFile.Name())
	if err := tmpFile.Chmod(sshHostKeyMode); err != nil {
		tmpFile.Close()
		return err
	}
	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	return renameFile(tmpFile.Name(), path)
}

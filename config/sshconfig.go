package config

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// SSHConfig loads nodes from an OpenSSH client config, as ~/.ssh/config: each Host it names without a pattern is a
// node of that name, which ssh://user@hostname:port reaches with the identity files it gives, see Node. A node of
// nodes with the same name takes its place.
//
//	ssh_config:
//	  enabled: true
//	  file: ~/.ssh/config       # the default
//
// Of its keywords, Host, HostName, User, Port, IdentityFile and Include are read, as ssh reads them: the first value
// of a keyword that a matching Host block gives is taken, Host * included. Without IdentityFile, the keys ssh tries
// by default that exist are. Match blocks and the other keywords, ProxyJump among them, are left out; a key with a
// passphrase cannot be used.
type SSHConfig struct {
	// Enabled loads the nodes.
	Enabled bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	// File is the config to load; empty means ~/.ssh/config. A leading tilde is the home directory, and a relative
	// path is under ~/.ssh.
	File string `yaml:"file,omitempty" json:"file,omitempty"`
}

// sshDefaultIdentities are the keys ssh tries without IdentityFile, under ~/.ssh.
var sshDefaultIdentities = []string{"id_rsa", "id_ecdsa", "id_ecdsa_sk", "id_ed25519", "id_ed25519_sk"}

// sshHome is the home directory the SSH config is read from; a variable for the tests.
var sshHome = os.UserHomeDir

// sshPath is file as the SSH config names it: a leading tilde is home, a relative path is under ~/.ssh.
func sshPath(home, file string) string {
	switch {
	case file == "~" || strings.HasPrefix(file, "~/"):
		return filepath.Join(home, file[1:])
	case filepath.IsAbs(file):
		return file
	}
	return filepath.Join(home, ".ssh", file)
}

// Path is the file the nodes are loaded from.
func (s SSHConfig) Path() (string, error) {
	home, err := sshHome()
	if err != nil {
		return "", err
	}
	file := s.File
	if file == "" {
		file = "~/.ssh/config"
	}
	return sshPath(home, file), nil
}

// Load reads the nodes of the SSH config, by Host, in their order; none when it is not enabled. A default file that
// does not exist has none; one named that does not exist is an error.
func (s SSHConfig) Load() ([]Node, error) {
	if !s.Enabled {
		return nil, nil
	}
	home, err := sshHome()
	if err != nil {
		return nil, err
	}
	file, err := s.Path()
	if err != nil {
		return nil, err
	}
	var blocks []sshBlock
	if err := readSSHConfig(home, file, &blocks, 0); err != nil {
		if s.File == "" && errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("ssh_config: %w", err)
	}
	var nodes []Node
	for _, block := range blocks {
		for _, alias := range block.patterns {
			if strings.ContainsAny(alias, "*?!") || slices.ContainsFunc(nodes, func(n Node) bool { return n.Name == alias }) || checkNodeName(alias) != nil {
				continue
			}
			nodes = append(nodes, Node{Name: alias, Entries: []string{sshNodeURL(home, alias, blocks)}})
		}
	}
	return nodes, nil
}

// sshBlock is a Host block of an SSH config: its patterns and its keywords, in lower case, with their values in
// their order.
type sshBlock struct {
	patterns []string
	options  [][2]string
}

// maxSSHIncludes bounds how deep Include nests.
const maxSSHIncludes = 16

// readSSHConfig adds the Host blocks of file to blocks. What comes before the first Host is of a block that every
// host matches, as is what an Include in it adds.
func readSSHConfig(home, file string, blocks *[]sshBlock, depth int) error {
	if depth > maxSSHIncludes {
		return fmt.Errorf("%s: Include nests too deep", file)
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	current := sshBlock{patterns: []string{"*"}}
	inMatch := false
	flush := func() {
		if len(current.options) != 0 || len(current.patterns) != 1 || current.patterns[0] != "*" {
			*blocks = append(*blocks, current)
		}
	}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		key, value := sshLine(scanner.Text())
		switch key {
		case "":
			continue
		case "host":
			flush()
			current, inMatch = sshBlock{patterns: strings.Fields(value)}, false
			continue
		case "match":
			flush()
			current, inMatch = sshBlock{}, true
			continue
		}
		if inMatch {
			continue
		}
		if key == "include" {
			// What it includes is read as if written here, inside the block it is in.
			flush()
			patterns := current.patterns
			for _, pattern := range strings.Fields(value) {
				matches, _ := filepath.Glob(sshPath(home, pattern))
				for _, included := range matches {
					var nested []sshBlock
					if err := readSSHConfig(home, included, &nested, depth+1); err != nil && !errors.Is(err, fs.ErrNotExist) {
						return err
					}
					for _, block := range nested {
						if !slices.Equal(patterns, []string{"*"}) && slices.Equal(block.patterns, []string{"*"}) {
							block.patterns = patterns
						}
						*blocks = append(*blocks, block)
					}
				}
			}
			current = sshBlock{patterns: patterns}
			continue
		}
		current.options = append(current.options, [2]string{key, value})
	}
	flush()
	return scanner.Err()
}

// sshLine is the keyword, in lower case, and the value of a line of an SSH config; an empty keyword for a blank line
// or a comment.
func sshLine(line string) (string, string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", ""
	}
	end := strings.IndexAny(line, " \t=")
	if end < 0 {
		return strings.ToLower(line), ""
	}
	key, value := line[:end], line[end:]
	value = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(value), "="))
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		value = value[1 : len(value)-1]
	}
	return strings.ToLower(key), value
}

// sshMatches tells whether the Host patterns match alias: one of them does, and none of those after "!".
func sshMatches(patterns []string, alias string) bool {
	matched := false
	for _, pattern := range patterns {
		negated := strings.HasPrefix(pattern, "!")
		if ok, _ := path.Match(strings.TrimPrefix(pattern, "!"), alias); ok {
			if negated {
				return false
			}
			matched = true
		}
	}
	return matched
}

// sshNodeURL is the URL that reaches alias as the blocks configure it.
func sshNodeURL(home, alias string, blocks []sshBlock) string {
	first := map[string]string{}
	var identities []string
	for _, block := range blocks {
		if !sshMatches(block.patterns, alias) {
			continue
		}
		for _, option := range block.options {
			key, value := option[0], option[1]
			if key == "identityfile" {
				identities = append(identities, value)
				continue
			}
			if _, ok := first[key]; !ok {
				first[key] = value
			}
		}
	}
	host := alias
	if name := first["hostname"]; name != "" {
		host = strings.ReplaceAll(name, "%h", alias)
	}
	port := first["port"]
	if port == "" {
		port = "22"
	}
	u := url.URL{Scheme: "ssh", Host: net.JoinHostPort(host, port)}
	if user := first["user"]; user != "" {
		u.User = url.User(user)
	}
	var query []string
	addKey := func(file string) { query = append(query, "identity_file="+queryValue(file)) }
	if len(identities) == 0 {
		for _, name := range sshDefaultIdentities {
			if file := filepath.Join(home, ".ssh", name); fileExists(file) {
				addKey(file)
			}
		}
	}
	for _, identity := range identities {
		identity = strings.NewReplacer("%d", home, "%h", host, "%r", first["user"]).Replace(identity)
		// ssh passes over a key that is not there, as the hop does.
		if file := sshPath(home, identity); !strings.EqualFold(identity, "none") && fileExists(file) {
			addKey(file)
		}
	}
	u.RawQuery = strings.Join(query, "&")
	return u.String()
}

// queryValue escapes value for a query, as url.QueryEscape does, but for the characters a file path is made of
// that a query takes as they are: "/", ":", "\\" and the like stay, so that the URL reads as the path. What would
// end or change the value, "&", "#", "+", "%", "=" or a space among them, is escaped; url.Values reads it back.
func queryValue(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 0x80 || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-._~/:@!$'()*,;\\", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func fileExists(file string) bool {
	info, err := os.Stat(file)
	return err == nil && !info.IsDir()
}

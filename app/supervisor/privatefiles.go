package supervisor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/permuteproxy"

	"github.com/wzshiming/jumpway/atomicfile"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged/asuser"
)

// The privileged service runs a configuration that the user wrote, or any of their programs: it may hold whatever the
// runtime takes. What the runtime does as administrator with a file the user names is for the user to have done alone. So
// it is given a configuration of its own, in a directory of its own, that names copies of the files, read as the user, and
// one that has the runtime do anything else with a file of the user's choice is refused. What the runtime could not use, or
// would not, is no reason to refuse the rest: the configuration of its own is without it.

// fileOptions are the options of a proxy URL that name a file to read.
var fileOptions = []string{"identity_file", "authorized_file", "hostkey_file", "tls_ca_file", "tls_cert_file", "tls_key_file"}

// namesFile tells the options of a proxy URL that name a file or a directory.
func namesFile(option string) bool {
	return strings.HasSuffix(option, "_file") || strings.HasSuffix(option, "_dir")
}

// ofACME tells the options of a proxy URL by which what listens there has its certificates issued, which it keeps in a
// directory. What dials has no use for them.
func ofACME(option string) bool { return strings.HasPrefix(option, "tls_acme") }

// unusable is what the private configuration has in place of entry, a proxy URL that permuteproxy cannot parse: the runtime
// cannot either, and a hop that has none but it fails as it would, in place of being left out.
func unusable(entry string) string {
	sum := sha256.Sum256([]byte(entry))
	return "not-a-proxy-url-" + hex.EncodeToString(sum[:8]) + "://invalid"
}

var isUnusable = regexp.MustCompile(`^not-a-proxy-url-[0-9a-f]{16}://invalid$`).MatchString

// Refuse tells why the privileged service refuses conf, which is generated for it: what it would do with administrator
// privileges it cannot leave to the user. It is nil for a configuration it takes, if that is valid otherwise.
func Refuse(conf *boredconfig.Config) error {
	const reason = "cannot be used with the transparent proxy, which runs with administrator privileges"
	if conf.SSHConfig.Enabled || conf.SSHConfig.File != "" {
		return errors.New("ssh_config " + reason)
	}
	if len(conf.NoProxy.FromEnv) != 0 {
		return errors.New("no_proxy.from_env " + reason)
	}
	listening := map[string]bool{}
	for _, proxy := range conf.Proxies {
		if proxy.IsEnabled() {
			listening[proxy.ListenWay] = true
		}
	}
	for _, forward := range conf.Forwards {
		if forward.IsEnabled() {
			listening[forward.ListenWay] = true
		}
	}
	// The servers a way to listen by goes through, by way of others.
	servers := make(map[string]boredconfig.Hop, len(conf.Servers))
	for _, server := range conf.Servers {
		servers[server.Name] = server.URLs
	}
	// listens tells what listening by hop would do that is refused, empty for nothing.
	var listens func(hop boredconfig.Hop, seen map[string]bool) string
	listens = func(hop boredconfig.Hop, seen map[string]bool) string {
		for _, entry := range hop {
			var what string
			if isURL(entry) {
				what = listensBy(entry)
			} else if !seen[entry] {
				seen[entry] = true
				what = listens(servers[entry], seen)
			}
			if what != "" {
				return what
			}
		}
		return ""
	}
	for _, way := range conf.Ways {
		if way.Name == "" || !listening[way.Name] {
			continue
		}
		err := eachHop(&boredconfig.Config{Ways: []boredconfig.Way{way}}, func(field string, hop *boredconfig.Hop) error {
			if what := listens(*hop, map[string]bool{}); what != "" {
				return fmt.Errorf("%s: listening by %s, %s", field, what, reason)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return eachHop(conf, func(field string, hop *boredconfig.Hop) error {
		for _, entry := range *hop {
			if !isURL(entry) {
				continue
			}
			chain, err := permuteproxy.ParseURI(entry)
			if err != nil {
				// See unusable.
				continue
			}
			for _, layer := range chain.Layers {
				for option := range layer.Options {
					if namesFile(option) && !ofACME(option) && !slices.Contains(fileOptions, option) {
						return fmt.Errorf("%s: %s %s", field, option, reason)
					}
				}
			}
		}
		return nil
	})
}

// listensBy tells what listening by the proxy URL entry would do to files of the user's choice, empty for nothing.
func listensBy(entry string) string {
	chain, err := permuteproxy.ParseURI(entry)
	if err != nil {
		return ""
	}
	if chain.Endpoint.Network == "cmd-nc-unix" {
		return "cmd-nc-unix, which removes the file of its socket"
	}
	for _, layer := range chain.Layers {
		for option := range layer.Options {
			if ofACME(option) {
				return option + ", whose certificates are kept in files"
			}
		}
	}
	return ""
}

// isURL tells whether an entry of a hop is a proxy URL, rather than the name of a server.
func isURL(entry string) bool { return strings.Contains(entry, ":") }

// eachHop calls visit with every hop of conf, those of the servers among them, and the field it is at.
func eachHop(conf *boredconfig.Config, visit func(field string, hop *boredconfig.Hop) error) error {
	hops := func(field string, hops []boredconfig.Hop) error {
		for i := range hops {
			if err := visit(fmt.Sprintf("%s.hops[%d]", field, i), &hops[i]); err != nil {
				return err
			}
		}
		return nil
	}
	var fork func(field string, routes []boredconfig.Route) error
	fork = func(field string, routes []boredconfig.Route) error {
		for i, route := range routes {
			at := fmt.Sprintf("%s.routes[%d]", field, i)
			if err := errors.Join(hops(at, route.Hops), fork(at, route.Routes)); err != nil {
				return err
			}
		}
		return nil
	}
	for _, way := range conf.Ways {
		field := fmt.Sprintf("ways[%s]", way.Name)
		if err := errors.Join(hops(field, way.Hops), fork(field, way.Routes)); err != nil {
			return err
		}
	}
	for i := range conf.Servers {
		server := &conf.Servers[i]
		if err := visit(fmt.Sprintf("servers[%s].urls", server.Name), &server.URLs); err != nil {
			return err
		}
	}
	return nil
}

// noProxyFile is the local file that source, one of no_proxy.from_file, names, as the runtime reads it; not local for a
// download.
func noProxyFile(source string) (path string, local bool, err error) {
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		return "", false, nil
	}
	u, err := url.Parse(source)
	if err != nil {
		return "", false, err
	}
	if u.Scheme != "" && u.Scheme != "file" {
		return "", false, fmt.Errorf("unknown scheme %s", u.Scheme)
	}
	return u.Path, true, nil
}

// noProxySource is path as a source of no_proxy.from_file.
func noProxySource(path string) string {
	return strings.ReplaceAll((&url.URL{Path: filepath.ToSlash(path)}).EscapedPath(), ":", "%3A")
}

// replaceFiles has replace give every file conf names, one Refuse takes, another path, in place, and takes out what the
// runtime would not use, see unusable and ofACME. ofHop tells the files of the options of proxy URLs, whose texts, in place
// of the paths alone, are the options.
func replaceFiles(conf *boredconfig.Config, replace func(path string, ofHop bool) (string, error), option func(before, after string)) error {
	local := func(path *string) error {
		if *path == "" {
			return nil
		}
		to, err := replace(*path, false)
		*path = to
		return err
	}
	for i := range conf.Lists {
		for j := range conf.Lists[i].Sources {
			if err := local(&conf.Lists[i].Sources[j].File); err != nil {
				return err
			}
		}
	}
	for i := range conf.DNS.Resolvers {
		for j := range conf.DNS.Resolvers[i].HostsFiles {
			if err := local(&conf.DNS.Resolvers[i].HostsFiles[j].File); err != nil {
				return err
			}
		}
	}
	var sources []string
	for _, source := range conf.NoProxy.FromFile {
		path, isLocal, err := noProxyFile(source)
		if err != nil {
			// The runtime skips it as well.
			log.Warn("Leave out a source of no_proxy.from_file", "source", source, "err", err)
			continue
		}
		if isLocal {
			if path, err = replace(path, false); err != nil {
				return err
			}
			source = noProxySource(path)
		}
		sources = append(sources, source)
	}
	conf.NoProxy.FromFile = sources
	return eachHop(conf, func(field string, of *boredconfig.Hop) error {
		hop := *of
		for i, entry := range hop {
			if !isURL(entry) {
				continue
			}
			u, err := url.Parse(entry)
			if err == nil && u.Scheme == "" {
				err = errors.New("a proxy URL has no scheme")
			}
			if err != nil {
				// The runtime refuses that.
				return fmt.Errorf("%s: %w", field, err)
			}
			if _, err := permuteproxy.ParseURI(entry); err != nil {
				log.Warn("Leave out a proxy URL that cannot be used", "at", field, "err", err)
				hop[i] = unusable(entry)
				// Without the password, and as text that a string in quotes may hold, that of a metric for one.
				_, fails := permuteproxy.ParseURI(hop[i])
				option(err.Error(), fails.Error())
				option(strings.NewReplacer(`"`, "%22", `\`, "%5C").Replace(u.Redacted()), hop[i])
				continue
			}
			if u.RawQuery == "" {
				continue
			}
			var options []string
			for text := range strings.SplitSeq(u.RawQuery, "&") {
				key, value, _ := strings.Cut(text, "=")
				name, err := url.QueryUnescape(key)
				if err == nil && ofACME(name) {
					continue
				}
				options = append(options, text)
				if err != nil || !slices.Contains(fileOptions, name) {
					continue
				}
				path, err := url.QueryUnescape(value)
				if err != nil || path == "" {
					continue
				}
				to, err := replace(path, true)
				if err != nil {
					return err
				}
				replaced := name + "=" + strings.ReplaceAll(url.QueryEscape(to), "%2F", "/")
				options[len(options)-1] = replaced
				option(text, replaced)
			}
			// The query starts at the first question mark.
			hop[i] = strings.Replace(entry, "?"+u.RawQuery, "?"+strings.Join(options, "&"), 1)
		}
		// Those that differed by what is taken out alone are the same now, which the runtime refuses.
		var once boredconfig.Hop
		for _, entry := range hop {
			if !slices.Contains(once, entry) {
				once = append(once, entry)
			}
		}
		*of = once
		return nil
	})
}

// checkFiles fails unless every file conf names is in dir, and what replaceFiles takes out is.
func checkFiles(conf *boredconfig.Config, dir string) error {
	inside := func(path string) error {
		if rel, err := filepath.Rel(dir, path); err != nil || rel != filepath.Base(path) || !filepath.IsAbs(path) {
			return fmt.Errorf("%s is not a copy", path)
		}
		return nil
	}
	if err := Refuse(conf); err != nil {
		return err
	}
	for _, list := range conf.Lists {
		for _, source := range list.Sources {
			if source.File != "" {
				if err := inside(source.File); err != nil {
					return err
				}
			}
		}
	}
	for _, resolver := range conf.DNS.Resolvers {
		for _, file := range resolver.HostsFiles {
			if file.File != "" {
				if err := inside(file.File); err != nil {
					return err
				}
			}
		}
	}
	for _, source := range conf.NoProxy.FromFile {
		if path, local, err := noProxyFile(source); err != nil {
			return err
		} else if local {
			if err := inside(filepath.FromSlash(path)); err != nil {
				return err
			}
		}
	}
	return eachHop(conf, func(field string, hop *boredconfig.Hop) error {
		for _, entry := range *hop {
			if !isURL(entry) {
				continue
			}
			// As the runtime reads it.
			chain, err := permuteproxy.ParseURI(entry)
			if err != nil && isUnusable(entry) {
				continue
			}
			if err != nil {
				return fmt.Errorf("%s: %w", field, err)
			}
			for _, layer := range chain.Layers {
				for option, path := range layer.Options {
					if ofACME(option) {
						return fmt.Errorf("%s: %s is left", field, option)
					}
					if namesFile(option) && path != "" {
						if err := inside(path); err != nil {
							return fmt.Errorf("%s: %s: %w", field, option, err)
						}
					}
				}
			}
		}
		return nil
	})
}

const (
	// maxCopy bounds a file the runtime reads, as itself does the lists, and maxCopies those of a configuration together.
	maxCopy   = 64 << 20
	maxCopies = 1 << 30
)

// copies are the files that a configuration names, copied to dir, a directory for administrators alone.
type copies struct {
	user *asuser.User
	dir  string
	// base, home and workDir are what the runtime resolves the paths against.
	base, home, workDir string
	left                int64
	// made are the copies by the path of the file, and named what the configuration has in place of a file by what it
	// had before.
	made  map[string]string
	named map[string]string
	// seen are the files as they were when they were copied, by their paths.
	seen map[string]os.FileInfo
	// failed are the files that could not be read.
	failed []error
}

// take has conf, which Refuse takes, name copies of its files.
func (c *copies) take(conf *boredconfig.Config) error {
	c.left, c.made, c.named, c.seen = maxCopies, map[string]string{}, map[string]string{}, map[string]os.FileInfo{}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	return replaceFiles(conf, func(path string, ofHop bool) (string, error) {
		return c.copy(c.resolve(path, ofHop))
	}, func(before, after string) { c.named[after] = before })
}

// resolve is path as the runtime reads it, of the configuration or of an option of a proxy URL.
func (c *copies) resolve(path string, ofHop bool) string {
	switch {
	case !ofHop && strings.HasPrefix(path, "~"), path == "~", strings.HasPrefix(path, "~/"):
		return filepath.Join(c.home, path[1:])
	case !ofHop && strings.HasPrefix(path, "."):
		return filepath.Join(c.base, path[1:])
	case !filepath.IsAbs(path) && c.workDir != "":
		return filepath.Join(c.workDir, path)
	}
	return path
}

// copy copies the file at path unless its copy is the same, as the runtime sees by the time of a file that it changed.
// In place of one that cannot be read it returns a path where there is nothing, as with no privileges to have.
func (c *copies) copy(path string) (string, error) {
	if to, ok := c.made[path]; ok {
		return to, nil
	}
	sum := sha256.Sum256([]byte(path))
	to := filepath.Join(c.dir, hex.EncodeToString(sum[:16]))
	c.seen[path] = c.look(path)
	data, err := readFile(c.user, path, min(maxCopy, c.left))
	if err != nil {
		c.failed = append(c.failed, err)
		to += ".missing"
	} else {
		c.left -= int64(len(data))
		if before, err := os.ReadFile(to); err != nil || string(before) != string(data) {
			if err := atomicfile.Write(to, data, 0o600); err != nil {
				return "", err
			}
		}
	}
	c.made[path], c.named[to] = to, path
	return to, nil
}

// copyInterval is how often the files are looked at for changes, as often as the runtime does its own at most.
const copyInterval = 5 * time.Second

// look is the state of the file at path, nil where the user sees none.
func (c *copies) look(path string) os.FileInfo {
	info, err := asuser.Do(c.user, func() (os.FileInfo, error) { return os.Stat(path) })
	if err != nil {
		return nil
	}
	return info
}

// again copies the files that changed since they were copied, for the runtime to find them changed. One that cannot be
// read keeps its copy; one that never could is for the next configuration to name.
func (c *copies) again() {
	for path, before := range c.seen {
		now := c.look(path)
		if now == nil || before == nil || now.Size() == before.Size() && now.ModTime().Equal(before.ModTime()) {
			continue
		}
		to := c.made[path]
		kept, err := os.Stat(to)
		if err != nil {
			continue
		}
		data, err := readFile(c.user, path, min(maxCopy, c.left+kept.Size()))
		if err == nil {
			err = atomicfile.Write(to, data, 0o600)
		}
		c.seen[path] = now
		if err != nil {
			log.Warn("Read a file of the configuration again", "path", path, "err", err)
			continue
		}
		c.left += kept.Size() - int64(len(data))
	}
}

// prune removes the copies that nothing names any more.
func (c *copies) prune() {
	files, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	for _, file := range files {
		if _, ok := c.named[filepath.Join(c.dir, file.Name())]; !ok {
			_ = os.Remove(filepath.Join(c.dir, file.Name()))
		}
	}
}

// restore replaces in text what files, see result.Files, has in place of the files of the user.
func restore(files map[string]string, text string) string {
	if len(files) == 0 {
		return text
	}
	var pairs []string
	for _, name := range longestFirst(files) {
		pairs = append(pairs, name, files[name])
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

func longestFirst(m map[string]string) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	return names
}

// hostKey is the host key of the SSH servers of the runtime, and downloaded where it keeps what it downloads, in its
// directory.
const hostKey = "ssh_host_ed25519_key"

var downloaded = []string{"cache/lists", "cache/hosts", "cache/no_proxy", "cache/iplocation-downloads"}

// seed has private begin with the host key of the runtime without the privileges, whose files are in dir, for the clients
// to find the one they know, and with its downloads, unless it has its own.
func seed(user *asuser.User, dir, private string) {
	left := int64(maxCopies)
	copy := func(name string) {
		to := filepath.Join(private, filepath.FromSlash(name))
		if _, err := os.Lstat(to); err == nil {
			return
		}
		size, err := copyFile(user, filepath.Join(dir, filepath.FromSlash(name)), to, left)
		left -= size
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Warn("Take over a file of the runtime", "file", name, "err", err)
		}
	}
	copy(hostKey)
	if _, err := os.Lstat(filepath.Join(private, "cache")); err == nil {
		return
	}
	for _, name := range downloaded {
		files, err := asuser.Do(user, func() ([]os.DirEntry, error) { return os.ReadDir(filepath.Join(dir, filepath.FromSlash(name))) })
		if err != nil {
			continue
		}
		for _, file := range files {
			if file.Type().IsRegular() && !strings.HasSuffix(file.Name(), ".tmp") {
				copy(name + "/" + file.Name())
			}
		}
	}
}

// copyFile copies the file at from, read as user, of no more than most bytes, to a new one, and returns its size.
func copyFile(user *asuser.User, from, to string, most int64) (int64, error) {
	file, size, err := openFile(user, from)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	if size > most {
		return 0, tooLong(from, most)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return 0, err
	}
	copied, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(copied, io.LimitReader(file, most))
	if closeErr := copied.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(to)
	}
	return n, err
}

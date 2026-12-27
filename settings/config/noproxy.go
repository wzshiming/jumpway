package config

import (
	"bufio"
	"errors"
	"fmt"
	"github.com/wzshiming/bored"
	"io"
	"net/url"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// NoProxy lists the hosts and networks that bypass the proxies: entries given inline, read from environment
// variables such as NO_PROXY, and read line by line from files or from what URLs were downloaded into, see
// NoProxyCacheDir. Every source may hold comma-separated entries.
type NoProxy struct {
	List     []string `yaml:"list" json:"list"`
	FromEnv  []string `yaml:"from_env" json:"from_env"`
	FromFile []string `yaml:"from_file" json:"from_file"`
}

// NoProxyCacheDir is where the URLs of from_file are downloaded, under the config directory,
// see bored.CacheFile.
func NoProxyCacheDir(configDir string) string { return bored.NoProxyCacheDir(configDir) }

// URLs are the sources of from_file that are http or https URLs.
func (n *NoProxy) URLs() []string {
	return slices.DeleteFunc(slices.Clone(n.FromFile), func(file string) bool { return !isHTTP(file) })
}

// openSource opens a source of from_file: what an http or https URL was downloaded into, or a local file, a path or a
// file URL, see localPath.
func openSource(configDir, file string) (*os.File, error) {
	if isHTTP(file) {
		return os.Open(bored.CacheFile(NoProxyCacheDir(configDir), file))
	}
	u, err := url.Parse(file)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "" && u.Scheme != "file" {
		return nil, fmt.Errorf("unknown scheme %s", u.Scheme)
	}
	path, err := localPath(configDir, u.Path)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

// GetList merges the entries of every source, sorted and without duplicates; configDir resolves relative paths and
// holds the downloads. A source that cannot be read is logged and skipped, and one not downloaded yet skipped.
func (n *NoProxy) GetList(configDir string) []string {
	set := map[string]struct{}{}
	for _, item := range n.List {
		addEntries(set, item)
	}
	for _, env := range n.FromEnv {
		addEntries(set, os.Getenv(env))
	}
	for _, file := range n.FromFile {
		f, err := openSource(configDir, file)
		if isHTTP(file) && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			log.Warn(i18n.OpenFile(), "err", err, "file", file)
			continue
		}
		reader := bufio.NewReader(f)
		for i := 0; ; i++ {
			line, _, err := reader.ReadLine()
			if err != nil {
				if err != io.EOF {
					log.Warn(i18n.OpenFile(), "err", err, "file", file, "line", i+1)
				}
				break
			}
			addEntries(set, string(line))
		}
		f.Close()
	}
	list := make([]string, 0, len(set))
	for item := range set {
		list = append(list, item)
	}
	sort.Strings(list)
	return list
}

// addEntries adds the comma-separated entries of val to set, trimmed of whitespace.
func addEntries(set map[string]struct{}, val string) {
	val = strings.TrimSpace(val)
	if val == "" {
		return
	}
	for _, m := range strings.Split(val, ",") {
		m = strings.TrimSpace(m)
		set[m] = struct{}{}
	}
}

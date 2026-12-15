package config

import (
	"bufio"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// NoProxy lists the hosts and networks that bypass the proxies: entries given inline, read from environment
// variables such as NO_PROXY, and read line by line from files or URLs. Every source may hold comma-separated entries.
type NoProxy struct {
	List     []string `yaml:"list" json:"list"`
	FromEnv  []string `yaml:"from_env" json:"from_env"`
	FromFile []string `yaml:"from_file" json:"from_file"`
}

// GetList merges the entries of every source, sorted and without duplicates; configDir resolves the files that start
// with "." and holds the download cache. A source that cannot be read is logged and skipped.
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
		if err != nil {
			log.Error(err, i18n.OpenFile(), "file", file)
			continue
		}
		reader := bufio.NewReader(f)
		for i := 0; ; i++ {
			line, _, err := reader.ReadLine()
			if err != nil {
				if err != io.EOF {
					log.Error(err, i18n.OpenFile(), "file", file, "line", i+1)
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

package translate

import (
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wzshiming/jumpway/settings/config"
)

// file is path, a file of the settings, absolute: a leading "~" is the home directory and a leading "." ConfigDir, as
// package config reads them, and so is what is relative otherwise, as the runtime has another working directory.
func (t *translator) file(path string) string {
	resolved := path
	switch {
	case path == "":
	case strings.HasPrefix(path, "~"):
		if t.Home != "" {
			resolved = filepath.Join(t.Home, path[1:])
		}
	case strings.HasPrefix(path, "."):
		resolved = filepath.Join(t.ConfigDir, path[1:])
	default:
		resolved = config.InConfigDir(t.ConfigDir, path)
	}
	t.names.path(resolved, path)
	return resolved
}

// fileOptions are the options of the proxy URLs that name a file.
var fileOptions = []string{"identity_file", "authorized_file", "hostkey_file", "tls_ca_file", "tls_cert_file", "tls_key_file"}

// url is entry, a proxy URL or the name of a node, with the files its options name absolute. What needs no change stays as
// it is written, since the statistics name a hop by it.
func (t *translator) url(entry string) string {
	u, err := url.Parse(entry)
	if err != nil || u.RawQuery == "" {
		return entry
	}
	options := strings.Split(u.RawQuery, "&")
	for i, option := range options {
		key, value, _ := strings.Cut(option, "=")
		name, err := url.QueryUnescape(key)
		if err != nil || !slices.Contains(fileOptions, name) {
			continue
		}
		path, err := url.QueryUnescape(value)
		if err != nil || path == "" || filepath.IsAbs(path) {
			continue
		}
		var resolved string
		if path != "~" && !strings.HasPrefix(path, "~/") {
			resolved = config.InConfigDir(t.ConfigDir, path)
		} else if t.Home != "" {
			resolved = filepath.Join(t.Home, path[1:])
		} else {
			continue
		}
		if resolved == path {
			continue
		}
		t.names.path(resolved, path)
		options[i] = key + "=" + strings.ReplaceAll(url.QueryEscape(resolved), "%2F", "/")
	}
	// The query starts at the first question mark.
	changed := strings.Replace(entry, "?"+u.RawQuery, "?"+strings.Join(options, "&"), 1)
	if changed != entry {
		if after, err := url.Parse(changed); err == nil {
			t.names.urls[after.Redacted()] = u.Redacted()
		}
	}
	return changed
}

// noProxySource is source, one of no_proxy.from_file, with a local file, a path or a file URL, as an absolute path. As
// source is, it is read as a URL, of which the path counts: what a URL would read otherwise is escaped.
func (t *translator) noProxySource(source string) string {
	path := source
	if !filepath.IsAbs(source) || strings.HasPrefix(source, "/") {
		u, err := url.Parse(source)
		if err != nil || u.Scheme != "" && u.Scheme != "file" {
			// A download, or what the runtime tells that it cannot read.
			return source
		}
		path = u.Path
	}
	escaped := (&url.URL{Path: filepath.ToSlash(t.file(path))}).EscapedPath()
	switch {
	case strings.HasPrefix(escaped, "//"):
		// Of a share of Windows, no host.
		return "/%2F" + escaped[2:]
	case !strings.HasPrefix(escaped, "/"):
		// Of a drive of Windows, no scheme.
		return strings.ReplaceAll(escaped, ":", "%3A")
	}
	return escaped
}

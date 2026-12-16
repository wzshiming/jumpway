package jumpway_test

import (
	"go/build"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const module = "github.com/wzshiming/jumpway"

// layers are the layers of ARCHITECTURE.md, from the top: a package imports only from its own layer or below.
// A package is in the layer of its longest listed prefix.
var layers = [][]string{
	{"cmd"},
	{"app"},
	{"engine"},
	{"proxy", "tunproxy", "metrics", "geoip", "config", "privileged", "daemon", "keepalive", "watchdog"},
	{"log", "i18n", "sockowner", "icon", "internal", ""},
}

func layerOf(t *testing.T, path string) int {
	t.Helper()
	best, layer := -1, -1
	for index, prefixes := range layers {
		for _, prefix := range prefixes {
			if (path == prefix || prefix != "" && strings.HasPrefix(path, prefix+"/")) && len(prefix) > best {
				best, layer = len(prefix), index
			}
		}
	}
	if layer < 0 {
		t.Fatalf("package %q is in no layer: add it to layers and to ARCHITECTURE.md", path)
	}
	return layer
}

func TestLayers(t *testing.T) {
	err := filepath.WalkDir(".", func(dir string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		name := entry.Name()
		if dir != "." && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "testdata" || name == "tools" || name == "ui") {
			return filepath.SkipDir
		}
		pkg, err := build.ImportDir(dir, 0)
		if err != nil {
			return nil // no Go files here
		}
		path := filepath.ToSlash(dir)
		if path == "." {
			path = ""
		}
		layer := layerOf(t, path)
		for _, imported := range pkg.Imports {
			if imported != module && !strings.HasPrefix(imported, module+"/") {
				continue
			}
			target := strings.TrimPrefix(strings.TrimPrefix(imported, module), "/")
			if layerOf(t, target) < layer {
				t.Errorf("%s imports %s from a layer above it", module+"/"+path, imported)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

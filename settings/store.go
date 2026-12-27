package settings

import (
	"bytes"
	_ "embed"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/pkg/browser"
	"github.com/wzshiming/jumpway/app/lists"
	"github.com/wzshiming/jumpway/atomicfile"
	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/jumpway/settings/yamlnode"
	"gopkg.in/yaml.v3"
)

//go:embed config.yaml
var defaultConfig string

// Store reads and writes config.yaml in its directory, which also holds what JumpWay caches and logs. Its writes take
// turns, so that a change made from a loaded config, see Update and SaveCapture, does not undo another made meanwhile
// by the web UI, the tray or the privileged service setting.
type Store struct {
	dir, path string
	mu        sync.Mutex
}

// DefaultDir is the directory of the config, ~/.jumpway.
func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".jumpway"), nil
}

// NewStore is the store of the config in dir.
func NewStore(dir string) *Store {
	return &Store{dir: dir, path: filepath.Join(dir, "config.yaml")}
}

// Dir is the directory of the config.
func (s *Store) Dir() string {
	return s.dir
}

// Path is the path of config.yaml.
func (s *Store) Path() string {
	return s.path
}

// configMode is the mode of config.yaml, which holds the passwords of proxies and listeners: only its owner may read it.
const configMode = 0o600

// Init writes the default config unless a non-empty one exists, and takes away the access of other users to one
// that exists, as JumpWay used to write it readable by everyone.
func (s *Store) Init() error {
	fi, err := os.Stat(s.path)
	if err == nil && fi.Size() != 0 {
		restrictMode(s.path, fi.Mode())
		return nil
	}
	return s.SaveRaw([]byte(defaultConfig))
}

// Load reads and parses config.yaml; it does not validate it, see Validate.
func (s *Store) Load() (*Settings, error) {
	data, err := atomicfile.Read(s.path)
	if err != nil {
		return nil, err
	}
	conf := Settings{}
	err = yaml.Unmarshal(data, &conf)
	if err != nil {
		return nil, err
	}
	return &conf, nil
}

// LoadApp reads what the app starts with, where the web UI listens and whether the tray shows, also of a config.yaml that
// Load or Validate refuses. Each that cannot be read, or used, is that of the default config.
func (s *Store) LoadApp() App {
	var app App
	if err := yaml.Unmarshal([]byte(defaultConfig), &app); err != nil {
		panic(err)
	}
	data, err := atomicfile.Read(s.path)
	if err != nil {
		return app
	}
	var webUI config.Address
	if decodeKey(data, "web_ui", &webUI) && config.CheckPortRange("web_ui.port", webUI.Port) == nil {
		app.WebUI = webUI
	}
	var tray bool
	if decodeKey(data, "tray", &tray) {
		app.Tray = &tray
	}
	return app
}

// decodeKey decodes the value of the key at the top of data into value. Where data does not read as a whole it takes the
// lines of the key alone. It reports whether it could.
func decodeKey(data []byte, key string, value any) bool {
	var keys map[string]yaml.Node
	if yaml.Unmarshal(data, &keys) != nil {
		lines := regexp.MustCompile(`(?m)^` + key + `:.*(?:\n(?:[ \t\r#].*)?$)*`).Find(data)
		if lines == nil || yaml.Unmarshal(lines, &keys) != nil {
			return false
		}
	}
	node, ok := keys[key]
	return ok && node.Decode(value) == nil
}

// Save writes conf as config.yaml, see SaveRaw. To change the config as it is, use Update.
func (s *Store) Save(conf *Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.save(conf)
}

func (s *Store) save(conf *Settings) error {
	out, err := yaml.Marshal(conf)
	if err != nil {
		return err
	}
	return s.saveRaw(out)
}

// Update loads the config, has change change it and, unless change fails, saves it, while no other write of the store
// runs: what another writes is never lost between the load and the save.
func (s *Store) Update(change func(conf *Settings) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	conf, err := s.Load()
	if err != nil {
		return err
	}
	if err := change(conf); err != nil {
		return err
	}
	return s.save(conf)
}

// LoadRaw reads config.yaml as it is.
func (s *Store) LoadRaw() ([]byte, error) {
	return atomicfile.Read(s.path)
}

// SaveRaw replaces config.yaml with data at once, through a temporary file of its directory.
func (s *Store) SaveRaw(data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveRaw(data)
}

func (s *Store) saveRaw(data []byte) error {
	return atomicfile.Write(s.path, data, configMode)
}

// Edit opens config.yaml in the editor of the system.
func (s *Store) Edit() error {
	return browser.OpenFile(s.path)
}

// SaveCapture writes capture as the config's capture selection, removing it when empty, and keeps the rest of the
// file, comments included, as it is. The config must still load and validate.
func (s *Store) SaveCapture(capture config.Capture) error {
	return s.saveKey("capture", capture, capture == config.Capture{}, func(conf *Settings) { conf.Capture = capture })
}

// SaveLanguage writes code as the config's language, removing it when empty, and keeps the rest of the file,
// comments included, as it is. The config must still load and validate.
func (s *Store) SaveLanguage(code string) error {
	return s.saveKey("language", code, code == "", func(conf *Settings) { conf.Language = code })
}

// contentOf is source without what tells how it is downloaded, which the defaults may have filled in.
func contentOf(source config.ListSource) config.ListSource {
	source.UpdateInterval, source.DownloadRule, source.DownloadDirect = "", "", false
	return source
}

// SaveListFormat writes format, as auto-detection told it, as the format of the source index of the list name, and
// keeps the rest of the file as it is: auto is replaced, or one line, or one entry of a mapping written on one line,
// is added. It writes
// nothing, and reports false, unless that source still names no format, or auto, and reads what source reads,
// however either is downloaded: a config changed meanwhile keeps its change. The config must still validate.
func (s *Store) SaveListFormat(name string, index int, source config.ListSource, format string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.LoadRaw()
	if err != nil {
		return false, err
	}
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return false, err
	}
	if document.Kind != yaml.DocumentNode || len(document.Content) != 1 {
		return false, nil
	}
	item := listSourceNode(yamlnode.Get(document.Content[0], "lists"), name, index)
	var stored config.ListSource
	if item == nil || item.Decode(&stored) != nil || stored.Format != "" && stored.Format != lists.FormatAuto {
		return false, nil
	}
	// What the config is to be: the source with the format, the rest as it is.
	var want Settings
	if err := document.Decode(&want); err != nil {
		return false, err
	}
	if !reflect.DeepEqual(contentOf(stored), contentOf(source)) {
		return false, nil
	}
	for i := range want.Lists {
		if want.Lists[i].Name == name {
			want.Lists[i].Sources[index].Format = format
			break
		}
	}
	if err := Validate(&want); err != nil {
		return false, err
	}
	out, ok := spliceFormat(data, item, format)
	var got Settings
	if ok && yaml.Unmarshal(out, &got) == nil && got.LoadSSHNodes() == nil && reflect.DeepEqual(got, want) {
		return true, s.saveRaw(out)
	}
	// Written as no line can be added to: the whole document again, its comments kept; not for a file of more than one
	// document, which would lose the others.
	if documents(data) != 1 {
		return false, nil
	}
	yamlnode.Set(item, "format", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: format})
	out, err = yaml.Marshal(&document)
	if err != nil {
		return false, err
	}
	return true, s.saveRaw(out)
}

// documents is how many YAML documents data holds, 0 when it does not read.
func documents(data []byte) int {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	n := 0
	for {
		var node yaml.Node
		if err := decoder.Decode(&node); err != nil {
			if errors.Is(err, io.EOF) {
				return n
			}
			return 0
		}
		n++
	}
}

// listSourceNode is the node of the source index of the list name among the lists of the node lists, nil when there
// is no such mapping.
func listSourceNode(lists *yaml.Node, name string, index int) *yaml.Node {
	if lists == nil || lists.Kind != yaml.SequenceNode {
		return nil
	}
	for _, list := range lists.Content {
		if named := yamlnode.Get(list, "name"); named == nil || named.Kind != yaml.ScalarNode || named.Value != name {
			continue
		}
		sources := yamlnode.Get(list, "sources")
		if sources == nil || sources.Kind != yaml.SequenceNode || index < 0 || index >= len(sources.Content) {
			return nil
		}
		if item := sources.Content[index]; item.Kind == yaml.MappingNode && len(item.Content) != 0 {
			return item
		}
		return nil
	}
	return nil
}

// spliceFormat writes format in the mapping item of data: in place of the value of its format, auto, or as a line
// after its last for a block mapping, with the indent of its keys, or as an entry before the brace that closes a flow
// mapping; false when it cannot tell where. What it gives is checked by reading it.
func spliceFormat(data []byte, item *yaml.Node, format string) ([]byte, bool) {
	lines := bytes.SplitAfter(data, []byte("\n"))
	offset := func(line, column int) int {
		// A column counts characters, not bytes.
		at := 0
		for _, text := range lines[:line-1] {
			at += len(text)
		}
		n := 1
		for i := range string(lines[line-1]) {
			if n == column {
				return at + i
			}
			n++
		}
		return at + len(lines[line-1])
	}
	if item.Line < 1 || item.Line > len(lines) {
		return nil, false
	}
	if value := yamlnode.Get(item, "format"); value != nil {
		// Its value, auto, written plainly or in quotes, is replaced.
		if value.Kind != yaml.ScalarNode || value.Value == "" || value.Line < 1 || value.Line > len(lines) {
			return nil, false
		}
		token := len(value.Value)
		if value.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
			token += 2
		}
		at := offset(value.Line, value.Column)
		if at+token > len(data) {
			return nil, false
		}
		return slices.Concat(data[:at], []byte(format), data[at+token:]), true
	}
	if item.Style&yaml.FlowStyle != 0 {
		// The brace that closes it: the first one outside quotes and the collections in it.
		depth, quote := 0, byte(0)
		for at := offset(item.Line, item.Column); at < len(data); at++ {
			c := data[at]
			switch {
			case quote == '"' && c == '\\':
				at++ // the character it escapes
			case quote != 0:
				if c == quote {
					quote = 0
				}
			case c == '"' || c == '\'':
				quote = c
			case c == '{' || c == '[':
				depth++
			case c == '}' || c == ']':
				if depth--; depth == 0 {
					return slices.Concat(data[:at], []byte(", format: "+format), data[at:]), true
				}
			}
		}
		return nil, false
	}
	// A value over more than one line ends where its node does not tell.
	last, multiline := 0, false
	var walk func(node *yaml.Node)
	walk = func(node *yaml.Node) {
		if node.Kind == yaml.ScalarNode && (node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 || strings.Contains(node.Value, "\n")) {
			multiline = true
		}
		last = max(last, node.Line)
		for _, child := range node.Content {
			walk(child)
		}
	}
	walk(item)
	key := item.Content[0]
	if multiline || last < 1 || last > len(lines) || key.Column < 1 {
		return nil, false
	}
	line := strings.Repeat(" ", key.Column-1) + "format: " + format + "\n"
	at := offset(last+1, 1)
	if !bytes.HasSuffix(data[:at], []byte("\n")) {
		line = "\n" + line
	}
	return slices.Concat(data[:at], []byte(line), data[at:]), true
}

// saveKey writes value as the top-level key of the config, removing the key when empty is true, and keeps the rest of
// the file, comments included, as it is; set sets the same on a Settings, for a file that is not a mapping. The config
// must still load and validate.
func (s *Store) saveKey(key string, value any, empty bool, set func(conf *Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.LoadRaw()
	if err != nil {
		return err
	}
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return err
	}
	if document.Kind != yaml.DocumentNode || len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		conf, err := s.Load()
		if err != nil {
			return err
		}
		set(conf)
		if err := Validate(conf); err != nil {
			return err
		}
		return s.save(conf)
	}
	// What a config of then kept in another section moves along, not to be lost with the section replaced.
	config.MigrateNode(document.Content[0])
	var node *yaml.Node
	if !empty {
		node = &yaml.Node{}
		if err := node.Encode(value); err != nil {
			return err
		}
	}
	yamlnode.Set(document.Content[0], key, node)
	out, err := yaml.Marshal(&document)
	if err != nil {
		return err
	}
	var conf Settings
	if err := yaml.Unmarshal(out, &conf); err != nil {
		return err
	}
	if err := Validate(&conf); err != nil {
		return err
	}
	return s.saveRaw(out)
}

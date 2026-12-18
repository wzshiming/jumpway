package config

import (
	_ "embed"
	"os"
	"path/filepath"
	"sync"

	"github.com/pkg/browser"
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
func (s *Store) Load() (*Config, error) {
	data, err := readFile(s.path)
	if err != nil {
		return nil, err
	}
	conf := Config{}
	err = yaml.Unmarshal(data, &conf)
	if err != nil {
		return nil, err
	}
	return &conf, nil
}

// Save writes conf as config.yaml, see SaveRaw. To change the config as it is, use Update.
func (s *Store) Save(conf *Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.save(conf)
}

func (s *Store) save(conf *Config) error {
	out, err := yaml.Marshal(conf)
	if err != nil {
		return err
	}
	return s.saveRaw(out)
}

// Update loads the config, has change change it and, unless change fails, saves it, while no other write of the store
// runs: what another writes is never lost between the load and the save.
func (s *Store) Update(change func(conf *Config) error) error {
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
	return readFile(s.path)
}

// SaveRaw replaces config.yaml with data at once, through a temporary file of its directory.
func (s *Store) SaveRaw(data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveRaw(data)
}

func (s *Store) saveRaw(data []byte) error {
	if err := os.MkdirAll(s.dir, 0755); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(s.dir, "config.yaml.*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmpFile.Name())
	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		return err
	}
	if err := tmpFile.Chmod(configMode); err != nil {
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
	return renameFile(tmpFile.Name(), s.path)
}

// Edit opens config.yaml in the editor of the system.
func (s *Store) Edit() error {
	return browser.OpenFile(s.path)
}

// SaveCapture writes capture as the config's capture selection, removing it when empty, and keeps the rest of the
// file, comments included, as it is. The config must still load and validate.
func (s *Store) SaveCapture(capture Capture) error {
	return s.saveKey("capture", capture, capture == Capture{}, func(conf *Config) { conf.Capture = capture })
}

// SaveLanguage writes code as the config's language, removing it when empty, and keeps the rest of the file,
// comments included, as it is. The config must still load and validate.
func (s *Store) SaveLanguage(code string) error {
	return s.saveKey("language", code, code == "", func(conf *Config) { conf.Language = code })
}

// SaveKillSwitch writes on as the config's kill switch, removing it when off, and keeps the rest of the file,
// comments included, as it is. The config must still load and validate.
func (s *Store) SaveKillSwitch(on bool) error {
	return s.saveKey("kill_switch", on, !on, func(conf *Config) { conf.KillSwitch = on })
}

// saveKey writes value as the top-level key of the config, removing the key when empty is true, and keeps the rest of
// the file, comments included, as it is; set sets the same on a Config, for a file that is not a mapping. The config
// must still load and validate.
func (s *Store) saveKey(key string, value any, empty bool, set func(conf *Config)) error {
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
	var node *yaml.Node
	if !empty {
		node = &yaml.Node{}
		if err := node.Encode(value); err != nil {
			return err
		}
	}
	setMappingKey(document.Content[0], key, node)
	out, err := yaml.Marshal(&document)
	if err != nil {
		return err
	}
	var conf Config
	if err := yaml.Unmarshal(out, &conf); err != nil {
		return err
	}
	if err := Validate(&conf); err != nil {
		return err
	}
	return s.saveRaw(out)
}

// setMappingKey sets key to value in the mapping node root, keeping the comments of the value it replaces, or removes
// key when value is nil. A new key goes last.
func setMappingKey(root *yaml.Node, key string, value *yaml.Node) {
	index := -1
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			index = i
			break
		}
	}
	switch {
	case value == nil:
		if index != -1 {
			root.Content = append(root.Content[:index], root.Content[index+2:]...)
		}
	case index == -1:
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
	default:
		old := root.Content[index+1]
		value.HeadComment, value.LineComment, value.FootComment = old.HeadComment, old.LineComment, old.FootComment
		root.Content[index+1] = value
	}
}

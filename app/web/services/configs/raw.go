package configs

import (
	"errors"
	"strings"

	"github.com/wzshiming/jumpway/settings"
	"gopkg.in/yaml.v3"
)

// RawConfig carries config.yaml verbatim.
type RawConfig struct {
	YAML string `json:"yaml"`
}

// GetRaw the config.yaml text
// #route:"GET /raw"#
func (s *ConfigsService) GetRaw() (raw *RawConfig, err error) {
	data, err := s.store.LoadRaw()
	if err != nil {
		return nil, err
	}
	return &RawConfig{YAML: string(data)}, nil
}

// UpdateRaw replaces config.yaml with the given text
// #route:"PUT /raw"#
func (s *ConfigsService) UpdateRaw(raw *RawConfig) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if raw == nil || strings.TrimSpace(raw.YAML) == "" {
		return errors.New("config is empty")
	}
	data := []byte(raw.YAML)
	var conf settings.Settings
	if err := yaml.Unmarshal(data, &conf); err != nil {
		return err
	}
	if err := s.control.Check(&conf); err != nil {
		return err
	}
	if err := s.store.SaveRaw(data); err != nil {
		return err
	}
	return s.reload()
}

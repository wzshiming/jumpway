package configs

import (
	"fmt"
	"sync"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
)

// ConfigsService
// #path:"/configs/"#
type ConfigsService struct {
	store   *config.Store
	runtime api.Runtime
	mu      sync.Mutex
}

// NewConfigsService returns the service that edits the config in store and has runtime reload it.
func NewConfigsService(store *config.Store, runtime api.Runtime) *ConfigsService {
	return &ConfigsService{store: store, runtime: runtime}
}

// SavedPrefix starts every error whose config was written but whose reload failed; the UI keys on it.
const SavedPrefix = "saved, but "

// reload applies the saved config and marks reload failures as such.
func (s *ConfigsService) reload() error {
	if err := s.runtime.Reload(); err != nil {
		return fmt.Errorf("%s%w", SavedPrefix, err)
	}
	return nil
}

// modify applies fn to the stored config, then validates, saves and reloads.
func (s *ConfigsService) modify(fn func(conf *config.Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.store.Update(func(conf *config.Config) error {
		if err := fn(conf); err != nil {
			return err
		}
		return config.Validate(conf)
	})
	if err != nil {
		return err
	}
	return s.reload()
}

// saveLocked validates, saves and reloads conf; s.mu must be held.
func (s *ConfigsService) saveLocked(conf *config.Config) error {
	if err := config.Validate(conf); err != nil {
		return err
	}
	if err := s.store.Save(conf); err != nil {
		return err
	}
	return s.reload()
}

// Update the Config
// #route:"PUT /"#
func (s *ConfigsService) Update(conf *config.Config) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(conf)
}

// Get the Config
// #route:"GET /"#
func (s *ConfigsService) Get() (conf *config.Config, err error) {
	return s.store.Load()
}

// Status of the running proxy
// #route:"GET /status"#
func (s *ConfigsService) Status() (status *api.Status, err error) {
	st := s.runtime.Status()
	return &st, nil
}

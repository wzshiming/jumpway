package configs

import (
	"fmt"
	"sync"

	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/settings"
)

// ConfigsService
// #path:"/configs/"#
type ConfigsService struct {
	store   *settings.Store
	control appapi.Control
	mu      sync.Mutex
}

// NewConfigsService returns the service that edits the config in store and has control apply it.
func NewConfigsService(store *settings.Store, control appapi.Control) *ConfigsService {
	return &ConfigsService{store: store, control: control}
}

// SavedPrefix starts every error whose config was written but whose reload failed; the UI keys on it.
const SavedPrefix = "saved, but "

// reload applies the saved config and marks reload failures as such.
func (s *ConfigsService) reload() error {
	if err := s.control.Reload(); err != nil {
		return fmt.Errorf("%s%w", SavedPrefix, err)
	}
	return nil
}

// modify applies fn to the stored config, then validates, saves and reloads.
func (s *ConfigsService) modify(fn func(conf *settings.Settings) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.store.Update(func(conf *settings.Settings) error {
		if err := fn(conf); err != nil {
			return err
		}
		return s.control.Check(conf)
	})
	if err != nil {
		return err
	}
	return s.reload()
}

// saveLocked validates, saves and reloads conf; s.mu must be held.
func (s *ConfigsService) saveLocked(conf *settings.Settings) error {
	if err := s.control.Check(conf); err != nil {
		return err
	}
	if err := s.store.Save(conf); err != nil {
		return err
	}
	return s.reload()
}

// Update the Config
// #route:"PUT /"#
func (s *ConfigsService) Update(conf *settings.Settings) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(conf)
}

// Get the Config
// #route:"GET /"#
func (s *ConfigsService) Get() (conf *settings.Settings, err error) {
	return s.store.Load()
}

// Status of the running proxy
// #route:"GET /status"#
func (s *ConfigsService) Status() (status *appapi.Status, err error) {
	st := s.control.Status()
	return &st, nil
}

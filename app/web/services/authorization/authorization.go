package authorization

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/privileged"
)

// changeTimeout bounds installing or removing the service, the administrator prompt it may wait for included; the web
// UI waits a little longer (api.ts, PRIVILEGED_TIMEOUT_MS), for this answer.
const changeTimeout = 5 * time.Minute

// Manager is the privileged service of this machine; System is the real one.
type Manager interface {
	Status() privileged.State
	Install(ctx context.Context) error
	Remove(ctx context.Context) error
}

// system manages the privileged service of this machine through package privileged.
type system struct{}

func (system) Status() privileged.State          { return privileged.Status() }
func (system) Install(ctx context.Context) error { return privileged.Install(ctx) }
func (system) Remove(ctx context.Context) error  { return privileged.Remove(ctx) }

// System is the Manager of the privileged service of this machine.
var System Manager = system{}

// PrivilegedService shows the privileged service, which keeps the administrator authorization of the TUN and TPROXY
// entries across restarts, and installs or removes it
// #path:"/privileged/"#
type PrivilegedService struct {
	store   *config.Store
	manager Manager
	mu      sync.Mutex
}

// NewPrivilegedService returns the service that keeps the setting in the config in store and has manager install
// or remove the privileged service.
func NewPrivilegedService(store *config.Store, manager Manager) *PrivilegedService {
	return &PrivilegedService{store: store, manager: manager}
}

// Status is what the web UI shows of the privileged service.
type Status struct {
	// Supported tells whether this system has the service.
	Supported bool `json:"supported"`
	// Elevated tells whether JumpWay has administrator privileges itself, and needs no service.
	Elevated bool `json:"elevated"`
	// Keep is the saved setting: whether JumpWay keeps the service installed.
	Keep bool `json:"keep"`
	// Installed tells whether the service is installed.
	Installed bool `json:"installed"`
	// Listening tells whether the service starts helpers when asked: it answers, or, as it runs only while a helper
	// does, the service manager or JumpWay can start it.
	Listening bool `json:"listening"`
}

// Setting is whether JumpWay keeps the privileged service installed.
type Setting struct {
	Keep bool `json:"keep"`
}

// status combines the saved setting with what manager reports.
func (s *PrivilegedService) status() (*Status, error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	st := s.manager.Status()
	return &Status{
		Supported: st.Supported,
		Elevated:  st.Elevated,
		Keep:      conf.KeepPrivilegedService(),
		Installed: st.Installed,
		Listening: st.Ready,
	}, nil
}

// Get whether the privileged service is kept, installed and listening
// #route:"GET /"#
func (s *PrivilegedService) Get() (status *Status, err error) {
	return s.status()
}

// errUnchanged has Update leave config.yaml as it is when it already says the setting.
var errUnchanged = errors.New("unchanged")

// Update saves whether JumpWay keeps the privileged service installed, then installs or removes it to match, which
// may put up the administrator prompt
// #route:"PUT /"#
func (s *PrivilegedService) Update(setting *Setting) (status *Status, err error) {
	if setting == nil {
		return nil, errors.New("setting is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.manager.Status().Supported {
		return nil, errors.New("this system has no privileged service")
	}
	saveErr := s.store.Update(func(conf *config.Config) error {
		if conf.KeepPrivilegedService() == setting.Keep {
			return errUnchanged
		}
		keep := setting.Keep
		// Absent is the default, keeping it.
		if keep {
			conf.PrivilegedService = nil
		} else {
			conf.PrivilegedService = &keep
		}
		return nil
	})
	if saveErr != nil && !errors.Is(saveErr, errUnchanged) {
		return nil, saveErr
	}
	ctx, cancel := context.WithTimeout(context.Background(), changeTimeout)
	defer cancel()
	installed := s.manager.Status().Installed
	switch {
	case !setting.Keep && installed:
		err = s.manager.Remove(ctx)
	case setting.Keep && !installed:
		err = s.manager.Install(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("%s%w", configs.SavedPrefix, err)
	}
	return s.status()
}

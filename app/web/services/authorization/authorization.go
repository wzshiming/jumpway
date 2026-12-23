package authorization

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/wzshiming/jumpway/privileged"
	"github.com/wzshiming/jumpway/settings"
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

// PrivilegedService shows the privileged service, which runs the transparent proxy with administrator privileges, and
// installs or removes it
// #path:"/privileged/"#
type PrivilegedService struct {
	store   *settings.Store
	manager Manager
	mu      sync.Mutex
}

// NewPrivilegedService returns the service that has manager install or remove the privileged service, as the config in
// store allows.
func NewPrivilegedService(store *settings.Store, manager Manager) *PrivilegedService {
	return &PrivilegedService{store: store, manager: manager}
}

// Status is what the web UI shows of the privileged service.
type Status struct {
	// Supported tells whether this system has the service.
	Supported bool `json:"supported"`
	// Elevated tells whether JumpWay has administrator privileges itself, and needs no service.
	Elevated bool `json:"elevated"`
	// Installed tells whether the service is installed.
	Installed bool `json:"installed"`
	// Listening tells whether the service runs the transparent proxy when asked: it answers, or, as it runs only while
	// that is on, the service manager or JumpWay can start it.
	Listening bool `json:"listening"`
}

// Setting is whether the privileged service is to be installed.
type Setting struct {
	Installed bool `json:"installed"`
}

func (s *PrivilegedService) status() *Status {
	st := s.manager.Status()
	return &Status{Supported: st.Supported, Elevated: st.Elevated, Installed: st.Installed, Listening: st.Ready}
}

// Get whether the privileged service is installed and listening
// #route:"GET /"#
func (s *PrivilegedService) Get() (status *Status, err error) {
	return s.status(), nil
}

// errInUse refuses to remove the service from under the rules, which it runs then.
var errInUse = errors.New("the privileged service runs the transparent proxy: turn that off first")

// Update installs the privileged service, or removes it, which is refused while the transparent proxy is on; either may
// put up the administrator prompt
// #route:"PUT /"#
func (s *PrivilegedService) Update(setting *Setting) (status *Status, err error) {
	if setting == nil {
		return nil, errors.New("setting is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.manager.Status()
	if !st.Supported {
		return nil, errors.New("this system has no privileged service")
	}
	if setting.Installed == st.Installed {
		return s.status(), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), changeTimeout)
	defer cancel()
	if setting.Installed {
		err = s.manager.Install(ctx)
	} else {
		conf, loadErr := s.store.Load()
		if loadErr != nil {
			return nil, loadErr
		}
		if conf.Capture.Rule != "" && !st.Elevated {
			return nil, errInUse
		}
		err = s.manager.Remove(ctx)
	}
	if err != nil {
		return nil, err
	}
	return s.status(), nil
}

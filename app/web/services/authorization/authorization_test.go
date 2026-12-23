package authorization

import (
	"context"
	"errors"
	"testing"

	"github.com/wzshiming/jumpway/privileged"
	"github.com/wzshiming/jumpway/settings"
)

// fakeManager is a privileged service that installs and removes in memory.
type fakeManager struct {
	state             privileged.State
	installs, removes int
	err               error
}

func (f *fakeManager) Status() privileged.State { return f.state }

func (f *fakeManager) Install(context.Context) error {
	f.installs++
	if f.err != nil {
		return f.err
	}
	f.state.Installed, f.state.Ready = true, true
	return nil
}

func (f *fakeManager) Remove(context.Context) error {
	f.removes++
	if f.err != nil {
		return f.err
	}
	f.state.Installed, f.state.Ready = false, false
	return nil
}

func newService(t *testing.T, manager *fakeManager) (*PrivilegedService, *settings.Store) {
	t.Helper()
	store := settings.NewStore(t.TempDir())
	if err := store.Init(); err != nil {
		t.Fatal(err)
	}
	return NewPrivilegedService(store, manager), store
}

func TestGetReportsTheService(t *testing.T) {
	m := &fakeManager{state: privileged.State{Supported: true, Installed: true, Ready: true}}
	s, _ := newService(t, m)
	st, err := s.Get()
	if err != nil {
		t.Fatal(err)
	}
	if want := (Status{Supported: true, Installed: true, Listening: true}); *st != want {
		t.Errorf("Get = %+v, want %+v", *st, want)
	}
}

func TestUpdateInstallsAndRemovesTheService(t *testing.T) {
	m := &fakeManager{state: privileged.State{Supported: true}}
	s, _ := newService(t, m)
	for range 2 {
		if st, err := s.Update(&Setting{Installed: true}); err != nil || !st.Installed || m.installs != 1 {
			t.Fatalf("Update on = %+v, %v after %d installs; want one", st, err, m.installs)
		}
	}
	for range 2 {
		if st, err := s.Update(&Setting{Installed: false}); err != nil || st.Installed || m.removes != 1 {
			t.Fatalf("Update off = %+v, %v after %d removes; want one", st, err, m.removes)
		}
	}
	m.err = errors.New("administrator privileges denied")
	if _, err := s.Update(&Setting{Installed: true}); !errors.Is(err, m.err) {
		t.Errorf("Update = %v, want %v", err, m.err)
	}
}

func TestUpdateLeavesTheServiceToTheTransparentProxy(t *testing.T) {
	m := &fakeManager{state: privileged.State{Supported: true, Installed: true, Ready: true}}
	s, store := newService(t, m)
	if err := store.Update(func(conf *settings.Settings) error {
		conf.Capture.Rule = conf.Rules[0].Name
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(&Setting{Installed: false}); err == nil || m.removes != 0 {
		t.Errorf("Update off = %v after %d removes, want it refused while the transparent proxy is on", err, m.removes)
	}
	// One with the privileges itself runs it without the service.
	m.state.Elevated = true
	if _, err := s.Update(&Setting{Installed: false}); err != nil || m.removes != 1 {
		t.Errorf("Update off = %v after %d removes", err, m.removes)
	}
}

func TestUpdateRefusesWhereThereIsNoService(t *testing.T) {
	m := &fakeManager{}
	s, _ := newService(t, m)
	if _, err := s.Update(&Setting{Installed: true}); err == nil {
		t.Error("Update succeeded on a system without the service")
	}
	if _, err := s.Update(nil); err == nil {
		t.Error("Update(nil) succeeded")
	}
}

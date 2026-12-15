package authorization

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/privileged"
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
	f.state.Installed, f.state.Listening = true, true
	return nil
}

func (f *fakeManager) Remove(context.Context) error {
	f.removes++
	if f.err != nil {
		return f.err
	}
	f.state.Installed, f.state.Listening = false, false
	return nil
}

func newService(t *testing.T, manager *fakeManager) (*PrivilegedService, *config.Store) {
	t.Helper()
	store := config.NewStore(t.TempDir())
	if err := store.Init(); err != nil {
		t.Fatal(err)
	}
	return NewPrivilegedService(store, manager), store
}

func TestGetReportsTheServiceAndTheSetting(t *testing.T) {
	m := &fakeManager{state: privileged.State{Supported: true, Installed: true, Listening: true}}
	s, _ := newService(t, m)
	st, err := s.Get()
	if err != nil {
		t.Fatal(err)
	}
	if want := (Status{Supported: true, Keep: true, Installed: true, Listening: true}); *st != want {
		t.Errorf("Get = %+v, want %+v", *st, want)
	}
}

func TestUpdateOffRemovesTheServiceAndSavesTheSetting(t *testing.T) {
	m := &fakeManager{state: privileged.State{Supported: true, Installed: true, Listening: true}}
	s, store := newService(t, m)
	st, err := s.Update(&Setting{Keep: false})
	if err != nil {
		t.Fatal(err)
	}
	if m.removes != 1 || st.Installed || st.Keep {
		t.Errorf("removes = %d, status = %+v; want the service removed and not kept", m.removes, *st)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.KeepPrivilegedService() {
		t.Error("the config still keeps the service")
	}
	// Off again removes nothing more.
	if _, err := s.Update(&Setting{Keep: false}); err != nil || m.removes != 1 {
		t.Errorf("Update off again = %v, removes = %d; want nothing more", err, m.removes)
	}
}

func TestUpdateOnInstallsTheServiceAndClearsTheSetting(t *testing.T) {
	m := &fakeManager{state: privileged.State{Supported: true}}
	s, store := newService(t, m)
	if _, err := s.Update(&Setting{Keep: false}); err != nil {
		t.Fatal(err)
	}
	st, err := s.Update(&Setting{Keep: true})
	if err != nil {
		t.Fatal(err)
	}
	if m.installs != 1 || !st.Installed || !st.Keep {
		t.Errorf("installs = %d, status = %+v; want the service installed and kept", m.installs, *st)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.PrivilegedService != nil {
		t.Errorf("privileged_service = %v, want absent, the default", *conf.PrivilegedService)
	}
}

func TestUpdateSaysTheSettingWasSavedWhenTheChangeFailed(t *testing.T) {
	m := &fakeManager{state: privileged.State{Supported: true, Installed: true}, err: errors.New("administrator privileges denied")}
	s, store := newService(t, m)
	_, err := s.Update(&Setting{Keep: false})
	if err == nil || !strings.HasPrefix(err.Error(), configs.SavedPrefix) {
		t.Fatalf("Update = %v, want an error that starts with %q", err, configs.SavedPrefix)
	}
	conf, _ := store.Load()
	if conf.KeepPrivilegedService() {
		t.Error("the setting was not saved")
	}
}

func TestUpdateRefusesWhereThereIsNoService(t *testing.T) {
	m := &fakeManager{}
	s, _ := newService(t, m)
	if _, err := s.Update(&Setting{Keep: false}); err == nil {
		t.Error("Update succeeded on a system without the service")
	}
	if _, err := s.Update(nil); err == nil {
		t.Error("Update(nil) succeeded")
	}
}

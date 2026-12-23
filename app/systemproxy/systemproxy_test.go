package systemproxy

import (
	"errors"
	"reflect"
	"testing"

	"github.com/wzshiming/sysproxy"
)

// fake is a System that has settings, unless reading them fails with getErr.
type fake struct {
	settings       sysproxy.Settings
	getErr, setErr error
	sets           int
	off            []sysproxy.Settings
}

func (f *fake) Get() (sysproxy.Settings, error) { return f.settings, f.getErr }

func (f *fake) Set(s sysproxy.Settings) error {
	if f.setErr == nil {
		f.settings, f.sets = s, f.sets+1
	}
	return f.setErr
}

func (f *fake) Each(s sysproxy.Settings, off bool) error {
	if off {
		f.off = append(f.off, s)
	}
	return nil
}

func TestPutBackLeavesWhatOthersChanged(t *testing.T) {
	const at, other = "127.0.0.1:1087", "other.example:3128"
	saved := sysproxy.Settings{HTTP: "proxy.example:3128", PAC: "http://wpad/p.pac", NoProxy: []string{"a.example"}}
	// As a desktop tells it that has one of the proxies and the PAC in effect.
	ours := sysproxy.Settings{HTTP: at, HTTPS: at, NoProxy: []string{"localhost"}}
	for _, tc := range []struct {
		name      string
		left      Left
		now, want sysproxy.Settings
		sets      int
	}{
		{"nothing changed", Left{Saved: &saved, Now: &ours}, ours, saved, 1},
		{"one proxy changed", Left{Saved: &saved, Now: &ours}, sysproxy.Settings{HTTP: other, HTTPS: at, NoProxy: []string{"b.example"}},
			sysproxy.Settings{HTTP: other, PAC: saved.PAC, NoProxy: []string{"b.example"}}, 1},
		{"turned off", Left{Saved: &saved, Now: &ours}, sysproxy.Settings{NoProxy: []string{"localhost"}}, sysproxy.Settings{NoProxy: []string{"localhost"}}, 0},
		{"another PAC", Left{Saved: &saved, Now: &ours}, sysproxy.Settings{PAC: "http://other/p.pac"}, sysproxy.Settings{PAC: "http://other/p.pac"}, 0},
		{"put back by another", Left{Saved: &saved, Now: &ours}, saved, saved, 0},
		{"told nothing once set", Left{Address: at, Saved: &saved}, sysproxy.Settings{HTTP: at, HTTPS: other}, sysproxy.Settings{HTTP: saved.HTTP, HTTPS: other, PAC: saved.PAC, NoProxy: saved.NoProxy}, 1},
		{"set one by one", Left{Set: &sysproxy.Settings{HTTP: at, HTTPS: at}}, sysproxy.Settings{HTTP: at, HTTPS: other}, sysproxy.Settings{HTTPS: other}, 1},
	} {
		dir, system := t.TempDir(), &fake{settings: tc.now}
		if err := Write(dir, tc.left); err != nil {
			t.Fatal(err)
		}
		// The second finds nothing to do.
		for range 2 {
			if err := PutBack(dir, system); err != nil {
				t.Errorf("%s: %v", tc.name, err)
			}
		}
		if !reflect.DeepEqual(system.settings, tc.want) || system.sets != tc.sets {
			t.Errorf("%s: %+v after %d changes, want %+v after %d", tc.name, system.settings, system.sets, tc.want, tc.sets)
		}
		if _, on, err := Read(dir); on || err != nil {
			t.Errorf("%s: on %v, %v once put back", tc.name, on, err)
		}
	}
}

func TestPutBackIsTriedAgain(t *testing.T) {
	dir, failure := t.TempDir(), errors.New("no session bus")
	set := sysproxy.Settings{HTTP: "127.0.0.1:1087"}
	if err := Write(dir, Left{Saved: &sysproxy.Settings{}, Now: &set}); err != nil {
		t.Fatal(err)
	}
	for _, system := range []*fake{{getErr: failure}, {settings: set, setErr: failure}} {
		if err := PutBack(dir, system); !errors.Is(err, failure) {
			t.Errorf("PutBack = %v", err)
		}
		if _, on, _ := Read(dir); !on {
			t.Fatal("it is forgotten though it failed")
		}
	}
	// One whose settings could never be read has turned off what was turned on.
	if err := Write(dir, Left{Set: &set}); err != nil {
		t.Fatal(err)
	}
	system := &fake{getErr: failure}
	if err := PutBack(dir, system); err != nil || !reflect.DeepEqual(system.off, []sysproxy.Settings{set}) {
		t.Errorf("PutBack = %v, turned off %+v", err, system.off)
	}
}

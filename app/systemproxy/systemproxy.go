// Package systemproxy keeps, in the config directory, what JumpWay set the system proxy to and what the system had before,
// for whoever is left once the rules stop for good to put it back: the app, the runtime that runs without it, or
// `jumpway stop`.
package systemproxy

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/wzshiming/sysproxy"

	"github.com/wzshiming/jumpway/atomicfile"
	"github.com/wzshiming/jumpway/settings"
)

// System reads and writes the proxy settings of the system, as package sysproxy does.
type System interface {
	Get() (sysproxy.Settings, error)
	Set(sysproxy.Settings) error
	// Each turns on, or off when off is true, the settings of s one by one, the proxies, the bypass list, the PAC
	// and the automatic detection that s has, for a system whose settings could not be read.
	Each(s sysproxy.Settings, off bool) error
}

// file is the file of the config directory that holds a Left while the system proxy is on.
const file = "system-proxy.json"

// Left is what has to be known of the system proxy while it is on: the rule it points at, for the next run of the app, and
// what to put back.
type Left struct {
	Rule    string `json:"rule"`
	Address string `json:"address"`
	// Settings are those it was set by, which count until the next run loads its own.
	Settings settings.SystemProxy `json:"settings"`
	// Saved are the settings the system had, nil when they could not be read; Set is then what was turned on.
	Saved *sysproxy.Settings `json:"saved,omitempty"`
	Set   *sysproxy.Settings `json:"set,omitempty"`
	// Now are the settings of the system as it told them once JumpWay had changed them, nil when it did not.
	Now *sysproxy.Settings `json:"now,omitempty"`
}

// Read is what the config directory dir holds, and whether it holds any: the system proxy is on.
func Read(dir string) (left Left, on bool, err error) {
	data, err := atomicfile.Read(filepath.Join(dir, file))
	if errors.Is(err, fs.ErrNotExist) {
		return Left{}, false, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &left)
	}
	if err != nil {
		return Left{}, false, err
	}
	return left, true, nil
}

// Write has the config directory dir hold left.
func Write(dir string, left Left) error {
	data, err := json.Marshal(left)
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(dir, file), data, 0o600)
}

// Forget is for a system proxy that is off.
func Forget(dir string) error {
	if err := atomicfile.Remove(filepath.Join(dir, file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// PutBack puts back what system had before JumpWay turned the system proxy on, as the config directory dir tells, but for
// what was changed since by somebody else, and forgets it. Where that fails it is there for the next one to try.
func PutBack(dir string, system System) error {
	left, on, err := Read(dir)
	if err != nil || !on {
		return err
	}
	now, err := system.Get()
	switch {
	case err == nil:
		if before, changed := left.before(now); changed {
			err = system.Set(before)
		}
	case left.Set != nil:
		// It could not be read then either.
		err = system.Each(*left.Set, true)
	}
	if err != nil {
		return err
	}
	return Forget(dir)
}

// before is now, the settings of the system, with those that still are as JumpWay left them as they were before, and
// whether that is a change: it is none once nothing points at JumpWay any more.
func (l Left) before(now sysproxy.Settings) (sysproxy.Settings, bool) {
	saved := sysproxy.Settings{}
	if l.Saved != nil {
		saved = *l.Saved
	}
	set := cmp.Or(l.Now, l.Set, &sysproxy.Settings{HTTP: l.Address, HTTPS: l.Address, SOCKS: l.Address, FTP: l.Address})
	before, ours := now, false
	for _, field := range []struct {
		before     *string
		set, saved string
	}{
		{&before.HTTP, set.HTTP, saved.HTTP}, {&before.HTTPS, set.HTTPS, saved.HTTPS},
		{&before.SOCKS, set.SOCKS, saved.SOCKS}, {&before.FTP, set.FTP, saved.FTP}, {&before.PAC, set.PAC, saved.PAC},
	} {
		if *field.before == field.set {
			ours = ours || field.set != "" && field.set != field.saved
			*field.before = field.saved
		}
	}
	if slices.Equal(now.NoProxy, set.NoProxy) {
		before.NoProxy = saved.NoProxy
	}
	if now.AutoDetect == set.AutoDetect {
		before.AutoDetect = saved.AutoDetect
	}
	return before, ours && !reflect.DeepEqual(before, now)
}

// OS is the System this program runs on.
type OS struct{}

// Get implements System.
func (OS) Get() (sysproxy.Settings, error) { return sysproxy.Get() }

// Set implements System.
func (OS) Set(s sysproxy.Settings) error { return sysproxy.Set(s) }

// Each implements System.
func (OS) Each(s sysproxy.Settings, off bool) error {
	var errs []error
	step := func(set bool, on func() error, offFn func() error) {
		if !set {
			return
		}
		fn := on
		if off {
			fn = offFn
		}
		if err := fn(); err != nil {
			errs = append(errs, err)
		}
	}
	address := func(on func(string) error, value string) func() error { return func() error { return on(value) } }
	// In the order of sysproxy.Set: on Linux, which has one of them in effect, the proxies win over the PAC, which
	// wins over the automatic detection.
	step(s.AutoDetect, sysproxy.OnAutoDetect, sysproxy.OffAutoDetect)
	step(s.PAC != "", address(sysproxy.OnPAC, s.PAC), sysproxy.OffPAC)
	step(s.HTTPS != "", address(sysproxy.OnHTTPS, s.HTTPS), sysproxy.OffHTTPS)
	step(s.HTTP != "", address(sysproxy.OnHTTP, s.HTTP), sysproxy.OffHTTP)
	step(s.SOCKS != "", address(sysproxy.OnSOCKS, s.SOCKS), sysproxy.OffSOCKS)
	step(s.FTP != "", address(sysproxy.OnFTP, s.FTP), sysproxy.OffFTP)
	step(s.NoProxy != nil, func() error { return sysproxy.OnNoProxy(s.NoProxy) }, sysproxy.OffNoProxy)
	return errors.Join(errs...)
}

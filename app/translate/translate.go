// Package translate makes the configuration of the runtime, which is that of package bored, of the settings, and tells what
// the runtime names after it in the names of the settings. It asks neither the network nor the system: it reads only what
// Options hands it.
package translate

import (
	"fmt"
	"slices"
	"time"

	boredconfig "github.com/wzshiming/bored/config"
	"gopkg.in/yaml.v3"

	"github.com/wzshiming/jumpway/settings/config"
)

// Options are what Config needs beside the settings.
type Options struct {
	// ConfigDir is the directory the relative files of the settings are resolved against, and Home that of the user, for ~;
	// without Home, what is below ~ is written as it is.
	ConfigDir string
	Home      string
	// Getenv reads the environment, for no_proxy.from_env.
	Getenv func(string) string
	// API and Metrics are where the runtime serves its REST API and its metrics, as host:port or unix://PATH; it does not when empty.
	API     string
	Metrics string
	// WithoutCapture leaves the TUN and the TPROXY entries off whatever the settings say.
	WithoutCapture bool
	// Probes, unless nil, has the runtime serve the proxies the latency and leak tests go through.
	Probes *Probes
}

// Probes are the proxies of the tests.
type Probes struct {
	Username, Password string
	// UDP writes udp.mode proxy when the settings leave it empty.
	UDP bool
	// Disabled are the disabled rules that a test goes through. The others have no proxy: their ways would have the
	// runtime download the databases they ask for.
	Disabled map[string]bool
}

// translator makes out of conf, section by section.
type translator struct {
	Options
	conf  *config.Config
	names *Names
	out   *boredconfig.Config
	// reached are the rules whose ways are written, see reachedRules, and unwritten the ways of the others.
	reached   map[string]bool
	unwritten []boredconfig.Way
	// offProxies are the disabled proxies, which are only checked.
	offProxies []boredconfig.Proxy
	// draft has routes converted for a trace, not for the file.
	draft bool
	// err is the first problem found.
	err error
}

// Config converts conf, which is valid and has its SSH nodes loaded. An error names the field of the settings.
func Config(conf *config.Config, o Options) (*boredconfig.Config, *Names, error) {
	var tested map[string]bool
	if o.Probes != nil {
		tested = o.Probes.Disabled
	}
	t := &translator{Options: o, conf: conf, names: newNames(conf), out: boredconfig.Default(), reached: reachedRules(conf, tested)}
	t.nodes()
	t.rules()
	t.dns()
	t.capture()
	t.lists()
	t.geoip()
	t.noProxy()
	t.udp()
	t.endpoints()
	t.probes()
	t.checkUnwritten()
	if t.err != nil {
		return nil, nil, t.err
	}
	return t.out, t.names, nil
}

// Marshal is the text of the file, with a first line that tells it is generated, and serial, another for each write.
func Marshal(conf *boredconfig.Config, serial uint64) ([]byte, error) {
	data, err := yaml.Marshal(conf)
	if err != nil {
		return nil, err
	}
	return append(fmt.Appendf(nil, "# Written by JumpWay from its settings, change those instead. Serial %d.\n", serial), data...), nil
}

// fail keeps the first problem found.
func (t *translator) fail(format string, args ...any) {
	if t.err == nil {
		t.err = fmt.Errorf(format, args...)
	}
}

// way is the way of rule, the value of field; empty for none.
func (t *translator) way(field, rule string) string {
	way := t.names.WayOf(rule)
	if rule != "" && way == "" {
		t.fail("%s %q is not a rule with a way", field, rule)
	}
	return way
}

// duration parses text, the value of field; an empty one is 0.
func (t *translator) duration(field, text string) boredconfig.Duration {
	if text == "" {
		return 0
	}
	d, err := time.ParseDuration(text)
	if err != nil {
		t.fail("%s %q is not a duration such as \"24h\"", field, text)
	}
	return boredconfig.Duration(d)
}

// seconds is a number of seconds of the settings.
func seconds(n uint32) boredconfig.Duration {
	return boredconfig.Duration(time.Duration(n) * time.Second)
}

func (t *translator) udp() {
	udp := t.conf.UDP
	t.out.UDP.Mode, t.out.UDP.NAT = udp.Mode, udp.NAT
	if udp.Idle != 0 {
		t.out.UDP.Idle = seconds(udp.Idle)
	}
	if t.Probes != nil && t.Probes.UDP && udp.Mode == "" {
		t.out.UDP.Mode = boredconfig.UDPModeProxy
	}
}

func (t *translator) endpoints() {
	t.out.Admin.Metrics.Listen = boredconfig.Address(t.Metrics)
	if t.API != "" {
		t.out.Admin.API.Listen, t.out.Admin.API.Endpoints = boredconfig.Address(t.API), slices.Clone(boredconfig.AllEndpoints)
	}
}

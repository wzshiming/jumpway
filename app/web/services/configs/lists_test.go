package configs

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"

	"github.com/wzshiming/jumpway/app/lists"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// routing is the answer of GetRouting.
func routing(t *testing.T) *Routing {
	t.Helper()
	got, err := (&ConfigsService{store: settings.NewStore(t.TempDir())}).GetRouting()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// matching is a configuration of the runtime with a route by the values of kind.
func matching(kind string, values ...string) *boredconfig.Config {
	conf := boredconfig.Default()
	conf.Lists = []boredconfig.List{{Name: "ads", Entries: []string{"ads.example.com"}}}
	conf.Ways = []boredconfig.Way{{Name: "office", Routes: []boredconfig.Route{{
		Match: boredconfig.Match{Kinds: map[string][]string{kind: values}}, Action: "direct",
	}}}}
	return conf
}

// listing is a configuration of the runtime with a list of a file in format.
func listing(format string, options map[string][]string) *boredconfig.Config {
	conf := boredconfig.Default()
	conf.Lists = []boredconfig.List{{Name: "ads", Sources: []boredconfig.Source{{File: "./ads", Format: format, Options: options}}}}
	return conf
}

// refusal is what the runtime tells of conf, which it must refuse.
func refusal(t *testing.T, conf *boredconfig.Config) string {
	t.Helper()
	err := bored.Validate(conf)
	if err == nil {
		t.Fatal("the runtime takes a name of nothing")
	}
	return err.Error()
}

// The runtime tells the kinds it knows only when it refuses another: those offered are the same, with values it takes.
func TestKindsAreThoseOfTheRuntime(t *testing.T) {
	written := map[string]string{
		"asn": "13335", "domain": "*.example.com", "ip": "203.0.113.0/24", "list": "ads", "port": "8000-8999",
		"process": "curl", "source": "192.168.1.0/24",
	}
	var names []string
	for _, kind := range routing(t).Kinds {
		names = append(names, kind.Name)
		values := kind.Values
		if len(values) == 0 {
			if written[kind.Name] == "" {
				t.Errorf("%s has neither values to choose from nor one in this test", kind.Name)
			}
			values = []string{written[kind.Name]}
		}
		if err := bored.Validate(matching(kind.Name, values...)); err != nil {
			t.Errorf("the runtime refuses the values of %s: %v", kind.Name, err)
		}
	}
	if got, want := refusal(t, matching("nope", "x")), fmt.Sprint(names); !strings.HasSuffix(got, want) {
		t.Errorf("the runtime knows other kinds than %s: %s", want, got)
	}
}

func TestFormatsAreThoseOfTheRuntime(t *testing.T) {
	values := map[string]string{"attribute": "ads", "behavior": "domain", "code": "cn"}
	answer := routing(t)
	var names []string
	for _, format := range answer.Formats {
		names = append(names, format.Name)
		options := map[string][]string{}
		for _, name := range format.Options {
			options[name] = []string{values[name]}
		}
		// Auto takes the options of any format, but not those of several at once.
		for _, name := range []string{format.Name, lists.FormatAuto} {
			if format.Name == lists.FormatAuto {
				options = nil
			}
			if err := bored.Validate(listing(name, options)); err != nil {
				t.Errorf("the runtime refuses the format %s with the options %v of %s: %v", name, options, format.Name, err)
			}
		}
		for name, value := range values {
			if slices.Contains(format.Options, name) {
				continue
			}
			if said := refusal(t, listing(format.Name, map[string][]string{name: {value}})); !strings.Contains(said, "is unknown") {
				t.Errorf("the option %s of the format %s is not offered, but the runtime says %s", name, format.Name, said)
			}
		}
	}
	if got, want := refusal(t, listing("nope", nil)), strings.Join(names, ", "); !strings.HasSuffix(got, " "+want) {
		t.Errorf("the runtime knows other formats than %s: %s", want, got)
	}
	if !slices.Contains(names, answer.DefaultFormat) || answer.DefaultFormat != lists.FormatAuto {
		t.Errorf("the default format is %q", answer.DefaultFormat)
	}
}

// The other values of the answer, which the runtime has of its own.
func TestRoutingDefaults(t *testing.T) {
	got := routing(t)
	if got.DefaultUpdateInterval != "24h0m0s" || got.MinUpdateInterval != "1h0m0s" || config.MinUpdateInterval != boredconfig.MinDownloadInterval {
		t.Errorf("the lists are downloaded every %s, at least every %s; the runtime takes %s", got.DefaultUpdateInterval, got.MinUpdateInterval, boredconfig.MinDownloadInterval)
	}
	for _, action := range got.Actions {
		conf := matching("network", "tcp")
		conf.Ways[0].Routes[0].Action = action
		if err := bored.Validate(conf); err != nil {
			t.Errorf("the runtime refuses the action %s: %v", action, err)
		}
	}
}

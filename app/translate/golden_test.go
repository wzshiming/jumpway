package translate

import (
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/wzshiming/bored"
	"gopkg.in/yaml.v3"

	"github.com/wzshiming/jumpway/settings/config"
)

var update = flag.Bool("update", false, "write the golden files")

var testOptions = Options{
	ConfigDir: "/etc/jumpway", Home: "/home/me", API: "unix:///run/api.sock", Metrics: "127.0.0.1:11089",
	Getenv: func(name string) string {
		return map[string]string{"NO_PROXY": "localhost, .corp.example,,", "no_proxy": "192.0.2.1"}[name]
	},
}

// slashed is text with the paths of Windows, and its name of the TUN, as those of other systems.
func slashed(text string) string {
	if runtime.GOOS != "windows" {
		return text
	}
	return strings.NewReplacer(`\`, "/", "%5C", "/", "name: "+TUNName("windows"), "name: "+TUNName("linux")).Replace(text)
}

// settings are the valid settings of text.
func settings(t *testing.T, text string) *config.Config {
	t.Helper()
	conf := &config.Config{}
	if err := yaml.Unmarshal([]byte(text), conf); err != nil {
		t.Fatal(err)
	}
	if err := config.Validate(conf); err != nil {
		t.Fatal(err)
	}
	return conf
}

// TestGolden compares what each file of settings is translated to, but for the sections that are as those of empty
// settings, which empty.golden.yaml holds.
func TestGolden(t *testing.T) {
	empty, _, err := Config(&config.Config{}, testOptions)
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("testdata/golden/*.in.yaml")
	if len(files) == 0 {
		t.Fatal("no settings")
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".in.yaml")
		t.Run(name, func(t *testing.T) {
			text, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			conf := settings(t, string(text))
			before, _ := yaml.Marshal(conf)
			options := testOptions
			if name == "probes" {
				options.Probes = &Probes{Username: "u", Password: "p", UDP: true, Disabled: map[string]bool{"home": true}}
			}
			out, _, err := Config(conf, options)
			if err != nil {
				t.Fatal(err)
			}
			if after, _ := yaml.Marshal(conf); string(after) != string(before) {
				t.Errorf("the settings became\n%s", after)
			}
			if err := bored.Validate(out); err != nil {
				t.Error(err)
			}
			if name != "empty" {
				sections, same := reflect.ValueOf(out).Elem(), reflect.ValueOf(empty).Elem()
				for i := range sections.NumField() {
					if reflect.DeepEqual(sections.Field(i).Interface(), same.Field(i).Interface()) {
						sections.Field(i).SetZero()
					}
				}
			}
			got, err := Marshal(out, 7)
			if err != nil {
				t.Fatal(err)
			}
			golden := strings.TrimSuffix(file, ".in.yaml") + ".golden.yaml"
			if *update {
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if want, _ := os.ReadFile(golden); slashed(string(got)) != slashed(string(want)) {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}

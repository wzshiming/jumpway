package translate

import (
	"bytes"
	"errors"
	"io"
	"os"
	"reflect"
	"testing"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"gopkg.in/yaml.v3"

	"github.com/wzshiming/jumpway/settings/config"
)

// refused are what the settings leave to the check of bored, as their errors name it.
var refused = []string{
	`lists[0]: entries[1] "not a domain" is no address, CIDR or domain`,
	`lists[0]: sources[0] format geosite: option code is required: the lists of the file to take, as cn`,
	`rules[0].forward.routes[0].match.geoip: "china" is no country code of two letters, as cn, nor "private"`,
}

// TestAccepted has bored take what the settings accept, once translated, written and read.
func TestAccepted(t *testing.T) {
	data, err := os.ReadFile("testdata/accepted.yaml")
	if err != nil {
		t.Fatal(err)
	}
	told := map[string]bool{}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	for i := 0; ; i++ {
		var conf config.Config
		if err := decoder.Decode(&conf); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		text, _ := yaml.Marshal(conf)
		if err := config.Validate(&conf); err != nil {
			t.Errorf("%d: the settings refuse %v\n%s", i, err, text)
			continue
		}
		out, names, err := Config(&conf, Options{ConfigDir: "/etc/jumpway", Home: "/home/me", Getenv: os.Getenv, Probes: &Probes{Username: "a", Password: "b"}})
		if err != nil {
			t.Errorf("%d: %v\n%s", i, err, text)
			continue
		}
		written, err := Marshal(out, uint64(i))
		if err != nil {
			t.Fatal(err)
		}
		read, err := boredconfig.Parse(written)
		if err != nil || !reflect.DeepEqual(read, out) {
			t.Errorf("%d: read %+v, %v, want %+v", i, read, err, out)
		}
		if err := bored.Validate(out); err != nil {
			told[names.Error(err.Error())] = true
		}
	}
	if want := map[string]bool{refused[0]: true, refused[1]: true, refused[2]: true}; !reflect.DeepEqual(told, want) {
		t.Errorf("refused %v, want %v", told, want)
	}
}

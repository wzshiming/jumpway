package supervisor

import (
	"path/filepath"

	boredconfig "github.com/wzshiming/bored/config"
	"gopkg.in/yaml.v3"

	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings/config"
)

// settingsFile is, beside the task, the settings the runtime took last, by which the next run of the app shows the runtime
// it takes up, whatever became of the settings since. The app alone reads it: the runtime goes by the generated
// configuration.
const settingsFile = "settings.yaml"

// applied is what settingsFile holds.
type applied struct {
	// Generated is the hash of the configuration that was generated of Settings, see hashOf.
	Generated string         `yaml:"generated"`
	Settings  *config.Config `yaml:"settings"`
}

// keepApplied keeps conf for the next run of the app, of which the generated configuration of hash was made. work is held.
func (s *Supervisor) keepApplied(conf *config.Config, hash string) {
	data, err := yaml.Marshal(applied{hash, conf})
	if err == nil {
		// An app that sudo runs leaves the user no file of root's.
		err = writeFile(ownerOf(filepath.Dir(s.place.path)), beside(s.place.path, settingsFile), data)
	}
	if err != nil {
		log.Warn("Keep the settings of the runtime", "err", err)
	}
}

// takeApplied has Snapshot tell of the settings an earlier run of the app kept, if generated, the configuration that the
// runtime has, was made of them. Else it tells of none until the first Apply. work is held.
func (s *Supervisor) takeApplied(generated *boredconfig.Config) {
	data, err := readFile(ownerOf(filepath.Dir(s.place.path)), beside(s.place.path, settingsFile), maxConfig)
	if err != nil {
		return
	}
	var kept applied
	if err := yaml.Unmarshal(data, &kept); err != nil {
		log.Warn("Read the settings of the runtime", "err", err)
		return
	}
	text, err := readFile(nil, beside(s.place.path, generatedFile), maxConfig)
	if err != nil || kept.Settings == nil || kept.Generated != hashOf(text) {
		return
	}
	conf := kept.Settings
	// It loads the SSH nodes as well.
	if err := config.Validate(conf); err != nil {
		log.Warn("Read the settings of the runtime", "err", err)
		return
	}
	wanted, names, err := translate.Config(conf, s.translation(conf, s.how))
	if err != nil {
		log.Warn("Read the settings of the runtime", "err", err)
		return
	}
	// As where the user declined the privileges.
	s.how.withoutCapture = captures(wanted) && !captures(generated)
	s.wanted = conf
	noProxy := conf.NoProxy.GetList(s.options.Dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conf, s.names, s.noProxy = conf, names, noProxy
	s.selectCaptures(conf, generated)
}

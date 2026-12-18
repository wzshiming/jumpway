package engine

import (
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// selectLanguage saves code as the language of the config, and reloads, which applies it and has the tray rebuilt in
// it; a language the config refuses is not saved. The error is the reload's, recorded as such.
func (e *Engine) selectLanguage(code string) error {
	if e.Stopped() {
		return nil
	}
	log.Info(i18n.Language(), "language", code)
	if err := e.store.SaveLanguage(code); err != nil {
		return e.failReload(err)
	}
	return e.reload()
}

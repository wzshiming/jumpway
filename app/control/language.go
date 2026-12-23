package control

import (
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// selectLanguage saves code as the language of the config, and reloads, which applies it and has the tray rebuilt in
// it; a language the config refuses is not saved. The error is the reload's, recorded as such.
func (c *Controller) selectLanguage(code string) error {
	if c.Stopped() {
		return nil
	}
	log.Info(i18n.Language(), "language", code)
	if err := c.store.SaveLanguage(code); err != nil {
		return c.failReload(err)
	}
	return c.reload()
}

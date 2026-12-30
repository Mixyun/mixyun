package plugins

import (
	"testing"

	"github.com/egoist/mygo/i18n"
)

func TestSettingsIncludeLocale(t *testing.T) {
	previous := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return previous }) })
	h := newTestHost(t)
	h.install("language", manifest("language"), map[string]string{"index.js": `
export default function activate(api) {
  const prefs = api.settings.get();
  api.ui.toast("locale:" + prefs.locale + ":" + Object.isFrozen(prefs));
}`})
	const want = "locale:zh-Hans:true"
	h.enable("language")
	h.wait("the active locale", func() bool { return h.ui.said(want) })
}

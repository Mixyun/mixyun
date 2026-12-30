package plugins

import "testing"

func TestSettingsIncludeLocale(t *testing.T) {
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

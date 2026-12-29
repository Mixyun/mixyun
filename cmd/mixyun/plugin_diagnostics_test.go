package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

func TestPluginDiagnosticsSnapshot(t *testing.T) {
	s := newTestShell(t)
	const id = "diagnose"
	dir := filepath.Join(s.svc.System.Info().DataDir, "addons", "plugins", id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"plugin.json": `{"id":"diagnose","name":"Example","version":"1.0.0","author":"A","main":"index.js","api":2,"permissions":["network","playback"]}`,
		"index.js":    `export default api => {api.sources.register({id:"demo",name:"Demo",hosts:["example.org"],search:()=>{throw Object.assign(new Error("secret-url"),{code:"AUTH_EXPIRED"})}, resolve:()=>({})})};`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	st := s.svc.Preferences.Get()
	st.EnabledPlugins = []string{id}
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.svc.Addons.Reload()
	s.refresh()
	s.plugins = newAppPluginHost(s.a, s.p)
	t.Cleanup(s.plugins.Close)
	s.plugins.SyncAndWait(st.EnabledPlugins, s.inv.Plugins)
	old := copyText
	t.Cleanup(func() { copyText = old })
	var copied string
	copyText = func(v string) { copied = v }
	tt := tester(t, s)
	show(s, tt, "/settings/plugins")
	click(t, s, tt, locales.PluginDiagnosticsTitle("Example"))
	if !tt.HasText(locales.PluginDiagnosticsState("running")) || !tt.HasText("search, resolve") {
		t.Fatal(tt.Texts())
	}
	if _, err := s.a.PluginSources().SearchCatalog(t.Context(), media.PluginSource(id, "demo"), "private-query"); err == nil {
		t.Fatal("expected failure")
	}
	click(t, s, tt, locales.LyricsChoiceRefresh())
	click(t, s, tt, locales.AccountSettingsCopy())
	if !strings.Contains(copied, "AUTH_EXPIRED") || strings.Contains(copied, "secret-url") || strings.Contains(copied, "private-query") {
		t.Fatalf("copy: %q", copied)
	}
	click(t, s, tt, locales.TrackInfoClose())
	if tt.HasText(locales.PluginDiagnosticsUptime()) {
		t.Fatal("dialog still open")
	}
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
)

func TestPerformanceHiddenInProduction(t *testing.T) {
	t.Setenv("MYGO_ENV", "production")
	s := newTestShell(t)
	for _, path := range []string{"/settings/about", settingsPath("", locales.PerformanceRecord())} {
		texts := paneTexts(t, s, path)
		if showsText(texts, locales.PerformanceTitle()) || showsText(texts, locales.PerformanceCopy()) {
			t.Errorf("performance diagnostics visible in %s", path)
		}
	}
}

func TestPerformanceSettingsAndCopy(t *testing.T) {
	t.Setenv("MYGO_ENV", "development")
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2000)
	show(s, tt, "/settings/about")
	for _, item := range tt.AccessAll() {
		if item.Role == ui.RoleSwitch && item.Name == locales.PerformanceRecord() {
			r := item.Bounds
			tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			break
		}
	}
	s.drain()
	tt.Frame()
	if !s.svc.Preferences.Get().PerformanceLog || !showsText(tt.Texts(), locales.PerformanceRestart()) {
		t.Fatalf("persisted %v, restart hint %v", s.svc.Preferences.Get().PerformanceLog, showsText(tt.Texts(), locales.PerformanceRestart()))
	}
	const log = "mygo: frame 4 took 21.1 ms: build 0.7\n"
	if err := os.WriteFile(filepath.Join(s.svc.System.LogsFolder(), "performance.log"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	var clipboard string
	old := copyText
	copyText = func(text string) { clipboard = text }
	t.Cleanup(func() { copyText = old })
	click(t, s, tt, locales.PerformanceCopy())
	until(t, s, tt, "performance log copied", func() bool { return clipboard != "" })
	if clipboard != strings.TrimSpace(log) {
		t.Errorf("clipboard = %q", clipboard)
	}
}

func TestPerformancePageOmitsPrivateRouteParts(t *testing.T) {
	for path, want := range map[string]string{
		"/search": "search", "/artist/private-id": "artist", "/library/history": "library/history",
		"/settings/appearance": "settings/appearance", "/settings/private-name": "settings", "/private-name": "other",
	} {
		if got := performancePage(path, false); got != want {
			t.Errorf("performancePage(%q) = %q, want %q", path, got, want)
		}
	}
}

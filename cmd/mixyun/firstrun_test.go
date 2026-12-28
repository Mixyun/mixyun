package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/gitsync"
	"github.com/fzn0x/mixmusic/locales"
)

// TestWelcomeFirstRun opens the guide only in an install that had no
// settings file, walks it with Next and Back from the keyboard, and saves
// that it was done as Escape skips it, for it not to open again.
func TestWelcomeFirstRun(t *testing.T) {
	old := newTestShell(t)
	old.welcomeFirstRun()
	if old.welcome.open {
		t.Fatal("the guide opens in an install that had a settings file")
	}

	s := newTestShellOf(t, func(o *app.Options) {
		if err := os.Remove(filepath.Join(o.DataDir, "settings.json")); err != nil {
			t.Fatal(err)
		}
	})
	s.welcomeFirstRun()
	if !s.welcome.open {
		t.Fatal("the guide doesn't open in a new install")
	}
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/")
	if !tt.HasText("Welcome to Mixyun") || !tt.HasText("Step 1 of 4") {
		t.Fatalf("the guide shows %q", tt.Texts())
	}
	// Next has the focus, for Enter; Shift+Tab reaches Back before it.
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	if !tt.HasText("Step 2 of 4") || !tt.HasText(locales.PluginSettingsGetPlugins()) {
		t.Fatalf("Next shows %q", tt.Texts())
	}
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	if !tt.HasText("Step 1 of 4") {
		t.Fatalf("Back shows %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.welcome.open || !s.svc.Preferences.Get().FirstRunDone {
		t.Fatalf("Escape leaves the guide open %v, done %v", s.welcome.open, s.svc.Preferences.Get().FirstRunDone)
	}
	s.welcomeFirstRun()
	if s.welcome.open {
		t.Error("the guide opens again once skipped")
	}

	// Settings › General opens it again.
	show(s, tt, "/settings/general")
	click(t, s, tt, "show the guide")
	tt.Advance(time.Second)
	if !s.welcome.open || !tt.HasText("Step 1 of 4") {
		t.Errorf("Settings › General doesn't open the guide: %q", tt.Texts())
	}
}

// TestWelcomeSync connects, in the guide's first step, a repository that
// holds another computer's library: the guide asks before merging, in the
// step, rather than in a dialog the guide would cover, and the library is
// there once it merged, before the steps that follow.
func TestWelcomeSync(t *testing.T) {
	remote := gitsync.NewMemory()
	other := t.TempDir()
	os.WriteFile(filepath.Join(other, "library.json"), []byte(`{"liked": [{"id": "yt:aaaaaaaaaaa", "source": "youtube", "title": "Slow Ferry"}], "playlists": []}`), 0o644)
	os.WriteFile(filepath.Join(other, "settings.json"), []byte(`{"theme": "aurora"}`), 0o644)
	if _, err := (&gitsync.Syncer{Dir: other, Remote: remote}).Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := newTestShellOf(t, func(o *app.Options) {
		o.SyncRemote = func(string, string, string) gitsync.Remote { return remote }
		o.SyncKeeper = &memKeeper{kept: map[string][]byte{}}
		if err := os.Remove(filepath.Join(o.DataDir, "settings.json")); err != nil {
			t.Fatal(err)
		}
	})
	// The window reads the settings again as the app tells, as it does
	// once open.
	t.Cleanup(s.a.Watch(func() { s.update(s.refresh) }))
	s.welcomeFirstRun()
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/")
	if tt.HasText("Paste both here, and connect.") {
		t.Fatal("sync form already open")
	}
	click(t, s, tt, locales.SettingsTabSync())
	tt.Advance(time.Second)
	if !tt.HasText("Paste both here, and connect.") {
		t.Fatalf("sync shows %q", tt.Texts())
	}
	fillSync(s)
	tt.Frame()
	click(t, s, tt, "connect")
	until(t, s, tt, "the question", func() bool { return tt.HasText(locales.SyncFirstTitle()) })
	if liked(s, "yt:aaaaaaaaaaa") {
		t.Fatal("the library merged before the user agreed")
	}
	click(t, s, tt, "merge")
	until(t, s, tt, "the merge", func() bool { return liked(s, "yt:aaaaaaaaaaa") && tt.HasText("Syncing with octo/sync") })
	if !s.welcome.open {
		t.Fatal("the merge closed the guide")
	}
	until(t, s, tt, "the settings", func() bool { return s.set.Theme == "aurora" })
	// Done saves the guide as done, and keeps the settings the sync
	// brought.
	_, step := s.welcomeSignals()
	step.Set(len(welcomeSteps) - 1)
	tt.Frame()
	click(t, s, tt, "Done")
	if got := s.svc.Preferences.Get(); !got.FirstRunDone || got.Theme != "aurora" {
		t.Errorf("after the guide, first run done %v and theme %q", got.FirstRunDone, got.Theme)
	}
}

func TestWelcomeAgent(t *testing.T) {
	s := newTestShell(t)
	was := copyText
	var copied string
	copyText = func(text string) { copied = text }
	t.Cleanup(func() { copyText = was })
	s.openWelcome()
	tt := testerOf(t, s, 1024, 680)
	show(s, tt, "/")
	for i := 1; i < len(welcomeSteps); i++ {
		click(t, s, tt, locales.WelcomeNext())
		tt.Advance(time.Second)
		if s.welcome.step != i {
			t.Fatalf("stuck at step %d", s.welcome.step)
		}
	}
	if copied != "" {
		t.Fatal("opening the guide wrote to the clipboard")
	}
	if tt.HasText(locales.AgentSetupCopy()) {
		t.Fatal("agent form already open")
	}
	click(t, s, tt, locales.AgentSetupTitle())
	tt.Advance(time.Second)
	click(t, s, tt, locales.AgentSetupCopy())
	if !strings.HasPrefix(copied, locales.AgentSetupPrompt()+"\n\n---\nname: mixyun") || !strings.Contains(copied, "mixyun status --json") {
		t.Fatal("expected setup prompt and embedded Skill")
	}
	click(t, s, tt, locales.WelcomeDone())
	if s.welcome.open || s.set.AssistantControl {
		t.Fatal("guide stayed open or enabled MCP")
	}
	show(s, tt, "/settings/assistants")
	copied = ""
	click(t, s, tt, locales.AgentSetupCopy())
	if !strings.HasSuffix(copied, mixyunSkill) {
		t.Fatal("missing Skill in settings")
	}
}

func TestWelcomePhone(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShellOf(t, func(o *app.Options) {
		if err := os.Remove(filepath.Join(o.DataDir, "settings.json")); err != nil {
			t.Fatal(err)
		}
	})
	s.welcomeFirstRun()
	if s.welcome.open {
		t.Fatal("phone opened the desktop guide")
	}
	for _, cmd := range s.commands() {
		if cmd.id == "settings.welcome" {
			t.Fatal("phone offers desktop guide")
		}
	}
}

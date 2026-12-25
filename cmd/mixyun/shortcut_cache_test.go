package main

import (
	"github.com/fzn0x/mixmusic/internal/player"
	"testing"
)

func TestCachedBindings(t *testing.T) {
	s := newTestShell(t)
	check := func() {
		t.Helper()
		want := s.commands()
		i := 0
		for cmd := range s.shortcutCommands {
			if i >= len(want) || cmd.id != want[i].id || cmd.shortcut != want[i].shortcut {
				t.Fatalf("unexpected shortcut %d: %s", i, cmd.id)
			}
			i++
		}
		if i != len(want) {
			t.Fatal("missing bindings")
		}
	}
	check()
	s.themeCommands = []command{{id: "theme.test", shortcut: "Mod+P", run: func() {}}}
	check()
	tt := testerOf(t, s, 1280, 820)
	show(s, tt, "/")
	s.st.Queue = []player.Item{{Track: testTracks[0]}, {Track: testTracks[1]}}
	s.st.Index = 0
	for cmd := range s.shortcutCommands {
		if cmd.id == "player.like" {
			s.st.Index = 1
			cmd.run()
			until(t, s, tt, "liked current track", func() bool { return s.a.IsLiked(testTracks[1].ID) })
			return
		}
	}
	t.Fatal("missing like action")
}

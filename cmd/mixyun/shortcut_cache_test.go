package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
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
	s.p.PlayTracks([]media.Track{testTracks[0], testTracks[1]}, 0)
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == testTracks[0].ID
	})
	for cmd := range s.shortcutCommands {
		if cmd.id == "player.like" {
			s.p.Next()
			s.settle(t, func(st player.State) bool {
				cur, ok := st.Current()
				return ok && cur.Track.ID == testTracks[1].ID
			})
			cmd.run()
			until(t, s, tt, "liked current track", func() bool { return s.a.IsLiked(testTracks[1].ID) })
			return
		}
	}
	t.Fatal("missing like action")
}

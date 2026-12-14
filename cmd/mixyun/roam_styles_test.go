package main

import (
	"context"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/locales"
)

func TestRoamStylesNavigation(t *testing.T) {
	for _, width := range []int{360, 1280} {
		s := newTestShell(t)
		window := testerOf(t, s, width, 900)
		styles := []netease.Style{{ID: 1000, Name: "流行", Children: []netease.Style{{ID: 1020, Name: "华语流行"}}}}
		cached := &loaded[[]netease.Style]{value: styles, done: true}
		s.loads["roam-styles"] = cached
		show(s, window, "/roam")
		click(t, s, window, locales.RoamStyles())
		click(t, s, window, "流行")
		if s.router.Path() != "/roam/styles/1000" {
			t.Fatalf("%d: %s", width, s.router.Path())
		}
		for _, name := range []string{"流行", "华语流行"} {
			if r, ok := window.Find(locales.TilesPlay(name)); !ok || r.W <= 0 {
				t.Fatalf("%d: missing play for %s", width, name)
			}
		}
		cached.at = time.Now().Add(-25 * time.Hour)
		cached.askedAt = cached.at
		if cached.freshen(24*time.Hour, time.Now()); !cached.quiet || !cached.again || len(cached.value) != 1 {
			t.Fatal("expired directory lost before refresh")
		}
	}
}

func TestRoamStylesRetry(t *testing.T) {
	for _, err := range []error{netease.ErrNoStyles, context.DeadlineExceeded} {
		s := newTestShell(t)
		window := testerOf(t, s, 360, 900)
		s.loads["roam-styles"] = &loaded[[]netease.Style]{done: true, err: err}
		show(s, window, "/roam/styles")
		if _, ok := window.Find(locales.WidgetsTryAgain()); !ok {
			t.Fatalf("missing retry after %v", err)
		}
	}
}

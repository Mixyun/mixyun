package main

import (
	"context"
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
)

func TestQueryHistory(t *testing.T) {
	s := newTestShell(t)
	for i := range 7 {
		if i == 6 { // Touch the oldest result via the interactive search fast path.
			s.collecting = true
			s.searchResults("0")
			s.collecting = false
			clear(s.showing)
		}
		key := fmt.Sprintf("search:%d", i)
		l := fetch(s, key, func(context.Context) (app.SearchResponse, error) { return app.SearchResponse{}, nil })
		s.settle(t, func(player.State) bool { return l.done })
	}
	if s.loads["search:0"] == nil || s.loads["search:1"] != nil || s.loads["search:6"] == nil {
		t.Fatal("expected eviction by last access")
	}
}

func TestTrimKeepsActiveQueries(t *testing.T) {
	s := newTestShell(t)
	for _, k := range []string{"search:a", "search:b", "search:c", "search:d", "suggest:q", "search-podcasts:q", "playlist:x"} {
		s.loads[k] = &loaded[int]{done: true}
	}
	s.shown["search:a"] = true
	s.showing["search:b"] = true
	s.loads["search:c"].(*loaded[int]).pending = true
	s.loads["search:d"].(*loaded[int]).refreshing = true
	active := &loaded[app.SearchResponse]{done: true}
	s.searchRun = &interactiveSearch{result: active}
	s.loads["search:e"] = active
	s.freeMemory()
	for _, k := range []string{"search:a", "search:b", "search:c", "search:d", "search:e", "playlist:x"} {
		if s.loads[k] == nil {
			t.Errorf("lost %s", k)
		}
	}
	if s.loads["suggest:q"] != nil || s.loads["search-podcasts:q"] != nil {
		t.Error("unused queries retained")
	}
}

func TestArtworkVisibleBudget(t *testing.T) {
	a := newTestArt(&scriptedArt{})
	old := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			if old.Get() {
				a.watch("old", 64)
			}
		})
		ui.Dynamic(func() { a.watch("new", 64) })
	}, 80, 80)
	defer tt.Close()
	tt.Frame()
	a.settle(t)
	a.settle(t)
	tt.Frame()
	for _, url := range []string{"old", "new"} {
		e := a.entry(url)
		a.bytes -= e.size
		e.size = artBudget/2 + 1
		a.bytes += e.size
	}
	a.evict()
	if a.entry("old") == nil || a.entry("new") == nil {
		t.Fatal("evicted visible artwork")
	}
	old.Set(false)
	tt.Frame()
	a.settle(t)
	if a.entry("old") != nil || a.entry("new") == nil || a.bytes != artBudget/2+1 {
		t.Fatal("did not shed offscreen pixels")
	}
}

func TestArtworkWithoutFrameTracking(t *testing.T) {
	a := newTestArt(&scriptedArt{})
	a.get("cover", 64)
	a.settle(t)
	a.bytes = artBudget + 1
	a.entry("cover").size = a.bytes
	a.evict()
	if a.bytes != 0 {
		t.Fatal("unbounded auxiliary window cache")
	}
}

func TestPlaybackMemoryGrace(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux desktop")
	}
	s := newTestShell(t)
	s.main = true
	s.navigate("/now-playing")
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.DynamicOn(func() string { return s.router.Location() }, func(string) {
			s.lastRelease = time.Now()
			s.playbackMemory(c)
		})
	}, 320, 240)
	s.loads["search:old"] = &loaded[int]{done: true}
	tt.Frame()
	tt.Advance(playerGrace / 2)
	s.navigate("/stats")
	tt.Frame()
	tt.Advance(playerGrace)
	if s.loads["search:old"] == nil {
		t.Fatal("trimmed after leaving the player")
	}
	s.navigate("/now-playing")
	tt.Frame()
	tt.Advance(playerGrace + time.Second)
	tt.Frame()
	if s.loads["search:old"] != nil {
		t.Fatal("did not trim after settling")
	}
}

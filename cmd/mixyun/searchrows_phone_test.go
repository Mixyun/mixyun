package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func TestPhoneSearchBarFollowsScroll(t *testing.T) {
	const w, h = 360, 640
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	results := &loaded[app.SearchResponse]{done: true}
	for i := range 40 {
		title := fmt.Sprintf("Track %d", i)
		results.value.YouTube.Tracks = append(results.value.YouTube.Tracks, media.Track{ID: title, Title: title, Source: media.SourceYouTube})
	}
	s.loads["search:kites"], s.loads["search:clouds"] = results, results
	s.searchPivot = 1 // Songs
	s.setSearchQuery("kites")
	tt := testerOf(t, s, w, h)
	show(s, tt, searchPath(s.query))
	label := locales.TopbarSearch()
	bar := func(want bool) {
		t.Helper()
		if hidden := s.phone.search.hidden; hidden == want {
			t.Fatalf("search bar hidden = %v, want visible = %v (scroll %v)", hidden, want, s.pageY())
		}
	}
	bar(true)
	const x = w / 2
	tt.FingerDown(ui.Point{X: x, Y: 380})
	for i := range 10 {
		tt.FingerMove(ui.Point{X: x, Y: 380 - float32(i+1)*16})
		tt.Advance(16 * time.Millisecond)
	}
	tt.Advance(time.Second)
	bar(false)
	if s.pageY() < phoneSearchHeight {
		t.Fatalf("the swipe didn't scroll through results: %v", s.pageY())
	}
	tt.FingerMove(ui.Point{X: x, Y: 225})
	tt.Advance(time.Second)
	bar(false)
	tt.FingerMove(ui.Point{X: x, Y: 255})
	tt.Advance(10 * time.Millisecond)
	y := s.pageY()
	row, _ := tt.Find("Track 4")
	tt.Advance(time.Second)
	bar(true)
	if after, ok := tt.Find("Track 4"); !ok || row != after || s.pageY() != y || y <= phoneSearchHeight {
		t.Fatalf("reopening moved the results: row %v to %v, scroll %v to %v", row, after, y, s.pageY())
	}
	tt.FingerUp(ui.Point{X: x, Y: 255})
	tt.Advance(time.Second)
	tap(s, tt, x, phoneSearchHeading+phoneSearchHeight/2)
	if !tt.Focused(label) {
		t.Fatal("tap didn't focus the search field")
	}
	y = s.pageY()
	tt.Scroll(ui.Point{X: x, Y: 380}, 0, 200)
	tt.Advance(time.Second)
	if s.pageY() <= y {
		t.Fatalf("scroll didn't move the results while editing: %v to %v", y, s.pageY())
	}
	bar(true)
	if s.query != "kites" {
		t.Fatalf("scroll changed the query to %q", s.query)
	}
	tt.Command("selectAll")
	tt.Frame()
	tt.Type("clouds")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	bar(true)
	editing, _ := tt.TextInputActive()
	if s.router.Location() != searchPath("clouds") || s.pageY() != 0 || editing {
		t.Fatalf("submitting opened %q at scroll %v with text input active = %v", s.router.Location(), s.pageY(), editing)
	}
	tt.Scroll(ui.Point{X: x, Y: 380}, 0, 200)
	tt.Advance(time.Second)
	bar(false)
	tt.Scroll(ui.Point{X: x, Y: 380}, 0, -1_000)
	tt.Advance(time.Second)
	bar(true)
	if s.pageY() != 0 {
		t.Fatalf("scrolling back did not reach the top: %v", s.pageY())
	}
}

func TestPhoneSearchFilters(t *testing.T) {
	asDevice(t, "android", 320, 640)
	s := searchSortShell(t)
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.Layout = settings.LayoutBlend }); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.setSearchQuery("kites")
	tt := testerOf(t, s, 320, 640)
	show(s, tt, searchPath("kites"))
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q: %q", label, tt.Texts())
		}
		return r
	}
	sortBy := locales.TrackToolsSortBy() + " · "
	services := locales.SearchServices() + " · "
	resultType := find(locales.SearchAllResults())
	source := find(services + locales.SearchAllServices())
	sort := find(sortBy + locales.SearchSortBestMatch())
	first := find("Spotify Cover")
	if source.Y+source.H > resultType.Y || resultType.Y != sort.Y || sort.X+sort.W > 320 || first.Y+first.H > 640/2 {
		t.Errorf("source should be above the types and sort controls: %v, %v, %v, first result %v", resultType, source, sort, first)
	}
	if width := 2*s.lk.tileWidth() + s.lk.gap + 2*s.lk.gutter; width > 320 {
		t.Errorf("two album cards need %v DIPs on a 320-DIP screen", width)
	}
	if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
		renderTo(t, s, tt, dir, "phone-search-320")
	}
	choose := func(button, option string) {
		t.Helper()
		tapOn(t, s, tt, button)
		if err := chooseMenu(tt, option); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	tapOn(t, s, tt, locales.SearchPivotSongs())
	choose(services+locales.SearchAllServices(), "YouTube Music")
	choose(sortBy+locales.SearchSortBestMatch(), locales.SearchSortMostPlayed())
	if s.searchPivot != 1 || s.searchScope != youtubeMusicScope || !textOrder(tt.Texts(), "Loud Cover", "Quiet Cover", "Plain Cover") || tt.HasText("Spotify Cover") {
		t.Fatalf("phone search did not apply its filters: %q", tt.Texts())
	}
	tapOn(t, s, tt, "Loud Cover")
	s.settle(t, func(st player.State) bool {
		current, ok := st.Current()
		return ok && st.Playing && current.Track.Title == "Loud Cover"
	})
}

// TestPhoneSearchRowsShowTitles keeps a song's title and artists in a
// phone's search: the album's and the plays' columns of a computer left
// the title no room, and only its "e" showed. The plays go after the
// artists instead.
func TestPhoneSearchRowsShowTitles(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	album := &media.Ref{ID: "sp-al", Name: "Lyfestyle"}
	spotify := []media.Track{
		{ID: "sp-1", Source: media.SourceSpotify, Title: "MISS MY DAWG (feat. Drake)", Explicit: true, DurationMs: 235000,
			Artists: []media.Ref{{ID: "sp-ar1", Name: "Yeat"}, {ID: "sp-ar2", Name: "Drake"}}, Album: album},
		{ID: "sp-2", Source: media.SourceSpotify, Title: "Marvins Room", DurationMs: 347000,
			Artists: []media.Ref{{ID: "sp-ar2", Name: "Drake"}}, Album: album},
	}
	youtube := []media.Track{
		{ID: "yt-1", Source: media.SourceYouTube, Title: "Hotline Bling", DurationMs: 267000,
			Artists: []media.Ref{{Name: "Drake"}}, Plays: 1_200_000_000},
		{ID: "yt-2", Source: media.SourceYouTube, Title: "God's Plan", DurationMs: 199000, Video: true,
			Artists: []media.Ref{{Name: "DrakeVEVO"}}, Plays: 905_000_000},
	}
	// The Redmi Note 13's 1080 by 2400 pixels at 440 dpi, and a smaller
	// phone.
	for _, size := range [][2]int{{392, 2000}, {360, 2000}} {
		s := newTestShell(t)
		s.loads["search:drake"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
			YouTube: media.SearchResults{Tracks: youtube[:1], Videos: youtube[1:]},
			Spotify: media.SearchResults{Tracks: spotify}, SpotifySignedIn: true}}
		tt := testerOf(t, s, size[0], size[1])
		show(s, tt, searchPath("drake"))
		for _, tr := range append(append([]media.Track{}, spotify...), youtube...) {
			title, ok := tt.Find(tr.Title)
			if !ok {
				t.Fatalf("%v: no %q: %q", size, tr.Title, tt.Texts())
			}
			// The short titles show whole; the long one, cut, takes about
			// a third of the row.
			if title.W < 60 || len(tr.Title) > 20 && title.W < 90 {
				t.Errorf("%v: %q is %v wide", size, tr.Title, title.W)
			}
		}
		for _, want := range []string{"Yeat,", "1.2B plays", "905M views"} {
			if !tt.HasText(want) {
				t.Errorf("%v: the search doesn't say %q: %q", size, want, tt.Texts())
			}
		}
		// The album's name is a computer's column.
		if tt.HasText("Lyfestyle") {
			t.Errorf("%v: a phone's row shows the album", size)
		}
	}
}

// TestPhoneRowsDontHover keeps a phone's rows as they are under a finger,
// held on a row and scrolling the list: the rows under it lit up, one
// after another, and showed their buttons, as the like button of a song
// not liked (#1040). A computer's row still shows them under the pointer.
func TestPhoneRowsDontHover(t *testing.T) {
	tracks := []media.Track{
		{ID: "yt-1", Source: media.SourceYouTube, Title: "Hotline Bling", DurationMs: 267000, Artists: []media.Ref{{Name: "Drake"}}},
		{ID: "yt-2", Source: media.SourceYouTube, Title: "One Dance", DurationMs: 173000, Artists: []media.Ref{{Name: "Drake"}}},
	}
	// The row's own like button, at its end: a phone's row has another,
	// its swipe's, at the start behind it (#912).
	likes := func(tt *ui.Tester, row ui.Rect) bool {
		for _, a := range tt.AccessAll() {
			if a.Name == locales.PlayerLike() && a.Bounds.X > 200 && a.Bounds.Y < row.Y+row.H && a.Bounds.Y+a.Bounds.H > row.Y {
				return true
			}
		}
		return false
	}
	for _, phone := range []bool{true, false} {
		func() {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = phone
			s := newTestShell(t)
			s.loads["search:drake"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
				YouTube: media.SearchResults{Tracks: tracks}}}
			tt := testerOf(t, s, 392, 1200)
			show(s, tt, searchPath("drake"))
			row, ok := tt.Find(tracks[0].Title)
			if !ok {
				t.Fatalf("phone %v: no row: %q", phone, tt.Texts())
			}
			if phone {
				tt.FingerDown(ui.Point{X: row.X, Y: row.Y + row.H/2})
				tt.Advance(300 * time.Millisecond)
				tt.FingerMove(ui.Point{X: row.X, Y: row.Y + row.H/2 - 30})
				tt.Advance(16 * time.Millisecond)
				if likes(tt, row) {
					t.Error("a finger on a phone's row shows its like button")
				}
				tt.FingerUp(ui.Point{X: row.X, Y: row.Y + row.H/2 - 30})
				return
			}
			tt.MoveTo(ui.Point{X: row.X, Y: row.Y + row.H/2})
			if !likes(tt, row) {
				t.Error("the pointer over a computer's row shows no like button")
			}
		}()
	}
}

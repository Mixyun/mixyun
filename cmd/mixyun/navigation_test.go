package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

func TestReturnPlayerAfterHiddenResize(t *testing.T) {
	s := markedShell(t)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/stats")
	click(t, s, tt, locales.PlayerOpenNowPlaying())
	settle(tt)
	tt.SetWindowHidden(true)
	s.update(s.idleWindow)
	s.drain()
	tt.Resize(390, 844)
	tt.Advance(time.Second)
	if s.phone.on || s.router.Path() != "/now-playing" {
		t.Fatal("hidden resize popped the player")
	}
	tt.Resize(1, 1)
	tt.Advance(time.Second)
	tt.SetWindowHidden(false)
	tt.Resize(1280, 820)
	settle(tt)
	if !s.desktopPlaying() || s.nowQueue || s.lyricsView.room <= 0 {
		t.Fatalf("restored at %q, lyrics height %v", s.router.Location(), s.lyricsView.room)
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if s.router.Path() != "/stats" {
		t.Fatalf("Back landed at %q", s.router.Location())
	}
}

func TestReturnSearchVisits(t *testing.T) {
	for _, phone := range []bool{false, true} {
		name, w, h := "desktop", 1280, 820
		if phone {
			name, w, h = "phone", 390, 844
		}
		t.Run(name, func(t *testing.T) {
			if phone {
				asDevice(t, "android", w, h)
			}
			s := searchSortShell(t)
			tracks := longPlaylist(s, "yt:long", "Long", 100).Tracks
			for i := range tracks {
				tracks[i].Plays = int64(i + 1)
			}
			results := s.loads["search:kites"].(*loaded[app.SearchResponse])
			results.value.YouTube.Tracks = tracks
			s.loads["search:clouds"] = results
			s.searchPivot = 1
			s.searchSort = searchSorting{query: "kites", general: sortMostPlayed}
			tt := testerOf(t, s, w, h)
			defer tt.Close()
			s.open(searchPath("kites"))
			settle(tt)
			scrollBy(tt, 1350)
			y := s.pageY()
			if y < 500 || s.searchSort.general != sortMostPlayed {
				t.Fatalf("first search at %v, order %q", y, s.searchSort.general)
			}
			s.open(searchPath("clouds"))
			settle(tt)
			if s.pageY() != 0 {
				t.Errorf("second query inherited scroll %v", s.pageY())
			}
			scrollBy(tt, 550)
			other := s.pageY()
			s.router.Back()
			settle(tt)
			if s.query != "kites" || s.searchQuerySignal().Peek() != "kites" || s.searchSort.general != sortMostPlayed || abs32(s.pageY()-y) > 1 {
				t.Errorf("back: query %q, order %q, y %v, want kites, most played, %v", s.query, s.searchSort.general, s.pageY(), y)
			}
			s.router.Forward()
			settle(tt)
			if s.query != "clouds" || s.searchSort.general != sortBestMatch || abs32(s.pageY()-other) > 1 {
				t.Errorf("forward: query %q, order %q, y %v, want clouds, best match, %v", s.query, s.searchSort.general, s.pageY(), other)
			}
		})
	}
}

func TestReturnArtistAndQueue(t *testing.T) {
	s := markedShell(t)
	for _, id := range []string{"a", "b"} {
		s.loads["artist:"+id] = &loaded[media.Artist]{done: true, value: media.Artist{ID: id, Name: id, TopTracks: testTracks[:3], Albums: []media.Album{{ID: "al-1", Title: "Migration"}}}}
	}
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/artist/a")
	click(t, s, tt, "albums")
	if s.artistPivot != 1 {
		t.Fatal("did not select albums")
	}
	s.navigate("/now-playing")
	settle(tt)
	click(t, s, tt, locales.PlayerQueue())
	settle(tt)
	s.navigate("/artist/b")
	settle(tt)
	if s.artistPivot != 0 {
		t.Fatal("new artist inherited albums")
	}
	click(t, s, tt, locales.TopbarBack())
	settle(tt)
	if _, ok := tt.Find(locales.PanelPlayTrack(testTracks[1].Title)); !ok || !s.desktopPlaying() || !s.nowQueue {
		t.Error("Back lost the open player queue")
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if s.router.Path() != "/artist/a" || s.artistPivot != 1 {
		t.Errorf("Back restored %q with tab %d", s.router.Path(), s.artistPivot)
	}
}

func TestReturnPlaylistVisits(t *testing.T) {
	s := newTestShell(t)
	p := longPlaylist(s, "yt:repeat", "Repeated", 100)
	path := playlistPath(p.ID)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, path)
	scrollBy(tt, 1500)
	first := s.pageY()
	if first < 500 {
		t.Fatal("playlist did not scroll")
	}
	s.navigate("/stats")
	settle(tt)
	s.navigate(path)
	settle(tt)
	scrollBy(tt, 550)
	second := s.pageY()
	if second == first {
		t.Fatal("no second scroll")
	}
	s.router.Back()
	settle(tt)
	longPlaylist(s, p.ID, p.Title, 3)
	s.router.Back()
	settle(tt)
	longPlaylist(s, p.ID, p.Title, 100)
	s.refreshPageView()
	settle(tt)
	if s.pageY() != first {
		t.Errorf("first visit after loading: %v, want %v", s.pageY(), first)
	}
	s.router.Forward()
	settle(tt)
	s.router.Forward()
	settle(tt)
	if s.pageY() != second {
		t.Errorf("second visit: %v, want %v", s.pageY(), second)
	}
}

func TestReturnPhoneLyrics(t *testing.T) {
	s, tt := sheetShell(t)
	defer tt.Close()
	s.navigate("/lyrics")
	settle(tt)
	s.navigate("/stats")
	settle(tt)
	if s.phone.sheet {
		t.Fatal("sheet still covers statistics")
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if !s.phone.sheet || s.phone.pages.pageSignal().Peek() != sheetLyrics {
		t.Fatalf("Back at %q lost lyrics", s.router.Location())
	}
}

func TestReturnPlaylistFilter(t *testing.T) {
	s := newTestShell(t)
	p := longPlaylist(s, "yt:filter", "Filter", 100)
	path := playlistPath(p.ID)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, path)
	click(t, s, tt, "Search this playlist")
	tt.Type("Midnight")
	settle(tt)
	if s.searching("playlist:"+p.ID) != "Midnight" {
		t.Fatal("filter did not apply")
	}
	s.navigate("/stats")
	settle(tt)
	s.navigate(path)
	settle(tt)
	click(t, s, tt, "Search this playlist")
	tt.Command("selectAll")
	tt.Frame()
	tt.Type("Teardrop")
	settle(tt)
	if s.searching("playlist:"+p.ID) != "Teardrop" {
		t.Fatal("second filter did not apply")
	}
	s.router.Back()
	settle(tt)
	s.router.Back()
	settle(tt)
	if s.searching("playlist:"+p.ID) != "Midnight" || !tt.HasText("Midnight City 0") {
		t.Errorf("first filter not restored: %q", s.searching("playlist:"+p.ID))
	}
	s.navigate("/explore")
	settle(tt)
	if s.router.CanGoForward() {
		t.Fatal("new page kept forward history")
	}
	s.router.Back()
	settle(tt)
	if s.searching("playlist:"+p.ID) != "Midnight" {
		t.Fatal("discarded branch overwrote the filter")
	}
}

func TestReturnHiddenLibrary(t *testing.T) {
	s := newTestShell(t)
	p := longPlaylist(s, "yt:hidden", "Hidden", 100)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, playlistPath(p.ID))
	scrollBy(tt, 1400)
	y := s.pageY()
	if y < 500 {
		t.Fatal("playlist did not scroll")
	}
	tt.SetWindowHidden(true)
	tt.Resize(1, 1)
	tt.Advance(time.Second)
	tt.SetWindowHidden(false)
	tt.Resize(1280, 820)
	settle(tt)
	if s.pageY() != y || !topBarHas(tt, "Play "+p.Title) {
		t.Errorf("restored at %v, want %v with header", s.pageY(), y)
	}
}

func TestReturnPlayerAcrossLayouts(t *testing.T) {
	s, tt := sungOn(t, "/now-playing", "en", stageSong, 10*time.Second)
	defer tt.Close()
	tt.Resize(390, 844)
	settle(tt)
	if !s.phone.sheet || s.phone.pages.pageSignal().Peek() != sheetLyrics {
		t.Fatal("lyrics not visible in narrow layout")
	}
	tt.Resize(1280, 900)
	settle(tt)
	if !s.desktopPlaying() || !tt.HasText(stageSong[2].Text) {
		t.Fatalf("widened to %q without lyrics", s.router.Location())
	}
	tt.Resize(390, 844)
	settle(tt)
	s.closePhoneSheets()
	settle(tt)
	tt.Resize(1280, 900)
	settle(tt)
	if s.desktopPlaying() {
		t.Fatal("reopened a manually dismissed player")
	}
}

func TestReturnAlbumVersion(t *testing.T) {
	s := kitesShell(t)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, artistPath("ar-ada"))
	click(t, s, tt, "Kites")
	shownAlbum(t, s, tt, "Paper Moon")
	click(t, s, tt, "deluxe edition")
	shownAlbum(t, s, tt, "Paper Moon (demo)")
	s.navigate(artistPath("ar-ada"))
	settle(tt)
	click(t, s, tt, "Kites")
	shownAlbum(t, s, tt, "Paper Moon")
	s.router.Back()
	settle(tt)
	s.router.Back()
	settle(tt)
	if !showsExactly(tt, "Paper Moon (demo)") {
		t.Error("Back lost the selected album version")
	}
	s.router.Forward()
	settle(tt)
	s.router.Forward()
	settle(tt)
	if !showsExactly(tt, "Paper Moon") {
		t.Error("Forward inherited the other visit's version")
	}
}

func TestReturnSelection(t *testing.T) {
	s, tt := pickPage(t)
	defer tt.Close()
	clickRow(t, s, tt, ui.Cmd, pickTracks[2].Title)
	s.navigate("/library")
	settle(tt)
	if len(s.picks.ids) > 0 {
		t.Fatal("selection followed to library")
	}
	s.router.Back()
	settle(tt)
	if !s.picks.ids[pickTracks[2].ID] || !tt.HasText("1 selected") {
		t.Error("Back lost selected track")
	}
}

func TestReturnPhoneSearchDraft(t *testing.T) {
	const w, h = 390, 844
	asDevice(t, "android", w, h)
	s := newTestShell(t)
	tt := testerOf(t, s, w, h)
	defer tt.Close()
	tapTab(s, tt, w, h, 0, 3)
	s.setSearchQuery("half written")
	tapTab(s, tt, w, h, 0, 2)
	tapTab(s, tt, w, h, 0, 3)
	if s.searchQuerySignal().Peek() != "half written" {
		t.Error("switching tabs lost the draft")
	}
}

func TestReturnPlayerQueueAcrossLayouts(t *testing.T) {
	s := markedShell(t)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/now-playing")
	click(t, s, tt, locales.PlayerQueue())
	settle(tt)
	tt.Resize(390, 844)
	settle(tt)
	if !s.queueOpenSignal().Peek() {
		t.Error("narrow layout lost queue")
	}
	tt.Resize(1280, 820)
	settle(tt)
	if !s.desktopPlaying() || !s.nowQueue {
		t.Error("wide layout lost queue")
	}
}

func TestReturnSearchAtTop(t *testing.T) {
	s := searchSortShell(t)
	results := s.loads["search:kites"].(*loaded[app.SearchResponse])
	results.value.YouTube.Tracks = longPlaylist(s, "yt:top", "Top", 100).Tracks
	s.loads["search:clouds"] = results
	s.searchPivot = 1
	tt := tester(t, s)
	defer tt.Close()
	s.open(searchPath("kites"))
	settle(tt)
	s.open(searchPath("clouds"))
	settle(tt)
	scrollBy(tt, 1200)
	if s.pageY() < 500 {
		t.Fatal("results did not scroll")
	}
	s.router.Back()
	settle(tt)
	if s.pageY() != 0 {
		t.Errorf("Back to top inherited %v", s.pageY())
	}
}

func TestReturnPhoneResume(t *testing.T) {
	asDevice(t, "android", 390, 844)
	s := newTestShell(t)
	longPlaylist(s, "yt:resume", "Resume", 100)
	s.comeBack([]byte(`{"location":"/playlist/yt:resume","y":1250}`))
	tt := testerOf(t, s, 390, 844)
	defer tt.Close()
	settle(tt)
	if s.pageY() != 1250 || !s.router.CanGoBack() {
		t.Fatalf("resumed at %v on %v", s.pageY(), s.router.History())
	}
}

func TestReturnHomeShelf(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1600)
	defer tt.Close()
	s.loads["home:youtube"] = &loaded[[]media.Shelf]{done: true, value: shelves(1, 20)}
	show(s, tt, "/")
	click(t, s, tt, locales.TilesScrollOn("Shelf 0"))
	settle(tt)
	const shelf = "/ home:youtube-0"
	x := s.shelfScroll[shelf].X()
	if x < 1 {
		t.Fatal("shelf did not scroll")
	}
	s.navigate("/stats")
	settle(tt)
	s.navigate("/")
	settle(tt)
	if s.shelfScroll[shelf].X() != 0 {
		t.Fatal("new Home visit inherited horizontal position")
	}
	s.router.Back()
	settle(tt)
	s.router.Back()
	settle(tt)
	if got := s.shelfScroll[shelf].X(); got != x {
		t.Errorf("shelf at %v, want %v", got, x)
	}
}

func TestReturnHistoryLimit(t *testing.T) {
	s := newTestShell(t)
	for i := range 125 {
		s.navigate("/artist/" + count(i%3))
		s.artistPivot = i
	}
	for i := 123; s.router.CanGoBack(); i-- {
		s.router.Back()
		if s.artistPivot != i {
			t.Fatalf("back: pivot %d, want %d", s.artistPivot, i)
		}
	}
	for s.router.CanGoForward() {
		next := s.artistPivot + 1
		s.router.Forward()
		if s.artistPivot != next {
			t.Fatalf("forward: pivot %d, want %d", s.artistPivot, next)
		}
	}
}

func TestReturnFromPlayerBar(t *testing.T) {
	s := markedShell(t)
	p := longPlaylist(s, "yt:bar", "From the player bar", 100)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, playlistPath(p.ID))
	scrollBy(tt, 1380)
	y := s.pageY()
	if y < 500 {
		t.Fatal("playlist did not scroll")
	}
	click(t, s, tt, locales.PlayerOpenNowPlaying())
	settle(tt)
	if !s.desktopPlaying() {
		t.Fatal("player did not open")
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if s.router.Path() != playlistPath(p.ID) || s.pageY() != y || !topBarHas(tt, "Play "+p.Title) {
		t.Errorf("returned to %q at %v, want playlist at %v with header", s.router.Location(), s.pageY(), y)
	}
}

func TestReturnRapidNavigation(t *testing.T) {
	s := newTestShell(t)
	p := longPlaylist(s, "yt:fast", "Fast", 100)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, playlistPath(p.ID))
	scrollBy(tt, 1600)
	y := s.pageY()
	s.navigate("/stats")
	settle(tt)
	s.router.Back()
	s.router.Back()
	settle(tt)
	s.router.Forward()
	settle(tt)
	if y < 500 || s.pageY() != y {
		t.Errorf("rapid Back lost the pending position: %v, want %v", s.pageY(), y)
	}
}

func TestReturnSideQueue(t *testing.T) {
	s := markedShell(t)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/stats")
	s.showPanel("queue")
	settle(tt)
	s.navigate("/library")
	settle(tt)
	s.showPanel("")
	settle(tt)
	s.router.Back()
	settle(tt)
	if _, ok := tt.Find(locales.PanelPlayTrack(testTracks[1].Title)); !ok || s.panel != "queue" {
		t.Error("Back lost the side queue")
	}
	if s.set.Panel != "none" {
		t.Error("Back changed the saved startup preference")
	}
	s.router.Forward()
	settle(tt)
	if s.panel != "" || s.panelOpenSignal().Peek() {
		t.Error("Forward reopened the side queue")
	}
}

package main

import (
	"context"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/app"
	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/internal/pluginsources"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
)

func TestWallAlbums(t *testing.T) {
	first := testTrack("yt:1", "One", "A", "Studio", media.SourceYouTube)
	other := testTrack("yt:2", "Two", "B", "Studio", media.SourceYouTube)
	file := testTrack("file:3", "Three", "A", "Studio", media.SourceFile)
	unnamed := testTrack("yt:4", "Four", "A", "", media.SourceYouTube)
	unnamed.Album = nil
	tracks := []media.Track{first, file, other, unnamed}
	got := wallAlbums([][]media.Track{tracks, {first}})
	if len(got) != 3 || len(got[0].tracks) != 2 || got[0].tracks[1].ID != other.ID || got[2].title != "Four" || tracks[1].ID != file.ID {
		t.Fatalf("grouped albums: %+v", got)
	}
	first.Album.ID = ""
	other.Album.ID = ""
	next := testTrack("yt:5", "Five", "A", "STUDIO", media.SourceYouTube)
	next.Album.ID = ""
	next.Artwork = []media.Image{{URL: "cover"}}
	got = wallAlbums([][]media.Track{{first, other, next}})
	if len(got) != 2 || len(got[0].tracks) != 2 || len(got[0].art) != 1 {
		t.Fatalf("grouping by album and artist: %+v", got)
	}
}

func TestWallArtistSongs(t *testing.T) {
	duet := testTrack("yt:duet", "Together", "Guest", "Studio", media.SourceYouTube)
	duet.Artists = append(duet.Artists, media.Ref{Name: "Star"})
	solo := testTrack("yt:solo", "Solo", "Star", "Studio", media.SourceYouTube)
	other := testTrack("yt:other", "Other", "Starship", "Studio", media.SourceYouTube)
	got := wallSongs([][]media.Track{{duet, solo, other}, {solo}}, "star")
	if len(got) != 2 || got[0].title != duet.Title || got[1].title != solo.Title || len(got[0].tracks) != 1 {
		t.Fatalf("artist wall lost a collaboration, grouped songs or included a namesake: %+v", got)
	}
}

func TestWallChooseArtist(t *testing.T) {
	s := newTestShell(t)
	if _, err := s.svc.Collection.LikeTracks(testTracks); err != nil {
		t.Fatal(err)
	}
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	click(t, s, tt, locales.RecordWallTools())
	click(t, s, tt, locales.RecordWallChooseArtist())
	tt.Advance(time.Second)
	tt.Type("sigur ros")
	tt.Frame()
	click(t, s, tt, locales.RailLibrary())
	tt.Frame()
	if tt.HasText("M83") {
		t.Fatal("unrelated artist still visible")
	}
	click(t, s, tt, "Sigur Rós")
	if s.wall.source != "artist" || s.wall.artist.Name != "Sigur Rós" || s.wallPicker.Peek() {
		t.Fatal(s.wall)
	}
	click(t, s, tt, locales.RecordWallTools())
	click(t, s, tt, locales.SearchScopeAll())
	if s.wall.source != "" || s.wall.artist.Name != "" {
		t.Fatal(s.wall)
	}
}

func TestWallArtistSearch(t *testing.T) {
	s := newTestShell(t)
	a := media.Artist{ID: "yt:UCharbour", Source: media.SourceYouTube, Name: "Harbour Lights", TopTracks: testTracks[:2]}
	s.loads["search:harbour"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
		YouTube: media.SearchResults{Artists: []media.Artist{a}},
	}}
	s.loads["artist:"+a.ID] = &loaded[media.Artist]{done: true, value: a}
	tt := testerOf(t, s, 850, 640)
	defer tt.Close()
	show(s, tt, "/wall")
	s.setSearchQuery("unsubmitted draft")
	s.searchPivot, s.searchScope = 2, youtubeScope
	click(t, s, tt, locales.RecordWallTools())
	click(t, s, tt, locales.RecordWallChooseArtist())
	tt.Advance(time.Second)
	if s.router.Path() != "/wall" || s.searchFocused.Peek() || !s.wallPicker.Peek() {
		t.Fatal("artist search left the wall or focused the sidebar")
	}
	tt.Type("harbour")
	tt.Frame()
	tt.Advance(time.Second)
	if s.router.Location() != "/wall" || !tt.HasText("YouTube Music") {
		t.Fatal(tt.Texts())
	}
	click(t, s, tt, a.Name)
	if s.router.Path() != "/wall" || s.wall.artist.ID != a.ID || s.wallPicker.Peek() {
		t.Fatal(s.wall)
	}
	if s.query != "unsubmitted draft" || s.searchPivot != 2 || s.searchScope != youtubeScope {
		t.Fatal("wall changed the main search field or filters")
	}
	s.searchPivot, s.searchScope = 0, allScope
	show(s, tt, searchPath("harbour"))
	s.wall = wallView{}
	click(t, s, tt, locales.RecordWallOpenArtist())
	tt.Advance(time.Second)
	if s.router.Path() != "/wall" || s.wall.artist.ID != a.ID {
		t.Fatal(s.wall)
	}
}

func TestWallArtistPluginSearch(t *testing.T) {
	s := newTestShell(t)
	customize(t, s, func(c *settings.Customize) {
		c.SourcesOff = []string{settings.SourceYouTubeMusic, settings.SourceYouTube, settings.SourceSpotify}
	})
	guest := media.Ref{Name: "Guest", ID: "2"}
	artist := media.Ref{Name: "Night Sky", ID: "1"}
	duet := media.Track{ID: "duet", Title: "Duet", Artists: []media.Ref{guest, artist}}
	solo := media.Track{ID: "other", Title: "Another", Artists: []media.Ref{artist}}
	var calls atomic.Int32
	remove, err := s.a.PluginSources().Register("night", "Plugin", "test", "Test music", []string{"example.org"}, func(ctx context.Context, q string) ([]media.Track, error) {
		calls.Add(1)
		if q != "Night" {
			t.Errorf("query %q", q)
		}
		return []media.Track{duet}, nil
	}, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{
		Artist: func(_ context.Context, id string) (media.Artist, error) {
			if id != "1" {
				t.Errorf("wrong artist %s", id)
			}
			return media.Artist{ID: id, Name: artist.Name, TopTracks: []media.Track{duet}, SongsID: "all"}, nil
		},
		Playlist: func(_ context.Context, id string) (media.Playlist, error) {
			return media.Playlist{ID: id, Title: "All", Tracks: []media.Track{duet, solo}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	click(t, s, tt, locales.RecordWallTools())
	click(t, s, tt, locales.RecordWallChooseArtist())
	tt.Advance(time.Second)
	tt.Type("Night")
	tt.Frame()
	tt.Advance(time.Second)
	waitText(t, s, tt, artist.Name)
	until(t, s, tt, "shared search cache", func() bool {
		return s.searchRun != nil && s.searchRun.result.done
	})
	cached := s.searchRun.result
	if tt.HasText(guest.Name) || !tt.HasText("Test music") || len(s.svc.Collection.Searches()) != 0 {
		t.Fatal(tt.Texts())
	}
	click(t, s, tt, artist.Name)
	if s.wall.artist.ID != media.PluginSourceID("night", "test", "1") || s.router.Path() != "/wall" {
		t.Fatal(s.wall)
	}
	until(t, s, tt, "artist playlist", func() bool {
		lists, _, _ := s.wallLibrary(s.wall.source)
		return len(lists) == 1 && len(lists[0]) == 2 && lists[0][1].Title == solo.Title
	})
	show(s, tt, searchPath("Night"))
	waitText(t, s, tt, locales.RecordWallOpenArtist())
	if s.loads["search:Night"] != cached || calls.Load() != 1 {
		t.Fatal("regular search repeated the artist lookup")
	}
	if history := s.svc.Collection.Searches(); len(history) != 1 || history[0] != "Night" {
		t.Fatalf("submitted search missing from history: %v", history)
	}
}

func TestWallArtistNewQueryCancelsPrevious(t *testing.T) {
	s := newTestShell(t)
	customize(t, s, func(c *settings.Customize) {
		c.SourcesOff = []string{settings.SourceYouTubeMusic, settings.SourceYouTube, settings.SourceSpotify}
	})
	started, canceled := make(chan struct{}, 1), make(chan struct{}, 1)
	remove, _ := registerDesktopSource(t, s, "shift", "Shift", func(ctx context.Context, q string) ([]media.Track, error) {
		if q == "Sky" {
			started <- struct{}{}
			<-ctx.Done()
			canceled <- struct{}{}
			return nil, ctx.Err()
		}
		return []media.Track{{ID: "two", Title: "Other", Artists: []media.Ref{{Name: "Skyline Band"}}}}, nil
	})
	defer remove()
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	click(t, s, tt, locales.RecordWallChooseArtist())
	tt.Advance(time.Second)
	tt.Type("Sky")
	tt.Frame()
	tt.Advance(time.Second)
	until(t, s, tt, "first query", func() bool { return len(started) > 0 })
	tt.Type("line")
	tt.Frame()
	tt.Advance(time.Second)
	until(t, s, tt, "new query", func() bool { return len(canceled) > 0 && tt.HasText("Skyline Band") })
	click(t, s, tt, "Skyline Band")
	if s.wall.artistSearch.query != "Skyline" {
		t.Fatal(s.wall)
	}
}

func TestWallArtistTranslatedName(t *testing.T) {
	s := newTestShell(t)
	customize(t, s, func(c *settings.Customize) {
		c.SourcesOff = []string{settings.SourceYouTubeMusic, settings.SourceYouTube, settings.SourceSpotify}
	})
	artist := media.Ref{ID: "123", Name: "ヨルシカ"}
	first := media.Track{ID: "a", Title: "First", Artists: []media.Ref{artist, {ID: "guest", Name: "Guest"}}}
	second := media.Track{ID: "b", Title: "Second", Artists: []media.Ref{artist}}
	remove, err := s.a.PluginSources().Register("music", "Plugin", "songs", "Music", []string{"example.org"}, func(_ context.Context, q string) ([]media.Track, error) {
		if q != "夜鹿" {
			t.Errorf("unexpected query %q", q)
		}
		return []media.Track{first, second}, nil
	}, func(context.Context, media.Track) (pluginsources.Audio, error) { return pluginsources.Audio{}, nil }, pluginsources.Options{
		Artist: func(_ context.Context, id string) (media.Artist, error) {
			return media.Artist{ID: id, Name: artist.Name, TopTracks: []media.Track{first, second}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	removeUploads, _ := registerDesktopSource(t, s, "uploads", "Uploads", func(context.Context, string) ([]media.Track, error) {
		var tracks []media.Track
		for i := range 5 {
			tracks = append(tracks, media.Track{ID: count(i + 1), Title: "Video", Artists: []media.Ref{{Name: "Uploader"}}})
		}
		return tracks, nil
	})
	defer removeUploads()
	removeFailed, _ := registerDesktopSource(t, s, "failed", "Failed", func(context.Context, string) ([]media.Track, error) { return nil, context.DeadlineExceeded })
	defer removeFailed()
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	click(t, s, tt, locales.RecordWallChooseArtist())
	tt.Advance(time.Second)
	tt.Type("夜鹿")
	tt.Frame()
	tt.Advance(time.Second)
	until(t, s, tt, "all sources", func() bool { return s.searchRun != nil && s.searchRun.result.done })
	if tt.HasText("Uploader") || tt.HasText("Guest") || !tt.HasText(artist.Name) {
		t.Fatal(tt.Texts())
	}
	click(t, s, tt, artist.Name)
	if s.router.Path() != "/wall" || s.wall.artist.ID != media.PluginSourceID("music", "songs", artist.ID) || s.wall.artistSearch.query != "夜鹿" {
		t.Fatal(s.wall)
	}
}

func TestWallArtistMultipleSources(t *testing.T) {
	s := newTestShell(t)
	yt := media.Artist{ID: "yt:sky", Source: media.SourceYouTube, Name: "Sky", TopTracks: testTracks[:1]}
	sp := media.Artist{ID: "spotify:sky", Source: media.SourceSpotify, Name: "Sky", TopTracks: testTracks[1:2]}
	s.loads["search:Sky"] = &loaded[app.SearchResponse]{done: true, value: app.SearchResponse{
		YouTube: media.SearchResults{Artists: []media.Artist{yt}}, Spotify: media.SearchResults{Artists: []media.Artist{sp}}, SpotifySignedIn: true,
	}}
	// Keep background source loads from rebuilding the search menu mid-click.
	s.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true}
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true}
	s.loads["search-podcasts:Sky"] = &loaded[app.PodcastSearch]{done: true}
	s.loads["artist:"+yt.ID] = &loaded[media.Artist]{done: true, value: yt}
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, searchPath("Sky"))
	click(t, s, tt, locales.RecordWallOpenArtist())
	if !tt.HasText("Sky · Spotify") {
		t.Fatal(tt.Texts())
	}
	click(t, s, tt, "Sky · YouTube Music")
	if s.router.Path() != "/wall" || s.wall.artist.ID != yt.ID {
		t.Fatal(s.wall)
	}
}

func TestWallSearchTracksOnly(t *testing.T) {
	s := newTestShell(t)
	remove, src := registerDesktopSource(t, s, "plain", "Plain", func(context.Context, string) ([]media.Track, error) { return nil, nil })
	defer remove()
	a := testTrack(media.ID(src, "a"), "Solo", "Sky", "Studio", src)
	b := testTrack(media.ID(src, "b"), "Other", "Skyline", "Studio", src)
	response := app.SearchResponse{Additional: map[media.Source]media.SearchResults{src: {Tracks: []media.Track{a, b}}}}
	s.loads["search:Sky"] = &loaded[app.SearchResponse]{done: true, value: response}
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, searchPath("Sky"))
	click(t, s, tt, locales.RecordWallOpenArtist())
	tt.Advance(time.Second)
	lists, _, _ := s.wallLibrary(s.wall.source)
	if s.router.Path() != "/wall" || len(lists) != 1 || len(lists[0]) != 1 || lists[0][0].ID != a.ID {
		t.Fatalf("wrong artist songs: %+v", lists)
	}
}

func TestWallArtistPage(t *testing.T) {
	s := newTestShell(t)
	a := media.Artist{ID: "yt:UCall", Source: media.SourceYouTube, Name: "Lights", TopTracks: testTracks[:1], SongsID: "yt:all"}
	s.loads["artist:"+a.ID] = &loaded[media.Artist]{done: true, value: a}
	tracks := append([]media.Track(nil), testTracks[:3]...)
	tracks[1].Explicit = true
	s.set.HideExplicit = true
	s.loads["playlist:"+a.SongsID] = &loaded[media.Playlist]{done: true, value: media.Playlist{ID: a.SongsID, Tracks: tracks}}
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, artistPath(a.ID))
	click(t, s, tt, locales.RecordWallOpenArtist())
	tt.Advance(time.Second)
	if s.router.Path() != "/wall" || s.wall.artist.ID != a.ID || s.wall.source != "artist" {
		t.Fatal(s.wall)
	}
	lists, _, notices := s.wallLibrary(s.wall.source)
	if len(notices) > 0 || len(lists) != 1 || len(lists[0]) != 2 || lists[0][1].ID != tracks[2].ID {
		t.Fatalf("wrong songs: %v %v", lists, notices)
	}
	if len(s.p.State().Queue) != 0 {
		t.Fatal("opening artist wall started playback")
	}
	s.router.Back()
	tt.Advance(time.Second)
	if s.router.Path() != artistPath(a.ID) {
		t.Fatal(s.router.Path())
	}
}

func TestWallShelfReleases(t *testing.T) {
	s := newTestShell(t)
	a := media.Artist{
		ID: "yt:lights", Name: "Lights", Source: media.SourceYouTube,
		Albums:  []media.Album{{ID: "al:1", Title: "An album"}},
		Singles: []media.Album{{ID: "al:2", Title: "A single"}},
	}
	s.loads["artist:"+a.ID] = &loaded[media.Artist]{done: true, value: a}
	s.wall.source = "artist"
	s.wall.artist = media.Ref{ID: a.ID, Name: a.Name}
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	check := func(album, single bool) {
		t.Helper()
		_, hasAlbum := tt.Find(a.Albums[0].Title)
		_, hasSingle := tt.Find(a.Singles[0].Title)
		if hasAlbum != album || hasSingle != single {
			t.Fatalf("release filter %q: album=%v single=%v", s.wall.release, hasAlbum, hasSingle)
		}
	}
	check(true, true)
	click(t, s, tt, locales.CollectionPivotAlbums())
	check(true, false)
	click(t, s, tt, locales.CollectionPivotSingles())
	check(false, true)
	click(t, s, tt, locales.RecordWallTools())
	click(t, s, tt, locales.RecordWallMosaic())
	if !s.wall.mosaic {
		t.Fatal("mosaic was not selected")
	}
	click(t, s, tt, locales.RecordWallTools())
	click(t, s, tt, locales.RecordWallShelves())
	check(false, true)
}

func TestWallShelfActions(t *testing.T) {
	s := newTestShell(t)
	s.wall.source = "liked"
	track := testTracks[0]
	if _, err := s.svc.Collection.LikeTracks([]media.Track{track}); err != nil {
		t.Fatal(err)
	}
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	box, ok := tt.Find(track.Album.Name)
	if !ok {
		t.Fatal("missing sleeve")
	}
	tt.MoveTo(box.Center())
	tt.Advance(time.Second)
	click(t, s, tt, locales.LibraryAddToQueue())
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 1 && st.Queue[0].Track.ID == track.ID })
	for clicks := 1; clicks <= 2; clicks++ {
		tt.PressButton(box.Center(), 0, clicks)
		tt.ReleaseButton(box.Center(), 0)
	}
	tt.Advance(time.Second)
	s.settle(t, func(st player.State) bool {
		return st.Playing && len(st.Queue) == 1 && st.Queue[0].Track.ID == track.ID
	})
	if s.router.Path() != "/wall" {
		t.Fatal("double click also opened the album")
	}
}

func TestWallVerticalRepeat(t *testing.T) {
	for _, n := range []int{1, 2, 6, 17, 64, 100, 512, 10000} {
		stride := wallStride(n)
		seen := make([]bool, n)
		for row := -n; row < 0; row++ {
			i := wallCell{row: row}.index(stride, n)
			if seen[i] {
				t.Fatalf("%d records, stride %d repeated record %d early", n, stride, i)
			}
			seen[i] = true
		}
	}
}

// Every visible unit belongs to exactly one sleeve, including partial
// sleeves clipped by the viewport and blocks on either side of the origin.
func TestWallMosaic(t *testing.T) {
	region := wallRegion{-23, -14, 23, 14}
	occupied := make(map[[2]int]wallCell)
	sizes := make(map[int]bool)
	v := wallCamera{x: -145, y: -86, step: wallDefaultStep}
	for c := range region.cells {
		a := c.square()
		sizes[a.side] = true
		box := v.box(c)
		if box.W != box.H || box.W != float32(a.side)*v.step-wallGap {
			t.Fatalf("wrong sleeve bounds: %+v", box)
		}
		for y := a.y; y < a.y+a.side; y++ {
			for x := a.x; x < a.x+a.side; x++ {
				pos := [2]int{x, y}
				if other, ok := occupied[pos]; ok {
					t.Fatalf("overlap at %v between %v and %v", pos, c, other)
				}
				occupied[pos] = c
				if got := v.cell((float32(x)+0.5)*v.step-v.x, (float32(y)+0.5)*v.step-v.y); got != c {
					t.Fatalf("%v hit %v instead of %v", pos, got, c)
				}
			}
		}
		for _, dir := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			next := c.neighbor(dir[0], dir[1]).square()
			if dir[0] > 0 && next.x != a.x+a.side || dir[0] < 0 && next.x+next.side != a.x || dir[1] > 0 && next.y != a.y+a.side || dir[1] < 0 && next.y+next.side != a.y {
				t.Fatalf("%+v moved %v to non-adjacent %+v", a, dir, next)
			}
		}
	}
	if len(sizes) != 3 {
		t.Fatalf("expected three sleeve sizes, got %v", sizes)
	}
	for y := region.top; y <= region.bottom; y++ {
		for x := region.left; x <= region.right; x++ {
			if _, ok := occupied[[2]int{x, y}]; !ok {
				t.Fatalf("gap at %d,%d", x, y)
			}
		}
	}
}

func TestWallCamera(t *testing.T) {
	v := wallCamera{x: -400, y: -205, step: 66}
	c := v.cell(28, 19)
	if !v.box(c).Contains(ui.Point{X: 28, Y: 19}) || c.col >= 0 || c.row >= 0 {
		t.Fatalf("negative cell: %+v", c)
	}
	for _, step := range []float32{10, 90, 400, 66} {
		x, y := (v.x+28)/v.step, (v.y+19)/v.step
		v.zoom(step, 28, 19)
		if math.Abs(float64((v.x+28)/v.step-x)) > 1e-5 || math.Abs(float64((v.y+19)/v.step-y)) > 1e-5 || v.step < wallMinStep || v.step > wallMaxStep {
			t.Fatalf("zoom lost its anchor: %+v", v)
		}
	}
}

// The glass must sample the moving wall even without a playing track.
func TestWallBehindRail(t *testing.T) {
	s := newTestShell(t)
	s.wall.mosaic = true
	if _, err := s.svc.Collection.LikeTracks(testTracks); err != nil {
		t.Fatal(err)
	}
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	for _, width := range []float32{1280, 850} {
		tt.Resize(width, 820)
		tt.Advance(time.Second)
		before := s.wall.camera
		scroll := ui.ScrollEvent{DX: 110, DY: 135, Precise: true}
		tt.SendScroll(ui.Point{X: 8, Y: 620}, scroll)
		if s.wall.camera != before {
			t.Fatalf("width %g: scrolling the rail moved the wall", width)
		}
		// Sample the padding away from controls and the right border.
		x := int(s.railWidth()) - 8
		start := tt.Image()
		tt.SendScroll(ui.Point{X: 430, Y: 360}, scroll)
		tt.Frame()
		end := tt.Image()
		changed := false
		for y := 100; y < 700; y += 40 {
			if at(start, x, y) != at(end, x, y) {
				changed = true
				break
			}
		}
		if !changed {
			t.Errorf("width %g: the wall did not move behind the rail", width)
		}
	}
}

func TestWallGestures(t *testing.T) {
	s := newTestShell(t)
	s.wall.mosaic = true
	if _, err := s.svc.Collection.LikeTracks(testTracks); err != nil {
		t.Fatal(err)
	}
	tt := tester(t, s)
	defer tt.Close()
	click(t, s, tt, "record wall")
	tt.Advance(time.Second)
	if s.router.Path() != "/wall" || s.panel != "" || tt.HasText(locales.TopbarPalette()) {
		t.Fatal(tt.Texts())
	}
	p := ui.Point{X: 340, Y: 170}
	before := s.wall.camera
	tt.Drag(p, ui.Point{X: 405, Y: 260})
	tt.Advance(time.Second)
	s.drain()
	if s.wall.camera.x >= before.x || s.wall.camera.y >= before.y || s.router.Path() != "/wall" || len(s.p.State().Queue) != 0 {
		t.Fatalf("drag: %+v -> %+v, route %s", before, s.wall.camera, s.router.Path())
	}
	tt.SendScroll(p, ui.ScrollEvent{DY: -40, Precise: true, Mods: ui.Ctrl})
	if s.wall.camera.step <= before.step {
		t.Fatal("zoom did not reach wall")
	}
	click(t, s, tt, locales.RecordWallTools())
	click(t, s, tt, locales.LibraryLiked())
	tt.Advance(time.Second)
	if s.wall.source != "liked" {
		t.Fatal("source selection did not reach wall")
	}
	for i := 1; i <= 2; i++ {
		tt.PressButton(p, 0, i)
		tt.ReleaseButton(p, 0)
	}
	tt.Advance(time.Second)
	s.drain()
	if s.router.Path() != "/wall" {
		t.Fatalf("double click opened %s", s.router.Path())
	}
	s.settle(t, func(st player.State) bool {
		return st.Playing && len(st.Queue) == 1 && st.Queue[0].Track.ID == testTracks[0].ID
	})
}

func TestWallLocalAlbum(t *testing.T) {
	s := newTestShell(t)
	tracks := []media.Track{testTrack("file:1", "First song", "Artist", "Local album", media.SourceFile), testTrack("file:2", "Second song", "Artist", "Local album", media.SourceFile)}
	for _, tr := range tracks {
		tr.Album.ID = ""
	}
	if _, err := s.svc.Collection.LikeTracks(tracks); err != nil {
		t.Fatal(err)
	}
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	click(t, s, tt, "Local album")
	tt.Advance(time.Second)
	s.drain()
	tt.Frame()
	click(t, s, tt, "Second song")
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 2 && st.Index == 1 })
}

func TestWallQueueDuplicates(t *testing.T) {
	s := newTestShell(t)
	s.wall.mosaic = true
	s.wall.source = "queue"
	s.p.PlayTracks([]media.Track{testTracks[0], testTracks[0]}, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	original := s.p.State().Queue[1].UID
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	// Click the second copy even when the initial camera shows a partial sleeve.
	p := s.wall.camera.box(wallCell{col: 1}).Center()
	p.X += s.railWidth()
	tt.PressButton(p, 0, 1)
	tt.ReleaseButton(p, 0)
	tt.Advance(time.Second)
	s.settle(t, func(st player.State) bool {
		it, ok := st.Current()
		return ok && it.UID == original && len(st.Queue) == 2
	})
}

func TestWallLikedPages(t *testing.T) {
	s := newTestShell(t)
	src := registerLikedPages(t, s, "online", func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
		if cursor == "" {
			return pluginsources.LikedPage{Tracks: []media.Track{{ID: "one", Title: "First"}}, NextCursor: "next"}, nil
		}
		return pluginsources.LikedPage{Tracks: []media.Track{{ID: "two", Title: "Second"}}}, nil
	})
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	key := "plugin-liked:" + string(src)
	until(t, s, tt, "first liked page", func() bool {
		l, ok := s.loads[key].(*loaded[likedView])
		return ok && l.done
	})
	click(t, s, tt, locales.RecordWallTools())
	click(t, s, tt, locales.SearchMoreSongs("online"))
	until(t, s, tt, "next liked page", func() bool { return len(s.loads[key].(*loaded[likedView]).value.Tracks) == 2 })
}

func TestWallBackRestoresView(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	defer tt.Close()
	show(s, tt, "/wall")
	if !tt.HasText(locales.RecordWallEmpty()) {
		t.Fatal(tt.Texts())
	}
	s.wall.camera = wallCamera{x: 75, y: -121, step: 95}
	previous := s.wall
	show(s, tt, "/library")
	if s.panel != shownPanel(s.set.Panel) {
		t.Fatalf("leaving the wall lost the panel: %s", s.panel)
	}
	s.wall.camera.x = 9
	s.router.Back()
	tt.Advance(time.Second)
	if s.wall != previous || s.panel != "" {
		t.Fatalf("Back showed wall %+v with panel %q", s.wall, s.panel)
	}
}

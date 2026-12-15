package main

import (
	"slices"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// biliPages are three pages of a Bilibili video, as a search of its BV ID
// lists them.
func biliPages() []media.Track {
	return []media.Track{
		{ID: "bv:BV1Yiz3YxEJM.101", Source: media.SourceBilibili, Title: "P1 One", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=1"},
		{ID: "bv:BV1Yiz3YxEJM.202", Source: media.SourceBilibili, Title: "P2 Two", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=2"},
		{ID: "bv:BV1Yiz3YxEJM.303", Source: media.SourceBilibili, Title: "P3 Three", URL: "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=3"},
	}
}

// biliSearch shows a search of the video's BV ID in the Bilibili scope.
func biliSearch(t *testing.T, tracks []media.Track) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 1200)
	res := app.SearchResponse{Additional: map[media.Source]media.SearchResults{
		media.SourceBilibili: {Tracks: tracks},
	}}
	s.loads["search:BV1Yiz3YxEJM"] = &loaded[app.SearchResponse]{done: true, value: res}
	s.searchScope = bilibiliScope
	show(s, tt, searchPath("BV1Yiz3YxEJM"))
	return s, tt
}

// TestBilibiliPartsMenu plays a video from the page its menu was opened on
// through the pages after it.
func TestBilibiliPartsMenu(t *testing.T) {
	tracks := biliPages()
	s, tt := biliSearch(t, tracks)
	if err := tt.RightClick(tracks[1].Title); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, locales.TracksPlayFromPart("P2")) || !slices.Contains(menu, locales.PlayerPlay()) {
		t.Fatalf("the menu holds %q", menu)
	}
	if err := tt.ChooseMenuItem(locales.TracksPlayFromPart("P2")); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(tracks) && st.Index == 1 })
	if cur, ok := s.p.State().Current(); !ok || cur.Track.ID != tracks[1].ID {
		t.Fatalf("current %+v, want %s", cur, tracks[1].ID)
	}
}

// TestBilibiliPartsButton plays the video from a row's button through every
// page, beside Play that plays the row's page alone.
func TestBilibiliPartsButton(t *testing.T) {
	tracks := biliManyPages(12)
	s, tt := biliSearch(t, tracks)
	s.p.SetShuffle(true)
	s.settle(t, func(st player.State) bool { return st.Shuffle })
	if err := tt.Click(locales.TracksPlayFromPart("P2")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(tracks) && st.Index == 1 })
	for i, want := range tracks {
		if s.p.State().Queue[i].Track.ID != want.ID {
			t.Fatalf("page %d is %s, want %s", i, s.p.State().Queue[i].Track.ID, want.ID)
		}
	}
	if !s.p.State().Shuffle {
		t.Fatal("playing the pages turned shuffle off")
	}
	if cur, ok := s.p.State().Current(); !ok || cur.Track.ID != tracks[1].ID {
		t.Fatalf("current %+v, want %s", cur, tracks[1].ID)
	}
}

// biliManyPages are n pages of one Bilibili video, as a search of its BV ID
// lists them.
func biliManyPages(n int) []media.Track {
	tracks := make([]media.Track, n)
	for i := range tracks {
		page := i + 1
		tracks[i] = media.Track{
			ID:     "bv:BV1Yiz3YxEJM." + strconv.Itoa(100+page),
			Source: media.SourceBilibili,
			Title:  "P" + strconv.Itoa(page),
			URL:    "https://www.bilibili.com/video/BV1Yiz3YxEJM/?p=" + strconv.Itoa(page),
		}
	}
	return tracks
}

// TestBilibiliPartsMenuPlaysEveryPage plays all of a video's pages from the
// one chosen, though a search shows the songs pivot's first ten rows.
func TestBilibiliPartsMenuPlaysEveryPage(t *testing.T) {
	tracks := biliManyPages(12)
	s, tt := biliSearch(t, tracks)
	if err := tt.RightClick(tracks[1].Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.TracksPlayFromPart("P2")); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	s.settle(t, func(st player.State) bool { return len(st.Queue) == len(tracks) && st.Index == 1 })
	if cur, ok := s.p.State().Current(); !ok || cur.Track.ID != tracks[1].ID {
		t.Fatalf("current %+v, want %s", cur, tracks[1].ID)
	}
}

// TestBilibiliMenuPlayKeepsOnePage keeps Play playing the one page, not the
// video.
func TestBilibiliMenuPlayKeepsOnePage(t *testing.T) {
	tracks := biliPages()
	s, tt := biliSearch(t, tracks)
	if err := tt.RightClick(tracks[2].Title); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.PlayerPlay()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	s.settle(t, func(st player.State) bool { return len(st.Queue) == 1 && st.Index == 0 })
	if cur, ok := s.p.State().Current(); !ok || cur.Track.ID != tracks[2].ID {
		t.Fatalf("current %+v, want %s", cur, tracks[2].ID)
	}
}

// TestBilibiliStart keeps a CID the video no longer lists from playing a
// page number that now names another recording, and lets a bare BV start
// at the first page.
func TestBilibiliStart(t *testing.T) {
	tracks := biliPages()
	if start, ok := bilibiliStart(tracks, tracks[1]); !ok || start != 1 {
		t.Fatalf("P2 start %d %v", start, ok)
	}
	if _, ok := bilibiliStart(tracks, media.Track{ID: "bv:BV1Yiz3YxEJM.999", Source: media.SourceBilibili}); ok {
		t.Fatal("a CID the video no longer lists started a page")
	}
	bare := media.Track{ID: "bv:BV1Yiz3YxEJM", Source: media.SourceBilibili}
	if start, ok := bilibiliStart(tracks, bare); !ok || start != 0 {
		t.Fatalf("bare BV start %d %v", start, ok)
	}
	if _, ok := bilibiliStart(nil, bare); ok {
		t.Fatal("an empty video started")
	}
}

// TestBilibiliPartsList tells a video's pages in order from other lists.
func TestBilibiliPartsList(t *testing.T) {
	pages := biliPages()
	if !bilibiliParts(pages) {
		t.Fatal("three ordered pages are not a video's")
	}
	reordered := slices.Clone(pages)
	reordered[1], reordered[2] = reordered[2], reordered[1]
	mixed := slices.Clone(pages)
	mixed[0].Source = media.SourceNetEase
	bare := slices.Clone(pages)
	bare[0].ID = "bv:BV1Yiz3YxEJM"
	duplicate := slices.Clone(pages)
	duplicate[2].URL = duplicate[1].URL
	for name, tracks := range map[string][]media.Track{
		"reordered": reordered, "mixed": mixed, "bare BV": bare, "duplicate page": duplicate, "one page": pages[:1],
	} {
		if bilibiliParts(tracks) {
			t.Errorf("%s: taken for a video's pages", name)
		}
	}
}

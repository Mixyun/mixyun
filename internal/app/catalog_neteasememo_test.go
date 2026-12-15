package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/store"

	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// neteaseOwnLyrics answers the lyrics of the songs its answer maps a
// native ID to, as two synced lines, counting the requests NetEase Cloud
// Music's own lyrics took.
type neteaseOwnLyrics struct {
	srv  *httptest.Server
	asks atomic.Int32
}

func newNetEaseOwnLyrics(t *testing.T, answer func(w http.ResponseWriter) bool) *neteaseOwnLyrics {
	t.Helper()
	ne := &neteaseOwnLyrics{}
	ne.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ne.asks.Add(1)
		if r.URL.Path != "/weapi/song/lyric/v1" {
			http.NotFound(w, r)
			return
		}
		if answer != nil && !answer(w) {
			return
		}
		fmt.Fprint(w, `{"code":200,"lrc":{"lyric":"[00:01.000]first line\n[00:03.000]second line"}}`)
	}))
	t.Cleanup(ne.srv.Close)
	return ne
}

// neteaseLyricsCatalog is lyricsSources whose catalog asks NetEase Cloud
// Music, as the desktop does, for its own lyrics first.
func neteaseLyricsCatalog(t *testing.T, ne *neteaseOwnLyrics) *lyricsSources {
	t.Helper()
	ls := newLyricsSources(t)
	client := netease.New()
	client.BaseURL = ne.srv.URL
	ls.c.a.netease = client
	ls.c.a.matcher = &match.Matcher{}
	ls.lrclib = status(http.StatusNotFound, "")
	return ls
}

func neteaseTrack(id string) media.Track {
	return media.Track{ID: id, Source: media.SourceNetEase, Title: "Song", DurationMs: 200000}
}

func neteaseOff(t *testing.T, ls *lyricsSources, off bool) {
	t.Helper()
	if err := ls.c.a.settings.Update(func(s *settings.Settings) error {
		s.SourcesOff = slicesDelete(s.SourcesOff, settings.SourceNetEase)
		if off {
			s.SourcesOff = append(s.SourcesOff, settings.SourceNetEase)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func slicesDelete(items []string, item string) []string {
	out := items[:0]
	for _, it := range items {
		if it != item {
			out = append(out, it)
		}
	}
	return out
}

// TestLyricsNetEaseOwnKept keeps NetEase Cloud Music's own lyrics of a
// song, of a song and of the tracks matched to one, under the key they are
// read with: back to a song whose lyrics were read, after another song's,
// they are not asked for again.
func TestLyricsNetEaseOwnKept(t *testing.T) {
	ne := newNetEaseOwnLyrics(t, nil)
	ls := neteaseLyricsCatalog(t, ne)
	first, second := neteaseTrack("ne:1"), neteaseTrack("ne:2")
	for _, track := range []media.Track{first, second, first} {
		l, err := ls.c.Lyrics(context.Background(), track)
		if err != nil || l.Source != lyricssources.NetEaseSource || !l.Synced || len(l.Lines) != 2 {
			t.Fatalf("lyrics of %s = %+v, %v", track.ID, l, err)
		}
	}
	if n := ne.asks.Load(); n != 2 {
		t.Errorf("NetEase asked %d times for the lyrics of two songs, not twice", n)
	}
	set := ls.c.a.settings.Get().Lyrics
	kept := first.ID + " " + lyricsSetup(set) + " ne=true ne_id=ne:1"
	if _, ok := ls.c.a.lyricsMemo.get(kept); !ok {
		t.Errorf("the lyrics of %s are not kept under %q", first.ID, kept)
	}
	if _, ok := ls.c.a.lyricsMemo.get(first.ID); ok {
		t.Errorf("the lyrics of %s are kept under the track's ID alone, which nothing reads", first.ID)
	}
}

// TestLyricsNetEaseOwnOffNotAskedOrServed asks nothing of NetEase Cloud
// Music while its source is off, neither for lyrics nor from an entry kept
// while it was on, and asks again, from the entry kept, once it is on.
func TestLyricsNetEaseOwnOffNotAskedOrServed(t *testing.T) {
	ne := newNetEaseOwnLyrics(t, nil)
	ls := neteaseLyricsCatalog(t, ne)
	ctx := context.Background()
	track := neteaseTrack("ne:1")
	if l, err := ls.c.Lyrics(ctx, track); err != nil || l.Source != lyricssources.NetEaseSource {
		t.Fatalf("lyrics while NetEase is on = %+v, %v", l, err)
	}
	asked := ne.asks.Load()
	neteaseOff(t, ls, true)
	if _, err := ls.c.Lyrics(ctx, track); err == nil {
		t.Fatal("the lyrics kept while NetEase was on were served with the source off")
	}
	if n := ne.asks.Load(); n != asked {
		t.Errorf("NetEase was asked %d times with the source off", n-asked)
	}
	neteaseOff(t, ls, false)
	l, err := ls.c.Lyrics(ctx, track)
	if err != nil || l.Source != lyricssources.NetEaseSource {
		t.Fatalf("lyrics once NetEase is on again = %+v, %v", l, err)
	}
	if n := ne.asks.Load(); n != asked {
		t.Errorf("NetEase was asked again once on, though the lyrics were kept: %d asks", n)
	}
}

// TestLyricsNetEaseOwnOffFromStart asks nothing of a source turned off that
// never asked for the song's lyrics.
func TestLyricsNetEaseOwnOffFromStart(t *testing.T) {
	ne := newNetEaseOwnLyrics(t, nil)
	ls := neteaseLyricsCatalog(t, ne)
	neteaseOff(t, ls, true)
	if _, err := ls.c.Lyrics(context.Background(), neteaseTrack("ne:1")); err == nil {
		t.Fatal("lyrics of a source turned off were found")
	}
	if n := ne.asks.Load(); n != 0 {
		t.Errorf("NetEase was asked %d times with the source off", n)
	}
}

// TestLyricsNetEaseOwnOldKeyIgnored keeps an entry under the bare track ID
// the earlier versions wrote, which nothing reads: the lyrics are asked for
// at the key they are read with, and the old entry is not served.
func TestLyricsNetEaseOwnOldKeyIgnored(t *testing.T) {
	ne := newNetEaseOwnLyrics(t, nil)
	ls := neteaseLyricsCatalog(t, ne)
	ctx := context.Background()
	track := neteaseTrack("ne:1")
	ls.c.a.lyricsMemo.put(track.ID, lyrics.Lyrics{Synced: true, Source: lyricssources.NetEaseSource,
		Lines: []lyrics.Line{{TimeMs: 0, Text: "old line"}, {TimeMs: 9000, Text: "old line 2"}}})
	l, err := ls.c.Lyrics(ctx, track)
	if err != nil || l.Source != lyricssources.NetEaseSource || len(l.Lines) != 2 || l.Lines[0].Text != "first line" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if n := ne.asks.Load(); n != 1 {
		t.Errorf("NetEase asked %d times, not once: an old entry was served", n)
	}
}

// TestLyricsMatchedToNetEaseOffAsksNothing asks nothing of NetEase Cloud
// Music for the lyrics of a track matched to one of its recordings while its
// source is off, nor serves what it kept while it was on.
func TestLyricsMatchedToNetEaseOffAsksNothing(t *testing.T) {
	ne := newNetEaseOwnLyrics(t, nil)
	ls := neteaseLyricsCatalog(t, ne)
	known, err := store.Open(filepath.Join(t.TempDir(), "matches.json"), map[string]media.Track{})
	if err != nil {
		t.Fatal(err)
	}
	known.Set(map[string]media.Track{"spotify:matched": {ID: "ne:1", Source: media.SourceNetEase}})
	ls.c.a.matcher = match.New(noSearch{}, known)
	track := media.Track{ID: "spotify:matched", Source: media.SourceSpotify, Title: "Song", DurationMs: 200000}
	ctx := context.Background()
	if l, err := ls.c.Lyrics(ctx, track); err != nil || l.Source != lyricssources.NetEaseSource {
		t.Fatalf("lyrics of a matched track = %+v, %v", l, err)
	}
	asked := ne.asks.Load()
	neteaseOff(t, ls, true)
	if _, err := ls.c.Lyrics(ctx, track); err == nil {
		t.Fatal("the matched lyrics kept while NetEase was on were served with the source off")
	}
	if n := ne.asks.Load(); n != asked {
		t.Errorf("NetEase was asked %d times with the source off", n-asked)
	}
}

// TestNetEaseTranslationOffAsksNothing translates nothing through NetEase
// Cloud Music while its source is off: its lyrics aren't asked for, nor
// their translation.
func TestNetEaseTranslationOffAsksNothing(t *testing.T) {
	ne := newNetEaseOwnLyrics(t, nil)
	client := netease.New()
	client.BaseURL = ne.srv.URL
	a := &App{
		netease:  client,
		matcher:  &match.Matcher{},
		settings: testSettings(t, func(s *settings.Settings) { s.SourcesOff = append(s.SourcesOff, settings.SourceNetEase) }),
	}
	c := &Catalog{a: a}
	track := neteaseTrack("ne:1")
	l := lyrics.Lyrics{Synced: true, Source: lyricssources.NetEaseSource, Lines: []lyrics.Line{
		{TimeMs: 1000, Text: "first line"}, {TimeMs: 3000, Text: "second line"},
	}}
	if tr, ok := c.neteaseTranslation(context.Background(), track, l, "zh"); ok {
		t.Fatalf("translation with NetEase off = %+v", tr)
	}
	if n := ne.asks.Load(); n != 0 {
		t.Errorf("NetEase was asked %d times with the source off", n)
	}
}

// TestLyricsNetEaseOwnRematchedKeepsApart rematches a Spotify track from one
// NetEase Cloud Music recording to another between reads: the lyrics kept
// for the first recording aren't served for the second.
func TestLyricsNetEaseOwnRematchedKeepsApart(t *testing.T) {
	var second atomic.Bool
	ne := newNetEaseOwnLyrics(t, func(w http.ResponseWriter) bool {
		if second.Load() {
			fmt.Fprint(w, `{"code":200,"lrc":{"lyric":"[00:01.000]third line\n[00:03.000]fourth line"}}`)
			return false
		}
		return true
	})
	ls := neteaseLyricsCatalog(t, ne)
	known, err := store.Open(filepath.Join(t.TempDir(), "matches.json"), map[string]media.Track{})
	if err != nil {
		t.Fatal(err)
	}
	known.Set(map[string]media.Track{"spotify:x": {ID: "ne:1", Source: media.SourceNetEase}})
	ls.c.a.matcher = match.New(nil, known)
	track := media.Track{ID: "spotify:x", Source: media.SourceSpotify, Title: "Song", DurationMs: 200000}
	ctx := context.Background()
	l, err := ls.c.Lyrics(ctx, track)
	if err != nil || l.Source != lyricssources.NetEaseSource || len(l.Lines) != 2 || l.Lines[0].Text != "first line" {
		t.Fatalf("lyrics of the first recording = %+v, %v", l, err)
	}
	if n := ne.asks.Load(); n != 1 {
		t.Fatalf("NetEase asked %d times for the first recording, not once", n)
	}
	second.Store(true)
	known.Set(map[string]media.Track{"spotify:x": {ID: "ne:2", Source: media.SourceNetEase}})
	l, err = ls.c.Lyrics(ctx, track)
	if err != nil || l.Source != lyricssources.NetEaseSource || len(l.Lines) != 2 || l.Lines[0].Text != "third line" {
		t.Fatalf("lyrics of the second recording = %+v, %v", l, err)
	}
	if n := ne.asks.Load(); n != 2 {
		t.Errorf("NetEase asked %d times for two recordings, not twice: the first's lyrics were served", n)
	}
}

// TestLyricsNetEaseOwnSourceToggledDuringLookup turns NetEase Cloud Music
// off while its answer is being read: the answer is kept under the key the
// lookup began with (source on), isn't served once off, and is served again
// without another request once on.
func TestLyricsNetEaseOwnSourceToggledDuringLookup(t *testing.T) {
	var ls *lyricsSources
	var toggled atomic.Bool
	ne := newNetEaseOwnLyrics(t, func(http.ResponseWriter) bool {
		if toggled.CompareAndSwap(false, true) && ls != nil {
			_ = ls.c.a.settings.Update(func(s *settings.Settings) error {
				s.SourcesOff = append(s.SourcesOff, settings.SourceNetEase)
				return nil
			})
		}
		return true
	})
	ls = neteaseLyricsCatalog(t, ne)
	track := neteaseTrack("ne:1")
	ctx := context.Background()
	l, err := ls.c.Lyrics(ctx, track)
	if err != nil || l.Source != lyricssources.NetEaseSource || len(l.Lines) != 2 {
		t.Fatalf("lyrics started while on = %+v, %v", l, err)
	}
	if n := ne.asks.Load(); n != 1 {
		t.Fatalf("NetEase asked %d times, not once", n)
	}
	if _, err := ls.c.Lyrics(ctx, track); err == nil {
		t.Fatal("the answer kept while on was served with the source off")
	}
	if n := ne.asks.Load(); n != 1 {
		t.Errorf("NetEase was asked %d times with the source off", n-1)
	}
	neteaseOff(t, ls, false)
	if l, err := ls.c.Lyrics(ctx, track); err != nil || l.Source != lyricssources.NetEaseSource {
		t.Fatalf("lyrics once on again = %+v, %v", l, err)
	}
	if n := ne.asks.Load(); n != 1 {
		t.Errorf("NetEase was asked %d times, not once: the answer kept while on wasn't served", n-1)
	}
}

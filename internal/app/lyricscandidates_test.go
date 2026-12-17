package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

const lrclibMatchedLive = `{"trackName":"Song (Live)","artistName":"Artist","duration":200.4,
	"syncedLyrics":"[00:01.00]Live from LRCLIB\n[00:04.00]Again"}`

// TestLyricsCandidatesListsSources enumerates local, plugin and native
// candidates with their metadata, ranked by match quality.
func TestLyricsCandidatesListsSources(t *testing.T) {
	ls := newLyricsSources(t)
	ls.c.a.lyricsPicks = newLyricsPicks(t.TempDir())
	ls.unison = status(http.StatusOK, unisonSynced)
	ls.lrclib = status(http.StatusOK, `{"trackName":"Song","artistName":"Artist","duration":200.4,
		"syncedLyrics":"[00:01.00]From LRCLIB\n[00:04.00]Again"}`)
	release := ls.c.a.RegisterLyricsProvider(LyricsProvider{
		ID: "custom", Name: "Custom",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{Synced: true, Source: "Custom", Language: "ja", Lines: []lyrics.Line{
				{TimeMs: 1000, Text: "一行"}, {TimeMs: 4000, Text: "二行"},
			}}, nil
		},
	})
	defer release()
	cands, err := ls.c.LyricsCandidates(context.Background(), aSong)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]int{}
	for i, c := range cands {
		byKey[c.Key] = i
	}
	for _, key := range []string{settings.LyricsUnison, settings.LyricsLRCLIB, "custom"} {
		if _, ok := byKey[key]; !ok {
			t.Fatalf("no candidate for %q in %+v", key, cands)
		}
	}
	// LRCLIB named this recording, so it ranks first despite coming after
	// Unison in the source order. LRCLIB credits only Artist out of the
	// track's two artists, so the artist component contributes 0.35 / 2.
	if cands[0].Key != settings.LyricsLRCLIB || cands[0].Match != "same" || cands[0].Quality != 0.875 {
		t.Errorf("first candidate = %+v", cands[0])
	}
	custom := cands[byKey["custom"]]
	if custom.Language != "ja" || custom.Timeline != "line" || custom.Lines != 2 || custom.Source != "Custom" {
		t.Errorf("plugin candidate = %+v", custom)
	}
	unison := cands[byKey[settings.LyricsUnison]]
	if unison.Match != "unknown" || unison.Timeline != "line" || unison.Source != "Unison" {
		t.Errorf("Unison candidate = %+v", unison)
	}
}

// TestLyricsCandidatesNetEaseMetadata lists NetEase Cloud Music's lyrics
// with whether it has a translation and romanization, and marks the
// recording as the track's own.
func TestLyricsCandidatesNetEaseMetadata(t *testing.T) {
	ls := newLyricsSources(t)
	ls.c.a.lyricsPicks = newLyricsPicks(t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"code":200,
			"lrc":{"lyric":"[00:01.000]こんにちは\n[00:03.000]さようなら"},
			"tlyric":{"lyric":"[00:01.000]你好\n[00:03.000]再见"},
			"romalrc":{"lyric":"[00:01.000]konnichiwa\n[00:03.000]sayounara"}}`))
	}))
	defer srv.Close()
	ls.c.a.netease = netease.New()
	ls.c.a.netease.BaseURL = srv.URL
	track := media.Track{ID: "ne:123", Source: media.SourceNetEase, Title: "Song",
		Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200400}
	cands, err := ls.c.LyricsCandidates(context.Background(), track)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, c := range cands {
		if c.Key != settings.SourceNetEase {
			continue
		}
		found = true
		if !c.HasTranslation || !c.HasRomanization || c.Language != "ja" || c.RecordingID != "ne:123" ||
			c.Match != "same" || c.Quality < 0.9 {
			t.Errorf("NetEase candidate = %+v", c)
		}
	}
	if !found {
		t.Fatalf("no NetEase candidate in %+v", cands)
	}
}

func sourceOff(t *testing.T, c *Catalog, source string, off bool) {
	t.Helper()
	if err := c.a.settings.Update(func(s *settings.Settings) error {
		s.SourcesOff = slicesDelete(s.SourcesOff, source)
		if off {
			s.SourcesOff = append(s.SourcesOff, source)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestPickedLyricsRespectsSourceSwitches checks that a picked source turned
// off falls back to the automatic lookup instead of serving the kept
// lyrics, and answers again once it is back on; a plugin source falls back
// the same way.
func TestPickedLyricsRespectsSourceSwitches(t *testing.T) {
	ctx := context.Background()

	// NetEase Cloud Music picked, switched off, then on again.
	ne := newNetEaseOwnLyrics(t, nil)
	ls := neteaseLyricsCatalog(t, ne)
	ls.c.a.lyricsPicks = newLyricsPicks(t.TempDir())
	track := neteaseTrack("ne:1")
	if err := ls.c.SetLyricsPreference(track, LyricsPreference{
		SourceKey: settings.SourceNetEase, SourceName: lyricssources.NetEaseSource, RecordingID: "ne:1",
	}); err != nil {
		t.Fatal(err)
	}
	if l, err := ls.c.Lyrics(ctx, track); err != nil || l.Source != lyricssources.NetEaseSource {
		t.Fatalf("picked NetEase lyrics = %+v, %v", l, err)
	}
	asked := ne.asks.Load()
	neteaseOff(t, ls, true)
	if l, err := ls.c.Lyrics(ctx, track); err == nil {
		t.Fatalf("picked NetEase lyrics served with the source off: %+v", l)
	}
	if n := ne.asks.Load(); n != asked {
		t.Errorf("NetEase asked %d times with the source off", n-asked)
	}
	neteaseOff(t, ls, false)
	if l, err := ls.c.Lyrics(ctx, track); err != nil || l.Source != lyricssources.NetEaseSource {
		t.Fatalf("picked NetEase lyrics once on again = %+v, %v", l, err)
	}
	if n := ne.asks.Load(); n != asked {
		t.Errorf("NetEase asked again once on, though the lyrics were kept: %d asks", n-asked)
	}

	// A plugin source picked and removed: the automatic order answers.
	pl := newLyricsSources(t)
	pl.c.a.lyricsPicks = newLyricsPicks(t.TempDir())
	pl.unison = status(http.StatusOK, unisonSynced)
	release := pl.c.a.RegisterLyricsProvider(LyricsProvider{
		ID: "custom", Name: "Custom",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{Synced: true, Source: "Custom", Lines: []lyrics.Line{
				{TimeMs: 1000, Text: "一行"}, {TimeMs: 4000, Text: "二行"},
			}}, nil
		},
	})
	if err := pl.c.SetLyricsPreference(aSong, LyricsPreference{SourceKey: "custom", SourceName: "Custom"}); err != nil {
		t.Fatal(err)
	}
	if l, err := pl.c.Lyrics(ctx, aSong); err != nil || l.Source != "Custom" {
		t.Fatalf("picked plugin lyrics = %+v, %v", l, err)
	}
	release()
	if l, err := pl.c.Lyrics(ctx, aSong); err != nil || l.Source != "Unison" {
		t.Fatalf("picked plugin lyrics after the plugin left = %+v, %v", l, err)
	}
}

// TestLyricsHonorsPreference picks the saved source over the automatic
// order and local synced lyrics, and applies the saved timing.
func TestLyricsHonorsPreference(t *testing.T) {
	ls := newLyricsSources(t)
	ls.c.a.lyricsPicks = newLyricsPicks(t.TempDir())
	ls.unison = status(http.StatusOK, unisonSynced)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "Unison" {
		t.Fatalf("automatic: %+v, %v", l, err)
	}
	if err := ls.c.SetLyricsPreference(aSong, LyricsPreference{
		SourceKey: settings.LyricsLRCLIB, SourceName: "LRCLIB", OffsetMs: 350,
	}); err != nil {
		t.Fatal(err)
	}
	l, err := ls.c.Lyrics(context.Background(), aSong)
	if err != nil || l.Source != "LRCLIB" {
		t.Fatalf("picked: %+v, %v", l, err)
	}
	if d := ls.c.LyricsOffset(aSong, l); d != 350*time.Millisecond {
		t.Errorf("picked lyrics timing = %v", d)
	}
	if err := ls.c.ClearLyricsPreference(aSong); err != nil {
		t.Fatal(err)
	}
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "Unison" {
		t.Errorf("after clear: %+v, %v", l, err)
	}
}

// TestLyricsPreferenceOverLocal takes a picked online candidate over the
// synced .lrc beside a local file: a local FLAC's audio with online lyrics.
func TestLyricsPreferenceOverLocal(t *testing.T) {
	dir := t.TempDir()
	music := dir + "/music"
	writeMusicFile(t, music, "Quiet Field.flac", flacTagged(t, "TITLE=Quiet Field", "ARTIST=Ada Field"))
	writeMusicFile(t, music, "Quiet Field.lrc", []byte("[00:01.00]Local line\n[00:04.00]Second line\n"))
	x := lyricsIndex(t, dir, music)
	ls, _ := localLyricsSources(t, x)
	ls.c.a.lyricsPicks = newLyricsPicks(t.TempDir())
	ls.unison = status(http.StatusOK, unisonSynced)
	track := trackTitled(t, x, "Quiet Field")
	if l, err := ls.c.Lyrics(context.Background(), track); err != nil || l.Source != "Quiet Field.lrc" {
		t.Fatalf("automatic local: %+v, %v", l, err)
	}
	cands, err := ls.c.LyricsCandidates(context.Background(), track)
	if err != nil {
		t.Fatal(err)
	}
	hasLRC := false
	for _, c := range cands {
		hasLRC = hasLRC || c.Key == "lrc" && c.Source == "Quiet Field.lrc" && c.Timeline == "line"
	}
	if !hasLRC {
		t.Errorf("local candidates have no .lrc: %+v", cands)
	}
	if err := ls.c.SetLyricsPreference(track, LyricsPreference{SourceKey: settings.LyricsUnison, SourceName: "Unison"}); err != nil {
		t.Fatal(err)
	}
	if l, err := ls.c.Lyrics(context.Background(), track); err != nil || l.Source != "Unison" {
		t.Errorf("picked online over local: %+v, %v", l, err)
	}
}

func TestLyricsRejectPartialTitleWithoutFallback(t *testing.T) {
	ls := newLyricsSources(t)
	withSources(t, ls, false, settings.LyricsSource{Key: settings.LyricsLRCLIB})
	ls.lrclib = status(http.StatusOK, `{"trackName":"Love Song","artistName":"Artist","duration":180,
		"syncedLyrics":"[00:01.00]Wrong song\n[00:04.00]Again"}`)
	track := aSong
	track.Title = "Love Story"
	track.Artists = []media.Ref{{Name: "Artist"}}
	track.DurationMs = 180000
	if l, err := ls.c.Lyrics(t.Context(), track); err == nil || len(l.Lines) != 0 {
		t.Fatalf("accepted a partial title match: %+v, %v", l, err)
	}
}

// TestLyricsRematchOnAnotherVersion replaces an automatic pick that named
// another version of the song with the best matching candidate, and lets a
// confirmed preference pin the other version.
func TestLyricsRematchOnAnotherVersion(t *testing.T) {
	ls := newLyricsSources(t)
	ls.c.a.lyricsPicks = newLyricsPicks(t.TempDir())
	withSources(t, ls, false, settings.LyricsSource{Key: settings.LyricsLRCLIB}, settings.LyricsSource{Key: settings.LyricsUnison})
	ls.lrclib = status(http.StatusOK, lrclibMatchedLive)
	ls.unison = status(http.StatusOK, unisonSynced)
	l, err := ls.c.Lyrics(context.Background(), aSong)
	if err != nil || l.Source != "Unison" || l.Lines[0].Text != "From Unison" {
		t.Fatalf("rematched lyrics = %+v, %v", l, err)
	}
	// Confirming the live version in the preference pins LRCLIB's lyrics.
	if err := ls.c.SetLyricsPreference(aSong, LyricsPreference{
		SourceKey: settings.LyricsLRCLIB, SourceName: "LRCLIB",
		VersionConfirmed: true, RecordingVersion: "live",
	}); err != nil {
		t.Fatal(err)
	}
	best, err := ls.c.RematchLyrics(context.Background(), aSong)
	if err != nil || best.Key != settings.LyricsLRCLIB || best.Match != "different" {
		t.Errorf("confirmed rematch = %+v, %v", best, err)
	}
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "LRCLIB" {
		t.Errorf("confirmed lyrics = %+v, %v", l, err)
	}
}

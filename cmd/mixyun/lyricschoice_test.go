package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/browser"
	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

func disableBuiltinLyricsSources(t *testing.T, s *shell) {
	t.Helper()
	st := s.svc.Preferences.Get()
	st.Lyrics.LyricsSources = []settings.LyricsSource{
		{Key: settings.LyricsBetterLyrics, Off: true},
		{Key: settings.LyricsUnison, Off: true},
		{Key: settings.LyricsLRCLIB, Off: true},
		{Key: settings.LyricsYouTubeMusic, Off: true},
		{Key: settings.LyricsCaptions, Off: false},
	}
	st.SourcesOff = []string{settings.SourceYouTubeMusic}
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
}

func registerTestLyricsProviders(t *testing.T, s *shell) {
	t.Helper()
	t0 := testTracks[0]
	// Alpha: word-synced Japanese lyrics matching the track recording.
	r1 := s.a.RegisterLyricsProvider(app.LyricsProvider{
		ID: "alpha", Name: "Alpha",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{
				Synced:            true,
				Source:            "Alpha",
				Language:          "ja",
				MatchedTitle:      t0.Title,
				MatchedArtist:     t0.Artists[0].Name,
				MatchedDurationMs: t0.DurationMs,
				Lines: []lyrics.Line{
					{
						TimeMs: 0,
						Text:   "深夜の街",
						Words:  []lyrics.Word{{Text: "深夜の街", StartMs: 0, EndMs: 2000}},
					},
					{
						TimeMs: 60000,
						Text:   "静かな港",
						Words:  []lyrics.Word{{Text: "静かな港", StartMs: 60000, EndMs: 62000}},
					},
				},
			}, nil
		},
	})
	t.Cleanup(r1)

	// Beta: line-synced English lyrics with no recording metadata (VerdictUnknown).
	r2 := s.a.RegisterLyricsProvider(app.LyricsProvider{
		ID: "beta", Name: "Beta",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{
				Synced:   true,
				Source:   "Beta",
				Language: "en",
				Lines: []lyrics.Line{
					{TimeMs: 0, Text: "Beta line one"},
					{TimeMs: 60000, Text: "Beta line two"},
				},
			}, nil
		},
	})
	t.Cleanup(r2)

	// Gamma: plain text English lyrics.
	r3 := s.a.RegisterLyricsProvider(app.LyricsProvider{
		ID: "gamma", Name: "Gamma",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{
				Synced:   false,
				Source:   "Gamma",
				Language: "en",
				Lines: []lyrics.Line{
					{Text: "Gamma plain line"},
				},
			}, nil
		},
	})
	t.Cleanup(r3)

	// Delta: live version recording (VerdictDifferent).
	r4 := s.a.RegisterLyricsProvider(app.LyricsProvider{
		ID: "delta", Name: "Delta",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{
				Synced:            true,
				Source:            "Delta",
				Language:          "en",
				MatchedTitle:      t0.Title + " (Live)",
				MatchedArtist:     t0.Artists[0].Name,
				MatchedDurationMs: 200000,
				Lines: []lyrics.Line{
					{TimeMs: 0, Text: "Delta live intro"},
					{TimeMs: 60000, Text: "Delta live chorus"},
				},
			}, nil
		},
	})
	t.Cleanup(r4)

	// Inst: instrumental candidate (TimelineInstrumental).
	r5 := s.a.RegisterLyricsProvider(app.LyricsProvider{
		ID: "inst", Name: "Inst",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{
				Instrumental: true,
				Source:       "Inst",
			}, nil
		},
	})
	t.Cleanup(r5)
}

type playbackSnapshot struct {
	playing bool
	index   int
	pos     time.Duration
	uids    []string
	ids     []string
}

func snapshotPlayback(st player.State) playbackSnapshot {
	uids := make([]string, len(st.Queue))
	ids := make([]string, len(st.Queue))
	for i, it := range st.Queue {
		uids[i] = it.UID
		ids[i] = it.Track.ID
	}
	return playbackSnapshot{
		playing: st.Playing,
		index:   st.Index,
		pos:     st.Position,
		uids:    uids,
		ids:     ids,
	}
}

func assertPlaybackUnchanged(t *testing.T, s *shell, want playbackSnapshot) {
	t.Helper()
	got := snapshotPlayback(s.p.State())
	if got.playing != want.playing || got.index != want.index || got.pos != want.pos ||
		!slices.Equal(got.uids, want.uids) || !slices.Equal(got.ids, want.ids) {
		t.Fatalf("playback/queue changed:\n got: %+v\nwant: %+v", got, want)
	}
}

// trackingStream wraps testStream to count audio Load calls so we can prove
// switching lyrics candidates never reloads audio.
type trackingStream struct {
	testStream
	loads atomic.Int32
}

func (s *trackingStream) Load(url string, cue audio.Cue) error {
	s.loads.Add(1)
	return s.testStream.Load(url, cue)
}

func openLyricsChoiceShellAt(t *testing.T, dir string) (*shell, *app.App, *player.Player, *trackingStream) {
	t.Helper()
	for _, d := range []string{"data", "cache", "logs"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	settingsPath := filepath.Join(dir, "data", "settings.json")
	if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
		if err := os.WriteFile(settingsPath, []byte(`{"layout": "tiles"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	opts := app.Options{
		DataDir:       filepath.Join(dir, "data"),
		CacheDir:      filepath.Join(dir, "cache"),
		LogsDir:       filepath.Join(dir, "logs"),
		Builtin:       builtin.FS,
		Version:       "0.4.0",
		OutputDevices: func() ([]app.OutputDevice, error) { return nil, nil },
		Browsers:      &app.BrowserSignIn{Find: func() []browser.Browser { return nil }},
		Firewall:      &app.Firewall{},
	}
	a, err := app.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	stream := &trackingStream{}
	p := player.New(testPlayer{a: a}, stream, playertest.Device{}, player.Saved{})
	stream.testStream.mu.Lock()
	stream.testStream.p = p
	stream.testStream.mu.Unlock()
	registerFonts()
	s := newShell(a, p)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true}
	s.loads["tools"] = &loaded[tools.Status]{done: true}
	for _, tr := range testTracks {
		s.loads["related-"+tr.ID] = &loaded[[]media.Shelf]{done: true}
	}
	disableBuiltinLyricsSources(t, s)
	return s, a, p, stream
}

// TestLyricsChoiceListsRankedCandidates checks that opening the desktop lyrics
// choice dialog lists ranked candidates with source, language, timeline,
// line count, match confidence, and recording metadata.
func TestLyricsChoiceListsRankedCandidates(t *testing.T) {
	s, a, p, _ := openLyricsChoiceShellAt(t, t.TempDir())
	t.Cleanup(func() { p.Close(); a.Close() })
	registerTestLyricsProviders(t, s)

	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })

	tt := testerOf(t, s, 1280, 960)
	s.open("/lyrics")
	until(t, s, tt, "initial lyrics", func() bool { return tt.HasText("深夜の街") })

	click(t, s, tt, locales.LyricsChoiceOpen())
	until(t, s, tt, "candidates", func() bool { return tt.HasText("Alpha") && tt.HasText("Delta") })

	texts := tt.Texts()
	// Ranked order: Alpha (same recording) before Beta (unknown) before Gamma (plain) before Delta (different version).
	iAlpha := slices.Index(texts, "Alpha")
	iBeta := slices.Index(texts, "Beta")
	iGamma := slices.Index(texts, "Gamma")
	iDelta := slices.Index(texts, "Delta")
	if iAlpha < 0 || iBeta <= iAlpha || iGamma <= iBeta || iDelta <= iGamma {
		t.Fatalf("candidates not in ranked order (Alpha=%d, Beta=%d, Gamma=%d, Delta=%d): %q", iAlpha, iBeta, iGamma, iDelta, texts)
	}

	for _, want := range []string{
		locales.LyricsChoiceActive(),
		locales.LyricsChoiceTimelineWord(),
		locales.LyricsChoiceTimelineLine(),
		locales.LyricsChoiceTimelinePlain(),
		locales.LyricsChoiceTimelineInstrumental(),
		locales.LyricsLangJapanese(),
		locales.LyricsLangEnglish(),
		locales.LyricsChoiceLines(2),
		locales.LyricsChoiceLines(1),
		locales.LyricsChoiceMatchUnknown(),
		locales.LyricsChoiceVersion(locales.LyricsChoiceVersionLive()),
		"Midnight City (Live) — M83 · 3:20",
	} {
		if !tt.HasText(want) {
			t.Errorf("dialog missing %q in %q", want, texts)
		}
	}
	// Alpha has recording match percentage and Delta has different version percentage.
	if !slices.ContainsFunc(texts, func(txt string) bool { return strings.HasPrefix(txt, "recording match · ") }) {
		t.Errorf("missing recording match percentage in %q", texts)
	}
	if !slices.ContainsFunc(texts, func(txt string) bool { return strings.HasPrefix(txt, "different version · ") }) {
		t.Errorf("missing different version percentage in %q", texts)
	}
}

// TestLyricsChoicePickConfirmRejectAndReset verifies manual candidate picking,
// recording confirmation, recording rejection, timing offset adjustment, and
// resetting to default without interrupting playback or altering the queue.
func TestLyricsChoicePickConfirmRejectAndReset(t *testing.T) {
	s, a, p, stream := openLyricsChoiceShellAt(t, t.TempDir())
	t.Cleanup(func() { p.Close(); a.Close() })
	registerTestLyricsProviders(t, s)

	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	s.p.Seek(59 * time.Second)
	s.settle(t, func(st player.State) bool { return st.Position == 59*time.Second })

	snap := snapshotPlayback(s.p.State())
	loadsBefore := stream.loads.Load()

	tt := testerOf(t, s, 1280, 960)
	show(s, tt, "/now-playing")
	until(t, s, tt, "page lyrics", func() bool { return tt.HasText("深夜の街") })

	// Open from the Now Playing page rail button.
	click(t, s, tt, locales.LyricsChoiceOpen())
	until(t, s, tt, "candidates", func() bool { return tt.HasText("Beta") && tt.HasText("Delta") })

	// 1. Manually pick Beta.
	click(t, s, tt, locales.LyricsChoiceUseLabel("Beta"))
	until(t, s, tt, "Beta lyrics", func() bool { return tt.HasText("Beta line one") })
	if pref := s.svc.Catalog.LyricsPreference(testTracks[0]); pref.SourceKey != "beta" || pref.SourceName != "Beta" {
		t.Fatalf("after picking Beta, pref = %+v", pref)
	}
	assertPlaybackUnchanged(t, s, snap)

	// 2. Confirm Delta's live recording.
	click(t, s, tt, locales.LyricsChoiceConfirmLabel("Delta"))
	until(t, s, tt, "Delta lyrics", func() bool { return tt.HasText("Delta live intro") })
	if pref := s.svc.Catalog.LyricsPreference(testTracks[0]); pref.SourceKey != "delta" || !pref.VersionConfirmed || pref.RecordingVersion != lyricssources.VersionLive {
		t.Fatalf("after confirming Delta, pref = %+v", pref)
	}
	if !tt.HasText(locales.LyricsChoiceConfirmed()) {
		t.Errorf("confirmed pill missing: %q", tt.Texts())
	}
	assertPlaybackUnchanged(t, s, snap)

	// 3. Adjust timing offset inside the dialog (+1s earlier with Shift+Earlier).
	pressNamed(t, s, tt, ui.Shift, locales.LyricsTimingEarlier())
	if ly, ok := s.loads["lyrics:"+testTracks[0].ID].(*loaded[lyrics.Lyrics]); !ok || !ly.done {
		t.Fatalf("lyrics not loaded after timing change")
	} else if got := s.svc.Catalog.LyricsOffset(testTracks[0], ly.value); got != time.Second {
		t.Fatalf("offset = %v, want 1s", got)
	}
	if pref := s.svc.Catalog.LyricsPreference(testTracks[0]); pref.OffsetMs != 1000 {
		t.Fatalf("persisted offsetMs = %d, want 1000", pref.OffsetMs)
	}
	assertPlaybackUnchanged(t, s, snap)

	// 3b. Switch translation source via the UI selector.
	// Select in one interaction, before draining unrelated background updates.
	label := locales.LyricsChoiceTranslationAuto()
	reveal(tt, label)
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	click(t, s, tt, "Unison")
	if pref := s.svc.Catalog.LyricsPreference(testTracks[0]); pref.TranslationSource != app.TranslationUnison {
		t.Fatalf("persisted translationSource = %q, want %q", pref.TranslationSource, app.TranslationUnison)
	}
	assertPlaybackUnchanged(t, s, snap)

	// 4. Reject Delta's matched recording -> clears confirmation and switches to next eligible candidate (Alpha).
	click(t, s, tt, locales.LyricsChoiceRejectLabel("Delta"))
	until(t, s, tt, "fallback after reject", func() bool { return tt.HasText("深夜の街") })
	if pref := s.svc.Catalog.LyricsPreference(testTracks[0]); pref.VersionConfirmed || pref.SourceKey != "alpha" || pref.OffsetMs != 0 {
		t.Fatalf("after rejecting Delta, pref = %+v", pref)
	}
	if !tt.HasText(locales.LyricsChoiceRejected()) {
		t.Errorf("rejected pill missing: %q", tt.Texts())
	}
	assertPlaybackUnchanged(t, s, snap)

	// 5. Reset to default -> clears preference and restores automatic state.
	click(t, s, tt, locales.LyricsChoiceReset())
	until(t, s, tt, "automatic summary", func() bool {
		return tt.HasText(locales.LyricsChoiceAutomaticSource("Alpha")) && !tt.HasText(locales.LyricsChoiceRejected())
	})
	if pref := s.svc.Catalog.LyricsPreference(testTracks[0]); !pref.Empty() {
		t.Fatalf("after reset, pref = %+v", pref)
	}
	assertPlaybackUnchanged(t, s, snap)

	if stream.loads.Load() != loadsBefore {
		t.Errorf("audio stream reloaded %d times while changing lyrics choices", stream.loads.Load()-loadsBefore)
	}
}

// TestLyricsChoicePersistsAcrossRestarts verifies that chosen source,
// recording confirmation, timing offset, and translation source persist across
// app restarts, and reset removes the persisted state.
func TestLyricsChoicePersistsAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	t0 := testTracks[0]

	// First run: pick and confirm Delta, adjust timing, set translation source.
	s1, a1, p1, _ := openLyricsChoiceShellAt(t, dir)
	registerTestLyricsProviders(t, s1)
	s1.p.PlayTracks(testTracks, 0)
	s1.settle(t, func(st player.State) bool { return st.Playing })
	tt1 := testerOf(t, s1, 1280, 960)
	s1.open("/lyrics")
	until(t, s1, tt1, "initial lyrics", func() bool { return tt1.HasText("深夜の街") })
	click(t, s1, tt1, locales.LyricsChoiceOpen())
	until(t, s1, tt1, "candidates", func() bool { return tt1.HasText("Delta") })
	click(t, s1, tt1, locales.LyricsChoiceConfirmLabel("Delta"))
	until(t, s1, tt1, "Delta lyrics", func() bool { return tt1.HasText("Delta live intro") })
	pressNamed(t, s1, tt1, ui.Shift, locales.LyricsTimingEarlier())
	s1.setLyricsTranslationSource(t0, app.TranslationUnison)
	p1.Close()
	a1.Close()

	// Second run on the same DataDir: verifies saved state is restored and shown.
	s2, a2, p2, _ := openLyricsChoiceShellAt(t, dir)
	t.Cleanup(func() { p2.Close(); a2.Close() })
	registerTestLyricsProviders(t, s2)
	s2.p.PlayTracks(testTracks, 0)
	s2.settle(t, func(st player.State) bool { return st.Playing })
	tt2 := testerOf(t, s2, 1280, 960)
	s2.open("/lyrics")
	until(t, s2, tt2, "restored Delta lyrics", func() bool { return tt2.HasText("Delta live intro") })

	pref := s2.svc.Catalog.LyricsPreference(t0)
	if pref.SourceKey != "delta" || !pref.VersionConfirmed || pref.RecordingVersion != lyricssources.VersionLive ||
		pref.OffsetMs != 1000 || pref.TranslationSource != app.TranslationUnison {
		t.Fatalf("restored pref = %+v", pref)
	}
	click(t, s2, tt2, locales.LyricsChoiceOpen())
	until(t, s2, tt2, "restored candidates", func() bool { return tt2.HasText("Delta") && tt2.HasText("Beta") })
	if !tt2.HasText(locales.LyricsChoiceChosen()) || !tt2.HasText(locales.LyricsChoiceConfirmed()) {
		t.Errorf("restored badges missing: %q", tt2.Texts())
	}
	if got := s2.drafts["lyrics-timing-dialog"].text; got != "1 s earlier" {
		t.Errorf("restored timing field = %q, want %q", got, "1 s earlier")
	}

	// Reset removes persisted preference.
	click(t, s2, tt2, locales.LyricsChoiceReset())
	until(t, s2, tt2, "reset to automatic", func() bool { return tt2.HasText("深夜の街") })
	if got := s2.svc.Catalog.LyricsPreference(t0); !got.Empty() {
		t.Fatalf("after reset, pref = %+v", got)
	}
}

// TestLyricsChoiceNowPlayingEmptyFallback ensures the lyrics choice control is
// still reachable on the Now Playing page when automatic lookup finds nothing.
func TestLyricsChoiceNowPlayingEmptyFallback(t *testing.T) {
	s, a, p, _ := openLyricsChoiceShellAt(t, t.TempDir())
	t.Cleanup(func() { p.Close(); a.Close() })

	// Only a different-version candidate exists, so automatic lookup returns not found.
	t0 := testTracks[0]
	rel := s.a.RegisterLyricsProvider(app.LyricsProvider{
		ID: "liveonly", Name: "LiveOnly",
		Query: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{
				Synced:        true,
				Source:        "LiveOnly",
				Language:      "en",
				MatchedTitle:  t0.Title + " (Live)",
				MatchedArtist: t0.Artists[0].Name,
				Lines:         []lyrics.Line{{TimeMs: 0, Text: "Live rescue line"}},
			}, nil
		},
	})
	t.Cleanup(rel)

	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 960)
	show(s, tt, "/now-playing")
	until(t, s, tt, "empty fallback button", func() bool { return tt.HasText(locales.LyricsChoiceOpen()) })

	click(t, s, tt, locales.LyricsChoiceOpen())
	until(t, s, tt, "candidate list", func() bool { return tt.HasText("LiveOnly") })
	click(t, s, tt, locales.LyricsChoiceConfirmLabel("LiveOnly"))
	until(t, s, tt, "rescued lyrics", func() bool { return tt.HasText("Live rescue line") })
}

// TestLyricsChoicePseudoLocale checks that all strings in the lyrics choice
// dialog come from the catalogs under en-XA.
func TestLyricsChoicePseudoLocale(t *testing.T) {
	usePseudoLocale(t)
	s, a, p, _ := openLyricsChoiceShellAt(t, t.TempDir())
	t.Cleanup(func() { p.Close(); a.Close() })
	registerTestLyricsProviders(t, s)

	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 960)
	s.panel = ""
	s.refreshChrome()
	tt.SetLocale("en-XA")
	xa := locales.In("en-XA")

	s.open("/lyrics")
	until(t, s, tt, "lyrics", func() bool { return tt.HasText("深夜の街") })
	click(t, s, tt, xa.LyricsChoiceOpen())
	until(t, s, tt, "candidates", func() bool { return tt.HasText("Alpha") && tt.HasText("Delta") })

	names := []string{
		"Midnight City", "M83", "Hurry Up, We're Dreaming",
		"Midnight City (Live) — M83 · 3:20",
		"Alpha", "Beta", "Gamma", "Delta", "Inst",
		"深夜の街", "静かな港", "Unison",
	}
	checkPseudo(t, "Lyrics choice dialog", tt.Texts(), names...)
}

func TestCandMatchesPrefEmptySourceUsesDisplaySource(t *testing.T) {
	cand := lyricssources.Candidate{Key: "plugin-key"}
	if !candMatchesPref(cand, app.LyricsPreference{SourceKey: "plugin-key", SourceName: "plugin-key"}) {
		t.Fatal("empty-source candidate should match its display source by key")
	}
	if !candMatchesPref(cand, app.LyricsPreference{SourceName: "plugin-key"}) {
		t.Fatal("empty-source candidate should match a source name equal to its key")
	}
	if candMatchesPref(cand, app.LyricsPreference{SourceKey: "plugin-key", SourceName: "other"}) {
		t.Fatal("empty-source candidate matched a different source name")
	}
}

func TestLyricsChoiceEmptySourceCandidateKeepsPickedState(t *testing.T) {
	s, a, p, _ := openLyricsChoiceShellAt(t, t.TempDir())
	t.Cleanup(func() { p.Close(); a.Close() })
	t0 := testTracks[0]
	cand := lyricssources.Candidate{
		Key: "plugin-key", Source: "", Language: "en",
		Timeline: lyricssources.TimelineLine, Lines: 2, Quality: 1, Match: lyricssources.VerdictSame,
		Lyrics: lyrics.Lyrics{
			Synced: true, Language: "en",
			MatchedTitle: t0.Title, MatchedArtist: t0.Artists[0].Name, MatchedDurationMs: t0.DurationMs,
			Lines: []lyrics.Line{{TimeMs: 0, Text: "Empty source line one"}, {TimeMs: 1000, Text: "Empty source line two"}},
		},
	}
	s.loads["lyrics-candidates:"+t0.ID] = &loaded[[]lyricssources.Candidate]{done: true, value: []lyricssources.Candidate{cand}}
	s.loads["lyrics:"+t0.ID] = &loaded[lyrics.Lyrics]{done: true, value: cand.Lyrics}

	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 960)
	show(s, tt, "/")
	s.openLyricsChoice(t0)
	until(t, s, tt, "empty source candidate", func() bool { return tt.HasText("plugin-key") })

	click(t, s, tt, locales.LyricsChoiceUseLabel("plugin-key"))
	until(t, s, tt, "chosen empty-source candidate", func() bool { return tt.HasText(locales.LyricsChoiceChosen()) })
	if pref := s.svc.Catalog.LyricsPreference(t0); pref.SourceKey != "plugin-key" || pref.SourceName != "plugin-key" {
		t.Fatalf("after picking empty-source candidate, pref = %+v", pref)
	}
	if !tt.HasText(locales.LyricsChoiceUsing()) {
		t.Errorf("Use button did not switch to the using label: %q", tt.Texts())
	}

	click(t, s, tt, locales.LyricsChoiceConfirmLabel("plugin-key"))
	until(t, s, tt, "confirmed empty-source candidate", func() bool { return tt.HasText(locales.LyricsChoiceConfirmed()) })
	if pref := s.svc.Catalog.LyricsPreference(t0); !pref.VersionConfirmed || pref.SourceKey != "plugin-key" {
		t.Fatalf("after confirming empty-source candidate, pref = %+v", pref)
	}
}

func TestLyricsChoiceFetchesLyricsWithoutLyricsView(t *testing.T) {
	s, a, p, _ := openLyricsChoiceShellAt(t, t.TempDir())
	t.Cleanup(func() { p.Close(); a.Close() })
	registerTestLyricsProviders(t, s)
	t0 := testTracks[0]

	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 960)
	show(s, tt, "/")
	if _, ok := s.loads["lyrics:"+t0.ID]; ok {
		t.Fatalf("lyrics loaded before opening dialog on home page")
	}

	s.openLyricsChoice(t0)
	until(t, s, tt, "dialog lyrics loaded", func() bool {
		return tt.HasText(locales.LyricsChoiceAutomaticSource("Alpha")) &&
			tt.HasText(locales.LyricsTimingEarlier()) &&
			!tt.HasText(locales.LyricsChoiceTimingUnavailable())
	})

	// Picking a candidate invalidates the lyrics cache; the open dialog must
	// fetch them again so its summary and timing stay in step.
	click(t, s, tt, locales.LyricsChoiceUseLabel("Beta"))
	until(t, s, tt, "refetched Beta lyrics", func() bool {
		l, ok := s.loads["lyrics:"+t0.ID].(*loaded[lyrics.Lyrics])
		return ok && l.done && l.err == nil && l.value.Source == "Beta" &&
			tt.HasText(locales.LyricsChoiceChosenSource("Beta")) &&
			tt.HasText(locales.LyricsTimingEarlier())
	})
}

func TestLyricsChoiceResetClearsTimingWithoutLyricsView(t *testing.T) {
	s, a, p, _ := openLyricsChoiceShellAt(t, t.TempDir())
	t.Cleanup(func() { p.Close(); a.Close() })
	registerTestLyricsProviders(t, s)
	t0 := testTracks[0]

	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 960)
	show(s, tt, "/")
	s.openLyricsChoice(t0)
	until(t, s, tt, "dialog lyrics loaded", func() bool {
		return tt.HasText(locales.LyricsChoiceAutomaticSource("Alpha")) && tt.HasText(locales.LyricsTimingEarlier())
	})
	pressNamed(t, s, tt, ui.Shift, locales.LyricsTimingEarlier())
	until(t, s, tt, "offset applied", func() bool {
		l, ok := s.loads["lyrics:"+t0.ID].(*loaded[lyrics.Lyrics])
		return ok && l.done && l.err == nil && s.svc.Catalog.LyricsOffset(t0, l.value) == time.Second
	})

	click(t, s, tt, locales.LyricsChoiceClose())
	s.invalidateTrackLyrics(t0)
	s.openLyricsChoice(t0)
	until(t, s, tt, "timing restored in dialog", func() bool {
		l, ok := s.loads["lyrics:"+t0.ID].(*loaded[lyrics.Lyrics])
		return ok && l.done && l.err == nil && s.svc.Catalog.LyricsOffset(t0, l.value) == time.Second &&
			s.drafts["lyrics-timing-dialog"].text == "1 s earlier"
	})

	click(t, s, tt, locales.LyricsChoiceReset())
	until(t, s, tt, "timing reset", func() bool {
		l, ok := s.loads["lyrics:"+t0.ID].(*loaded[lyrics.Lyrics])
		return ok && l.done && l.err == nil && s.svc.Catalog.LyricsOffset(t0, l.value) == 0 &&
			s.drafts["lyrics-timing-dialog"].text == locales.LyricsTimingNone()
	})
	if pref := s.svc.Catalog.LyricsPreference(t0); !pref.Empty() {
		t.Fatalf("after reset, pref = %+v", pref)
	}
}

package lyricssources

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

func candidateTrack() media.Track {
	return media.Track{ID: "yt:abcdefghijk", Source: media.SourceYouTube, Title: "Song",
		Artists: []media.Ref{{Name: "Artist"}}, DurationMs: 200000}
}

func syncedLines(text string) lyrics.Lyrics {
	return lyrics.Lyrics{Synced: true, Source: text, Lines: []lyrics.Line{
		{TimeMs: 1000, Text: text + " one"}, {TimeMs: 4000, Text: text + " two"},
	}}
}

func TestTimelineOf(t *testing.T) {
	word := syncedLines("w")
	word.Lines[0].Words = []lyrics.Word{{Text: "w", StartMs: 1000, EndMs: 1500}}
	for _, c := range []struct {
		name string
		l    lyrics.Lyrics
		want Timeline
	}{
		{"word", word, TimelineWord},
		{"line", syncedLines("l"), TimelineLine},
		{"plain", lyrics.Plain("one\ntwo", "p"), TimelinePlain},
		{"instrumental", lyrics.Lyrics{Instrumental: true}, TimelineInstrumental},
	} {
		if got := TimelineOf(c.l); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestRecordingVersion(t *testing.T) {
	for title, want := range map[string]string{
		"Song":                   VersionStudio,
		"Song (Remastered 2011)": VersionStudio,
		"Song (Live)":            VersionLive,
		"Song (Live at Wembley)": VersionLive,
		"Song (Instrumental)":    VersionInstrumental,
		"Song (Off Vocal)":       VersionInstrumental,
		"Song (Club Remix)":      VersionRemix,
		"Song (Acoustic)":        VersionAcoustic,
		"Song (Cover)":           VersionCover,
		"Song (Demo)":            VersionDemo,
		"Song (Sped Up)":         VersionAltered,
		"":                       "",
	} {
		if got := RecordingVersion(title); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
}

func TestScoreCandidateExplainsMatch(t *testing.T) {
	track := candidateTrack()
	same := NewCandidate("lrclib", lyrics.Lyrics{
		Synced: true, Source: "LRCLIB",
		MatchedTitle: "Song", MatchedArtist: "Artist", MatchedDurationMs: 200000,
		Lines: []lyrics.Line{{TimeMs: 0, Text: "one"}, {TimeMs: 1000, Text: "two"}},
	}, CandidateInfo{})
	if s := ScoreCandidate(track, same); s.Verdict != VerdictSame || s.Total < 0.9 || s.VersionFactor != 1 {
		t.Errorf("same recording: %+v", s)
	}
	live := NewCandidate("lrclib", lyrics.Lyrics{
		Synced: true, Source: "LRCLIB",
		MatchedTitle: "Song (Live)", MatchedArtist: "Artist", MatchedDurationMs: 200000,
		Lines: []lyrics.Line{{TimeMs: 0, Text: "one"}, {TimeMs: 1000, Text: "two"}},
	}, CandidateInfo{})
	if s := ScoreCandidate(track, live); s.Verdict != VerdictDifferent || s.VersionFactor != 0.25 || s.Total >= 0.5 {
		t.Errorf("live recording: %+v", s)
	}
	// A different artist is the same song by another artist, uncertain.
	otherArtist := NewCandidate("lrclib", lyrics.Lyrics{
		Synced: true, Source: "LRCLIB",
		MatchedTitle: "Song", MatchedArtist: "Someone Else", MatchedDurationMs: 200000,
		Lines: []lyrics.Line{{TimeMs: 0, Text: "one"}, {TimeMs: 1000, Text: "two"}},
	}, CandidateInfo{})
	if s := ScoreCandidate(track, otherArtist); s.Verdict != VerdictUncertain {
		t.Errorf("other artist: %+v", s)
	}
	unknown := NewCandidate("unison", syncedLines("u"), CandidateInfo{})
	if s := ScoreCandidate(track, unknown); s.Verdict != VerdictUnknown || s.Total != 0.5 || s.Reason == "" {
		t.Errorf("no matched record: %+v", s)
	}
}

func TestCandidateMetadataAndScored(t *testing.T) {
	l := lyrics.Lyrics{Synced: true, Source: "NetEase Cloud Music", Language: "ja",
		Lines: []lyrics.Line{{TimeMs: 0, Text: "a"}, {TimeMs: 1000, Text: "b"}}}
	c := NewCandidate(settings.SourceNetEase, l, CandidateInfo{HasTranslation: true, HasRomanization: true})
	if c.Source != "NetEase Cloud Music" || c.Language != "ja" || c.Timeline != TimelineLine ||
		c.Lines != 2 || !c.HasTranslation || !c.HasRomanization {
		t.Fatalf("candidate = %+v", c)
	}
	c = c.Scored(candidateTrack())
	if c.Match != VerdictUnknown || c.Quality != 0.5 || c.NeedsRematch() {
		t.Errorf("scored unknown = %+v", c)
	}
}

func TestRankAndChooseCandidates(t *testing.T) {
	track := candidateTrack()
	set := settings.Lyrics{LyricsSources: []settings.LyricsSource{
		{Key: settings.LyricsLRCLIB}, {Key: settings.LyricsUnison}, {Key: settings.LyricsBetterLyrics},
	}}
	matched := func(title string) lyrics.Lyrics {
		return lyrics.Lyrics{Synced: true, Source: title,
			MatchedTitle: title, MatchedArtist: "Artist", MatchedDurationMs: 200000,
			Lines: []lyrics.Line{{TimeMs: 0, Text: title}, {TimeMs: 1000, Text: "two"}}}
	}
	same := NewCandidate(settings.LyricsLRCLIB, matched("Song"), CandidateInfo{})
	unknown := NewCandidate(settings.LyricsUnison, syncedLines("unison"), CandidateInfo{})
	uncertain := NewCandidate(settings.LyricsBetterLyrics, lyrics.Lyrics{Synced: true, Source: "Better Lyrics",
		MatchedTitle: "Song", MatchedArtist: "Someone Else", MatchedDurationMs: 200000,
		Lines: []lyrics.Line{{TimeMs: 0, Text: "one"}, {TimeMs: 1000, Text: "two"}}}, CandidateInfo{})
	different := NewCandidate(settings.LyricsLRCLIB, matched("Song (Live)"), CandidateInfo{})
	ranked := RankCandidates(track, []Candidate{different, uncertain, unknown, same}, set)
	want := []MatchVerdict{VerdictSame, VerdictUnknown, VerdictUncertain, VerdictDifferent}
	for i, c := range ranked {
		if c.Match != want[i] {
			t.Fatalf("rank %d = %s, want %s (all %+v)", i, c.Match, want[i], ranked)
		}
	}
	// Equal candidates tie-break by the user's source order.
	a := NewCandidate(settings.LyricsUnison, syncedLines("a"), CandidateInfo{})
	b := NewCandidate(settings.LyricsLRCLIB, syncedLines("b"), CandidateInfo{})
	ranked = RankCandidates(track, []Candidate{a, b}, set)
	if ranked[0].Key != settings.LyricsLRCLIB {
		t.Errorf("source order tie-break: %+v", ranked)
	}
	// Choose picks the best eligible; a pin of another version needs confirmation.
	cands := []Candidate{different, same, unknown}
	if got, ok := ChooseCandidate(track, cands, set, "", false); !ok || got.Match != VerdictSame {
		t.Errorf("automatic pick = %+v, %v", got, ok)
	}
	if got, ok := ChooseCandidate(track, cands, set, settings.LyricsLRCLIB, false); !ok || got.Match != VerdictSame {
		t.Errorf("pinned lrclib should fall back to same version: %+v, %v", got, ok)
	}
	if got, ok := ChooseCandidate(track, cands, set, settings.LyricsLRCLIB, true); !ok || got.Quality <= 0 {
		t.Errorf("confirmed pick = %+v, %v", got, ok)
	}
	different = different.Scored(track)
	if !different.NeedsRematch() || !uncertain.Scored(track).NeedsRematch() || unknown.NeedsRematch() {
		t.Errorf("NeedsRematch: different %v, uncertain %v, unknown %v",
			different.NeedsRematch(), uncertain.Scored(track).NeedsRematch(), unknown.NeedsRematch())
	}
}

func TestGatherAsksEveryEnabledSource(t *testing.T) {
	set := settings.Lyrics{LyricsSources: []settings.LyricsSource{
		{Key: settings.LyricsUnison}, {Key: settings.LyricsLRCLIB, Off: true}, {Key: settings.LyricsBetterLyrics},
	}}
	var asked []string
	lookups := map[string]Lookup{
		settings.LyricsUnison: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			asked = append(asked, settings.LyricsUnison)
			return syncedLines("unison"), nil
		},
		settings.LyricsLRCLIB: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			asked = append(asked, settings.LyricsLRCLIB)
			return syncedLines("lrclib"), nil
		},
		settings.LyricsBetterLyrics: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			asked = append(asked, settings.LyricsBetterLyrics)
			return lyrics.Lyrics{}, errors.New("down")
		},
		"plugin-a": func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			asked = append(asked, "plugin-a")
			return syncedLines("plugin"), nil
		},
	}
	answers := Gather(context.Background(), candidateTrack(), lyrics.Query{Title: "Song"}, set, lookups)
	if len(answers) != 3 {
		t.Fatalf("answers = %+v", answers)
	}
	if len(asked) != 3 || asked[0] != settings.LyricsUnison || asked[1] != settings.LyricsBetterLyrics || asked[2] != "plugin-a" {
		t.Errorf("asked = %v", asked)
	}
	if answers[0].Key != settings.LyricsUnison || answers[0].Err != nil ||
		answers[1].Key != settings.LyricsBetterLyrics || answers[1].Err == nil ||
		answers[2].Key != "plugin-a" || answers[2].Lyrics.Source != "plugin" {
		t.Errorf("answers = %+v", answers)
	}
}

func TestLocalCandidatesListsLRC(t *testing.T) {
	dir := t.TempDir()
	audio := filepath.Join(dir, "track.flac")
	if err := os.WriteFile(audio, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "track.lrc"), []byte("[00:01.00]First\n[00:03.00]Second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cands := LocalCandidates([]string{audio})
	if len(cands) != 1 || cands[0].Key != "lrc" || cands[0].Source != "track.lrc" || !cands[0].Lyrics.Synced {
		t.Fatalf("local candidates = %+v", cands)
	}
}

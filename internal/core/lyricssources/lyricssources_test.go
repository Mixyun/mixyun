package lyricssources

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

func TestAskOrderAndWordPreference(t *testing.T) {
	lineSynced := lyrics.Lyrics{
		Synced: true,
		Source: "LRCLIB",
		Lines:  []lyrics.Line{{TimeMs: 1000, Text: "hello"}},
	}
	wordSynced := lyrics.Lyrics{
		Synced: true,
		Source: "BetterLyrics",
		Lines: []lyrics.Line{{
			TimeMs: 1000,
			Text:   "hello world",
			Words: []lyrics.Word{
				{Text: "hello ", StartMs: 1000, EndMs: 1400},
				{Text: "world", StartMs: 1400, EndMs: 2000},
			},
		}},
	}

	set := settings.Lyrics{
		LyricsSources: []settings.LyricsSource{
			{Key: settings.LyricsLRCLIB},
			{Key: settings.LyricsBetterLyrics},
		},
		LyricsPreferWords: true,
	}
	got, err := Ask(context.Background(), media.Track{ID: "yt:1", Title: "Song"}, lyrics.Query{Title: "Song"}, set, map[string]Lookup{
		settings.LyricsLRCLIB:       func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) { return lineSynced, nil },
		settings.LyricsBetterLyrics: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) { return wordSynced, nil },
	})
	if err != nil {
		t.Fatalf("Ask failed: %v", err)
	}
	if got.Source != "BetterLyrics" || !got.WordTimed() {
		t.Fatalf("expected word-timed BetterLyrics to win, got %+v", got)
	}
}

func TestLocalLyricsBesideFile(t *testing.T) {
	dir := t.TempDir()
	audioPath := filepath.Join(dir, "track.flac")
	lrcPath := filepath.Join(dir, "track.lrc")
	if err := os.WriteFile(audioPath, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lrcPath, []byte("[00:01.00]第一行\n[00:03.50]第二行\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, ok := LocalLyrics([]string{audioPath})
	if !ok || !l.Synced || len(l.Lines) != 2 || l.Lines[0].Text != "第一行" {
		t.Fatalf("unexpected LocalLyrics: ok=%v, l=%+v", ok, l)
	}
}

func TestAskExtraPluginSourcesAfterKnownSources(t *testing.T) {
	known := lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{{TimeMs: 1000, Text: "known"}, {TimeMs: 2000, Text: "two"}}}
	extra := lyrics.Lyrics{Synced: true, Source: "Plugin", Lines: []lyrics.Line{{TimeMs: 1000, Text: "extra"}, {TimeMs: 2000, Text: "two"}}}
	set := settings.Lyrics{LyricsSources: []settings.LyricsSource{{Key: settings.LyricsLRCLIB}}}
	tasks := 0
	got, err := Ask(context.Background(), media.Track{ID: "yt:1", Title: "Song"}, lyrics.Query{Title: "Song"}, set, map[string]Lookup{
		settings.LyricsLRCLIB: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			return lyrics.Lyrics{}, lyrics.ErrNotFound
		},
		"plugin-source": func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			tasks++
			return extra, nil
		},
	})
	if err != nil || got.Source != "Plugin" || tasks != 1 {
		t.Fatalf("lyrics = %+v, %v; tasks %d", got, err, tasks)
	}
	// A synced native answer stops before extra plugin sources are asked.
	tasks = 0
	got, err = Ask(context.Background(), media.Track{ID: "yt:1", Title: "Song"}, lyrics.Query{Title: "Song"}, set, map[string]Lookup{
		settings.LyricsLRCLIB: func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) { return known, nil },
		"plugin-source": func(context.Context, media.Track, lyrics.Query) (lyrics.Lyrics, error) {
			tasks++
			return extra, nil
		},
	})
	if err != nil || got.Source != "LRCLIB" || tasks != 0 {
		t.Fatalf("native first: lyrics = %+v, %v; tasks %d", got, err, tasks)
	}
}

func TestParseNetEase(t *testing.T) {
	l, ok := ParseNetEase(netease.SongLyrics{
		LRC: "[00:01.00]Line 1\n[00:05.00]Line 2\n",
	})
	if !ok || !l.Synced || len(l.Lines) != 2 || l.Source != NetEaseSource {
		t.Fatalf("unexpected ParseNetEase LRC: ok=%v l=%+v", ok, l)
	}
	inst, ok := ParseNetEase(netease.SongLyrics{PureMusic: true})
	if !ok || !inst.Instrumental {
		t.Fatalf("expected instrumental, got ok=%v inst=%+v", ok, inst)
	}
}

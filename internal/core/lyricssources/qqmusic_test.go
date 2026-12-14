package lyricssources

import (
	"context"
	"errors"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
)

func TestQQMusicMID(t *testing.T) {
	const mid = "003OUlho2HcRHA"
	for _, c := range []struct {
		name  string
		track media.Track
		mid   string
		ok    bool
	}{
		{"its own recording", media.Track{ID: "qq:" + mid, Source: media.SourceQQMusic}, mid, true},
		{"a queue entry of only the ID", media.Track{ID: "qq:" + mid}, mid, true},
		{"a MID that isn't one", media.Track{ID: "qq:short", Source: media.SourceQQMusic}, "", false},
		{"another source", media.Track{ID: "ne:42", Source: media.SourceNetEase}, "", false},
		{"an ID of another source", media.Track{ID: "yt:abcdefghijk", Source: media.SourceQQMusic}, "", false},
		{"no ID", media.Track{Source: media.SourceQQMusic}, "", false},
	} {
		mid, ok := QQMusicMID(c.track)
		if ok != c.ok || mid != c.mid {
			t.Errorf("%s: MID %q, %v; want %q, %v", c.name, mid, ok, c.mid, c.ok)
		}
	}
}

const qqSampleLRC = "[ti:Sample]\n[00:01.00]First line\n[00:04.50]Second line\n[00:09.25]Third line\n"

func TestParseQQMusic(t *testing.T) {
	l, ok := ParseQQMusic(qqmusic.SongLyrics{MID: "003OUlho2HcRHA", LRC: qqSampleLRC, Translation: "[00:01.00]Uno"})
	if !ok || !l.Synced || l.Source != QQMusicSource || len(l.Lines) != 3 {
		t.Fatalf("lyrics = %+v, %v", l, ok)
	}
	if l.Lines[0].Text != "First line" || l.Lines[0].TimeMs != 1000 || l.Lines[2].TimeMs != 9250 {
		t.Errorf("lines = %+v", l.Lines)
	}

	// A piece of music has no sung lines, and no lines at all.
	l, ok = ParseQQMusic(qqmusic.SongLyrics{MID: "003OUlho2HcRHA", Instrumental: true})
	if !ok || !l.Instrumental || l.Source != QQMusicSource || len(l.Lines) != 0 {
		t.Errorf("instrumental: %+v, %v", l, ok)
	}

	// A line or none shows as no lyrics: one line would never move.
	for name, lrc := range map[string]string{
		"one line": "[00:01.00]Only line",
		"nothing":  "",
		"no times": "First line\nSecond line",
	} {
		if l, ok := ParseQQMusic(qqmusic.SongLyrics{LRC: lrc}); ok {
			t.Errorf("%s: lyrics = %+v", name, l)
		}
	}
}

// qqCustomize has QQ Music on or off as on says.
func qqCustomize(on bool) settings.Customize {
	c := settings.Default().Customize
	if !on {
		c.SourcesOff = []string{settings.SourceQQMusic}
	}
	return c
}

func TestQQMusicLyrics(t *testing.T) {
	qqTrack := media.Track{ID: "qq:003OUlho2HcRHA", Source: media.SourceQQMusic, Title: "Same Title"}
	asked := ""
	fetch := func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
		asked = mid
		return qqmusic.SongLyrics{MID: mid, LRC: qqSampleLRC}, nil
	}

	l, ok, err := QQMusicLyrics(context.Background(), qqTrack, qqCustomize(true), fetch)
	if err != nil || !ok || l.Source != QQMusicSource || asked != "003OUlho2HcRHA" {
		t.Errorf("on: lyrics = %+v, %v, %v; asked %q", l, ok, err, asked)
	}

	// Switched off, QQ Music isn't asked at all.
	asked = ""
	if _, ok, err := QQMusicLyrics(context.Background(), qqTrack, qqCustomize(false), fetch); ok || err != nil || asked != "" {
		t.Errorf("off: ok %v, %v; asked %q", ok, err, asked)
	}

	// A track of another source is never QQ Music's own, even with the same
	// title.
	asked = ""
	ne := media.Track{ID: "ne:42", Source: media.SourceNetEase, Title: "Same Title"}
	if _, ok, err := QQMusicLyrics(context.Background(), ne, qqCustomize(true), fetch); ok || err != nil || asked != "" {
		t.Errorf("other source: ok %v, %v; asked %q", ok, err, asked)
	}
}

// TestQQMusicLyricsPastNoLyrics tells a recording QQ Music has no lyrics of,
// and one whose answer shows no lyrics, from a failure to answer.
func TestQQMusicLyricsPastNoLyrics(t *testing.T) {
	track := media.Track{ID: "qq:003OUlho2HcRHA", Source: media.SourceQQMusic}
	for name, fetch := range map[string]func(context.Context, string) (qqmusic.SongLyrics, error){
		"no lyrics": func(context.Context, string) (qqmusic.SongLyrics, error) {
			return qqmusic.SongLyrics{}, qqmusic.ErrNoLyrics
		},
		"too few lines": func(context.Context, string) (qqmusic.SongLyrics, error) {
			return qqmusic.SongLyrics{LRC: "[00:01.00]Only line"}, nil
		},
	} {
		l, ok, err := QQMusicLyrics(context.Background(), track, qqCustomize(true), fetch)
		if ok || err != nil || len(l.Lines) != 0 {
			t.Errorf("%s: %+v, %v, %v", name, l, ok, err)
		}
	}

	// A source that couldn't be asked is a failure, which the caller may
	// show as such but never caches as the lyrics of the track.
	down := errors.New("qqmusic: QQ Music answered HTTP 429")
	if _, ok, err := QQMusicLyrics(context.Background(), track, qqCustomize(true),
		func(context.Context, string) (qqmusic.SongLyrics, error) { return qqmusic.SongLyrics{}, down }); ok || !errors.Is(err, down) {
		t.Errorf("down: ok %v, %v", ok, err)
	}
	if _, ok, err := QQMusicLyrics(context.Background(), track, qqCustomize(true),
		func(context.Context, string) (qqmusic.SongLyrics, error) {
			return qqmusic.SongLyrics{}, context.Canceled
		}); ok || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: ok %v, %v", ok, err)
	}
}

// TestQQMusicLyricsCancelled asks with a context that ends first: no answer,
// and no lyrics kept.
func TestQQMusicLyricsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, ok, err := QQMusicLyrics(ctx, media.Track{ID: "qq:003OUlho2HcRHA", Source: media.SourceQQMusic}, qqCustomize(true),
		func(ctx context.Context, _ string) (qqmusic.SongLyrics, error) {
			return qqmusic.SongLyrics{}, ctx.Err()
		})
	if ok || !errors.Is(err, context.Canceled) {
		t.Errorf("ok %v, %v", ok, err)
	}
}

// qqOriginalLRC is lyrics of a song in three languages, with a blank line
// before the song starts, a line sung twice at one time, and times in
// milliseconds.
const qqOriginalLRC = "[ti:Sample]\n[00:00.00]\n[00:01.20]ああ サンプル\n[00:04.123]Hello world\n[00:04.123]Same time\n[00:09.25]最後の行"

// qqTranslatedLRC translates three of those lines, in the same times, and
// leaves one without a translation.
const qqTranslatedLRC = "[by:someone]\n[00:01.20]啊 示例\n[00:04.12]你好世界\n[00:09.25]"

// TestAlignQQMusicTranslation puts QQ Music's translation on the line of the
// lyrics sung at its time: by the time, not by the line's number, for lines
// missing from the translation, two lines at one time, and times in
// milliseconds.
func TestAlignQQMusicTranslation(t *testing.T) {
	l, ok := ParseQQMusic(qqmusic.SongLyrics{LRC: qqOriginalLRC})
	if !ok || len(l.Lines) != 5 || l.Language != "ja" {
		t.Fatalf("lyrics = %+v, %v", l, ok)
	}
	tr, ok := AlignQQMusicTranslation(qqmusic.SongLyrics{LRC: qqOriginalLRC, Translation: qqTranslatedLRC}, l, "zh")
	if !ok || len(tr.Lines) != 5 {
		t.Fatalf("translation = %+v, %v", tr, ok)
	}
	want := []string{"", "啊 示例", "你好世界", "你好世界", ""}
	for i, line := range tr.Lines {
		if line.Text != want[i] {
			t.Errorf("line %d, at %d ms: %q, want %q", i, l.Lines[i].TimeMs, line.Text, want[i])
		}
		if line.Romanized != "" {
			t.Errorf("line %d: romanized %q, though QQ Music's roma is encrypted", i, line.Romanized)
		}
	}
	if tr.From != "ja" || tr.To != "zh" {
		t.Errorf("from %q to %q", tr.From, tr.To)
	}
}

// TestAlignQQMusicTranslationLanguages shows QQ Music's translation only in
// the language it is written in: Chinese for a translation into Chinese, and
// none for another language, or traditional characters.
func TestAlignQQMusicTranslationLanguages(t *testing.T) {
	l, ok := ParseQQMusic(qqmusic.SongLyrics{LRC: qqOriginalLRC})
	if !ok {
		t.Fatal("no lyrics")
	}
	for _, to := range []string{"en", "zh-Hant", "zh-TW", "", "ja"} {
		if tr, ok := AlignQQMusicTranslation(qqmusic.SongLyrics{Translation: qqTranslatedLRC}, l, to); ok {
			t.Errorf("to %q: translation = %+v", to, tr)
		}
	}
	// The characters QQ Music writes are the simplified ones, which a
	// request for simplified Chinese takes.
	if tr, ok := AlignQQMusicTranslation(qqmusic.SongLyrics{Translation: qqTranslatedLRC}, l, "zh-Hans"); !ok || tr.Lines[1].Text != "啊 示例" {
		t.Errorf("to zh-Hans: translation = %+v, %v", tr, ok)
	}
	// A translation in English shows for English.
	english := "[00:01.20]The you and to my love\n[00:04.123]And the world is yours\n[00:09.25]Never to be"
	l, ok = ParseQQMusic(qqmusic.SongLyrics{LRC: qqOriginalLRC})
	if !ok {
		t.Fatal("no lyrics")
	}
	if tr, ok := AlignQQMusicTranslation(qqmusic.SongLyrics{Translation: english}, l, "en"); !ok ||
		tr.Lines[1].Text != "The you and to my love" || tr.Lines[2].Text != "And the world is yours" {
		t.Errorf("English translation = %+v, %v", tr, ok)
	}
}

// TestAlignQQMusicTranslationNothing tells no translation of lyrics that
// have none, of a piece of music, or of a translation that says the same
// words as the lyrics.
func TestAlignQQMusicTranslationNothing(t *testing.T) {
	l, ok := ParseQQMusic(qqmusic.SongLyrics{LRC: "[00:01.00]La la\n[00:05.00]La la la"})
	if !ok {
		t.Fatal("no lyrics")
	}
	for name, found := range map[string]qqmusic.SongLyrics{
		"none":  {},
		"same":  {Translation: "[00:01.00]La la\n[00:05.00]La la la"},
		"empty": {Translation: "[00:01.00]\n[00:05.00]"},
	} {
		if tr, ok := AlignQQMusicTranslation(found, l, "zh"); ok {
			t.Errorf("%s: translation = %+v", name, tr)
		}
	}
	instr, ok := ParseQQMusic(qqmusic.SongLyrics{Instrumental: true})
	if !ok {
		t.Fatal("no instrumental lyrics")
	}
	if tr, ok := AlignQQMusicTranslation(qqmusic.SongLyrics{Translation: qqTranslatedLRC}, instr, "zh"); ok {
		t.Errorf("instrumental: translation = %+v", tr)
	}
}

// TestQQMusicLyricsOfKeepsTheAnswer tells the lyrics of a song and the answer
// of QQ Music they came from, translation and all, in one ask.
func TestQQMusicLyricsOfKeepsTheAnswer(t *testing.T) {
	track := media.Track{ID: "qq:003OUlho2HcRHA", Source: media.SourceQQMusic}
	asks := 0
	fetch := func(_ context.Context, mid string) (qqmusic.SongLyrics, error) {
		asks++
		return qqmusic.SongLyrics{MID: mid, LRC: qqOriginalLRC, Translation: qqTranslatedLRC}, nil
	}
	l, found, ok, err := QQMusicLyricsOf(context.Background(), track, qqCustomize(true), fetch)
	if err != nil || !ok || asks != 1 || found.Translation != qqTranslatedLRC || len(l.Lines) != 5 {
		t.Fatalf("lyrics = %+v, answer = %+v, %v; asked %d times", l, found, err, asks)
	}
	// Switched off, there is no answer to keep.
	if _, found, ok, err := QQMusicLyricsOf(context.Background(), track, qqCustomize(false), fetch); ok || err != nil || found.LRC != "" || asks != 1 {
		t.Errorf("off: answer = %+v, %v; asked %d times", found, err, asks)
	}
}

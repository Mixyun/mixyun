package lyricssources

import (
	"context"
	"errors"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// QQMusicSource names QQ Music as the source of lyrics.
const QQMusicSource = "QQ Music"

// QQMusicMID returns the MID of track's own recording on QQ Music: of a
// track of QQ Music, and of a queue entry of an older version that holds
// only the ID of the recording, "qq:MID". ok is false for tracks of any
// other source, whose recording on QQ Music, if there is one, is another
// song.
func QQMusicMID(track media.Track) (mid string, ok bool) {
	if track.RecordingSource() != media.SourceQQMusic {
		return "", false
	}
	_, mid, err := media.ParseID(track.ID)
	if err != nil || !qqmusic.ValidMID(mid) {
		return "", false
	}
	return mid, true
}

// QQMusicLyrics returns QQ Music's own lyrics of track, when track is a
// recording of QQ Music and the user left QQ Music on in customize: the
// lyrics of that recording, which are of it alone, not those of a match
// elsewhere. fetch asks QQ Music for the lyrics of a MID.
//
// ok is false for a track of another source, and for one QQ Music has no
// lyrics of, which QQMusicLyrics returns as no error: it is past those that
// the other sources of lyrics are asked. err is QQ Music's failure to
// answer, which the caller may log and may ask the other sources past too.
func QQMusicLyrics(ctx context.Context, track media.Track, customize settings.Customize,
	fetch func(context.Context, string) (qqmusic.SongLyrics, error)) (l lyrics.Lyrics, ok bool, err error) {
	l, _, ok, err = QQMusicLyricsOf(ctx, track, customize, fetch)
	return l, ok, err
}

// QQMusicLyricsOf is QQMusicLyrics, with too the answer of QQ Music the
// lyrics were made of, which holds their translation when QQ Music has one:
// the words of the song, and the same song's translation, come in one answer.
// found is the zero SongLyrics when ok is false.
func QQMusicLyricsOf(ctx context.Context, track media.Track, customize settings.Customize,
	fetch func(context.Context, string) (qqmusic.SongLyrics, error)) (l lyrics.Lyrics, found qqmusic.SongLyrics, ok bool, err error) {
	mid, ok := QQMusicMID(track)
	if !ok || !customize.SourceOn(settings.SourceQQMusic) {
		return lyrics.Lyrics{}, qqmusic.SongLyrics{}, false, nil
	}
	found, err = fetch(ctx, mid)
	if errors.Is(err, qqmusic.ErrNoLyrics) {
		return lyrics.Lyrics{}, qqmusic.SongLyrics{}, false, nil
	}
	if err != nil {
		return lyrics.Lyrics{}, qqmusic.SongLyrics{}, false, err
	}
	if l, ok = ParseQQMusic(found); !ok {
		return lyrics.Lyrics{}, qqmusic.SongLyrics{}, false, nil
	}
	return l, found, true, nil
}

// ParseQQMusic converts the lyrics QQ Music has of a song into
// lyrics.Lyrics. ok is false for an answer of too few lines to show as the
// lyrics of a song, which is how QQ Music answers "no lyrics" other than by
// ErrNoLyrics.
func ParseQQMusic(found qqmusic.SongLyrics) (lyrics.Lyrics, bool) {
	if found.Instrumental {
		return lyrics.Lyrics{Instrumental: true, Lines: []lyrics.Line{}, Source: QQMusicSource}, true
	}
	lines := lyrics.ParseLRC(found.LRC)
	if len(lines) < 2 {
		return lyrics.Lyrics{}, false
	}
	l := lyrics.Timed(lines, QQMusicSource)
	l.Language = lyrics.GuessLanguage(l.Lines)
	return l, true
}

// AlignQQMusicTranslation aligns QQ Music's translation of its lyrics l to
// l's lines, by their times as AlignLRC does, when QQ Music wrote the
// translation in the language to: to of "zh" for a translation in Chinese,
// as QQ Music has them. None for a song without one, a translation of
// another language than to, or lyrics of another source.
//
// QQ Music's romanization, its roma, comes encrypted (see A.md): none is
// made here in its place, and TranslatedLine.Romanized stays empty.
func AlignQQMusicTranslation(found qqmusic.SongLyrics, l lyrics.Lyrics, to string) (lyrics.Translation, bool) {
	if found.Translation == "" || len(l.Lines) == 0 || to == "" {
		return lyrics.Translation{}, false
	}
	// Only a translation in the language asked for shows as it: the one
	// QQ Music has is in its own language, Chinese, and says so.
	if !sameLyricsLanguage(lyrics.GuessLanguage(lyrics.ParseLRC(found.Translation)), to) {
		return lyrics.Translation{}, false
	}
	meanings := lyrics.AlignLRC(l.Lines, found.Translation)
	tr := lyrics.Translation{From: l.Language, To: to, Lines: make([]lyrics.TranslatedLine, len(l.Lines))}
	some := false
	for i, line := range l.Lines {
		text := strings.TrimSpace(meanings[i])
		if text == "" || text == line.Text {
			continue
		}
		tr.Lines[i].Text = text
		some = true
	}
	if !some {
		return lyrics.Translation{}, false
	}
	return tr, true
}

// sameLyricsLanguage tells whether lyrics in the language lang are in the
// language to, a code of ISO 639-1 that may name a region or a script, as
// "pt-BR" or "zh-Hant": Chinese of a script other than the one to names is
// another language, as a translation in simplified characters isn't one in
// traditional ones.
func sameLyricsLanguage(lang, to string) bool {
	lang, to = strings.ToLower(lang), strings.ToLower(to)
	if lang == "" || to == "" {
		return false
	}
	if lang == to {
		return true
	}
	base, toBase := lang, to
	if i := strings.IndexByte(base, '-'); i >= 0 {
		base = base[:i]
	}
	if i := strings.IndexByte(toBase, '-'); i >= 0 {
		toBase = toBase[:i]
	}
	if base != toBase {
		return false
	}
	if base == "zh" {
		// QQ Music's translation is in simplified characters: a translation
		// into traditional ones isn't one.
		for _, part := range strings.Split(to, "-") {
			switch part {
			case "hant", "tw", "hk", "mo":
				return false
			}
		}
	}
	return true
}

package lyricssources

import (
	"context"
	"errors"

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
	mid, ok := QQMusicMID(track)
	if !ok || !customize.SourceOn(settings.SourceQQMusic) {
		return lyrics.Lyrics{}, false, nil
	}
	found, err := fetch(ctx, mid)
	if errors.Is(err, qqmusic.ErrNoLyrics) {
		return lyrics.Lyrics{}, false, nil
	}
	if err != nil {
		return lyrics.Lyrics{}, false, err
	}
	if l, ok = ParseQQMusic(found); !ok {
		return lyrics.Lyrics{}, false, nil
	}
	return l, true, nil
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

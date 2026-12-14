package qqmusic

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
	"unicode/utf8"
)

// SongLyrics are the lyrics QQ Music has of the recording a MID names, as the
// song's page hands them out: the LRC text of the lyrics, and of their
// translation when QQ Music has one.
type SongLyrics struct {
	// MID is the MID of the song the lyrics are of.
	MID string
	// LRC is the lyrics in the LRC format, timed line by line, as QQ Music
	// writes them: "[mm:ss.xx]text" lines, metadata lines such as "[ti:…]",
	// and possibly several times on one line. Plain lyrics come without
	// times, and "" only with Instrumental set.
	LRC string
	// Instrumental is set for a recording QQ Music has no sung lyrics of,
	// as a piece of music: LRC then holds no more than the placeholder line
	// QQ Music puts at 0 ms in place of lyrics.
	Instrumental bool
	// Translation is the LRC text of a translation of LRC, timed to the
	// same lines; "" when QQ Music has none.
	Translation string
	// Code is the code the lyrics module answered with: 0 when it answered
	// with lyrics.
	Code int
}

var (
	// ErrNoLyrics is returned when QQ Music has no lyrics of a song: a MID
	// it doesn't know, or a song it has none of. It is a final answer, not
	// a source that is down.
	ErrNoLyrics = errors.New("qqmusic: no lyrics of this song")
	// errLyricAnswer is returned for an answer that is not the lyrics its
	// request asked for: not base64, encrypted after all, too large, or
	// not text at all.
	errLyricAnswer = errors.New("qqmusic: malformed lyrics answer")
)

// MaxLRC bounds the bytes of the lyrics of one song, before and after
// decoding; longer payloads are malformed, not lyrics.
const MaxLRC = 1 << 20

// noLyricsCode is the lyrics module's answer for a song it has no lyrics of,
// as for a MID that names no song.
const noLyricsCode = 24001

// Lyrics returns the lyrics QQ Music has of the song mid names, and their
// translation when it has one, from the gateway's public lyrics module. It
// asks by MID alone (the module takes the numeric song ID as 0), asks for the
// text unencrypted, and returns ErrNoLyrics for a song QQ Music has none of.
//
// The payload QQ Music calls qrc, its word-by-word timing, and its roma
// (romanization) come encrypted and are not read (see A.md).
func (c *Client) Lyrics(ctx context.Context, mid string) (SongLyrics, error) {
	if !ValidMID(mid) {
		return SongLyrics{}, fmt.Errorf("qqmusic: %q is not a song MID", mid)
	}
	data, err := c.post(ctx, lyricsRequest(mid))
	if err != nil {
		return SongLyrics{}, err
	}
	return parseLyrics(data, mid)
}

// lyricsRequest asks the gateway's lyrics module for the LRC text of a song
// and its translation, unencrypted and without the word-by-word timing.
// "crypt": 0 is what makes the module answer with plain base64 LRC instead of
// the encrypted payload; "qrc": 0 and "roma": 0 keep the encrypted extras out
// of the answer.
func lyricsRequest(mid string) map[string]any {
	return map[string]any{
		"comm": map[string]any{"uin": 0, "format": "json", "ct": 11, "cv": "1003006"},
		"req_0": map[string]any{
			"module": "music.musichallSong.PlayLyricInfo",
			"method": "GetPlayLyricInfo",
			"param": map[string]any{
				"songMID": mid, "songID": 0, "crypt": 0, "lrc_txt": 0,
				"qrc": 0, "trans": 1, "roma": 0, "format": "json",
			},
		},
	}
}

type lyricsAnswer struct {
	Code *int `json:"code"`
	Req  struct {
		Code *int       `json:"code"`
		Data *lyricData `json:"data"`
	} `json:"req_0"`
}

// lyricData is the lyrics module's record. Every field is base64 of a text;
// the module sets crypt to 1 when it answered with encrypted ones instead.
type lyricData struct {
	Lyric string  `json:"lyric"`
	Trans string  `json:"trans"`
	Crypt flexInt `json:"crypt"`
}

func parseLyrics(data []byte, mid string) (SongLyrics, error) {
	var a lyricsAnswer
	if err := json.Unmarshal(data, &a); err != nil {
		return SongLyrics{}, fmt.Errorf("qqmusic: reading the lyrics answer: %w", err)
	}
	if a.Code == nil || a.Req.Code == nil {
		return SongLyrics{}, errors.New("qqmusic: lyrics answer without a code")
	}
	if *a.Code != 0 {
		return SongLyrics{}, fmt.Errorf("qqmusic: QQ Music answered code %d for the lyrics of %s", *a.Code, mid)
	}
	l := SongLyrics{MID: mid, Code: *a.Req.Code}
	if l.Code == noLyricsCode {
		return SongLyrics{}, ErrNoLyrics
	}
	if l.Code != 0 {
		return SongLyrics{}, fmt.Errorf("qqmusic: the lyrics module answered code %d for %s", l.Code, mid)
	}
	d := a.Req.Data
	if d == nil {
		return SongLyrics{}, ErrNoLyrics
	}
	if d.Crypt != 0 {
		return SongLyrics{}, errLyricAnswer
	}
	lrc, err := lyricText(d.Lyric)
	if err != nil {
		return SongLyrics{}, err
	}
	if lrc == "" {
		return SongLyrics{}, ErrNoLyrics
	}
	l.LRC = lrc
	l.Instrumental = onlyPlaceholderLine(lrc)
	if d.Trans != "" {
		// A translation that can't be read is no reason to lose the
		// lyrics themselves.
		if trans, err := lyricText(d.Trans); err == nil {
			l.Translation = trans
		}
	}
	return l, nil
}

// lyricText decodes one base64 text of the lyrics answer and returns it as
// text with CRLF line endings made LF and the HTML entities the gateway
// sometimes writes unescaped. "" for an empty field.
func lyricText(field string) (string, error) {
	if len(field) > MaxLRC*2 {
		return "", fmt.Errorf("%w: %d bytes of base64", errLyricAnswer, len(field))
	}
	if field == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(field))
	if err != nil {
		return "", fmt.Errorf("%w: %v", errLyricAnswer, err)
	}
	if len(raw) > MaxLRC {
		return "", fmt.Errorf("%w: %d bytes", errLyricAnswer, len(raw))
	}
	if !utf8.Valid(raw) {
		return "", fmt.Errorf("%w: not text", errLyricAnswer)
	}
	text := strings.TrimSpace(strings.ReplaceAll(string(raw), "\r\n", "\n"))
	if strings.Contains(text, "&") {
		text = html.UnescapeString(text)
	}
	return text, nil
}

// onlyPlaceholderLine reports whether lrc has a single timed line, at 0 ms:
// which is what QQ Music answers for a recording it has no lyrics of, a piece
// of music, rather than the empty answer it gives for a song it has none of
// at all.
func onlyPlaceholderLine(lrc string) bool {
	timed, first := 0, ""
	for raw := range strings.SplitSeq(lrc, "\n") {
		raw = strings.TrimSpace(raw)
		if raw == "" || !strings.HasPrefix(raw, "[") {
			continue
		}
		// A metadata line such as "[ti:…]" doesn't start with a time; a
		// timed one starts "[mm:ss".
		if len(raw) < 2 || raw[1] < '0' || raw[1] > '9' {
			continue
		}
		end := strings.IndexByte(raw, ']')
		if end < 0 {
			continue
		}
		if timed == 0 {
			first = raw[:end+1]
		}
		timed++
	}
	return timed == 1 && isZeroTime(first)
}

// isZeroTime reports whether tag is a time of 0, as "[00:00.00]".
func isZeroTime(tag string) bool {
	for _, r := range tag {
		if r != '[' && r != ']' && r != ':' && r != '.' && r != '0' {
			return false
		}
	}
	return true
}

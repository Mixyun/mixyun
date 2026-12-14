package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// Lyrics beside a NAS track are read over the same WebDAV root as its
// audio: the .lrc of the same name in the same folder (nas_lyrics.go).
// They are bounded to maxLRC, never followed off the configured host, and
// decoded as UTF-8, UTF-16 with a BOM, or GB18030 for older Chinese files.
var (
	errNASLyrics     = errors.New("NAS: cannot read lyrics")
	errNASLyricsNone = errors.New("NAS: no lyrics beside the file")
)

// nasSourceSetting is the NAS music source's key once the independent
// source switch is present; keeping the check here makes a disabled NAS
// source stop reading its .lrc over the network too.
const nasSourceSetting = "nas"

// nasLyrics returns the lyrics of a NAS track from the .lrc beside it.
func (c *Catalog) nasLyrics(ctx context.Context, track media.Track) (lyrics.Lyrics, bool) {
	if track.Source != media.SourceNAS || c.a.nasStore.secret == nil {
		return lyrics.Lyrics{}, false
	}
	if c.a.settings != nil && !c.a.settings.Get().SourceOn(nasSourceSetting) {
		return lyrics.Lyrics{}, false
	}
	login, err := c.a.nasStore.Load()
	if err != nil {
		return lyrics.Lyrics{}, false
	}
	l, err := nasLRC(ctx, c.a.nasTransport, login, track.ID)
	if err != nil {
		if !errors.Is(err, errNASLyricsNone) {
			log.Printf("mixmusic: the lyrics of %s, beside it on the NAS: %v", track.ID, err)
		}
		return lyrics.Lyrics{}, false
	}
	return l, true
}

// nasLRCRequest builds the GET of the .lrc beside the audio file of id.
// The path comes from the track's own name, never from a server response,
// and nasURL refuses any part that would climb out of the configured root.
func nasLRCRequest(login nasCredential, id string) (*http.Request, string, error) {
	source, native, err := media.ParseID(id)
	if err != nil || source != media.SourceNAS {
		return nil, "", media.ErrBadID
	}
	key, encoded, ok := strings.Cut(native, ".")
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	filename := string(decoded)
	if !ok || err != nil || !localfiles.Plays(filename) {
		return nil, "", media.ErrBadID
	}
	if key != (NASAccount{login.Folder, login.Username}).key() {
		return nil, "", ErrNASAccess
	}
	name := strings.TrimSuffix(filename, path.Ext(filename)) + ".lrc"
	file, err := nasURL(login, name)
	if err != nil {
		return nil, "", err
	}
	file.Path = strings.TrimSuffix(file.Path, "/")
	request, err := http.NewRequest(http.MethodGet, file.String(), nil)
	if err != nil {
		return nil, "", ErrNASAddress
	}
	request.SetBasicAuth(login.Username, login.Password)
	request.Header.Set("Accept-Encoding", "identity")
	return request, path.Base(name), nil
}

// nasLRC fetches and parses the .lrc beside the audio file of id.
func nasLRC(ctx context.Context, transport http.RoundTripper, login nasCredential, id string) (lyrics.Lyrics, error) {
	request, name, err := nasLRCRequest(login, id)
	if err != nil {
		return lyrics.Lyrics{}, err
	}
	response, err := nasClient(transport, request.URL, login.Fingerprint).Do(request.WithContext(ctx))
	if err != nil {
		if ctx.Err() != nil {
			return lyrics.Lyrics{}, ctx.Err()
		}
		return lyrics.Lyrics{}, errNASLyrics
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return lyrics.Lyrics{}, errNASLyricsNone
	case http.StatusUnauthorized, http.StatusForbidden:
		return lyrics.Lyrics{}, ErrNASAccess
	default:
		return lyrics.Lyrics{}, errNASLyrics
	}
	if response.ContentLength > maxLRC {
		return lyrics.Lyrics{}, errNASLyrics
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxLRC+1))
	if err != nil {
		if ctx.Err() != nil {
			return lyrics.Lyrics{}, ctx.Err()
		}
		return lyrics.Lyrics{}, errNASLyrics
	}
	if len(body) > maxLRC {
		return lyrics.Lyrics{}, errNASLyrics
	}
	l, ok := lyrics.FromText(nasLyricsText(body), name)
	if !ok {
		return lyrics.Lyrics{}, errNASLyricsNone
	}
	if l.Language == "" {
		l.Language = lyrics.GuessLanguage(l.Lines)
	}
	return l, nil
}

// nasLyricsText decodes the bytes of a .lrc. UTF-8 and UTF-16 with a BOM
// read as lyrics.DecodeText reads them; other bytes, as a Chinese .lrc
// saved in GBK, are read as GB18030, and as DecodeText if that fails.
func nasLyricsText(b []byte) string {
	if utf8.Valid(b) || bytes.HasPrefix(b, []byte{0xFF, 0xFE}) || bytes.HasPrefix(b, []byte{0xFE, 0xFF}) {
		return lyrics.DecodeText(b)
	}
	text, _, err := transform.String(simplifiedchinese.GB18030.NewDecoder(), string(b))
	if err == nil && !strings.ContainsRune(text, utf8.RuneError) {
		return text
	}
	return lyrics.DecodeText(b)
}

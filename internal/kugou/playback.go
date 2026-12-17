package kugou

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// playURL is Kugou's legacy mobile song-info endpoint. It predates the signed
// play gateway and answers anonymously, in plain JSON, with either the full
// recording's temporary address or a business refusal.
const playURL = "https://m.kugou.com/app/i/getSongInfo.php"

// errPlaybackURL is returned for an address Kugou cannot have meant.
var errPlaybackURL = errors.New("kugou: no usable playback address")

// errAnotherSong is returned when the answer describes another recording.
var errAnotherSong = errors.New("kugou: answer about another recording")

// Playback is what Kugou's legacy endpoint offers of one recording: the
// temporary address of its audio (empty when there is none), how long and how
// large that audio is, and Kugou's own rights flags and refusal.
//
// URL and BackupURLs are temporary: Kugou hands them out per request with an
// expiry in the path, so they are meant to be used in memory and never
// cached, persisted or shared. The fields are excluded from JSON for that
// reason.
type Playback struct {
	Hash    string   `json:"hash"`
	Title   string   `json:"title,omitempty"`
	Singers []string `json:"singers,omitempty"`
	AlbumID string   `json:"album_id,omitempty"`
	// URL is the temporary official address, empty when Kugou gave none.
	URL        string   `json:"-"`
	BackupURLs []string `json:"-"`
	// DurationMS is the length of the audio handed out, in milliseconds.
	// A preview, were one ever handed out, would show a shorter length than
	// the search result; compare it with Song.DurationMS.
	DurationMS int64  `json:"duration_ms,omitempty"`
	BitRate    int    `json:"bit_rate,omitempty"`
	Size       int64  `json:"size,omitempty"`
	Format     string `json:"format,omitempty"`
	Privilege  int    `json:"privilege,omitempty"`
	PayType    int    `json:"pay_type,omitempty"`
	// Restricted is true when Kugou refused the audio (a paid recording, for
	// instance); Reason then carries Kugou's own words.
	Restricted bool   `json:"restricted,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// Playback asks for a recording's anonymous audio by its file hash. A refusal
// is not an error: Restricted is then true, URL empty and Reason set. An
// unknown hash is an *Error with Kugou's code. The address, when there is
// one, is temporary and stays in memory: it is never cached here.
func (c *Client) Playback(ctx context.Context, hash string) (Playback, error) {
	normalized := normalizeHash(hash)
	if normalized == "" {
		return Playback{}, fmt.Errorf("kugou: %q is not a recording hash", hash)
	}
	data, err := c.play(ctx, normalized)
	if err != nil {
		return Playback{}, err
	}
	return parsePlayback(data, normalized)
}

// play asks the legacy endpoint for one hash and returns the body.
func (c *Client) play(ctx context.Context, hash string) ([]byte, error) {
	q := url.Values{}
	q.Set("cmd", "playInfo")
	q.Set("hash", hash)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.playURL()+"?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("kugou: building the request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", "https://www.kugou.com/")
	resp, err := c.doer().Do(req)
	if err != nil {
		return nil, fmt.Errorf("kugou: asking Kugou: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kugou: Kugou answered HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, bodyCap+1))
	if err != nil {
		return nil, fmt.Errorf("kugou: reading the answer: %w", err)
	}
	if len(data) > bodyCap {
		return nil, fmt.Errorf("kugou: Kugou's answer is larger than %d bytes", bodyCap)
	}
	return data, nil
}

// playAnswer is the legacy endpoint's answer. Its identifiers and numbers are
// written as either a number or a string, and backup_url is an array of
// strings on a playable answer but an empty object on a refusal.
type playAnswer struct {
	Status     *flexInt   `json:"status"`
	ErrCode    flexInt    `json:"errcode"`
	Error      string     `json:"error"`
	URL        string     `json:"url"`
	BackupURL  urlList    `json:"backup_url"`
	TimeLength flexInt    `json:"timeLength"`
	BitRate    flexInt    `json:"bitRate"`
	FileSize   flexInt    `json:"fileSize"`
	ExtName    string     `json:"extName"`
	Hash       flexString `json:"hash"`
	ReqHash    flexString `json:"req_hash"`
	SongName   string     `json:"songName"`
	AuthorName string     `json:"author_name"`
	AlbumID    flexString `json:"albumid"`
	Privilege  flexInt    `json:"privilege"`
	PayType    flexInt    `json:"pay_type"`
}

// urlList reads a field Kugou writes as an array of URLs or as an empty
// object.
type urlList []string

func (l *urlList) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if text == "" || text == "null" || text == "{}" {
		*l = nil
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*l = list
	return nil
}

// parsePlayback reads one answer about the recording named by hash.
func parsePlayback(data []byte, hash string) (Playback, error) {
	var a playAnswer
	if err := json.Unmarshal(data, &a); err != nil {
		return Playback{}, fmt.Errorf("kugou: reading the answer: %w", err)
	}
	if a.Status == nil {
		return Playback{}, fmt.Errorf("kugou: missing response status")
	}
	rawReq, rawHash := strings.TrimSpace(a.ReqHash.text()), strings.TrimSpace(a.Hash.text())
	reqEcho, hashEcho := normalizeHash(rawReq), normalizeHash(rawHash)
	if rawReq != "" && reqEcho == "" {
		return Playback{}, fmt.Errorf("%w: malformed req_hash echo", errAnotherSong)
	}
	if rawHash != "" && hashEcho == "" {
		return Playback{}, fmt.Errorf("%w: malformed hash echo", errAnotherSong)
	}
	if reqEcho != "" && reqEcho != hash {
		return Playback{}, errAnotherSong
	}
	if hashEcho != "" && hashEcho != hash {
		return Playback{}, errAnotherSong
	}
	if a.ErrCode != 0 {
		return Playback{}, &Error{Code: int(a.ErrCode), Message: a.Error}
	}
	p := Playback{
		Hash:       hash,
		Title:      strings.TrimSpace(a.SongName),
		Singers:    splitSingers(a.AuthorName),
		AlbumID:    a.AlbumID.text(),
		DurationMS: int64(max(0, int(a.TimeLength))) * 1000,
		BitRate:    int(a.BitRate),
		Size:       int64(a.FileSize),
		Format:     strings.TrimSpace(a.ExtName),
		Privilege:  int(a.Privilege),
		PayType:    int(a.PayType),
	}
	if *a.Status != 1 {
		p.Restricted = true
		p.Reason = strings.TrimSpace(a.Error)
		return p, nil
	}
	if reqEcho != hash && hashEcho != hash {
		return Playback{}, fmt.Errorf("%w: playback answer carries no matching hash echo", errAnotherSong)
	}
	links := make([]string, 0, 1+len(a.BackupURL))
	for _, raw := range append([]string{a.URL}, a.BackupURL...) {
		if link, ok := playbackURL(raw); ok {
			links = append(links, link)
		}
	}
	if len(links) == 0 {
		if strings.TrimSpace(a.URL) != "" || len(a.BackupURL) > 0 {
			return Playback{}, errPlaybackURL
		}
		return p, nil
	}
	p.URL = links[0]
	p.BackupURLs = links[1:]
	return p, nil
}

// playbackURL accepts only an https address on a kugou.com host, without
// credentials, a custom port or a fragment, and without a path that could
// climb out of its directory. A plain http address is asked for over https,
// as the artwork URLs are.
func playbackURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" {
		return "", false
	}
	if u.Scheme == "http" {
		u.Scheme = "https"
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" ||
		host == "" || !strings.HasSuffix(host, ".kugou.com") ||
		!strings.HasPrefix(u.Path, "/") || strings.Contains(u.Path, "..") {
		return "", false
	}
	return u.String(), true
}

package kugou

// How Kugou's public search and legacy song-info endpoints reach the
// catalog, the player and the stream proxy.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	// searchLimit is how many songs a media search asks Kugou for: ten is
	// the only page size the endpoint was observed to serve.
	searchLimit = maxPerPage

	// audioProbeBytes is the range read to confirm an address holds audio.
	audioProbeBytes = 4095
)

// The refusals product callers tell apart: a paid or restricted song, a
// response with no usable audio, a hash that cannot be confirmed, and a
// transport or server failure that may work on the next try.
var (
	ErrUnavailable = errors.New("Kugou Music: no playable audio available")
	ErrRestricted  = errors.New("Kugou Music: playback restricted for anonymous listeners")
	ErrUnverified  = errors.New("Kugou Music: cannot confirm which recording this hash names")
	ErrTransport   = errors.New("Kugou Music did not answer")
)

// client is the gateway the media adapter asks; tests replace it.
var client = New()

// ValidHash reports whether hash is Kugou's 32-hex recording file hash.
func ValidHash(hash string) bool { return normalizeHash(hash) != "" }

// NormalizeHash returns hash upper-cased when it is a file hash, else "".
func NormalizeHash(hash string) string { return normalizeHash(hash) }

// Search returns the songs Kugou finds for query, in Kugou's own order and
// without repeats of a hash. A blank query finds nothing.
func Search(ctx context.Context, query string) (media.SearchResults, error) {
	out := media.SearchResults{Tracks: []media.Track{}}
	query = strings.TrimSpace(query)
	if query == "" {
		return out, nil
	}
	songs, err := client.Search(ctx, query, searchLimit)
	if err != nil {
		return out, err
	}
	for _, song := range songs {
		if track, ok := trackOf(song); ok {
			out.Tracks = append(out.Tracks, track)
		}
	}
	return out, nil
}

// Lookup confirms a recording's hash through Kugou's legacy song-info
// endpoint and returns the catalog track it names. It refuses paid songs,
// hashes without a public address, and answers about another hash.
func Lookup(ctx context.Context, hash string) (media.Track, error) {
	pb, err := playbackFor(ctx, hash)
	if err != nil {
		return media.Track{}, err
	}
	track, ok := trackOfPlayback(pb)
	if !ok {
		return media.Track{}, ErrUnavailable
	}
	return track, nil
}

// Resolve returns the temporary audio address of a recording. Callers
// resolve it again for every playback and must not store it.
func Resolve(ctx context.Context, hash string) (string, error) {
	pb, err := playbackFor(ctx, hash)
	if err != nil {
		return "", err
	}
	return pb.URL, nil
}

// VerifyTrack confirms before playback that Kugou's response for the
// track's hash names the same recording, so a queue entry or favorite with
// a stale or mistyped hash is refused instead of playing other audio.
func VerifyTrack(ctx context.Context, track media.Track) error {
	source, native, err := media.ParseID(track.ID)
	if err != nil || source != media.SourceKugou || !ValidHash(native) {
		return media.ErrBadID
	}
	if strings.TrimSpace(track.Title) == "" {
		return fmt.Errorf("%w: hash %s has no title to check it against", ErrUnverified, native)
	}
	if track.DurationMs <= 0 {
		return fmt.Errorf("%w: hash %s has no duration to check against", ErrUnverified, native)
	}
	pb, err := playbackFor(ctx, native)
	if err != nil {
		return err
	}
	if !sameRecording(pb, track) {
		return fmt.Errorf("%w: hash %s is %q by %s, not %q by %s",
			ErrUnverified, native, pb.Title, strings.Join(pb.Singers, "、"), track.Title, track.ArtistNames())
	}
	return nil
}

// ConfirmAudio reads the first range of an address and confirms that its
// total length is an audio recording of durationMS at the 128 kbps the
// legacy endpoint serves, rather than a short preview or an error page.
func ConfirmAudio(ctx context.Context, address string, durationMS int64) error {
	if durationMS <= 0 {
		return fmt.Errorf("%w: duration %d is not positive", ErrUnverified, durationMS)
	}
	u, err := url.Parse(address)
	if err != nil || !validAudioURL(u) {
		return fmt.Errorf("%w: address is not a Kugou https audio URL", ErrUnverified)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrTransport, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", audioProbeBytes-1))
	resp, err := client.doer().Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("%w: asking for the audio: %w", ErrTransport, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: the audio answered HTTP %d", ErrTransport, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, audioProbeBytes+1))
	if err != nil {
		return fmt.Errorf("%w: reading the audio: %w", ErrTransport, err)
	}
	if !looksLikeMP3(body) {
		return fmt.Errorf("%w: the address did not answer with MP3 audio", ErrUnverified)
	}
	total := int64(0)
	if resp.StatusCode == http.StatusPartialContent {
		start, end, size, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok || start != 0 || end < 0 || size <= 0 {
			return fmt.Errorf("%w: the audio gave no usable Content-Range", ErrUnverified)
		}
		total = size
	} else if resp.ContentLength > 0 {
		total = resp.ContentLength
	}
	if total <= 0 {
		return fmt.Errorf("%w: the audio gave no total length", ErrUnverified)
	}
	// 128 kbps is 16 bytes per millisecond. MP3 tags and rounding keep the
	// full-file size within a modest range of that.
	want := float64(durationMS) * 16
	if float64(total) < 0.85*want || float64(total) > 1.15*want {
		return fmt.Errorf("%w: the address serves %d bytes for a recording of %d ms", ErrUnverified, total, durationMS)
	}
	return nil
}

// playbackFor resolves a validated hash and turns Kugou's refusal or
// transport failure into the product's own errors.
func playbackFor(ctx context.Context, hash string) (Playback, error) {
	normalized := normalizeHash(hash)
	if normalized == "" {
		return Playback{}, fmt.Errorf("%w: %q is not a recording hash", ErrUnverified, hash)
	}
	pb, err := client.Playback(ctx, normalized)
	if err != nil {
		return Playback{}, classifyPlaybackError(err)
	}
	if pb.Restricted {
		reason := strings.TrimSpace(pb.Reason)
		if reason == "" {
			reason = "Kugou offers no public audio for this song"
		}
		return Playback{}, fmt.Errorf("%w: %s", ErrRestricted, reason)
	}
	if pb.URL == "" {
		return Playback{}, ErrUnavailable
	}
	if pb.DurationMS <= 0 {
		return Playback{}, fmt.Errorf("%w: hash %s gave no usable duration", ErrUnverified, normalized)
	}
	return pb, nil
}

func classifyPlaybackError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, errAnotherSong) {
		return fmt.Errorf("%w: %w", ErrUnverified, err)
	}
	var refusal *Error
	if errors.As(err, &refusal) {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if errors.Is(err, errPlaybackURL) {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return fmt.Errorf("%w: %w", ErrTransport, err)
}

// trackOf maps a search song to the catalog's track. It reports false for
// a song without a usable hash or title.
func trackOf(song Song) (media.Track, bool) {
	hash := normalizeHash(song.Hash)
	title := strings.TrimSpace(song.Title)
	if hash == "" || title == "" || song.DurationMS <= 0 {
		return media.Track{}, false
	}
	track := media.Track{
		ID:         media.ID(media.SourceKugou, hash),
		Source:     media.SourceKugou,
		Title:      title,
		Artists:    make([]media.Ref, 0, len(song.Singers)),
		DurationMs: int(song.DurationMS),
		Artwork:    artwork(song.Artwork),
	}
	for _, name := range song.Singers {
		if name = strings.TrimSpace(name); name != "" {
			track.Artists = append(track.Artists, media.Ref{Name: name})
		}
	}
	if album := strings.TrimSpace(song.Album); album != "" {
		track.Album = &media.Ref{Name: album}
	}
	return track, true
}

// trackOfPlayback maps a song-info answer to a catalog track, without its
// temporary address.
func trackOfPlayback(pb Playback) (media.Track, bool) {
	hash := normalizeHash(pb.Hash)
	title := strings.TrimSpace(pb.Title)
	if hash == "" || title == "" || pb.DurationMS <= 0 {
		return media.Track{}, false
	}
	track := media.Track{
		ID:         media.ID(media.SourceKugou, hash),
		Source:     media.SourceKugou,
		Title:      title,
		Artists:    make([]media.Ref, 0, len(pb.Singers)),
		DurationMs: int(pb.DurationMS),
		Artwork:    []media.Image{},
	}
	for _, name := range pb.Singers {
		if name = strings.TrimSpace(name); name != "" {
			track.Artists = append(track.Artists, media.Ref{Name: name})
		}
	}
	return track, true
}

// sameRecording reports whether Kugou's song-info answer and a stored
// track name the same recording: same title, a shared singer when both
// name singers, and the same length when both give one.
func sameRecording(pb Playback, track media.Track) bool {
	if pb.DurationMS <= 0 || track.DurationMs <= 0 {
		return false
	}
	if !sameTitle(pb.Title, track.Title) {
		return false
	}
	switch {
	case len(pb.Singers) > 0 && len(track.Artists) > 0:
		if !sharedSinger(pb.Singers, track.Artists) {
			return false
		}
	case len(pb.Singers) > 0 || len(track.Artists) > 0:
		return false
	}
	d := pb.DurationMS - int64(track.DurationMs)
	if d < 0 {
		d = -d
	}
	return d <= 2000
}

// MatchTrack compares a looked-up recording with the original search
// track: the same Kugou hash, title, a shared singer, and a length within
// two seconds. Callers keep the search metadata for playback after a match,
// so a shorter excerpt answering for the hash cannot replace it.
func MatchTrack(want, lookedUp media.Track) error {
	wantSource, wantHash, err := media.ParseID(want.ID)
	if err != nil || wantSource != media.SourceKugou || !ValidHash(wantHash) {
		return fmt.Errorf("%w: %q is not a Kugou track ID", ErrUnverified, want.ID)
	}
	gotSource, gotHash, err := media.ParseID(lookedUp.ID)
	if err != nil || gotSource != media.SourceKugou || !ValidHash(gotHash) {
		return fmt.Errorf("%w: %q is not a Kugou track ID", ErrUnverified, lookedUp.ID)
	}
	if normalizeHash(wantHash) != normalizeHash(gotHash) {
		return fmt.Errorf("%w: hash %s is not %s", ErrUnverified, gotHash, wantHash)
	}
	if want.DurationMs <= 0 || lookedUp.DurationMs <= 0 {
		return fmt.Errorf("%w: hash %s has no duration to match", ErrUnverified, wantHash)
	}
	singers := make([]string, 0, len(lookedUp.Artists))
	for _, a := range lookedUp.Artists {
		singers = append(singers, a.Name)
	}
	pb := Playback{Hash: normalizeHash(gotHash), Title: lookedUp.Title, Singers: singers, DurationMS: int64(lookedUp.DurationMs)}
	if !sameRecording(pb, want) {
		return fmt.Errorf("%w: hash %s is %q (%d ms) by %s, not %q (%d ms) by %s",
			ErrUnverified, wantHash, lookedUp.Title, lookedUp.DurationMs, strings.Join(singers, "、"),
			want.Title, want.DurationMs, want.ArtistNames())
	}
	return nil
}

func normalizeText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

func sameTitle(a, b string) bool {
	na := normalizeText(a)
	return na != "" && na == normalizeText(b)
}

func sharedSinger(a []string, b []media.Ref) bool {
	theirs := make(map[string]bool, len(a))
	for _, name := range a {
		theirs[normalizeText(name)] = true
	}
	for _, artist := range b {
		if theirs[normalizeText(artist.Name)] {
			return true
		}
	}
	return false
}

// artwork returns Kugou's cover when its address is an https Kugou host.
func artwork(raw string) []media.Image {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !validAudioURL(u) {
		return []media.Image{}
	}
	return []media.Image{{URL: u.String(), Width: 480, Height: 480}}
}

// validAudioURL accepts only an https Kugou URL without credentials, a
// custom port, a fragment or a path that climbs out of its directory.
func validAudioURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" ||
		!isKugouHost(u.Hostname()) || !strings.HasPrefix(u.Path, "/") || strings.Contains(u.Path, "..") {
		return false
	}
	return true
}

// looksLikeMP3 reports whether body begins with an ID3 tag or an MPEG
// frame sync, so an HTML error page served with 200 is not taken for audio.
func looksLikeMP3(body []byte) bool {
	if len(body) >= 3 && string(body[:3]) == "ID3" {
		return true
	}
	limit := min(len(body)-1, 4096)
	for i := 0; i < limit; i++ {
		if body[i] == 0xFF && body[i+1]&0xE0 == 0xE0 {
			return true
		}
	}
	return false
}

// parseContentRange reads "bytes start-end/total", where total may be "*".
func parseContentRange(value string) (start, end, total int64, ok bool) {
	value = strings.TrimSpace(value)
	rest, found := strings.CutPrefix(value, "bytes ")
	if !found {
		return 0, 0, 0, false
	}
	span, size, found := strings.Cut(rest, "/")
	if !found || size == "*" {
		return 0, 0, 0, false
	}
	a, b, found := strings.Cut(span, "-")
	if !found {
		return 0, 0, 0, false
	}
	start, err1 := strconv.ParseInt(strings.TrimSpace(a), 10, 64)
	end, err2 := strconv.ParseInt(strings.TrimSpace(b), 10, 64)
	total, err3 := strconv.ParseInt(strings.TrimSpace(size), 10, 64)
	if err1 != nil || err2 != nil || err3 != nil || start < 0 || end < start || total <= 0 {
		return 0, 0, 0, false
	}
	return start, end, total, true
}

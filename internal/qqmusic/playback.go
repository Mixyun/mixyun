package qqmusic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// Playback is what QQ Music's public gateway offers of one song: the song, the
// address of its audio (empty when there is none), the gateway's reason, and
// whether the song is sold or only sampled.
type Playback struct {
	Song    Song   `json:"song"`
	URL     string `json:"-"`
	Code    int    `json:"code"`
	Paid    bool   `json:"paid"`
	Preview bool   `json:"preview"`
	// Level is the quality level QQ Music actually returned, from the
	// file name of its address; "" when the answer names none.
	Level Level `json:"-"`
}

// errPlaybackURL is returned for an address the gateway cannot have meant.
var errPlaybackURL = errors.New("qqmusic: no usable playback address")
var errAnotherSong = errors.New("qqmusic: response for another song")

// Playback asks the gateway for a song's playback, signed in when the
// client has a session and anonymously otherwise. A song with no address is
// not an error: URL is then empty and Code says why.
func (c *Client) Playback(ctx context.Context, mid string) (Playback, error) {
	return c.playbackAt(ctx, mid, "")
}

// PlaybackAt asks the gateway for a song's playback at level. The answer's
// Level tells what QQ Music actually gave; a level the account may not have
// is answered with no address or a preview, not an error.
func (c *Client) PlaybackAt(ctx context.Context, mid string, level Level) (Playback, error) {
	if level != "" && levelRank(level) == 0 {
		return Playback{}, fmt.Errorf("qqmusic: unknown audio level %q", level)
	}
	return c.playbackAt(ctx, mid, level)
}

func (c *Client) playbackAt(ctx context.Context, mid string, level Level) (Playback, error) {
	if !ValidMID(mid) {
		return Playback{}, fmt.Errorf("qqmusic: %q is not a song MID", mid)
	}
	data, err := c.post(ctx, c.playbackRequest(mid, level))
	if err != nil {
		return Playback{}, err
	}
	return parsePlayback(data, mid)
}

// playbackRequest asks for the detail and the vkey in one call, as the
// signed-in account when there is one, and for the file name of level when
// one is asked for.
func (c *Client) playbackRequest(mid string, level Level) map[string]any {
	s := c.Session()
	comm := map[string]any{"uin": 0, "format": "json"}
	uin := any("0")
	loginflag := 0
	if s.SignedIn() {
		comm["uin"] = s.UIN
		if s.Key != "" {
			comm["authst"] = s.Key
		}
		uin = s.UIN
		loginflag = 1
	}
	param := map[string]any{
		"guid": "10000", "songmid": []string{mid}, "songtype": []int{0},
		"uin": uin, "loginflag": loginflag, "platform": "20",
	}
	if name := filenameFor(mid, level); name != "" {
		param["filename"] = []string{name}
	}
	return map[string]any{
		"comm": comm,
		"req_0": map[string]any{
			"module": "music.pf_song_detail_svr",
			"method": "get_song_detail_yqq",
			"param":  map[string]any{"song_mid": mid},
		},
		"req_1": map[string]any{
			"module": "vkey.GetVkeyServer",
			"method": "CgiGetVkey",
			"param":  param,
		},
	}
}

// filenameFor returns the gateway's file name for mid at level, or "" for
// no particular level.
func filenameFor(mid string, level Level) string {
	switch level {
	case LevelStandard:
		return "M500" + mid + ".mp3"
	case LevelHigher:
		return "C400" + mid + ".m4a"
	case LevelExhigh:
		return "M800" + mid + ".mp3"
	case LevelLossless:
		return "F000" + mid + ".flac"
	case LevelHires:
		return "Q000" + mid + ".flac"
	}
	return ""
}

// levelFromFilename reads the quality level QQ Music's file name prefixes
// name.
func levelFromFilename(name string) Level {
	name = strings.ToUpper(strings.TrimSpace(name))
	switch {
	case strings.HasPrefix(name, "M500"):
		return LevelStandard
	case strings.HasPrefix(name, "C400"):
		return LevelHigher
	case strings.HasPrefix(name, "M800"):
		return LevelExhigh
	case strings.HasPrefix(name, "F000"):
		return LevelLossless
	case strings.HasPrefix(name, "Q000"):
		return LevelHires
	}
	return ""
}

// levelFromURL reads the level from the file name of an address.
func levelFromURL(link string) Level {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return levelFromFilename(path.Base(u.Path))
}

// ResolveLevel returns the playable answer for mid at the highest level up
// to want that the account may play, falling back to lower levels when QQ
// Music offers only a preview or no address. The Playback's Level tells the
// level actually found.
func (c *Client) ResolveLevel(ctx context.Context, mid string, want Level) (Playback, error) {
	if !ValidMID(mid) {
		return Playback{}, fmt.Errorf("qqmusic: %q is not a song MID", mid)
	}
	if want == "" {
		want = LevelBest
	}
	if levelRank(want) == 0 {
		return Playback{}, fmt.Errorf("qqmusic: unknown audio level %q", want)
	}
	levels := levelsFor(want, c.Entitlement())
	var (
		best     Playback
		bestRank int
		lastErr  error
	)
	for i, level := range levels {
		p, err := c.PlaybackAt(ctx, mid, level)
		if err != nil {
			return Playback{}, err
		}
		if err := playbackError(p); err != nil {
			lastErr = err
			continue
		}
		rank := levelRank(p.Level)
		if rank == 0 {
			rank = levelRank(level)
			p.Level = level
		}
		if rank >= bestRank {
			best, bestRank = p, rank
		}
		if i+1 == len(levels) || rank >= levelRank(levels[i+1]) {
			return best, nil
		}
	}
	if bestRank > 0 {
		return best, nil
	}
	if lastErr != nil {
		return Playback{}, lastErr
	}
	return Playback{}, ErrUnavailable
}

type playAnswer struct {
	Code   *int `json:"code"`
	Detail struct {
		Code *int `json:"code"`
		Data struct {
			Track trackInfo `json:"track_info"`
		} `json:"data"`
	} `json:"req_0"`
	Play struct {
		Code *int     `json:"code"`
		Data playData `json:"data"`
	} `json:"req_1"`
}

type playData struct {
	MidURLs []midURL `json:"midurlinfo"`
	Sip     []string `json:"sip"`
}

type midURL struct {
	SongMID, Filename, Purl string
	Result                  *int
}

// trackInfo is a detail record with the sale flags it carries.
type trackInfo struct {
	record
	Pay struct {
		PayPlay flexInt `json:"pay_play"`
	} `json:"pay"`
}

func parsePlayback(data []byte, mid string) (Playback, error) {
	var a playAnswer
	if err := json.Unmarshal(data, &a); err != nil {
		return Playback{}, fmt.Errorf("qqmusic: reading the answer: %w", err)
	}
	if a.Code == nil || a.Detail.Code == nil || a.Play.Code == nil {
		return Playback{}, fmt.Errorf("qqmusic: missing response code")
	}
	if *a.Code != 0 {
		return Playback{}, fmt.Errorf("qqmusic: QQ Music answered code %d", *a.Code)
	}
	if *a.Detail.Code != 0 || *a.Play.Code != 0 {
		return Playback{}, fmt.Errorf("qqmusic: QQ Music answered module codes %d and %d", *a.Detail.Code, *a.Play.Code)
	}
	track := a.Detail.Data.Track.record
	if track.MID != mid {
		return Playback{}, errAnotherSong
	}
	p := Playback{Song: songOf(track), Paid: a.Detail.Data.Track.Pay.PayPlay > 0}
	if len(a.Play.Data.MidURLs) == 0 {
		return p, nil
	}
	info := a.Play.Data.MidURLs[0]
	if info.SongMID != mid {
		return Playback{}, errAnotherSong
	}
	if info.Result == nil {
		return Playback{}, errors.New("qqmusic: missing playback result")
	}
	p.Code = *info.Result
	p.Preview = strings.HasPrefix(info.Filename, "RS") || strings.HasPrefix(info.Filename, "AU")
	p.Level = levelFromFilename(info.Filename)
	if info.Purl == "" || p.Code != 0 {
		return p, nil
	}
	link, err := playbackURL(a.Play.Data.Sip, info.Purl)
	if err != nil {
		return Playback{}, err
	}
	p.URL = link
	if p.Level == "" {
		p.Level = levelFromURL(link)
	}
	return p, nil
}

// playbackError says why p isn't a full playable address, or nil when it is.
func playbackError(p Playback) error {
	if p.URL == "" {
		switch {
		case p.Paid && p.Code == 104003:
			return fmt.Errorf("%w (code %d)", ErrRestricted, p.Code)
		case p.Code != 0:
			return fmt.Errorf("%w (code %d)", ErrUnavailable, p.Code)
		default:
			return ErrUnavailable
		}
	}
	if p.Preview || previewName(p.URL) {
		return fmt.Errorf("%w (code %d)", ErrPreview, p.Code)
	}
	return nil
}

// playbackURL joins the gateway's official sip base and a relative purl,
// refusing anything the gateway could use to point the client elsewhere.
func playbackURL(sips []string, purl string) (string, error) {
	if len(sips) == 0 || strings.Contains(purl, "://") || strings.HasPrefix(purl, "/") ||
		strings.ContainsAny(purl, "\\ \t\r\n") {
		return "", errPlaybackURL
	}
	base := strings.Replace(strings.TrimSuffix(sips[0], "/"), "http://", "https://", 1)
	b, err := url.Parse(base)
	if err != nil || b.Scheme != "https" || b.User != nil || b.Port() != "" ||
		b.RawQuery != "" || b.Fragment != "" || !strings.HasSuffix(b.Hostname(), ".tc.qq.com") {
		return "", errPlaybackURL
	}
	link := base + "/" + purl
	if f, err := url.Parse(link); err != nil || f.Scheme != "https" || f.User != nil ||
		f.Port() != "" || !strings.HasSuffix(f.Hostname(), ".tc.qq.com") {
		return "", errPlaybackURL
	}
	return link, nil
}

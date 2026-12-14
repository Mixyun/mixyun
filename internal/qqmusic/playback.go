package qqmusic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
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
}

// errPlaybackURL is returned for an address the gateway cannot have meant.
var errPlaybackURL = errors.New("qqmusic: no usable playback address")
var errAnotherSong = errors.New("qqmusic: response for another song")

// Playback asks the public gateway for a song's anonymous playback. A song
// with no address is not an error: URL is then empty and Code says why.
func (c *Client) Playback(ctx context.Context, mid string) (Playback, error) {
	if !ValidMID(mid) {
		return Playback{}, fmt.Errorf("qqmusic: %q is not a song MID", mid)
	}
	data, err := c.post(ctx, playbackRequest(mid))
	if err != nil {
		return Playback{}, err
	}
	return parsePlayback(data, mid)
}

// playbackRequest asks for the detail and the anonymous vkey in one call.
func playbackRequest(mid string) map[string]any {
	return map[string]any{
		"comm": map[string]any{"uin": 0, "format": "json"},
		"req_0": map[string]any{
			"module": "music.pf_song_detail_svr",
			"method": "get_song_detail_yqq",
			"param":  map[string]any{"song_mid": mid},
		},
		"req_1": map[string]any{
			"module": "vkey.GetVkeyServer",
			"method": "CgiGetVkey",
			"param": map[string]any{
				"guid": "10000", "songmid": []string{mid}, "songtype": []int{0},
				"uin": "0", "loginflag": 0, "platform": "20",
			},
		},
	}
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
	if info.Purl == "" || p.Code != 0 {
		return p, nil
	}
	link, err := playbackURL(a.Play.Data.Sip, info.Purl)
	if err != nil {
		return Playback{}, err
	}
	p.URL = link
	return p, nil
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

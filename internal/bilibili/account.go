package bilibili

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

var ErrFolder = errors.New("Bilibili: folder unavailable for this account")
var ErrSignedOut = errors.New("Bilibili: sign in again to read favorites")

// Session contains only the cookie needed for read-only account requests.
// Keep it in the credential store, never in a playlist or a stream URL.
type Session struct {
	Cookie string
	MID    int64
	Name   string
}

type Challenge struct {
	URL string
	Key string `json:"qrcode_key"`
}

type QRStatus int

const (
	Confirmed QRStatus = 0
	Expired   QRStatus = 86038
	Scanned   QRStatus = 86090
	Waiting   QRStatus = 86101
)

const passport = "https://passport.bilibili.com/x/passport-login/web/qrcode/"
const api = "https://api.bilibili.com/x/"

func request(ctx context.Context, address string, params url.Values, cookie string, dst any) ([]*http.Cookie, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(params) > 0 {
		address += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("Bilibili: invalid request")
	}
	req.Header.Set("User-Agent", "Mixyun/0.9.1")
	if bv := params.Get("bvid"); bv != "" {
		req.Header.Set("Referer", site+"video/"+bv+"/")
	} else if cookie != "" || strings.HasPrefix(address, passport) {
		req.Header.Set("Referer", site)
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "SESSDATA", Value: cookie})
	}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Do not expose QR challenge keys in transport errors.
		return nil, &url.Error{Op: "GET", URL: "Bilibili", Err: errors.New("connection failed")}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Bilibili: HTTP %d", res.StatusCode)
	}
	var result struct {
		Code *int
		Data json.RawMessage
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&result); err != nil || result.Code == nil {
		return nil, errors.New("Bilibili: invalid response")
	}
	if *result.Code == -101 {
		return nil, ErrSignedOut
	}
	if *result.Code != 0 {
		return nil, fmt.Errorf("Bilibili: API error %d", *result.Code)
	}
	if len(result.Data) == 0 || string(result.Data) == "null" {
		return nil, ErrUnavailable
	}
	if err := json.Unmarshal(result.Data, dst); err != nil {
		return nil, err
	}
	return res.Cookies(), nil
}

func NewChallenge(ctx context.Context) (Challenge, error) {
	var qr Challenge
	if _, err := request(ctx, passport+"generate", nil, "", &qr); err != nil {
		return Challenge{}, err
	}
	u, err := url.Parse(qr.URL)
	if err != nil || u.Scheme != "https" || u.Host != "account.bilibili.com" || u.User != nil || qr.Key == "" {
		return Challenge{}, errors.New("Bilibili: invalid login challenge")
	}
	return qr, nil
}

func Poll(ctx context.Context, key string) (QRStatus, Session, error) {
	var data struct{ Code *QRStatus }
	cookies, err := request(ctx, passport+"poll", url.Values{"qrcode_key": {key}}, "", &data)
	if err != nil {
		return Waiting, Session{}, err
	}
	if data.Code == nil {
		return Waiting, Session{}, errors.New("Bilibili: missing login status")
	}
	switch *data.Code {
	case Waiting, Scanned, Expired:
		return *data.Code, Session{}, nil
	case Confirmed:
		for _, c := range cookies {
			if c.Name == "SESSDATA" && c.Value != "" {
				session, err := profile(ctx, c.Value)
				return Confirmed, session, err
			}
		}
	}
	return Expired, Session{}, errors.New("Bilibili: login was not confirmed")
}

func profile(ctx context.Context, cookie string) (Session, error) {
	var me struct {
		IsLogin bool
		MID     int64
		Uname   string
	}
	if _, err := request(ctx, api+"web-interface/nav", nil, cookie, &me); err != nil {
		return Session{}, err
	}
	if !me.IsLogin || me.MID <= 0 {
		return Session{}, ErrSignedOut
	}
	return Session{Cookie: cookie, MID: me.MID, Name: me.Uname}, nil
}

func (s Session) Favorites(ctx context.Context) ([]media.Playlist, error) {
	if s.MID <= 0 || s.Cookie == "" {
		return nil, ErrSignedOut
	}
	// A public folder listing can succeed after a session expires.
	me, err := profile(ctx, s.Cookie)
	if err != nil {
		return nil, err
	}
	if me.MID != s.MID {
		return nil, ErrSignedOut
	}
	s.Name = me.Name
	// The compact list-all response omits covers. The paged endpoint
	// returns the folder artwork, including manually selected covers.
	params := url.Values{"up_mid": {strconv.FormatInt(s.MID, 10)}, "type": {"2"}, "ps": {"20"}}
	var playlists []media.Playlist
	// The paging window can show a folder on two pages. It is listed once,
	// and a cover that comes with the repeat fills the one listed.
	seen := make(map[int64]int)
	lastPage, stalled := "", 0
	for page := 1; ; page++ {
		var result struct {
			List []folder
			More bool `json:"has_more"`
		}
		params.Set("pn", strconv.Itoa(page))
		if _, err := request(ctx, api+"v3/fav/folder/created/list", params, s.Cookie, &result); err != nil {
			return nil, err
		}
		before := len(playlists)
		parts := make([]string, 0, len(result.List))
		for _, f := range result.List {
			parts = append(parts, strconv.FormatInt(f.ID, 10)+":"+f.Cover)
			if f.ID <= 0 {
				continue
			}
			if at, ok := seen[f.ID]; ok {
				if len(f.Cover) > 0 && len(playlists[at].Artwork) == 0 {
					playlists[at].Artwork = artwork(f.Cover)
				}
				continue
			}
			seen[f.ID] = len(playlists)
			playlists = append(playlists, f.playlist(s))
		}
		if !result.More || len(result.List) == 0 {
			break
		}
		// A page of only repeated folders is still read on, as the paging
		// window can slide without a new folder; stop when the API keeps
		// returning the same page without progress.
		key := strings.Join(parts, "|")
		if len(playlists) == before && key == lastPage {
			stalled++
			if stalled >= 2 {
				break
			}
		} else if len(playlists) != before {
			stalled = 0
		} else {
			stalled = 0
		}
		lastPage = key
	}
	return playlists, nil
}

type folder struct {
	ID           int64
	Title, Cover string
	Count        int `json:"media_count"`
}

func (f folder) playlist(s Session) media.Playlist {
	id := strconv.FormatInt(f.ID, 10)
	p := media.Playlist{
		ID:     media.ID(media.SourceBilibili, "fav."+strconv.FormatInt(s.MID, 10)+"."+id),
		Source: media.SourceBilibili, Title: f.Title, Owner: s.Name, TrackCount: f.Count,
	}
	if f.Cover != "" {
		p.Artwork = artwork(f.Cover)
	}
	return p
}

// FavoritePage binds a saved folder ID to the account that listed it.
func (s Session) FavoritePage(ctx context.Context, native string, page int) (media.Playlist, error) {
	prefix := "fav." + strconv.FormatInt(s.MID, 10) + "."
	raw, ok := strings.CutPrefix(native, prefix)
	id, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil || id <= 0 || page < 1 || strconv.FormatInt(id, 10) != raw {
		return media.Playlist{}, ErrFolder
	}
	if s.MID <= 0 || s.Cookie == "" {
		return media.Playlist{}, ErrSignedOut
	}
	var data struct {
		Info   folder
		More   bool `json:"has_more"`
		Medias []struct {
			BVID, Title, Cover   string
			Type, Duration, Attr int
			Upper                struct{ Name string }
		}
	}
	params := url.Values{"media_id": {raw}, "pn": {strconv.Itoa(page)}, "ps": {"20"}, "platform": {"web"}, "order": {"mtime"}}
	if _, err := request(ctx, api+"v3/fav/resource/list", params, s.Cookie, &data); err != nil {
		return media.Playlist{}, err
	}
	if data.Info.ID != id {
		return media.Playlist{}, ErrUnavailable
	}
	p := data.Info.playlist(s)
	seen := map[string]bool{}
	for _, v := range data.Medias {
		if v.Type != 2 || v.Attr&1 != 0 || !videoID.MatchString(v.BVID) || seen[v.BVID] {
			continue
		}
		seen[v.BVID] = true
		p.Tracks = append(p.Tracks, track(v.BVID, v.Title, v.Upper.Name, v.Cover, v.Duration, 0))
	}
	if len(p.Artwork) == 0 {
		for _, t := range p.Tracks {
			if len(t.Artwork) > 0 {
				p.Artwork = t.Artwork
				break
			}
		}
	}
	if data.More && len(data.Medias) > 0 && page < media.MaxTracks {
		p.More = strconv.Itoa(page + 1)
	}
	return p, nil
}

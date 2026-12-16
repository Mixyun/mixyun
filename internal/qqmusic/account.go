package qqmusic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrSignedOut is returned when a request needs a signed-in account and the
// session has none.
var ErrSignedOut = errors.New("qqmusic: not signed in")

// flexFlag is a boolean QQ Music writes as a number, a string or a boolean,
// and that reads as false when it is none of them.
type flexFlag bool

func (b *flexFlag) UnmarshalJSON(data []byte) error {
	switch strings.ToLower(strings.Trim(string(data), `"`)) {
	case "1", "true", "yes":
		*b = true
	default:
		*b = false
	}
	return nil
}

// userInfoAnswer is the gateway's answer to GetLoginUserInfo.
type userInfoAnswer struct {
	Code *int `json:"code"`
	Req  struct {
		Code *int `json:"code"`
		Data struct {
			UIN  flexInt  `json:"uin"`
			VIP  flexFlag `json:"vip"`
			SVIP flexFlag `json:"svip"`
		} `json:"data"`
	} `json:"req_0"`
}

// VerifySession checks s against QQ Music and fills what the gateway knows
// of the account: its membership, which caps the levels it may play. A
// session without both the account number and the music key is refused with
// ErrSignedOut, and so is one the gateway answers as a guest.
func (c *Client) VerifySession(ctx context.Context, s Session) (Session, error) {
	s = s.normalize()
	if !s.SignedIn() {
		return Session{}, ErrSignedOut
	}
	data, err := c.postAs(ctx, s, map[string]any{
		"comm": map[string]any{"uin": s.UIN, "authst": s.Key, "format": "json"},
		"req_0": map[string]any{
			"module": "music.UserInfo.userInfoServer",
			"method": "GetLoginUserInfo",
			"param":  map[string]any{},
		},
	})
	if err != nil {
		return Session{}, err
	}
	var a userInfoAnswer
	if err := json.Unmarshal(data, &a); err != nil {
		return Session{}, fmt.Errorf("qqmusic: reading the account: %w", err)
	}
	if a.Code == nil || a.Req.Code == nil {
		return Session{}, errors.New("qqmusic: account answer without a code")
	}
	if *a.Code != 0 || *a.Req.Code != 0 {
		return Session{}, fmt.Errorf("qqmusic: QQ Music refused the session (codes %d and %d)", *a.Code, *a.Req.Code)
	}
	// The gateway answers a session it does not accept as a guest.
	if a.Req.Data.UIN <= 0 {
		return Session{}, fmt.Errorf("%w: QQ Music answered as a guest", ErrSignedOut)
	}
	if strconv.Itoa(int(a.Req.Data.UIN)) != strings.TrimLeft(s.UIN, "0") {
		return Session{}, fmt.Errorf("%w: QQ Music verified a different account", ErrSignedOut)
	}
	s.VIP = bool(a.Req.Data.VIP) || bool(a.Req.Data.SVIP)
	return s, nil
}

// TODO(#110): the signed-in account's personal playlists and favorites are
// not implemented yet. They belong in this package behind these boundaries,
// separate from playback and without UI until complete:
//
//   func (c *Client) UserPlaylists(ctx context.Context, uin string) ([]media.Playlist, error)
//   func (c *Client) LikedSongs(ctx context.Context, uin string) ([]media.Track, error)
//
// Both should ask the musicu gateway as the session (Client.SetSession),
// parse QQ Music's playlist and favorite modules, and return ErrSignedOut
// when the session lacks UIN or Key.

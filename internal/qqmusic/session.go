package qqmusic

import (
	"sort"
	"strings"
)

// Level is a QQ Music audio quality level. The names match the quality
// levels NetEase Cloud Music and the stream cache use: "standard" (128
// kbit/s), "higher", "exhigh" (320 kbit/s), "lossless" (FLAC) and "hires"
// (Hi-Res FLAC).
type Level string

const (
	LevelStandard Level = "standard"
	LevelHigher   Level = "higher"
	LevelExhigh   Level = "exhigh"
	LevelLossless Level = "lossless"
	LevelHires    Level = "hires"
)

// LevelBest is the highest level asked for at best quality; an account's
// entitlement caps it.
const LevelBest = LevelHires

// LevelForQuality maps the stream quality setting ("best" or "saver") to
// the QQ Music level to ask for before entitlement caps it.
func LevelForQuality(q string) Level {
	if q == "saver" {
		return LevelStandard
	}
	return LevelBest
}

// Session is a signed-in QQ Music account, kept between runs. UIN is the
// account's number and Key its qm_keyst token; Cookies holds the other login
// cookies, such as uin, qm_keyst and qqmusic_key, which QQ Music's gateway
// expects beside them.
type Session struct {
	UIN     string            `json:"uin,omitempty"`
	Key     string            `json:"key,omitempty"`
	Cookies map[string]string `json:"cookies,omitempty"`
	// VIP is set for an account whose membership entitles it to lossless
	// and Hi-Res audio. QR login does not know it yet; a later profile read
	// may set it.
	VIP bool `json:"vip,omitempty"`
}

// SignedIn reports whether s carries what the gateway needs to ask as an
// account: the account number and a music key. A session with only the
// account number, as a sign-in still waiting for its key has, is not signed
// in.
func (s Session) SignedIn() bool {
	return s.UIN != "" && s.Key != ""
}

// normalize fills UIN and Key from the cookies when they are missing and
// trims the login cookies.
func (s Session) normalize() Session {
	cookies := make(map[string]string, len(s.Cookies))
	for k, v := range s.Cookies {
		if k = strings.TrimSpace(k); k != "" && strings.TrimSpace(v) != "" {
			cookies[k] = strings.TrimSpace(v)
		}
	}
	if len(cookies) == 0 {
		cookies = nil
	}
	s.Cookies = cookies
	if s.UIN == "" {
		s.UIN = cookieValue(cookies, "uin", "p_uin", "ptui_loginuin")
	}
	s.UIN = normalizeUIN(s.UIN)
	if s.Key == "" {
		s.Key = cookieValue(cookies, "qm_keyst", "qqmusic_key", "p_skey")
	}
	return s
}

// normalizeUIN strips the "o" prefix QQ Music's cookies put before an
// account number and any whitespace.
func normalizeUIN(uin string) string {
	uin = strings.TrimSpace(uin)
	uin = strings.TrimPrefix(uin, "o")
	uin = strings.TrimPrefix(uin, "O")
	return uin
}

func cookieValue(cookies map[string]string, names ...string) string {
	for _, name := range names {
		if v := cookies[name]; v != "" {
			return v
		}
	}
	return ""
}

// cookieHeader returns the Cookie header of the session, or "" signed out.
func (s Session) cookieHeader() string {
	s = s.normalize()
	if !s.SignedIn() {
		return ""
	}
	cookies := make(map[string]string, len(s.Cookies)+2)
	for k, v := range s.Cookies {
		cookies[k] = v
	}
	if cookies["uin"] == "" && s.UIN != "" {
		cookies["uin"] = "o" + s.UIN
	}
	if cookies["qm_keyst"] == "" && s.Key != "" {
		cookies["qm_keyst"] = s.Key
	}
	keys := make([]string, 0, len(cookies))
	for k := range cookies {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+cookies[k])
	}
	return strings.Join(parts, "; ")
}

// Entitlement is what an account may play: the highest level QQ Music
// grants it. A signed-out listener gets standard; a signed-in account
// without a membership gets higher; a member gets Hi-Res.
type Entitlement struct {
	SignedIn bool  `json:"signedIn"`
	VIP      bool  `json:"vip"`
	MaxLevel Level `json:"maxLevel"`
}

// Entitlement returns what s may play.
func (s Session) Entitlement() Entitlement {
	s = s.normalize()
	switch {
	case !s.SignedIn():
		return Entitlement{MaxLevel: LevelStandard}
	case s.VIP:
		return Entitlement{SignedIn: true, VIP: true, MaxLevel: LevelHires}
	default:
		return Entitlement{SignedIn: true, MaxLevel: LevelHigher}
	}
}

// SetSession signs the client in with s, or out with the zero Session.
func (c *Client) SetSession(s Session) {
	c.sessionMu.Lock()
	c.session = s.normalize()
	c.sessionMu.Unlock()
}

// Session returns the client's session, normalized.
func (c *Client) Session() Session {
	if c == nil {
		return Session{}
	}
	c.sessionMu.RLock()
	defer c.sessionMu.RUnlock()
	return c.session
}

// SignedIn reports whether the client has a session.
func (c *Client) SignedIn() bool { return c.Session().SignedIn() }

// Entitlement returns what the client's account may play.
func (c *Client) Entitlement() Entitlement { return c.Session().Entitlement() }

// levelRank orders levels from smallest to largest, 0 for an unknown one.
func levelRank(level Level) int {
	switch level {
	case LevelStandard:
		return 1
	case LevelHigher:
		return 2
	case LevelExhigh:
		return 3
	case LevelLossless:
		return 4
	case LevelHires:
		return 5
	}
	return 0
}

// levelsFor returns the levels to ask for want, capped by ent, from the
// highest down to standard.
func levelsFor(want Level, ent Entitlement) []Level {
	wantRank := levelRank(want)
	if wantRank == 0 {
		wantRank = levelRank(LevelBest)
	}
	maxRank := levelRank(ent.MaxLevel)
	if maxRank == 0 {
		maxRank = levelRank(LevelStandard)
	}
	if wantRank > maxRank {
		wantRank = maxRank
	}
	levels := make([]Level, 0, wantRank)
	for _, level := range []Level{LevelHires, LevelLossless, LevelExhigh, LevelHigher, LevelStandard} {
		if r := levelRank(level); r <= wantRank {
			levels = append(levels, level)
		}
	}
	return levels
}

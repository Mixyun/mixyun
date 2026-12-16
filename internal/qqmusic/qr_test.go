package qqmusic

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// loginServer fakes QQ's QR login, the authorization exchange it redirects
// to, and the musicu gateway of one account.
type loginServer struct {
	vip   bool
	noKey bool
	guest bool

	mu       sync.Mutex
	asked    []Level
	authst   string
	uin      string
	exchange int
	server   *httptest.Server
}

func newLoginServer(t *testing.T, vip, noKey, guest bool) *loginServer {
	t.Helper()
	ls := &loginServer{vip: vip, noKey: noKey, guest: guest}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ptqrshow":
			http.SetCookie(w, &http.Cookie{Name: "qrsig", Value: "sig-1"})
			_, _ = w.Write([]byte("PNG"))
		case "/ptqrlogin":
			http.SetCookie(w, &http.Cookie{Name: "uin", Value: "o12345"})
			_, _ = w.Write([]byte(`ptuiCB('0','0','` + srv.URL + `/oauth/jump','0','登录成功！','昵称')`))
		case "/oauth/jump":
			ls.mu.Lock()
			ls.exchange++
			ls.mu.Unlock()
			http.Redirect(w, r, "/oauth/callback", http.StatusFound)
		case "/oauth/callback":
			if !ls.noKey {
				http.SetCookie(w, &http.Cookie{Name: "qm_keyst", Value: "KEY"})
				http.SetCookie(w, &http.Cookie{Name: "p_skey", Value: "PS"})
			}
			_, _ = w.Write([]byte("ok"))
		default:
			ls.gateway(t, w, r)
		}
	}))
	t.Cleanup(srv.Close)
	ls.server = srv
	return ls
}

func (ls *loginServer) gateway(t *testing.T, w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Errorf("gateway request: %v", err)
		return
	}
	comm, _ := body["comm"].(map[string]any)
	req, _ := body["req_0"].(map[string]any)
	if req["module"] == "music.UserInfo.userInfoServer" {
		ls.mu.Lock()
		ls.authst, _ = comm["authst"].(string)
		ls.uin = comm["uin"].(string)
		ls.mu.Unlock()
		uin, vip := 12345, 0
		if ls.guest {
			uin = 0
		}
		if ls.vip {
			vip = 1
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":  0,
			"req_0": map[string]any{"code": 0, "data": map[string]any{"uin": uin, "vip": vip}},
		})
		return
	}
	param := map[string]any{}
	for _, key := range []string{"req_0", "req_1"} {
		if part, ok := body[key].(map[string]any); ok && part["module"] == "vkey.GetVkeyServer" {
			param, _ = part["param"].(map[string]any)
		}
	}
	filename := ""
	if names, _ := param["filename"].([]any); len(names) > 0 {
		filename, _ = names[0].(string)
	}
	level := levelFromFilename(filename)
	ls.mu.Lock()
	ls.asked = append(ls.asked, level)
	ls.mu.Unlock()
	_ = json.NewEncoder(w).Encode(playbackAnswer(filename, filename+"?vkey=abc"))
}

func (ls *loginServer) client() *Client {
	return &Client{BaseURL: ls.server.URL, QRBaseURL: ls.server.URL}
}

func (ls *loginServer) askedLevels() []Level {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	return append([]Level(nil), ls.asked...)
}

func TestQRCheckRefusesSessionWithoutMusicKey(t *testing.T) {
	ls := newLoginServer(t, true, true, false)
	st, session, err := ls.client().QRCheck(context.Background(), "sig-1")
	if err == nil {
		t.Fatalf("QRCheck accepted a session without a music key: %v %+v", st, session)
	}
	if !strings.Contains(err.Error(), "music key") {
		t.Errorf("err = %v, want a music key error", err)
	}
	if session.SignedIn() || session.UIN != "" {
		t.Errorf("session returned with the error: %+v", session)
	}
	if ls.exchange != 1 {
		t.Errorf("authorization exchange ran %d times, want 1", ls.exchange)
	}
}

func TestQRCheckFetchesEntitlement(t *testing.T) {
	ls := newLoginServer(t, true, false, false)
	st, session, err := ls.client().QRCheck(context.Background(), "sig-1")
	if err != nil || st != QRSigned {
		t.Fatalf("QRCheck = %v, %v", st, err)
	}
	if session.UIN != "12345" || session.Key != "KEY" || !session.VIP || session.Cookies["p_skey"] != "PS" {
		t.Fatalf("session = %+v, want the exchanged cookies and VIP membership", session)
	}
	if ls.authst != "KEY" || ls.uin != "12345" {
		t.Errorf("verification asked as uin %q authst %q", ls.uin, ls.authst)
	}
	if ent := session.Entitlement(); ent.MaxLevel != LevelHires {
		t.Errorf("entitlement = %+v, want Hi-Res", ent)
	}
}

func TestQRCheckRefusesGuestSession(t *testing.T) {
	ls := newLoginServer(t, true, false, true)
	st, session, err := ls.client().QRCheck(context.Background(), "sig-1")
	if !errors.Is(err, ErrSignedOut) {
		t.Fatalf("QRCheck err = %v, want ErrSignedOut", err)
	}
	if session.SignedIn() || st != 0 {
		t.Errorf("QRCheck = %v, %+v with the error", st, session)
	}
}

// TestQRFlowPlaysAtEntitledLevel signs in by scanning a QR code and plays a
// song as the account it returned: a member asks for Hi-Res at best, a free
// account is capped at higher, and saver stays at standard.
func TestQRFlowPlaysAtEntitledLevel(t *testing.T) {
	tests := []struct {
		name      string
		vip       bool
		quality   string
		wantLevel Level
		wantAsked []Level
	}{
		{"member at best asks Hi-Res", true, "best", LevelHires, []Level{LevelHires}},
		{"free account at best is capped at higher", false, "best", LevelHigher, []Level{LevelHigher}},
		{"member at saver stays at standard", true, "saver", LevelStandard, []Level{LevelStandard}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ls := newLoginServer(t, tt.vip, false, false)
			c := ls.client()
			ch, err := c.QRKey(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			st, session, err := c.QRCheck(context.Background(), ch.Key)
			if err != nil || st != QRSigned {
				t.Fatalf("QRCheck = %v, %v", st, err)
			}
			c.SetSession(session)
			p, err := c.ResolveLevel(context.Background(), testMID, LevelForQuality(tt.quality))
			if err != nil {
				t.Fatal(err)
			}
			if p.Level != tt.wantLevel || p.URL == "" {
				t.Errorf("playback = %+v, want level %q", p, tt.wantLevel)
			}
			asked := ls.askedLevels()
			if len(asked) != len(tt.wantAsked) {
				t.Fatalf("asked = %v, want %v", asked, tt.wantAsked)
			}
			for i := range asked {
				if asked[i] != tt.wantAsked[i] {
					t.Fatalf("asked = %v, want %v", asked, tt.wantAsked)
				}
			}
		})
	}
}

func TestVerifySessionNeedsKey(t *testing.T) {
	c := &Client{HTTP: &http.Client{Transport: failTransport{t}}}
	if _, err := c.VerifySession(context.Background(), Session{Cookies: map[string]string{"uin": "o12345"}}); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("VerifySession err = %v, want ErrSignedOut", err)
	}
}

func TestCheckLoginURL(t *testing.T) {
	prod := &Client{}
	for _, raw := range []string{
		"https://graph.qq.com/oauth2.0/login_jump",
		"https://ssl.ptlogin2.qq.com/check_sig",
		"https://qq.com/x",
	} {
		u, _ := url.Parse(raw)
		if err := prod.checkLoginURL(u); err != nil {
			t.Errorf("refused %s: %v", raw, err)
		}
	}
	for _, raw := range []string{
		"http://graph.qq.com/oauth2.0/login_jump",
		"https://evil.example/oauth",
		"https://qq.com.evil.example/x",
		"https://user@graph.qq.com/x",
		"https://graph.qq.com:8443/x",
	} {
		u, _ := url.Parse(raw)
		if err := prod.checkLoginURL(u); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	// Tests point the QR endpoints at their own server.
	test := &Client{QRBaseURL: "http://127.0.0.1:1234"}
	u, _ := url.Parse("http://127.0.0.1:1234/oauth/jump")
	if err := test.checkLoginURL(u); err != nil {
		t.Errorf("test server address refused: %v", err)
	}
}

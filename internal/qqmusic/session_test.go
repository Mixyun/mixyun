package qqmusic

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestSessionNormalizeAndEntitlement(t *testing.T) {
	s := Session{Cookies: map[string]string{"uin": "o12345", "qm_keyst": "KEY", "skey": "S"}}.normalize()
	if s.UIN != "12345" || s.Key != "KEY" || !s.SignedIn() {
		t.Fatalf("session = %+v", s)
	}
	if got := s.cookieHeader(); !strings.Contains(got, "qm_keyst=KEY") || !strings.Contains(got, "skey=S") {
		t.Errorf("cookie header = %q", got)
	}
	if ent := (Session{}).Entitlement(); ent.SignedIn || ent.VIP || ent.MaxLevel != LevelStandard {
		t.Errorf("signed-out entitlement = %+v", ent)
	}
	if ent := s.Entitlement(); !ent.SignedIn || ent.VIP || ent.MaxLevel != LevelHigher {
		t.Errorf("signed-in entitlement = %+v", ent)
	}
	s.VIP = true
	if ent := s.Entitlement(); !ent.SignedIn || !ent.VIP || ent.MaxLevel != LevelHires {
		t.Errorf("VIP entitlement = %+v", ent)
	}
	if got := LevelForQuality("saver"); got != LevelStandard {
		t.Errorf("saver level = %q", got)
	}
	if got := LevelForQuality("best"); got != LevelBest {
		t.Errorf("best level = %q", got)
	}
}

func TestLevelsForCapsByEntitlement(t *testing.T) {
	if got, want := levelsFor(LevelBest, Entitlement{MaxLevel: LevelStandard}), []Level{LevelStandard}; !reflect.DeepEqual(got, want) {
		t.Errorf("signed out = %v, want %v", got, want)
	}
	if got, want := levelsFor(LevelBest, Entitlement{SignedIn: true, MaxLevel: LevelHigher}), []Level{LevelHigher, LevelStandard}; !reflect.DeepEqual(got, want) {
		t.Errorf("non-VIP = %v, want %v", got, want)
	}
	want := []Level{LevelHires, LevelLossless, LevelExhigh, LevelHigher, LevelStandard}
	if got := levelsFor(LevelBest, Entitlement{SignedIn: true, VIP: true, MaxLevel: LevelHires}); !reflect.DeepEqual(got, want) {
		t.Errorf("VIP = %v, want %v", got, want)
	}
	if got, want := levelsFor(LevelStandard, Entitlement{SignedIn: true, VIP: true, MaxLevel: LevelHires}), []Level{LevelStandard}; !reflect.DeepEqual(got, want) {
		t.Errorf("saver = %v, want %v", got, want)
	}
}

func TestPlaybackUsesSessionAndLevel(t *testing.T) {
	var got map[string]any
	var gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("request: %v", err)
		}
		filename := "M800" + testMID + ".mp3"
		if vp, ok := got["req_1"].(map[string]any)["param"].(map[string]any); ok {
			if names, _ := vp["filename"].([]any); len(names) > 0 {
				filename = names[0].(string)
			}
		}
		json.NewEncoder(w).Encode(playbackAnswer(filename, filename+"?vkey=abc"))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	c.SetSession(Session{UIN: "12345", Key: "KEY", VIP: true})
	p, err := c.PlaybackAt(context.Background(), testMID, LevelLossless)
	if err != nil {
		t.Fatal(err)
	}
	if p.Level != LevelLossless || p.URL == "" || !strings.HasPrefix(p.URL, "https://dl.stream.tc.qq.com/") {
		t.Errorf("playback = %+v", p)
	}
	if !strings.Contains(gotCookie, "uin=o12345") || !strings.Contains(gotCookie, "qm_keyst=KEY") {
		t.Errorf("Cookie = %q", gotCookie)
	}
	comm := got["comm"].(map[string]any)
	if comm["uin"] != "12345" || comm["authst"] != "KEY" {
		t.Errorf("comm = %v", comm)
	}
	vp := got["req_1"].(map[string]any)["param"].(map[string]any)
	if vp["uin"] != "12345" || vp["loginflag"] != float64(1) {
		t.Errorf("vkey param = %v", vp)
	}
	names, _ := vp["filename"].([]any)
	if len(names) != 1 || names[0] != "F000"+testMID+".flac" {
		t.Errorf("filename = %v", vp["filename"])
	}
}

func playbackAnswer(filename, purl string) map[string]any {
	return map[string]any{
		"code": 0,
		"req_0": map[string]any{"code": 0, "data": map[string]any{
			"track_info": map[string]any{
				"mid": testMID, "name": "晴天", "interval": 269,
				"singer": []any{map[string]any{"name": "周杰伦"}},
				"pay":    map[string]any{"pay_play": 0},
			},
		}},
		"req_1": map[string]any{"code": 0, "data": map[string]any{
			"midurlinfo": []any{map[string]any{
				"songmid": testMID, "filename": filename, "purl": purl, "result": 0,
			}},
			"sip": []string{"http://dl.stream.tc.qq.com/"},
		}},
	}
}

func TestResolveLevelCapsAndFallsBack(t *testing.T) {
	tests := []struct {
		name      string
		session   Session
		want      Level
		answer    func(level Level, filename string) (map[string]any, int)
		wantLevel Level
		wantAsked []Level
		wantErr   error
	}{
		{
			name: "signed out asks standard only",
			want: LevelBest,
			answer: func(level Level, filename string) (map[string]any, int) {
				return playbackAnswer(filename, filename+"?vkey=abc"), 0
			},
			wantLevel: LevelStandard,
			wantAsked: []Level{LevelStandard},
		},
		{
			name:    "VIP tries Hi-Res then falls back to exhigh",
			session: Session{UIN: "12345", Key: "KEY", VIP: true},
			want:    LevelBest,
			answer: func(level Level, filename string) (map[string]any, int) {
				if level == LevelHires || level == LevelLossless {
					a := playbackAnswer(filename, filename+"?vkey=abc")
					a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
						map[string]any{"songmid": testMID, "filename": filename, "purl": filename + "?vkey=abc", "result": 0},
					}
					// A preview file name makes the answer unusable at this level.
					fn := "RS02" + testMID + ".mp3"
					a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
						map[string]any{"songmid": testMID, "filename": fn, "purl": fn + "?vkey=abc", "result": 0},
					}
					return a, 0
				}
				return playbackAnswer(filename, filename+"?vkey=abc"), 0
			},
			wantLevel: LevelExhigh,
			wantAsked: []Level{LevelHires, LevelLossless, LevelExhigh},
		},
		{
			name:    "VIP gets Hi-Res",
			session: Session{UIN: "12345", Key: "KEY", VIP: true},
			want:    LevelBest,
			answer: func(level Level, filename string) (map[string]any, int) {
				return playbackAnswer(filename, filename+"?vkey=abc"), 0
			},
			wantLevel: LevelHires,
			wantAsked: []Level{LevelHires},
		},
		{
			name:    "no entitled level is unavailable",
			session: Session{UIN: "12345", Key: "KEY", VIP: true},
			want:    LevelLossless,
			answer: func(level Level, filename string) (map[string]any, int) {
				a := playbackAnswer("", "")
				a["req_1"].(map[string]any)["data"].(map[string]any)["midurlinfo"] = []any{
					map[string]any{"songmid": testMID, "filename": filename, "purl": "", "result": 104003},
				}
				return a, 0
			},
			wantErr: ErrUnavailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var asked []Level
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("request: %v", err)
				}
				vp := body["req_1"].(map[string]any)["param"].(map[string]any)
				filename := ""
				if names, _ := vp["filename"].([]any); len(names) > 0 {
					filename = names[0].(string)
				}
				level := levelFromFilename(filename)
				asked = append(asked, level)
				answer, status := tt.answer(level, filename)
				if status != 0 {
					w.WriteHeader(status)
				}
				json.NewEncoder(w).Encode(answer)
			}))
			defer srv.Close()
			c := &Client{BaseURL: srv.URL}
			c.SetSession(tt.session)
			p, err := c.ResolveLevel(context.Background(), testMID, tt.want)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.Level != tt.wantLevel {
				t.Errorf("level = %q, want %q", p.Level, tt.wantLevel)
			}
			if !reflect.DeepEqual(asked, tt.wantAsked) {
				t.Errorf("asked = %v, want %v", asked, tt.wantAsked)
			}
		})
	}
}

func TestPlaybackAtRejectsUnknownLevel(t *testing.T) {
	c := &Client{HTTP: &http.Client{Transport: failTransport{t}}}
	if _, err := c.PlaybackAt(context.Background(), testMID, Level("ultra")); err == nil {
		t.Fatal("PlaybackAt accepted an unknown level")
	}
	if _, err := c.ResolveLevel(context.Background(), "short", LevelBest); err == nil {
		t.Fatal("ResolveLevel accepted a bad MID")
	}
}

func TestQRKeyAndCheck(t *testing.T) {
	var gotToken, gotCookie string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ptqrshow":
			if r.URL.Query().Get("appid") != qrAppID || r.URL.Query().Get("pt_3rd_aid") != qr3rdAID {
				t.Errorf("qr show query = %v", r.URL.Query())
			}
			http.SetCookie(w, &http.Cookie{Name: "qrsig", Value: "sig-123"})
			_, _ = w.Write([]byte("PNG"))
		case "/ptqrlogin":
			gotCookie = r.Header.Get("Cookie")
			gotToken = r.URL.Query().Get("ptqrtoken")
			switch gotToken {
			case qrToken("sig-123"):
				http.SetCookie(w, &http.Cookie{Name: "uin", Value: "o12345"})
				_, _ = w.Write([]byte(`ptuiCB('0','0','` + srv.URL + `/jump','0','登录成功！','昵称')`))
			default:
				t.Errorf("ptqrtoken = %q", gotToken)
				_, _ = w.Write([]byte(`ptuiCB('65','0','','0','二维码已失效','')`))
			}
		case "/jump":
			if !strings.Contains(r.Header.Get("Cookie"), "uin=o12345") {
				t.Errorf("jump cookie = %q", r.Header.Get("Cookie"))
			}
			http.SetCookie(w, &http.Cookie{Name: "qm_keyst", Value: "KEY"})
			_, _ = w.Write([]byte("ok"))
		default:
			// The gateway's GetLoginUserInfo.
			_, _ = w.Write([]byte(`{"code":0,"req_0":{"code":0,"data":{"uin":12345,"vip":0}}}`))
		}
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, QRBaseURL: srv.URL}
	ch, err := c.QRKey(context.Background())
	if err != nil || ch.Key != "sig-123" || string(ch.Image) != "PNG" || !strings.Contains(ch.URL, "/ptqrshow?") {
		t.Fatalf("QRKey = %+v, %v", ch, err)
	}
	st, session, err := c.QRCheck(context.Background(), ch.Key)
	if err != nil || st != QRSigned || session.UIN != "12345" || session.Key != "KEY" || !session.SignedIn() || session.VIP {
		t.Fatalf("QRCheck = %v, %+v, %v", st, session, err)
	}
	if !strings.Contains(gotCookie, "qrsig=sig-123") {
		t.Errorf("QRCheck cookie = %q", gotCookie)
	}
	// A waiting status is not an error and carries no session.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`ptuiCB('67','0','','0','请点击确认','')`))
	}))
	defer srv2.Close()
	c.QRBaseURL = srv2.URL
	st, session, err = c.QRCheck(context.Background(), "sig-123")
	if err != nil || st != QRConfirm || session.SignedIn() {
		t.Errorf("waiting QRCheck = %v, %+v, %v", st, session, err)
	}
}

func TestQRKeyRequiresCookie(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("PNG"))
	}))
	defer srv.Close()
	c := &Client{QRBaseURL: srv.URL}
	if _, err := c.QRKey(context.Background()); err == nil {
		t.Fatal("QRKey accepted a response without qrsig")
	}
}

func TestQRToken(t *testing.T) {
	if got := qrToken("abc"); got == "" {
		t.Fatal("empty token")
	}
}

package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/stream"
)

const testQQMID = "0039MnYb0qxYhV"

// TestQQMusicQRCheckKeepsSession signs in through a fake QR login, keeps
// the session in the credential store, and loads it in the next run.
func TestQQMusicQRCheckKeepsSession(t *testing.T) {
	keeper := newKeeper()
	polls := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ptqrshow":
			http.SetCookie(w, &http.Cookie{Name: "qrsig", Value: "sig-1"})
			_, _ = w.Write([]byte("PNG"))
		case "/ptqrlogin":
			polls++
			if polls == 1 {
				_, _ = w.Write([]byte(`ptuiCB('66','0','','0','请扫描二维码','')`))
				return
			}
			uin := "o12345"
			if polls == 3 {
				uin = "o67890"
			}
			http.SetCookie(w, &http.Cookie{Name: "uin", Value: uin})
			_, _ = w.Write([]byte(`ptuiCB('0','0','` + srv.URL + `/oauth/jump','0','登录成功！','昵称')`))
		case "/oauth/jump":
			http.SetCookie(w, &http.Cookie{Name: "qm_keyst", Value: "KEY"})
			_, _ = w.Write([]byte("ok"))
		default:
			// The gateway's GetLoginUserInfo: a free account.
			_, _ = w.Write([]byte(`{"code":0,"req_0":{"code":0,"data":{"uin":12345,"vip":0}}}`))
		}
	}))
	defer srv.Close()

	a := newQuietApp(t, func(o *Options) { o.SecretKeeper = keeper })
	a.qq.QRBaseURL = srv.URL
	a.qq.BaseURL = srv.URL
	accounts := &Accounts{a: a}
	ctx := context.Background()

	ch, err := accounts.QQMusicQR(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Key != "sig-1" || string(ch.Image) != "PNG" || ch.URL == "" {
		t.Fatalf("QR challenge = %+v", ch)
	}
	st, _, err := accounts.QQMusicQRCheck(ctx, ch.Key)
	if err != nil || st != qqmusic.QRWaiting {
		t.Fatalf("waiting check = %v, %v", st, err)
	}
	if _, ok := keeper.kept[qqMusicSecret]; ok {
		t.Fatal("waiting sign-in kept a session")
	}

	st, status, err := accounts.QQMusicQRCheck(ctx, ch.Key)
	if err != nil || st != qqmusic.QRSigned {
		t.Fatalf("signed check = %v, %v", st, err)
	}
	if !status.QQMusic.SignedIn || status.QQMusic.UIN != "12345" || status.QQMusic.VIP || status.QQMusic.Level != qqmusic.LevelHigher {
		t.Errorf("account status = %+v", status.QQMusic)
	}
	if s := a.qq.Session(); !s.SignedIn() || s.UIN != "12345" || s.Key != "KEY" {
		t.Errorf("session = %+v", s)
	}
	kept, ok := keeper.kept[qqMusicSecret]
	if !ok || !strings.Contains(string(kept), `"uin":"12345"`) {
		t.Errorf("kept = %q, ok %v", kept, ok)
	}

	// A second login with a mismatched gateway identity must leave the
	// verified account intact in memory and in the credential store.
	if _, _, err := accounts.QQMusicQRCheck(ctx, ch.Key); err == nil {
		t.Fatal("accepted a session verified for another account")
	}
	if a.qq.Session().UIN != "12345" || string(keeper.kept[qqMusicSecret]) != string(kept) {
		t.Fatal("mismatched login replaced the verified session")
	}

	// The next run loads the kept session.
	next := newQuietApp(t, func(o *Options) { o.SecretKeeper = keeper })
	if s := next.qq.Session(); !s.SignedIn() || s.UIN != "12345" || s.Key != "KEY" {
		t.Errorf("next run session = %+v", s)
	}
	if got := next.knownAccountsStatus().QQMusic; !got.SignedIn || got.UIN != "12345" {
		t.Errorf("next run status = %+v", got)
	}

	if err := accounts.QQMusicLogout(ctx); err != nil {
		t.Fatal(err)
	}
	if s := a.qq.Session(); s.SignedIn() {
		t.Errorf("session after logout = %+v", s)
	}
	if _, ok := keeper.kept[qqMusicSecret]; ok {
		t.Error("logout kept the session")
	}
	if got := a.knownAccountsStatus().QQMusic; got.SignedIn || got.Level != qqmusic.LevelStandard {
		t.Errorf("status after logout = %+v", got)
	}
}

// TestQQMusicVerifyDetectsExpiryAndRescans checks that QQMusicVerify updates
// membership on success, preserves the session on transient failures, and
// clears an expired session while marking it expired for re-scan.
func TestQQMusicVerifyDetectsExpiryAndRescans(t *testing.T) {
	keeper := newKeeper()
	keeper.kept[qqMusicSecret] = []byte(`{"uin":"12345","key":"OLDKEY","cookies":{"uin":"o12345","qm_keyst":"OLDKEY"}}`)

	var mode atomic.Int32 // 0 = vip, 1 = transient 500, 2 = guest (expired), 3 = new login vip
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ptqrshow":
			http.SetCookie(w, &http.Cookie{Name: "qrsig", Value: "sig-rescan"})
			_, _ = w.Write([]byte("PNG"))
		case "/ptqrlogin":
			http.SetCookie(w, &http.Cookie{Name: "uin", Value: "o12345"})
			_, _ = w.Write([]byte(`ptuiCB('0','0','` + srv.URL + `/oauth/jump','0','登录成功！','昵称')`))
		case "/oauth/jump":
			http.SetCookie(w, &http.Cookie{Name: "qm_keyst", Value: "NEWKEY"})
			_, _ = w.Write([]byte("ok"))
		default:
			switch mode.Load() {
			case 1:
				http.Error(w, "down", http.StatusInternalServerError)
			case 2:
				_, _ = w.Write([]byte(`{"code":0,"req_0":{"code":0,"data":{"uin":0,"vip":0}}}`))
			default:
				_, _ = w.Write([]byte(`{"code":0,"req_0":{"code":0,"data":{"uin":12345,"vip":1}}}`))
			}
		}
	}))
	defer srv.Close()

	a := newQuietApp(t, func(o *Options) { o.SecretKeeper = keeper })
	a.qq.QRBaseURL = srv.URL
	a.qq.BaseURL = srv.URL
	accounts := &Accounts{a: a}
	ctx := context.Background()

	// Refresh membership (free -> VIP).
	status, err := accounts.QQMusicVerify(ctx)
	if err != nil {
		t.Fatalf("verify valid: %v", err)
	}
	if !status.QQMusic.SignedIn || !status.QQMusic.VIP || status.QQMusic.Level != qqmusic.LevelHires || status.QQMusic.Expired {
		t.Fatalf("verified status = %+v", status.QQMusic)
	}

	// Transient error keeps the session intact.
	mode.Store(1)
	if _, err := accounts.QQMusicVerify(ctx); err == nil {
		t.Fatal("expected error on gateway 500")
	}
	if got := a.knownAccountsStatus().QQMusic; !got.SignedIn || got.Expired {
		t.Fatalf("transient error altered status = %+v", got)
	}

	// Gateway answering as guest marks the session expired and clears secrets.
	mode.Store(2)
	status, err = accounts.QQMusicVerify(ctx)
	if !errors.Is(err, qqmusic.ErrSignedOut) {
		t.Fatalf("verify expired err = %v, want ErrSignedOut", err)
	}
	if status.QQMusic.SignedIn || !status.QQMusic.Expired || status.QQMusic.UIN != "12345" || status.QQMusic.Level != qqmusic.LevelStandard {
		t.Fatalf("expired status = %+v", status.QQMusic)
	}
	if a.qq.Session().SignedIn() {
		t.Fatal("expired session stayed active on client")
	}
	if _, ok := keeper.kept[qqMusicSecret]; ok {
		t.Fatal("expired session stayed in credential store")
	}

	// Re-scanning restores the session and clears the expired flag.
	mode.Store(3)
	ch, err := accounts.QQMusicQR(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st, status, err := accounts.QQMusicQRCheck(ctx, ch.Key)
	if err != nil || st != qqmusic.QRSigned {
		t.Fatalf("rescan check = %v, %v", st, err)
	}
	if !status.QQMusic.SignedIn || status.QQMusic.Expired || !status.QQMusic.VIP || status.QQMusic.UIN != "12345" {
		t.Fatalf("rescanned status = %+v", status.QQMusic)
	}

	// Logout clears expired state as well.
	mode.Store(2)
	if _, err := accounts.QQMusicVerify(ctx); !errors.Is(err, qqmusic.ErrSignedOut) {
		t.Fatalf("second expire err = %v", err)
	}
	if err := accounts.QQMusicLogout(ctx); err != nil {
		t.Fatal(err)
	}
	if got := a.knownAccountsStatus().QQMusic; got.SignedIn || got.Expired || got.UIN != "" {
		t.Fatalf("status after logout = %+v", got)
	}
}

// TestQQMusicStreamResolvesAtEntitledLevel wires the resolver to the QQ
// Music client and asks at the quality the account may play.
func TestQQMusicStreamResolvesAtEntitledLevel(t *testing.T) {
	keeper := newKeeper()
	keeper.kept[qqMusicSecret] = []byte(`{"uin":"12345","key":"KEY","cookies":{"uin":"o12345","qm_keyst":"KEY"},"vip":true}`)
	var asked []string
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
		asked = append(asked, filename)
		if comm, _ := body["comm"].(map[string]any); comm["uin"] != "12345" || comm["authst"] != "KEY" {
			t.Errorf("comm = %v", comm)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"req_0": map[string]any{"code": 0, "data": map[string]any{
				"track_info": map[string]any{
					"mid": testQQMID, "name": "晴天", "interval": 269,
					"singer": []any{map[string]any{"name": "周杰伦"}},
					"pay":    map[string]any{"pay_play": 0},
				},
			}},
			"req_1": map[string]any{"code": 0, "data": map[string]any{
				"midurlinfo": []any{map[string]any{
					"songmid": testQQMID, "filename": filename,
					"purl": filename + "?vkey=abc", "result": 0,
				}},
				"sip": []string{"http://dl.stream.tc.qq.com/"},
			}},
		})
	}))
	defer srv.Close()

	a := newQuietApp(t, func(o *Options) { o.SecretKeeper = keeper })
	a.qq.BaseURL = srv.URL
	ctx := context.Background()

	s, err := a.resolver.Resolve(ctx, stream.QQMusicKey(testQQMID))
	if err != nil {
		t.Fatal(err)
	}
	if s.Level != string(qqmusic.LevelHires) || s.MimeType != "audio/flac" || s.Expires.IsZero() {
		t.Errorf("stream = %+v", s)
	}
	if len(asked) != 1 || !strings.HasPrefix(asked[0], "Q000") {
		t.Errorf("asked = %v", asked)
	}

	a.resolver.SetQuality(stream.QualitySaver)
	s, err = a.resolver.Resolve(ctx, stream.QQMusicKey(testQQMID))
	if err != nil {
		t.Fatal(err)
	}
	if s.Level != string(qqmusic.LevelStandard) {
		t.Errorf("saver stream = %+v", s)
	}
	if len(asked) != 2 || !strings.HasPrefix(asked[1], "M500") {
		t.Errorf("asked = %v", asked)
	}
}

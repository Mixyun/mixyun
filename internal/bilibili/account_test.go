package bilibili

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestQRAndFavorites(t *testing.T) {
	old := client
	t.Cleanup(func() { client = old })
	client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		header := http.Header{}
		body := ""
		if r.URL.Host == "api.bilibili.com" {
			if c, err := r.Cookie("SESSDATA"); err != nil || c.Value != "test-session" {
				t.Fatal("missing account cookie")
			}
		} else if r.Header.Get("Cookie") != "" {
			t.Fatal("cookie sent to login endpoint")
		}
		switch r.URL.Path {
		case "/x/passport-login/web/qrcode/generate":
			body = `{"url":"https://account.bilibili.com/h5/account-h5/auth/scan-web?x=1","qrcode_key":"sample"}`
		case "/x/passport-login/web/qrcode/poll":
			if r.URL.Query().Get("qrcode_key") != "sample" {
				t.Fatal("wrong key")
			}
			header.Add("Set-Cookie", "SESSDATA=test-session; Path=/; Secure; HttpOnly")
			body = `{"code":0}`
		case "/x/web-interface/nav":
			body = `{"isLogin":true,"mid":123,"uname":"Example"}`
		case "/x/v3/fav/folder/created/list":
			if r.URL.Query().Get("up_mid") != "123" {
				t.Fatal("wrong user")
			}
			switch r.URL.Query().Get("pn") {
			case "1":
				body = `{"has_more":true,"list":[{"id":99,"title":"Live","media_count":3}]}`
			case "2":
				body = `{"list":[{"id":99},{"id":100,"cover":"http://i2.hdslb.com/folder.jpg"}]}`
			default:
				t.Fatal("unexpected folder page")
			}
		case "/x/v3/fav/resource/list":
			if r.URL.Query().Get("media_id") != "99" {
				t.Fatal("wrong folder")
			}
			switch r.URL.Query().Get("pn") {
			case "1":
				body = `{"info":{"id":99,"title":"Live"},"has_more":true,"medias":[{"type":2,"bvid":"BV1Yiz3YxEJM","title":"Spring","cover":"//i1.hdslb.com/video.jpg","upper":{"name":"Example"}},{"type":2,"bvid":"BV1Yiz3YxEJM"},{"type":2,"attr":1,"bvid":"BV1JHLUz4EUy"}]}`
			case "2":
				body = `{"info":{"id":99},"has_more":false,"medias":[{"type":2,"bvid":"BV1JHLUz4EUy"}]}`
			default:
				t.Fatal("unexpected page")
			}
		default:
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":` + body + `}`))}, nil
	})}
	ctx := t.Context()
	qr, err := NewChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	status, s, err := Poll(ctx, qr.Key)
	if err != nil || status != Confirmed || s.MID != 123 {
		t.Fatal("login failed", err)
	}
	folders, err := s.Favorites(ctx)
	if err != nil || len(folders) != 2 || folders[0].ID != "bv:fav.123.99" {
		t.Fatal(folders, err)
	}
	if len(folders[1].Artwork) != 1 || folders[1].Artwork[0].URL != "https://i2.hdslb.com/folder.jpg" {
		t.Fatal("missing folder cover", folders[1].Artwork)
	}
	first, err := s.FavoritePage(ctx, "fav.123.99", 1)
	if err != nil || len(first.Tracks) != 1 || first.More != "2" || first.Tracks[0].ArtistNames() != "Example" {
		t.Fatal(first, err)
	}
	if len(first.Artwork) != 1 || first.Artwork[0].URL != "https://i1.hdslb.com/video.jpg" {
		t.Fatal("missing video fallback", first.Artwork)
	}
	last, err := s.FavoritePage(ctx, "fav.123.99", 2)
	if err != nil || len(last.Tracks) != 1 || last.More != "" {
		t.Fatal(last, err)
	}
	if _, err := s.FavoritePage(ctx, "fav.456.99", 1); !errors.Is(err, ErrFolder) {
		t.Fatal("foreign folder must not sign out current user")
	}
}

func TestPollStates(t *testing.T) {
	for _, tc := range []struct {
		body   string
		want   QRStatus
		failed bool
	}{
		{`{"code":0,"data":{"code":86101}}`, Waiting, false},
		{`{"code":0,"data":{"code":86090}}`, Scanned, false},
		{`{"code":0,"data":{"code":86038}}`, Expired, false},
		{`{"code":0,"data":{"code":0}}`, Expired, true},
		{`{"code":0,"data":{}}`, Waiting, true},
	} {
		fixture(t, func(*http.Request) string { return tc.body })
		status, session, err := Poll(t.Context(), "test")
		if (err != nil) != tc.failed || status != tc.want || session.Cookie != "" {
			t.Errorf("unexpected state %d: %v", status, err)
		}
	}
}

package bilibili

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// favServer answers the account endpoints of one test. status lets a test
// fail a request; reply builds the data of the requests it lets through.
type favServer struct {
	mu     sync.Mutex
	calls  []string
	status func(*http.Request) int
	reply  func(*http.Request) string
}

func (f *favServer) install(t *testing.T) {
	t.Helper()
	old := client
	t.Cleanup(func() { client = old })
	client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		f.mu.Lock()
		f.calls = append(f.calls, r.URL.Path+"?"+r.URL.RawQuery)
		f.mu.Unlock()
		code := http.StatusOK
		if f.status != nil {
			code = f.status(r)
		}
		body := ""
		if code == http.StatusOK {
			body = `{"code":0,"data":` + f.reply(r) + `}`
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

func (f *favServer) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, call := range f.calls {
		if strings.HasPrefix(call, prefix) {
			n++
		}
	}
	return n
}

func nav(r *http.Request) (int64, bool) {
	var mid int64
	switch {
	case strings.Contains(r.Header.Get("Cookie"), "SESSDATA=a"):
		mid = 123
	case strings.Contains(r.Header.Get("Cookie"), "SESSDATA=b"):
		mid = 456
	default:
		return 0, false
	}
	return mid, true
}

// A folder the paging window repeats with its cover only on the later page
// keeps that cover: the duplicate is not dropped whole.
func TestFavoritesKeepsLaterCover(t *testing.T) {
	srv := &favServer{reply: func(r *http.Request) string {
		switch r.URL.Path {
		case "/x/web-interface/nav":
			return `{"isLogin":true,"mid":123,"uname":"Example"}`
		case "/x/v3/fav/folder/created/list":
			switch r.URL.Query().Get("pn") {
			case "1":
				return `{"has_more":true,"list":[{"id":99,"title":"Live"}]}`
			case "2":
				return `{"has_more":false,"list":[{"id":99,"title":"Live","cover":"//i2.hdslb.com/late.jpg"}]}`
			}
		}
		t.Fatalf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
		return ""
	}}
	srv.install(t)
	s := Session{Cookie: "test-session", MID: 123, Name: "Example"}
	folders, err := s.Favorites(t.Context())
	if err != nil || len(folders) != 1 {
		t.Fatal(folders, err)
	}
	if len(folders[0].Artwork) != 1 || folders[0].Artwork[0].URL != "https://i2.hdslb.com/late.jpg" {
		t.Fatalf("cover of the repeated folder dropped: %+v", folders[0].Artwork)
	}
}

// A page whose entries all fail to play yields no tracks but still names
// the page after it, so the reader goes on to the videos that do play.
func TestFavoritePageAllInvalid(t *testing.T) {
	srv := &favServer{reply: func(r *http.Request) string {
		if r.URL.Path != "/x/v3/fav/resource/list" || r.URL.Query().Get("media_id") != "99" {
			t.Fatalf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		switch r.URL.Query().Get("pn") {
		case "1":
			return `{"info":{"id":99,"title":"Live","cover":"//i2.hdslb.com/folder.jpg"},"has_more":true,"medias":[
				{"type":2,"attr":1,"bvid":"BV1Yiz3YxEJM","title":"Deleted"},
				{"type":1,"bvid":"BV1Yiz3YxEJM","title":"Not a video"}]}`
		case "2":
			return `{"info":{"id":99,"title":"Live"},"has_more":true,"medias":[{"type":2,"attr":1,"bvid":"BV1JHLUz4EUy","title":"Deleted"}]}`
		case "3":
			return `{"info":{"id":99,"title":"Live"},"has_more":false,"medias":[{"type":2,"bvid":"BV1JHLUz4EUy","title":"Spring"}]}`
		}
		t.Fatalf("unexpected page %s", r.URL.RawQuery)
		return ""
	}}
	srv.install(t)
	s := Session{Cookie: "test-session", MID: 123, Name: "Example"}
	first, err := s.FavoritePage(t.Context(), "fav.123.99", 1)
	if err != nil || len(first.Tracks) != 0 || first.More != "2" {
		t.Fatalf("all-invalid page: %+v %v", first, err)
	}
	if len(first.Artwork) != 1 || first.Artwork[0].URL != "https://i2.hdslb.com/folder.jpg" {
		t.Fatalf("all-invalid page dropped the folder cover: %+v", first.Artwork)
	}
	// The page after an all-invalid one is still read.
	next, err := s.FavoritePage(t.Context(), "fav.123.99", 2)
	if err != nil || len(next.Tracks) != 0 || next.More != "3" {
		t.Fatalf("second all-invalid page: %+v %v", next, err)
	}
	last, err := s.FavoritePage(t.Context(), "fav.123.99", 3)
	if err != nil || len(last.Tracks) != 1 || last.Tracks[0].Title != "Spring" || last.More != "" {
		t.Fatalf("last page: %+v %v", last, err)
	}
}

// A page that fails once is read again, and the tracks it gives are not
// counted twice.
func TestFavoritePageRetry(t *testing.T) {
	waits := media.PageWaits
	media.PageWaits = []time.Duration{time.Millisecond}
	t.Cleanup(func() { media.PageWaits = waits })
	var failed bool
	srv := &favServer{
		status: func(r *http.Request) int {
			if r.URL.Query().Get("pn") == "2" && !failed {
				failed = true
				return http.StatusInternalServerError
			}
			return http.StatusOK
		},
		reply: func(r *http.Request) string {
			switch r.URL.Query().Get("pn") {
			case "1":
				return `{"info":{"id":99,"title":"Live"},"has_more":true,"medias":[{"type":2,"bvid":"BV1Yiz3YxEJM","title":"One"}]}`
			case "2":
				return `{"info":{"id":99,"title":"Live"},"has_more":false,"medias":[{"type":2,"bvid":"BV1JHLUz4EUy","title":"Two"}]}`
			}
			t.Fatalf("unexpected page %s", r.URL.RawQuery)
			return ""
		},
	}
	srv.install(t)
	s := Session{Cookie: "test-session", MID: 123, Name: "Example"}
	read := func(ctx context.Context, token string) ([]media.Track, string, error) {
		p, err := s.FavoritePage(ctx, "fav.123.99", atoi(token))
		return p.Tracks, p.More, err
	}
	tracks, next, err := media.ReadPage(t.Context(), read, "1")
	if err != nil || len(tracks) != 1 || next != "2" {
		t.Fatal(tracks, next, err)
	}
	tracks, next, err = media.ReadPage(t.Context(), read, "2")
	if err != nil || len(tracks) != 1 || tracks[0].Title != "Two" || next != "" {
		t.Fatalf("retried page: %+v %q %v", tracks, next, err)
	}
	if n := srv.count("/x/v3/fav/resource/list"); n != 3 {
		t.Fatalf("want two attempts of page 2, got %d requests", n)
	}
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// A page that keeps failing stops the read with the page that failed kept
// as the one to read on from.
func TestFavoritePagePersistentFailure(t *testing.T) {
	waits := media.PageWaits
	media.PageWaits = []time.Duration{time.Millisecond}
	t.Cleanup(func() { media.PageWaits = waits })
	srv := &favServer{
		status: func(r *http.Request) int {
			if r.URL.Query().Get("pn") == "2" {
				return http.StatusInternalServerError
			}
			return http.StatusOK
		},
		reply: func(*http.Request) string {
			return `{"info":{"id":99,"title":"Live"},"has_more":true,"medias":[{"type":2,"bvid":"BV1Yiz3YxEJM","title":"One"}]}`
		},
	}
	srv.install(t)
	s := Session{Cookie: "test-session", MID: 123, Name: "Example"}
	p := media.Playlist{ID: "bv:fav.123.99", Source: media.SourceBilibili, More: "2"}
	err := p.ReadOnCounting(t.Context(), func(ctx context.Context, token string) ([]media.Track, string, media.Unplayable, error) {
		next, err := s.FavoritePage(ctx, "fav.123.99", atoi(token))
		return next.Tracks, next.More, media.Unplayable{}, err
	}, nil)
	if err == nil || p.More != "2" || len(p.Tracks) != 0 {
		t.Fatalf("failed page: %+v %v", p, err)
	}
}

// The same folder number under two accounts is two playlists, and neither
// account reads the other's page.
func TestFavoriteFolderAccountIsolation(t *testing.T) {
	srv := &favServer{reply: func(r *http.Request) string {
		if r.URL.Path != "/x/v3/fav/resource/list" || r.URL.Query().Get("media_id") != "99" {
			t.Fatalf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		return `{"info":{"id":99,"title":"Mine","cover":"//i1.hdslb.com/` + r.URL.Query().Get("media_id") + `.jpg"},"has_more":false,"medias":[{"type":2,"bvid":"BV1Yiz3YxEJM","title":"One"}]}`
	}}
	srv.install(t)
	first := Session{Cookie: "a", MID: 123, Name: "A"}
	second := Session{Cookie: "b", MID: 456, Name: "B"}
	a, err := first.FavoritePage(t.Context(), "fav.123.99", 1)
	if err != nil {
		t.Fatal(err)
	}
	b, err := second.FavoritePage(t.Context(), "fav.456.99", 1)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID || a.ID != "bv:fav.123.99" || b.ID != "bv:fav.456.99" {
		t.Fatalf("folders of two accounts share an ID: %q %q", a.ID, b.ID)
	}
	if a.Owner != "A" || b.Owner != "B" {
		t.Fatalf("owner leaked across accounts: %q %q", a.Owner, b.Owner)
	}
	// The saved folder of another account is refused before any request.
	before := srv.count("/x/v3/fav/resource/list")
	if _, err := second.FavoritePage(t.Context(), "fav.123.99", 1); !errors.Is(err, ErrFolder) {
		t.Fatal(err)
	}
	if srv.count("/x/v3/fav/resource/list") != before {
		t.Fatal("foreign folder reached the network")
	}
	// A signed-out session reads no folder, and asks for nothing.
	if _, err := (Session{}).FavoritePage(t.Context(), "fav.123.99", 1); err == nil {
		t.Fatal("signed-out session read a folder")
	}
	if srv.count("/x/v3/fav/resource/list") != before {
		t.Fatal("signed-out session reached the network")
	}
}

// A cover from one account's folder never fills another account's tile,
// even for the same folder number.
func TestFavoritesCoverIsolationAcrossAccounts(t *testing.T) {
	srv := &favServer{reply: func(r *http.Request) string {
		if r.URL.Path == "/x/web-interface/nav" {
			mid, ok := nav(r)
			if !ok {
				t.Fatal("nav without a session cookie")
			}
			return `{"isLogin":true,"mid":` + strconv.FormatInt(mid, 10) + `,"uname":"Example"}`
		}
		if r.URL.Path != "/x/v3/fav/folder/created/list" {
			t.Fatalf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		return `{"has_more":false,"list":[{"id":99,"title":"Mine","cover":"//i1.hdslb.com/` + r.URL.Query().Get("up_mid") + `.jpg"}]}`
	}}
	srv.install(t)
	a, err := Session{Cookie: "a", MID: 123, Name: "A"}.Favorites(t.Context())
	if err != nil || len(a) != 1 {
		t.Fatal(a, err)
	}
	b, err := Session{Cookie: "b", MID: 456, Name: "B"}.Favorites(t.Context())
	if err != nil || len(b) != 1 {
		t.Fatal(b, err)
	}
	if a[0].ID == b[0].ID {
		t.Fatalf("folders of two accounts share an ID: %q", a[0].ID)
	}
	if len(a[0].Artwork) != 1 || !strings.HasSuffix(a[0].Artwork[0].URL, "/123.jpg") {
		t.Fatalf("first account cover: %+v", a[0].Artwork)
	}
	if len(b[0].Artwork) != 1 || !strings.HasSuffix(b[0].Artwork[0].URL, "/456.jpg") {
		t.Fatalf("second account cover: %+v", b[0].Artwork)
	}
}

// TestFavoritesRepeatedPageContinues keeps reading a paging window whose
// page repeats a folder and carries its missing cover, then reaches the
// next page's folder.
func TestFavoritesRepeatedPageContinues(t *testing.T) {
	srv := &favServer{reply: func(r *http.Request) string {
		if r.URL.Path == "/x/web-interface/nav" {
			return `{"isLogin":true,"mid":123,"uname":"Example"}`
		}
		if r.URL.Path != "/x/v3/fav/folder/created/list" {
			t.Fatalf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
			return ""
		}
		switch r.URL.Query().Get("pn") {
		case "1":
			return `{"has_more":true,"list":[{"id":99,"title":"Live"}]}`
		case "2":
			return `{"has_more":true,"list":[{"id":99,"title":"Live","cover":"//i2.hdslb.com/late.jpg"}]}`
		case "3":
			return `{"has_more":false,"list":[{"id":100,"title":"Second","cover":"//i2.hdslb.com/second.jpg"}]}`
		}
		t.Fatalf("unexpected page %s", r.URL.RawQuery)
		return ""
	}}
	srv.install(t)
	s := Session{Cookie: "test-session", MID: 123, Name: "Example"}
	folders, err := s.Favorites(t.Context())
	if err != nil || len(folders) != 2 {
		t.Fatalf("folders %+v %v", folders, err)
	}
	if folders[0].ID != "bv:fav.123.99" || len(folders[0].Artwork) != 1 || folders[0].Artwork[0].URL != "https://i2.hdslb.com/late.jpg" {
		t.Fatalf("repeated folder cover: %+v", folders[0])
	}
	if folders[1].ID != "bv:fav.123.100" || len(folders[1].Artwork) != 1 || folders[1].Artwork[0].URL != "https://i2.hdslb.com/second.jpg" {
		t.Fatalf("next page folder: %+v", folders[1])
	}
}

// TestFavoritesMissingCover lists folders without covers once, continuing
// past a repeated identical page, and FavoritePage falls back to the first
// track cover when the folder has none.
func TestFavoritesMissingCover(t *testing.T) {
	srv := &favServer{reply: func(r *http.Request) string {
		switch r.URL.Path {
		case "/x/web-interface/nav":
			return `{"isLogin":true,"mid":123,"uname":"Example"}`
		case "/x/v3/fav/folder/created/list":
			switch r.URL.Query().Get("pn") {
			case "1":
				return `{"has_more":true,"list":[{"id":99,"title":"Live"}]}`
			case "2":
				return `{"has_more":true,"list":[{"id":99,"title":"Live"}]}`
			case "3":
				return `{"has_more":false,"list":[{"id":100,"title":"No Cover"}]}`
			}
		case "/x/v3/fav/resource/list":
			switch r.URL.Query().Get("pn") {
			case "1":
				return `{"info":{"id":99,"title":"Live"},"has_more":false,"medias":[{"type":2,"bvid":"BV1Yiz3YxEJM","title":"No Cover"},{"type":2,"bvid":"BV1JHLUz4EUy","title":"Fallback","cover":"//i1.hdslb.com/video.jpg"}]}`
			case "2":
				return `{"info":{"id":99,"title":"Live"},"has_more":false,"medias":[{"type":2,"bvid":"BV1Yiz3YxEJM","title":"Still No Cover"}]}`
			}
		}
		t.Fatalf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
		return ""
	}}
	srv.install(t)
	s := Session{Cookie: "test-session", MID: 123, Name: "Example"}
	folders, err := s.Favorites(t.Context())
	if err != nil || len(folders) != 2 {
		t.Fatalf("folders %+v %v", folders, err)
	}
	for _, f := range folders {
		if len(f.Artwork) != 0 {
			t.Fatalf("missing cover got %+v", f.Artwork)
		}
	}
	first, err := s.FavoritePage(t.Context(), "fav.123.99", 1)
	if err != nil || len(first.Artwork) != 1 || first.Artwork[0].URL != "https://i1.hdslb.com/video.jpg" {
		t.Fatalf("video cover fallback: %+v %v", first, err)
	}
	second, err := s.FavoritePage(t.Context(), "fav.123.99", 2)
	if err != nil || len(second.Artwork) != 0 {
		t.Fatalf("missing track and folder cover: %+v %v", second, err)
	}
}

// TestFavoritesAccountSwitchCoverIsolation switches between accounts (and
// back) across repeated paging pages without sharing folder covers.
func TestFavoritesAccountSwitchCoverIsolation(t *testing.T) {
	srv := &favServer{reply: func(r *http.Request) string {
		if r.URL.Path == "/x/web-interface/nav" {
			mid, ok := nav(r)
			if !ok {
				t.Fatal("nav without session cookie")
			}
			name := "A"
			if mid == 456 {
				name = "B"
			}
			return `{"isLogin":true,"mid":` + strconv.FormatInt(mid, 10) + `,"uname":"` + name + `"}`
		}
		if r.URL.Path != "/x/v3/fav/folder/created/list" {
			t.Fatalf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
			return ""
		}
		up := r.URL.Query().Get("up_mid")
		switch r.URL.Query().Get("pn") {
		case "1":
			return `{"has_more":true,"list":[{"id":99,"title":"Mine"}]}`
		case "2":
			return `{"has_more":false,"list":[{"id":99,"title":"Mine","cover":"//i1.hdslb.com/` + up + `.jpg"}]}`
		}
		t.Fatalf("unexpected page %s", r.URL.RawQuery)
		return ""
	}}
	srv.install(t)
	a := Session{Cookie: "a", MID: 123, Name: "A"}
	b := Session{Cookie: "b", MID: 456, Name: "B"}
	check := func(s Session, mid, owner string) {
		t.Helper()
		folders, err := s.Favorites(t.Context())
		if err != nil || len(folders) != 1 {
			t.Fatalf("%s folders %+v %v", owner, folders, err)
		}
		wantID := "bv:fav." + mid + ".99"
		if folders[0].ID != wantID || folders[0].Owner != owner {
			t.Fatalf("%s folder %+v, want %s %s", owner, folders[0], wantID, owner)
		}
		if len(folders[0].Artwork) != 1 || !strings.HasSuffix(folders[0].Artwork[0].URL, "/"+mid+".jpg") {
			t.Fatalf("%s cover %+v", owner, folders[0].Artwork)
		}
	}
	check(a, "123", "A")
	check(b, "456", "B")
	check(a, "123", "A")
}

// TestFavoritesCyclingPagesStop bounds paging when the API cycles pages with
// the same folders in alternating order and churning covers, so no progress
// is made and the read must stop without discarding the folders collected.
func TestFavoritesCyclingPagesStop(t *testing.T) {
	srv := &favServer{reply: func(r *http.Request) string {
		if r.URL.Path == "/x/web-interface/nav" {
			return `{"isLogin":true,"mid":123,"uname":"Example"}`
		}
		if r.URL.Path != "/x/v3/fav/folder/created/list" {
			t.Fatalf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
			return ""
		}
		switch r.URL.Query().Get("pn") {
		case "1", "3", "5":
			return `{"has_more":true,"list":[{"id":99,"title":"A","cover":"//i1.hdslb.com/a1.jpg"},{"id":100,"title":"B","cover":"//i1.hdslb.com/b1.jpg"}]}`
		default:
			return `{"has_more":true,"list":[{"id":100,"title":"B","cover":"//i1.hdslb.com/b2.jpg"},{"id":99,"title":"A","cover":"//i1.hdslb.com/a2.jpg"}]}`
		}
	}}
	srv.install(t)
	s := Session{Cookie: "test-session", MID: 123, Name: "Example"}
	folders, err := s.Favorites(t.Context())
	if err != nil || len(folders) != 2 {
		t.Fatalf("folders %+v %v", folders, err)
	}
	if folders[0].Artwork[0].URL != "https://i1.hdslb.com/a1.jpg" || folders[1].Artwork[0].URL != "https://i1.hdslb.com/b1.jpg" {
		t.Fatalf("covers changed on cycling pages: %+v %+v", folders[0].Artwork, folders[1].Artwork)
	}
	if n := srv.count("/x/v3/fav/folder/created/list"); n != 3 {
		t.Fatalf("cycling pages read %d times, want 3", n)
	}
}

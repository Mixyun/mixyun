package jellyfin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// routes answers the methods these tests use, and records each request.
type routes struct {
	info      string
	infoAuth  string
	libraries string
	items     string
	status    int
}

func (r routes) handler(t *testing.T) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/System/Info/Public":
			io := r.info
			if io == "" {
				io = `{"ServerName":"Home","Version":"10.9.11","Id":"abc"}`
			}
			w.Write([]byte(io))
		case "/System/Info":
			w.Write([]byte(`{"ServerName":"Home"}`))
		case "/Library/MediaFolders":
			io := r.libraries
			if io == "" {
				io = `{"Items":[{"Id":"m","Name":"Music","CollectionType":"music"},{"Id":"b","Name":"Books","CollectionType":"books"}]}`
			}
			w.Write([]byte(io))
		case "/Items":
			w.Write([]byte(r.items))
		default:
			http.NotFound(w, q)
		}
	}
}

func serverFor(t *testing.T, r routes) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(r.handler(t))
	t.Cleanup(s.Close)
	return s
}

func login(t *testing.T, s *httptest.Server, token string) *Client {
	t.Helper()
	c := New()
	if err := c.SetLogin(s.URL, token); err != nil {
		t.Fatalf("SetLogin: %v", err)
	}
	return c
}

func TestServerInfo(t *testing.T) {
	s := serverFor(t, routes{})
	info, err := login(t, s, "tok").ServerInfo(context.Background())
	if err != nil {
		t.Fatalf("ServerInfo: %v", err)
	}
	if info.Name != "Home" || info.Version != "10.9.11" || info.ID != "abc" {
		t.Fatalf("info = %+v", info)
	}
}

func TestTokenTravelsInHeaderOnly(t *testing.T) {
	var gotHeader, gotQuery string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		gotHeader = q.Header.Get("X-Emby-Token")
		gotQuery = q.URL.RawQuery
		w.Write([]byte(`{"ServerName":"Home","Version":"1","Id":"abc"}`))
	}))
	t.Cleanup(s.Close)
	if _, err := login(t, s, "test-token").ServerInfo(context.Background()); err != nil {
		t.Fatalf("ServerInfo: %v", err)
	}
	if gotHeader != "test-token" {
		t.Fatalf("X-Emby-Token = %q", gotHeader)
	}
	if strings.Contains(gotQuery, "test-token") {
		t.Fatalf("token in the address: %q", gotQuery)
	}
}

func TestMusicLibrariesKeepMusicAlone(t *testing.T) {
	s := serverFor(t, routes{})
	libs, err := login(t, s, "t").MusicLibraries(context.Background())
	if err != nil {
		t.Fatalf("MusicLibraries: %v", err)
	}
	if len(libs) != 1 || libs[0].Name != "Music" || libs[0].ID != "m" {
		t.Fatalf("libraries = %+v", libs)
	}
}

func TestSearchPagesAndClamps(t *testing.T) {
	var got map[string]string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path != "/Items" {
			t.Fatalf("path = %q", q.URL.Path)
		}
		got = map[string]string{}
		for _, k := range []string{"searchTerm", "StartIndex", "Limit", "IncludeItemTypes", "Recursive"} {
			got[k] = q.URL.Query().Get(k)
		}
		w.Write([]byte(`{"Items":[{"Id":"a","Name":"Blue","Album":"Kind of Blue","Artists":["Miles"],"RunTimeTicks":3450000000,"IndexNumber":1,"ParentIndexNumber":1,"ProductionYear":1959}],"TotalRecordCount":120,"StartIndex":40}`))
	}))
	t.Cleanup(s.Close)

	c := login(t, s, "t")
	page, err := c.Search(context.Background(), "  miles  ", 0, 40)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if got["searchTerm"] != "miles" || got["StartIndex"] != "40" || got["Limit"] != "50" ||
		got["IncludeItemTypes"] != "Audio" || got["Recursive"] != "true" {
		t.Fatalf("params = %+v", got)
	}
	if page.Total != 120 || page.Start != 40 || page.Limit != 50 || len(page.Items) != 1 {
		t.Fatalf("page = %+v", page)
	}
	if ms := page.Items[0].DurationMs(); ms != 345000 {
		t.Fatalf("duration = %d ms", ms)
	}
	if page.Items[0].Year != 1959 || page.Items[0].Artists[0] != "Miles" {
		t.Fatalf("item = %+v", page.Items[0])
	}

	if _, err := c.Search(context.Background(), "x", 1000, -5); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if got["Limit"] != "200" || got["StartIndex"] != "0" {
		t.Fatalf("clamped params = %+v", got)
	}
}

func TestSearchEmptyQuery(t *testing.T) {
	s := serverFor(t, routes{})
	if _, err := login(t, s, "t").Search(context.Background(), "   ", 10, 0); !errors.Is(err, ErrEmptyQuery) {
		t.Fatalf("err = %v", err)
	}
}

func TestEmptyLibraryIsAList(t *testing.T) {
	s := serverFor(t, routes{items: `{"Items":null,"TotalRecordCount":0}`})
	page, err := login(t, s, "t").Search(context.Background(), "x", 10, 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if page.Items == nil || len(page.Items) != 0 || page.Total != 0 {
		t.Fatalf("page = %+v", page)
	}
}

func TestRefusedToken(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   error
	}{
		{http.StatusUnauthorized, ErrUnauthorized},
		{http.StatusForbidden, ErrForbidden},
	} {
		status := tc.status
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			w.WriteHeader(status)
		}))
		c := login(t, s, "bad")
		if err := c.Ping(context.Background()); !errors.Is(err, tc.want) {
			t.Fatalf("status %d: err = %v", status, err)
		}
		if _, err := c.MusicLibraries(context.Background()); !errors.Is(err, tc.want) {
			t.Fatalf("status %d: libraries err = %v", status, err)
		}
		s.Close()
	}
}

func TestOtherStatusAndBadJSON(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/Library/MediaFolders" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Write([]byte(`<html>not jellyfin</html>`))
	}))
	t.Cleanup(s.Close)
	c := login(t, s, "t")
	if _, err := c.ServerInfo(context.Background()); err == nil || !strings.Contains(err.Error(), "JSON") {
		t.Fatalf("bad JSON err = %v", err)
	}
	if _, err := c.MusicLibraries(context.Background()); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("status err = %v", err)
	}
}

func TestRedirectOffOriginIsRefused(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		hits.Add(1)
		w.Write([]byte(`{"ServerName":"Elsewhere","Id":"x"}`))
	}))
	t.Cleanup(other.Close)

	main := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		http.Redirect(w, q, other.URL+"/System/Info/Public", http.StatusFound)
	}))
	t.Cleanup(main.Close)

	if _, err := login(t, main, "secret").ServerInfo(context.Background()); err == nil {
		t.Fatal("cross-origin redirect was followed")
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("the other server was asked %d times", n)
	}
}

func TestRedirectWithinOriginIsFollowed(t *testing.T) {
	var seen atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/System/Info/Public" {
			http.Redirect(w, q, "/info/moved", http.StatusFound)
			return
		}
		if q.URL.Path == "/info/moved" {
			if q.Header.Get("X-Emby-Token") != "t" {
				t.Errorf("token lost on redirect")
			}
			seen.Add(1)
			w.Write([]byte(`{"ServerName":"Home","Id":"abc"}`))
			return
		}
		http.NotFound(w, q)
	}))
	t.Cleanup(s.Close)
	info, err := login(t, s, "t").ServerInfo(context.Background())
	if err != nil || info.Name != "Home" {
		t.Fatalf("info = %+v, err = %v", info, err)
	}
	if seen.Load() != 1 {
		t.Fatalf("redirected request seen %d times", seen.Load())
	}
}

func TestSetLoginAddresses(t *testing.T) {
	c := New()
	for _, bad := range []string{
		"ftp://music.example.com", "https://user:pw@music.example.com",
		"https://music.example.com/?x=1", "https://music.example.com/#f", "://",
	} {
		if err := c.SetLogin(bad, "t"); err == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
	if err := c.SetLogin("music.example.com/jellyfin/", " t "); err != nil {
		t.Fatalf("plain address: %v", err)
	}
	if addr, ok := c.Login(); addr != "https://music.example.com/jellyfin" || !ok {
		t.Fatalf("Login = %q, %v", addr, ok)
	}
	if err := c.SetLogin("", ""); err != nil {
		t.Fatalf("sign out: %v", err)
	}
	if _, ok := c.Login(); ok {
		t.Fatal("still signed in")
	}
	if _, err := c.ServerInfo(context.Background()); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("signed out err = %v", err)
	}
}

func TestCanceled(t *testing.T) {
	block := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		<-block
	}))
	t.Cleanup(func() { close(block); s.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := login(t, s, "t")
	c.HTTP.Timeout = 5 * time.Second
	start := time.Now()
	_, err := c.ServerInfo(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("waited %v for a canceled call", time.Since(start))
	}
}

func TestServerUnderPath(t *testing.T) {
	var path atomic.Value
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		path.Store(q.URL.Path)
		w.Write([]byte(`{"ServerName":"Home","Id":"abc"}`))
	}))
	t.Cleanup(s.Close)
	c := New()
	if err := c.SetLogin(s.URL+"/jellyfin/", "t"); err != nil {
		t.Fatalf("SetLogin: %v", err)
	}
	if _, err := c.ServerInfo(context.Background()); err != nil {
		t.Fatalf("ServerInfo: %v", err)
	}
	if p, _ := path.Load().(string); p != "/jellyfin/System/Info/Public" {
		t.Fatalf("path = %q", p)
	}
}

// TestServerInfoKeepsFirstServerID: once the login answered as one server,
// a later public answer naming another server does not move the client's
// identity, so items of that other server stay foreign.
func TestServerInfoKeepsFirstServerID(t *testing.T) {
	var id atomic.Value
	id.Store("srv-a")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/System/Info/Public":
			w.Write([]byte(`{"ServerName":"Home","Version":"10.9","Id":"` + id.Load().(string) + `"}`))
		case "/Items":
			w.Write([]byte(`{"Items":[{"Id":"song1","Name":"Blue","ServerId":"srv-b"}],"TotalRecordCount":1}`))
		default:
			http.NotFound(w, q)
		}
	}))
	t.Cleanup(s.Close)
	c := login(t, s, "t")
	if info, err := c.ServerInfo(context.Background()); err != nil || info.ID != "srv-a" {
		t.Fatalf("first info = %+v, %v", info, err)
	}
	id.Store("srv-b")
	if info, err := c.ServerInfo(context.Background()); err != nil || info.ID != "srv-b" {
		t.Fatalf("changed info = %+v, %v", info, err)
	}
	if _, err := c.Lookup(context.Background(), "lib-music", "song1"); !errors.Is(err, ErrForeignItem) {
		t.Fatalf("changed server's item error = %v", err)
	}
}

// TestRedirectKeepsOriginalOriginAfterReconnect: a request started with the
// first login must not follow a redirect to the origin a later login chose,
// which would pass the first server's token to the second.
func TestRedirectKeepsOriginalOriginAfterReconnect(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		hits.Add(1)
		w.Write([]byte(`{"ServerName":"Elsewhere","Id":"srv-b"}`))
	}))
	t.Cleanup(other.Close)

	arrived := make(chan struct{})
	loginChanged := make(chan struct{})
	main := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		close(arrived)
		<-loginChanged
		http.Redirect(w, q, other.URL+"/System/Info/Public", http.StatusFound)
	}))
	t.Cleanup(main.Close)

	c := login(t, main, "tok-a")
	done := make(chan error, 1)
	go func() {
		_, err := c.ServerInfo(context.Background())
		done <- err
	}()
	<-arrived
	if err := c.SetLogin(other.URL, "tok-b"); err != nil {
		t.Fatal(err)
	}
	close(loginChanged)
	if err := <-done; err == nil {
		t.Fatal("redirect to the new origin was followed")
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("the other origin was asked %d times", n)
	}
}

// TestOpenRedirectKeepsOriginalOriginAfterReconnect is the stream request's
// half of the same rule.
func TestOpenRedirectKeepsOriginalOriginAfterReconnect(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		hits.Add(1)
		http.NotFound(w, q)
	}))
	t.Cleanup(other.Close)

	arrived := make(chan struct{})
	loginChanged := make(chan struct{})
	main := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/System/Info/Public":
			w.Write([]byte(`{"ServerName":"Home","Id":"srv-a"}`))
		case "/Audio/song1/stream":
			close(arrived)
			<-loginChanged
			http.Redirect(w, q, other.URL+"/Audio/song1/stream", http.StatusFound)
		default:
			http.NotFound(w, q)
		}
	}))
	t.Cleanup(main.Close)

	c := login(t, main, "tok-a")
	if _, err := c.ServerInfo(context.Background()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		s, err := c.Open(context.Background(), Item{ID: "song1", ServerID: "srv-a"})
		if s != nil {
			s.Close()
		}
		done <- err
	}()
	<-arrived
	if err := c.SetLogin(other.URL, "tok-b"); err != nil {
		t.Fatal(err)
	}
	close(loginChanged)
	if err := <-done; err == nil {
		t.Fatal("redirect to the new origin was followed")
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("the other origin was asked %d times", n)
	}
}

// TestSearchLibraryUsesParentAndRefusesForeignItem keeps a selected
// library's search on that library and refuses songs another server owns.
func TestSearchLibraryUsesParentAndRefusesForeignItem(t *testing.T) {
	var got map[string]string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/System/Info/Public":
			w.Write([]byte(`{"ServerName":"Home","Id":"srv-a"}`))
		case "/Items":
			got = map[string]string{
				"ParentId":   q.URL.Query().Get("ParentId"),
				"searchTerm": q.URL.Query().Get("searchTerm"),
				"Limit":      q.URL.Query().Get("Limit"),
				"StartIndex": q.URL.Query().Get("StartIndex"),
			}
			w.Write([]byte(`{"Items":[{"Id":"song1","Name":"Blue","ServerId":"srv-a"}],"TotalRecordCount":1}`))
		default:
			http.NotFound(w, q)
		}
	}))
	t.Cleanup(s.Close)
	c := login(t, s, "t")
	page, err := c.SearchLibrary(context.Background(), "lib-shared", "blue", 10, 0)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != "song1" {
		t.Fatalf("SearchLibrary = %+v, %v", page, err)
	}
	if got["ParentId"] != "lib-shared" || got["searchTerm"] != "blue" || got["Limit"] != "10" || got["StartIndex"] != "0" {
		t.Fatalf("search params = %v", got)
	}
	if _, err := c.SearchLibrary(context.Background(), "../x", "blue", 10, 0); !errors.Is(err, ErrBadItemID) {
		t.Fatalf("bad library ID = %v", err)
	}

	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/System/Info/Public":
			w.Write([]byte(`{"ServerName":"Home","Id":"srv-a"}`))
		case "/Items":
			w.Write([]byte(`{"Items":[{"Id":"song1","Name":"Blue","ServerId":"srv-b"}],"TotalRecordCount":1}`))
		default:
			http.NotFound(w, q)
		}
	}))
	t.Cleanup(foreign.Close)
	if _, err := login(t, foreign, "t").SearchLibrary(context.Background(), "lib-shared", "blue", 10, 0); !errors.Is(err, ErrForeignItem) {
		t.Fatalf("foreign search item = %v", err)
	}
}

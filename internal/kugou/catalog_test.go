package kugou

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func useCatalogClient(t *testing.T, c *Client) {
	t.Helper()
	old := client
	client = c
	t.Cleanup(func() { client = old })
}

func searchServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func playbackServerFor(t *testing.T, body string) *httptest.Server {
	t.Helper()
	return playbackServer(t, body, nil)
}

const catalogSearchAnswer = `{"status":1,"error_code":0,"error_msg":"","data":{"total":1,"lists":[
 {"SongName":"春日影","SingerName":"MyGO!!!!!","AlbumName":"迷迹波","AlbumID":79861699,
  "FileHash":"8e83bf91e143c3574fcf3f5716f249e5","Duration":256,"Privilege":8,
  "Image":"http://imge.kugou.com/stdmusic/{size}/cover.jpg"}]}}`

func TestCatalogSearch(t *testing.T) {
	srv := searchServer(t, catalogSearchAnswer)
	useCatalogClient(t, &Client{BaseURL: srv.URL + "/song_search_v2"})
	res, err := Search(context.Background(), "春日影")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tracks) != 1 {
		t.Fatalf("tracks = %+v", res.Tracks)
	}
	tr := res.Tracks[0]
	if tr.ID != "kg:8E83BF91E143C3574FCF3F5716F249E5" || tr.Source != media.SourceKugou {
		t.Errorf("track ID/source = %q/%q", tr.ID, tr.Source)
	}
	if tr.Title != "春日影" || len(tr.Artists) != 1 || tr.Artists[0].Name != "MyGO!!!!!" || tr.Album == nil || tr.Album.Name != "迷迹波" {
		t.Errorf("track metadata = %+v", tr)
	}
	if tr.DurationMs != 256000 {
		t.Errorf("duration = %d", tr.DurationMs)
	}
	if len(tr.Artwork) != 1 || tr.Artwork[0].URL != "https://imge.kugou.com/stdmusic/480/cover.jpg" || tr.Artwork[0].Width != 480 {
		t.Errorf("artwork = %+v", tr.Artwork)
	}

	// A cover off Kugou isn't kept.
	bad := `{"status":1,"error_code":0,"data":{"total":1,"lists":[
	 {"SongName":"示例","FileHash":"8E83BF91E143C3574FCF3F5716F249E5","Duration":10,"Image":"https://evil.example/a.jpg"}]}}`
	srv2 := searchServer(t, bad)
	useCatalogClient(t, &Client{BaseURL: srv2.URL + "/song_search_v2"})
	res, err = Search(context.Background(), "示例")
	if err != nil || len(res.Tracks) != 1 || len(res.Tracks[0].Artwork) != 0 {
		t.Fatalf("bad cover search = %+v, %v", res, err)
	}
	if got, _ := Search(context.Background(), "   "); len(got.Tracks) != 0 {
		t.Errorf("blank search = %+v", got)
	}
	// A record without a usable duration is not a track that can be checked.
	noDuration := `{"status":1,"error_code":0,"data":{"total":2,"lists":[
	 {"SongName":"缺时长","FileHash":"8E83BF91E143C3574FCF3F5716F249E5","Duration":0},
	 {"SongName":"坏时长","FileHash":"8E83BF91E143C3574FCF3F5716F249E5","Duration":"bad"}]}}`
	srv3 := searchServer(t, noDuration)
	useCatalogClient(t, &Client{BaseURL: srv3.URL + "/song_search_v2"})
	if res, err := Search(context.Background(), "缺时长"); err != nil || len(res.Tracks) != 0 {
		t.Errorf("zero-duration search = %+v, %v", res, err)
	}
}

func TestCatalogLookupAndResolve(t *testing.T) {
	srv := playbackServerFor(t, playableAnswer)
	useCatalogClient(t, &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"})

	track, err := Lookup(context.Background(), strings.ToLower(testHash))
	if err != nil {
		t.Fatal(err)
	}
	if track.ID != "kg:"+NormalizeHash(testHash) || track.Title != "示例曲" || len(track.Artists) != 2 || track.DurationMs != 256000 || track.URL != "" {
		t.Errorf("lookup = %+v", track)
	}
	link, err := Resolve(context.Background(), testHash)
	if err != nil || !strings.HasPrefix(link, "https://sharefs.kugou.com/") {
		t.Fatalf("resolve = %q, %v", link, err)
	}
	if err := VerifyTrack(context.Background(), track); err != nil {
		t.Fatalf("VerifyTrack: %v", err)
	}
	if err := MatchTrack(track, track); err != nil {
		t.Fatalf("MatchTrack same track: %v", err)
	}
	for name, changed := range map[string]media.Track{
		"shorter excerpt": func() media.Track { t := track; t.DurationMs = 30000; return t }(),
		"another title":   func() media.Track { t := track; t.Title = "另一首"; return t }(),
		"another singer":  func() media.Track { t := track; t.Artists = []media.Ref{{Name: "别的歌手"}}; return t }(),
	} {
		if err := MatchTrack(track, changed); !errors.Is(err, ErrUnverified) {
			t.Errorf("%s MatchTrack = %v, want ErrUnverified", name, err)
		}
	}
	// A stored track without a duration cannot be confirmed.
	if err := VerifyTrack(context.Background(), media.Track{ID: track.ID, Title: track.Title, Artists: track.Artists}); !errors.Is(err, ErrUnverified) {
		t.Errorf("zero duration VerifyTrack = %v, want ErrUnverified", err)
	}
	// A playback answer with no usable duration cannot be confirmed.
	noDuration := strings.Replace(playableAnswer, `"timeLength":256`, `"timeLength":0`, 1)
	ndSrv := playbackServerFor(t, noDuration)
	useCatalogClient(t, &Client{PlayURL: ndSrv.URL + "/app/i/getSongInfo.php"})
	if _, err := Lookup(context.Background(), testHash); !errors.Is(err, ErrUnverified) {
		t.Errorf("zero-duration Lookup = %v, want ErrUnverified", err)
	}
	if _, err := Resolve(context.Background(), testHash); !errors.Is(err, ErrUnverified) {
		t.Errorf("zero-duration Resolve = %v, want ErrUnverified", err)
	}
	useCatalogClient(t, &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"})

	// A stored track with the same hash but another artist or title is refused.
	other := track
	other.Title = "另一首"
	if err := VerifyTrack(context.Background(), other); !errors.Is(err, ErrUnverified) {
		t.Errorf("wrong title verify = %v, want ErrUnverified", err)
	}
	other = track
	other.Title = "示例曲"
	other.Artists = []media.Ref{{Name: "别的歌手"}}
	if err := VerifyTrack(context.Background(), other); !errors.Is(err, ErrUnverified) {
		t.Errorf("wrong singer verify = %v, want ErrUnverified", err)
	}

	restricted := playbackServerFor(t, restrictedAnswer)
	useCatalogClient(t, &Client{PlayURL: restricted.URL + "/app/i/getSongInfo.php"})
	if _, err := Lookup(context.Background(), testHash); !errors.Is(err, ErrRestricted) || !strings.Contains(err.Error(), "需要付费") {
		t.Errorf("restricted lookup = %v", err)
	}
	if _, err := Resolve(context.Background(), testHash); !errors.Is(err, ErrRestricted) {
		t.Errorf("restricted resolve = %v", err)
	}
	if err := VerifyTrack(context.Background(), track); !errors.Is(err, ErrRestricted) {
		t.Errorf("restricted verify = %v", err)
	}
}

func TestCatalogErrorClassification(t *testing.T) {
	unknown := playbackServerFor(t, `{"status":0,"errcode":30001,"error":"data not found","url":"","backup_url":{}}`)
	useCatalogClient(t, &Client{PlayURL: unknown.URL + "/app/i/getSongInfo.php"})
	if _, err := Resolve(context.Background(), testHash); !errors.Is(err, ErrUnavailable) {
		t.Errorf("unknown hash = %v, want ErrUnavailable", err)
	}
	badURL := playbackServerFor(t, `{"status":1,"errcode":0,"url":"https://evil.example/a.mp3","backup_url":[],"req_hash":"`+testHash+`"}`)
	useCatalogClient(t, &Client{PlayURL: badURL.URL + "/app/i/getSongInfo.php"})
	if _, err := Resolve(context.Background(), testHash); !errors.Is(err, ErrUnavailable) {
		t.Errorf("bad address = %v, want ErrUnavailable", err)
	}
	other := playbackServerFor(t, strings.Replace(playableAnswer, `"req_hash":"0123456789ABCDEF0123456789ABCDEF"`, `"req_hash":"FEDCBA9876543210FEDCBA9876543210"`, 1))
	useCatalogClient(t, &Client{PlayURL: other.URL + "/app/i/getSongInfo.php"})
	if _, err := Resolve(context.Background(), testHash); !errors.Is(err, ErrUnverified) {
		t.Errorf("other recording = %v, want ErrUnverified", err)
	}
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer down.Close()
	useCatalogClient(t, &Client{PlayURL: down.URL + "/app/i/getSongInfo.php"})
	if _, err := Resolve(context.Background(), testHash); !errors.Is(err, ErrTransport) {
		t.Errorf("HTTP 502 = %v, want ErrTransport", err)
	}
	if _, err := Resolve(context.Background(), "not-a-hash"); !errors.Is(err, ErrUnverified) {
		t.Errorf("invalid hash = %v, want ErrUnverified", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestConfirmAudio(t *testing.T) {
	var asked atomic.Int32
	serve := func(t *testing.T, status int, contentRange, body string, redirect string) *Client {
		t.Helper()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked.Add(1)
			if redirect != "" {
				http.Redirect(w, r, redirect, http.StatusFound)
				return
			}
			if contentRange != "" {
				w.Header().Set("Content-Range", contentRange)
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)
		return &Client{HTTP: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			req2 := req.Clone(req.Context())
			req2.URL.Scheme = "http"
			req2.URL.Host = srv.Listener.Addr().String()
			return http.DefaultTransport.RoundTrip(req2)
		})}}
	}
	audio := strings.Repeat("ID3", 100) + strings.Repeat("x", 2048)
	useCatalogClient(t, serve(t, http.StatusPartialContent, "bytes 0-2047/4107073", audio, ""))
	if err := ConfirmAudio(context.Background(), "https://sharefs.kugou.com/audio.mp3", 256000); err != nil {
		t.Fatalf("ConfirmAudio good: %v", err)
	}
	asked.Store(0)
	if err := ConfirmAudio(context.Background(), "https://sharefs.kugou.com/audio.mp3", 0); !errors.Is(err, ErrUnverified) {
		t.Errorf("zero duration ConfirmAudio = %v, want ErrUnverified", err)
	}
	if asked.Load() != 0 {
		t.Errorf("zero duration probed the network %d times", asked.Load())
	}
	asked.Store(0)
	useCatalogClient(t, serve(t, http.StatusPartialContent, "bytes 0-2047/1000", audio, ""))
	if err := ConfirmAudio(context.Background(), "https://sharefs.kugou.com/audio.mp3", 256000); !errors.Is(err, ErrUnverified) {
		t.Errorf("short audio = %v, want ErrUnverified", err)
	}
	useCatalogClient(t, serve(t, http.StatusPartialContent, "bytes 0-2047/4107073", "<html>not audio</html>", ""))
	if err := ConfirmAudio(context.Background(), "https://sharefs.kugou.com/audio.mp3", 256000); !errors.Is(err, ErrUnverified) {
		t.Errorf("HTML audio = %v, want ErrUnverified", err)
	}
	asked.Store(0)
	useCatalogClient(t, serve(t, http.StatusPartialContent, "bytes 0-2047/4107073", audio, "https://evil.example/a.mp3"))
	if err := ConfirmAudio(context.Background(), "https://sharefs.kugou.com/audio.mp3", 256000); !errors.Is(err, ErrTransport) {
		t.Errorf("off-host redirect = %v, want ErrTransport", err)
	}
	if asked.Load() != 1 {
		t.Errorf("redirected audio requests = %d, want 1", asked.Load())
	}
	if err := ConfirmAudio(context.Background(), "https://evil.example/a.mp3", 256000); !errors.Is(err, ErrUnverified) {
		t.Errorf("off-Kugou address = %v, want ErrUnverified", err)
	}
}

func TestRedirectsStayOnKugou(t *testing.T) {
	// Allowed redirect to another test https server on the allowed host.
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(playableAnswer))
	}))
	defer target.Close()
	front := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/app/i/getSongInfo.php", http.StatusFound)
	}))
	defer front.Close()
	testHTTP := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	c := &Client{PlayURL: front.URL + "/app/i/getSongInfo.php", HTTP: testHTTP, hosts: []string{"127.0.0.1"}}
	if _, err := c.Playback(context.Background(), testHash); err != nil {
		t.Fatalf("allowed redirect: %v", err)
	}

	// A redirect off Kugou is refused before the other host is contacted.
	bad := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.invalid/song_search_v2", http.StatusFound)
	}))
	defer bad.Close()
	c = &Client{BaseURL: bad.URL + "/song_search_v2", HTTP: testHTTP, hosts: []string{"127.0.0.1"}}
	if _, err := c.Search(context.Background(), "示例", 10); err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("off-Kugou redirect error = %v", err)
	}

	// A non-https redirect is refused too.
	bad2 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://sharefs.kugou.com/song.mp3", http.StatusFound)
	}))
	defer bad2.Close()
	c = &Client{PlayURL: bad2.URL + "/app/i/getSongInfo.php", HTTP: testHTTP, hosts: []string{"127.0.0.1"}}
	if _, err := c.Playback(context.Background(), testHash); err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("http redirect error = %v", err)
	}
}

func TestPlaybackEchoOfDifferentHashIsRefused(t *testing.T) {
	body := strings.Replace(playableAnswer, `"hash":"0123456789ABCDEF0123456789ABCDEF"`, `"hash":"FEDCBA9876543210FEDCBA9876543210"`, 1)
	srv := playbackServer(t, body, nil)
	defer srv.Close()
	c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
	if _, err := c.Playback(context.Background(), testHash); !errors.Is(err, errAnotherSong) {
		t.Fatalf("different hash = %v, want errAnotherSong", err)
	}
}

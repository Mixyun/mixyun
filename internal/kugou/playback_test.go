package kugou

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The answers below are made up. The playable one mirrors the shape of the
// legacy endpoint: a temporary address plus a backup, the audio's length,
// bitrate and size, and Kugou's rights flags.
const (
	testHash = "0123456789abcdef0123456789abcdef"

	playableAnswer = `{"status":1,"errcode":0,"error":"",
 "url":"https://sharefs.kugou.com/202612141622/abcdef/v3/0123456789abcdef0123456789abcdef/yp/full/song.mp3",
 "backup_url":["https://sharefs.tx.kugou.com/202612141622/123456/v3/0123456789abcdef0123456789abcdef/yp/full/song.mp3"],
 "timeLength":256,"bitRate":128,"fileSize":4107073,"extName":"mp3",
 "hash":"0123456789ABCDEF0123456789ABCDEF","req_hash":"0123456789ABCDEF0123456789ABCDEF",
 "songName":"示例曲","author_name":"示例歌手、第二位","albumid":"79861699",
 "privilege":8,"pay_type":0}`

	restrictedAnswer = `{"status":0,"errcode":0,"error":"需要付费","url":"",
 "backup_url":{},"timeLength":0,"bitRate":0,"fileSize":0,"extName":"",
 "hash":"0123456789ABCDEF0123456789ABCDEF","req_hash":"0123456789ABCDEF0123456789ABCDEF",
 "songName":"示例曲","author_name":"示例歌手","privilege":10,"pay_type":3}`
)

// playbackServer answers every request with body and records the query of the
// last one.
func playbackServer(t *testing.T, body string, query *map[string]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/app/i/getSongInfo.php" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent")
		}
		if query != nil {
			q := make(map[string]string, len(r.URL.Query()))
			for k := range r.URL.Query() {
				q[k] = r.URL.Query().Get(k)
			}
			*query = q
		}
		_, _ = w.Write([]byte(body))
	}))
}

func TestPlayback(t *testing.T) {
	var query map[string]string
	srv := playbackServer(t, playableAnswer, &query)
	defer srv.Close()

	c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
	// A lowercase hash names the same recording and is asked for upper-cased.
	p, err := c.Playback(context.Background(), strings.ToLower(testHash))
	if err != nil {
		t.Fatal(err)
	}
	if query["cmd"] != "playInfo" || query["hash"] != "0123456789ABCDEF0123456789ABCDEF" {
		t.Errorf("query = %v", query)
	}
	if p.Hash != "0123456789ABCDEF0123456789ABCDEF" {
		t.Errorf("hash = %q", p.Hash)
	}
	if p.URL != "https://sharefs.kugou.com/202612141622/abcdef/v3/0123456789abcdef0123456789abcdef/yp/full/song.mp3" {
		t.Errorf("url = %q", p.URL)
	}
	if len(p.BackupURLs) != 1 || !strings.Contains(p.BackupURLs[0], "sharefs.tx.kugou.com") {
		t.Errorf("backups = %v", p.BackupURLs)
	}
	if p.DurationMS != 256000 || p.BitRate != 128 || p.Size != 4107073 || p.Format != "mp3" {
		t.Errorf("audio = %dms/%dkbps/%d/%q", p.DurationMS, p.BitRate, p.Size, p.Format)
	}
	if p.Title != "示例曲" || p.AlbumID != "79861699" {
		t.Errorf("song = %+v", p)
	}
	if len(p.Singers) != 2 || p.Singers[0] != "示例歌手" || p.Singers[1] != "第二位" {
		t.Errorf("singers = %v", p.Singers)
	}
	if p.Privilege != 8 || p.PayType != 0 || p.Restricted || p.Reason != "" {
		t.Errorf("rights = %d/%d restricted=%v reason=%q", p.Privilege, p.PayType, p.Restricted, p.Reason)
	}
}

// TestPlaybackTemporaryAddressIsNotSerialised keeps the address out of any
// JSON a caller might log or store: it is meant for memory only.
func TestPlaybackTemporaryAddressIsNotSerialised(t *testing.T) {
	srv := playbackServer(t, playableAnswer, nil)
	defer srv.Close()

	c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
	p, err := c.Playback(context.Background(), testHash)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sharefs") || strings.Contains(string(data), ".mp3") {
		t.Errorf("address leaked into JSON: %s", data)
	}
}

func TestPlaybackRestricted(t *testing.T) {
	srv := playbackServer(t, restrictedAnswer, nil)
	defer srv.Close()

	c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
	p, err := c.Playback(context.Background(), testHash)
	if err != nil {
		t.Fatalf("a refusal is not an error: %v", err)
	}
	if !p.Restricted || p.Reason != "需要付费" {
		t.Errorf("restricted = %v, reason = %q", p.Restricted, p.Reason)
	}
	if p.URL != "" || len(p.BackupURLs) != 0 {
		t.Errorf("address handed out for a restricted song: %q %v", p.URL, p.BackupURLs)
	}
	if p.Privilege != 10 || p.PayType != 3 || p.DurationMS != 0 {
		t.Errorf("flags = %d/%d/%dms", p.Privilege, p.PayType, p.DurationMS)
	}
}

func TestPlaybackUnknownRecording(t *testing.T) {
	srv := playbackServer(t, `{"status":0,"errcode":30001,"error":"data not found",
 "url":"","backup_url":{},"req_hash":"0123456789ABCDEF0123456789ABCDEF"}`, nil)
	defer srv.Close()

	c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
	_, err := c.Playback(context.Background(), testHash)
	var refusal *Error
	if !errors.As(err, &refusal) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if refusal.Code != 30001 || refusal.Message != "data not found" {
		t.Errorf("refusal = %+v", refusal)
	}
}

func TestPlaybackRejectsAddresses(t *testing.T) {
	bad := []string{
		"https://evil.example/song.mp3",
		"https://sharefs.kugou.com.evil.example/song.mp3",
		"https://user:pw@sharefs.kugou.com/song.mp3",
		"https://sharefs.kugou.com:8443/song.mp3",
		"https://sharefs.kugou.com/song.mp3#fragment",
		"https://sharefs.kugou.com/../../etc/passwd",
		"ftp://sharefs.kugou.com/song.mp3",
		"javascript:alert(1)",
		"//sharefs.kugou.com/song.mp3",
		"not a url",
	}
	for _, address := range bad {
		t.Run(address, func(t *testing.T) {
			body := `{"status":1,"errcode":0,"url":` + strconvQuote(address) + `,
 "backup_url":[],"timeLength":256,"fileSize":4107073,
 "req_hash":"0123456789ABCDEF0123456789ABCDEF"}`
			srv := playbackServer(t, body, nil)
			defer srv.Close()
			c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
			p, err := c.Playback(context.Background(), testHash)
			if !errors.Is(err, errPlaybackURL) {
				t.Fatalf("err = %v, want errPlaybackURL", err)
			}
			if p.URL != "" || len(p.BackupURLs) != 0 {
				t.Errorf("address kept: %q %v", p.URL, p.BackupURLs)
			}
		})
	}
}

func TestPlaybackFallsBackToBackup(t *testing.T) {
	body := `{"status":1,"errcode":0,
 "url":"https://evil.example/song.mp3",
 "backup_url":["https://sharefs.kugou.com/202612141622/abc/v3/hash/yp/full/song.mp3"],
 "timeLength":256,"fileSize":4107073,
 "req_hash":"0123456789ABCDEF0123456789ABCDEF"}`
	srv := playbackServer(t, body, nil)
	defer srv.Close()

	c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
	p, err := c.Playback(context.Background(), testHash)
	if err != nil {
		t.Fatal(err)
	}
	if p.URL != "https://sharefs.kugou.com/202612141622/abc/v3/hash/yp/full/song.mp3" {
		t.Errorf("url = %q", p.URL)
	}
	if len(p.BackupURLs) != 0 {
		t.Errorf("backups = %v", p.BackupURLs)
	}
}

func TestPlaybackUpgradesPlainHTTP(t *testing.T) {
	body := `{"status":1,"errcode":0,
 "url":"http://sharefs.kugou.com/202612141622/abc/v3/hash/yp/full/song.mp3",
 "backup_url":[],"timeLength":256,"fileSize":4107073,
 "req_hash":"0123456789ABCDEF0123456789ABCDEF"}`
	srv := playbackServer(t, body, nil)
	defer srv.Close()

	c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
	p, err := c.Playback(context.Background(), testHash)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p.URL, "https://sharefs.kugou.com/") {
		t.Errorf("url = %q", p.URL)
	}
}

func TestPlaybackSuccessWithoutAddress(t *testing.T) {
	body := `{"status":1,"errcode":0,"url":"","backup_url":[],
 "timeLength":0,"fileSize":0,"req_hash":"0123456789ABCDEF0123456789ABCDEF"}`
	srv := playbackServer(t, body, nil)
	defer srv.Close()

	c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
	p, err := c.Playback(context.Background(), testHash)
	if err != nil {
		t.Fatal(err)
	}
	if p.URL != "" || p.Restricted {
		t.Errorf("playback = %+v", p)
	}
}

func TestPlaybackRejectsAnotherRecording(t *testing.T) {
	body := `{"status":1,"errcode":0,"url":"https://sharefs.kugou.com/song.mp3",
 "backup_url":[],"req_hash":"FEDCBA9876543210FEDCBA9876543210"}`
	srv := playbackServer(t, body, nil)
	defer srv.Close()

	c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
	_, err := c.Playback(context.Background(), testHash)
	if !errors.Is(err, errAnotherSong) {
		t.Fatalf("err = %v, want errAnotherSong", err)
	}
}

func TestPlaybackInvalidHash(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
	}))
	defer srv.Close()

	c := &Client{PlayURL: srv.URL}
	for _, hash := range []string{"", "abc", "0123456789abcdef0123456789abcde", "0123456789abcdef0123456789abcdeg"} {
		if _, err := c.Playback(context.Background(), hash); err == nil {
			t.Errorf("hash %q accepted", hash)
		}
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("%d requests for invalid hashes", n)
	}
}

func TestPlaybackTransportFailures(t *testing.T) {
	cases := []struct {
		name string
		code int
		body string
		want string
	}{
		{"http error", http.StatusBadGateway, `{"status":1}`, "HTTP 502"},
		{"malformed json", http.StatusOK, `{"status":1,`, "reading the answer"},
		{"missing status", http.StatusOK, `{"errcode":0,"url":""}`, "missing response status"},
		{"oversized body", http.StatusOK, `{"status":1,"pad":"` + strings.Repeat("a", bodyCap) + `"}`, "larger than"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := &Client{PlayURL: srv.URL}
			_, err := c.Playback(context.Background(), testHash)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			var refusal *Error
			if errors.As(err, &refusal) {
				t.Errorf("transport failure reported as a refusal: %v", err)
			}
		})
	}
}

func TestPlaybackCancelled(t *testing.T) {
	srv := playbackServer(t, playableAnswer, nil)
	defer srv.Close()

	c := &Client{PlayURL: srv.URL + "/app/i/getSongInfo.php"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if _, err := c.Playback(ctx, testHash); err == nil {
		t.Fatal("cancelled request succeeded")
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("cancelled request took %s", time.Since(start))
	}
}

func TestPlaybackIsNotCached(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(playableAnswer))
	}))
	defer srv.Close()

	c := &Client{PlayURL: srv.URL}
	for i := 0; i < 2; i++ {
		if _, err := c.Playback(context.Background(), testHash); err != nil {
			t.Fatal(err)
		}
	}
	if n := requests.Load(); n != 2 {
		t.Errorf("requests = %d, want 2: the temporary address must not be cached", n)
	}
}

// strconvQuote writes a Go string as a JSON string literal.
func strconvQuote(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

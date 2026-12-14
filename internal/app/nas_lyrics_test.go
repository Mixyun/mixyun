package app

// Lyrics beside a NAS track (#N1): the .lrc of the same name in the same
// WebDAV folder, read over the configured root only. Only httptest servers
// on 127.0.0.1 answer, and every song and lyric is made up.

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// nasLyricsServer is a WebDAV root at /music answering GETs with lrc, and
// counting them. Every request must carry the saved credentials.
func nasLyricsServer(t *testing.T, lrc http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var gets atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: only GET is expected", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if user, password, ok := r.BasicAuth(); !ok || user != "user" || password != "secret" {
			t.Errorf("%s: credentials %q/%q", r.URL.Path, user, password)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gets.Add(1)
		lrc(w, r)
	}))
	t.Cleanup(server.Close)
	return server, &gets
}

// nasLyricsCatalog is a catalog whose saved NAS account is server, and
// whose online sources answer as newLyricsSources has them.
func nasLyricsCatalog(t *testing.T, server *httptest.Server) (*lyricsSources, NASAccount) {
	t.Helper()
	ls := newLyricsSources(t)
	ls.c.a.nasTransport = server.Client().Transport
	ls.c.a.nasStore = jsonSecret[nasCredential]{testSecret(t, newKeeper(), nil)}
	account := NASAccount{server.URL + "/music", "user"}
	if err := ls.c.a.nasStore.Save(nasCredential{Folder: account.Folder, Username: account.Username, Password: "secret"}); err != nil {
		t.Fatal(err)
	}
	return ls, account
}

func nasLyricsTrack(account NASAccount, directory, name string) media.Track {
	track := account.Track(directory, name)
	track.Artists = []media.Ref{{Name: "Ada Field"}}
	return track
}

const nasSyncedLRC = "[ar:Ada Field]\n[ti:歌 曲]\n[00:01.00]第一行\n[00:04.00]第二行\n"

func TestNASLyricsBesideTrack(t *testing.T) {
	var path string
	server, gets := nasLyricsServer(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Write([]byte(nasSyncedLRC))
	})
	ls, account := nasLyricsCatalog(t, server)
	l, err := ls.c.Lyrics(context.Background(), nasLyricsTrack(account, "音乐/专辑 #1", "歌 曲.flac"))
	checkLocalLyrics(t, l, err, true, "歌 曲.lrc", "第一行")
	if path != "/music/音乐/专辑 #1/歌 曲.lrc" {
		t.Errorf("asked for %q", path)
	}
	if n := gets.Load(); n != 1 {
		t.Errorf("%d GETs", n)
	}
	if n := ls.unisonAsks.Load() + ls.lrcAsks.Load(); n != 0 {
		t.Errorf("the online sources were asked %d times for a synced .lrc", n)
	}
}

// TestNASLyricsEscapesPath checks that a track's folder and filename are
// escaped as URL path segments, including characters that would otherwise
// start a query, a fragment or a percent escape.
func TestNASLyricsEscapesPath(t *testing.T) {
	var escaped, path, rawQuery, fragment string
	server, _ := nasLyricsServer(t, func(w http.ResponseWriter, r *http.Request) {
		escaped, path = r.URL.EscapedPath(), r.URL.Path
		rawQuery, fragment = r.URL.RawQuery, r.URL.Fragment
		w.Write([]byte(nasSyncedLRC))
	})
	ls, account := nasLyricsCatalog(t, server)
	l, err := ls.c.Lyrics(context.Background(), nasLyricsTrack(account, "音乐/专辑 ?#", "歌 曲?#%.flac"))
	checkLocalLyrics(t, l, err, true, "歌 曲?#%.lrc", "第一行")
	want := "/music/" + url.PathEscape("音乐") + "/" + url.PathEscape("专辑 ?#") + "/" + url.PathEscape("歌 曲?#%.lrc")
	if escaped != want {
		t.Errorf("escaped path = %q, want %q", escaped, want)
	}
	if path != "/music/音乐/专辑 ?#/歌 曲?#%.lrc" {
		t.Errorf("decoded path = %q", path)
	}
	if rawQuery != "" || fragment != "" {
		t.Errorf("path characters leaked into query=%q fragment=%q", rawQuery, fragment)
	}
}

// TestNASLyricsDoesNotFollowRedirect checks that a redirect is never
// followed, so the saved credentials cannot leave the configured origin.
func TestNASLyricsDoesNotFollowRedirect(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.Write([]byte(nasSyncedLRC))
	}))
	defer target.Close()
	server, _ := nasLyricsServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/lyrics.lrc", http.StatusFound)
	})
	ls, account := nasLyricsCatalog(t, server)
	ls.unison = status(http.StatusOK, unisonSynced)
	l, err := ls.c.Lyrics(context.Background(), nasLyricsTrack(account, "", "歌 曲.flac"))
	checkLocalLyrics(t, l, err, true, "Unison", "From Unison")
	if targetHits.Load() != 0 {
		t.Errorf("followed redirect to another origin %d times", targetHits.Load())
	}
}

// TestNASLyricsPinnedPrivateTLS checks that a private-IP NAS .lrc request
// uses the saved certificate fingerprint: the right pin reads the .lrc, a
// wrong pin fails before an HTTP request and falls back to online lyrics.
func TestNASLyricsPinnedPrivateTLS(t *testing.T) {
	var gets atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != "user" || pass != "secret" {
			t.Errorf("credentials %q/%q", user, pass)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gets.Add(1)
		w.Write([]byte(nasSyncedLRC))
	}))
	defer server.Close()
	fixture := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	pin := nasFingerprint(server.Certificate())
	catalogFor := func(fingerprint string) (*lyricsSources, NASAccount) {
		ls := newLyricsSources(t)
		ls.c.a.nasTransport = fixture
		ls.c.a.nasStore = jsonSecret[nasCredential]{testSecret(t, newKeeper(), nil)}
		account := NASAccount{Folder: "https://192.168.1.1/music", Username: "user"}
		if err := ls.c.a.nasStore.Save(nasCredential{Folder: account.Folder, Username: account.Username, Password: "secret", Fingerprint: fingerprint}); err != nil {
			t.Fatal(err)
		}
		return ls, account
	}
	ls, account := catalogFor(pin)
	l, err := ls.c.Lyrics(context.Background(), nasLyricsTrack(account, "专辑", "歌 曲.flac"))
	checkLocalLyrics(t, l, err, true, "歌 曲.lrc", "第一行")
	if gets.Load() != 1 {
		t.Fatalf("pinned TLS GETs = %d, want 1", gets.Load())
	}

	lsBad, _ := catalogFor(strings.Repeat("0", 64))
	lsBad.unison = status(http.StatusOK, unisonSynced)
	l, err = lsBad.c.Lyrics(context.Background(), nasLyricsTrack(account, "专辑", "歌 曲.flac"))
	checkLocalLyrics(t, l, err, true, "Unison", "From Unison")
	if gets.Load() != 1 {
		t.Errorf("wrong pin reached the HTTP handler: GETs = %d", gets.Load())
	}
}

// TestNASLyricsDisabledSource checks that turning the NAS source off stops
// reading its .lrc over the network and leaves the online sources to answer.
func TestNASLyricsDisabledSource(t *testing.T) {
	server, gets := nasLyricsServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(nasSyncedLRC))
	})
	ls, account := nasLyricsCatalog(t, server)
	if err := ls.c.a.settings.Update(func(s *settings.Settings) error {
		s.SourcesOff = []string{settings.SourceNAS}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ls.unison = status(http.StatusOK, unisonSynced)
	l, err := ls.c.Lyrics(context.Background(), nasLyricsTrack(account, "", "歌 曲.flac"))
	checkLocalLyrics(t, l, err, true, "Unison", "From Unison")
	if gets.Load() != 0 {
		t.Errorf("disabled NAS source made %d .lrc requests", gets.Load())
	}
}

func TestNASLyricsFallback(t *testing.T) {
	plain := "[ar:Ada Field]\n玻璃河\n静静流\n"
	oversized := strings.Repeat("x", maxLRC+1)
	for _, c := range []struct {
		name   string
		lrc    http.HandlerFunc
		unison http.HandlerFunc
		synced bool
		source string
		first  string
	}{
		{"no .lrc beside the file", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) }, status(http.StatusOK, unisonSynced), true, "Unison", "From Unison"},
		{"a .lrc too big to read", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(oversized)) }, status(http.StatusOK, unisonSynced), true, "Unison", "From Unison"},
		{"a .lrc refused", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) }, status(http.StatusOK, unisonSynced), true, "Unison", "From Unison"},
		{"a .lrc that redirects", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://example.invalid/lyrics.lrc", http.StatusFound)
		}, status(http.StatusOK, unisonSynced), true, "Unison", "From Unison"},
		{"a .lrc with plain lyrics, and synced online", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(plain)) }, status(http.StatusOK, unisonSynced), true, "Unison", "From Unison"},
		{"a .lrc with plain lyrics, and none online", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(plain)) }, status(http.StatusNotFound, unisonMiss), false, "歌 曲.lrc", "玻璃河"},
		{"a .lrc that is only whitespace", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(" \n\t\n")) }, status(http.StatusOK, unisonSynced), true, "Unison", "From Unison"},
	} {
		t.Run(c.name, func(t *testing.T) {
			server, _ := nasLyricsServer(t, c.lrc)
			ls, account := nasLyricsCatalog(t, server)
			ls.unison = c.unison
			l, err := ls.c.Lyrics(context.Background(), nasLyricsTrack(account, "", "歌 曲.flac"))
			checkLocalLyrics(t, l, err, c.synced, c.source, c.first)
		})
	}
}

func TestNASLyricsEncoding(t *testing.T) {
	gbk, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("[00:01.00]中文歌词\n[00:04.00]第二行\n"))
	if err != nil {
		t.Fatal(err)
	}
	utf16le := []byte{0xFF, 0xFE}
	for _, r := range "[00:01.00]中文歌词\n[00:04.00]第二行\n" {
		utf16le = binary.LittleEndian.AppendUint16(utf16le, uint16(r))
	}
	for _, c := range []struct {
		name string
		body []byte
	}{
		{"UTF-8 with a BOM", append([]byte{0xEF, 0xBB, 0xBF}, []byte("[00:01.00]中文歌词\n[00:04.00]第二行\n")...)},
		{"UTF-16 little endian with a BOM", utf16le},
		{"GB18030, as an older Chinese .lrc", gbk},
	} {
		t.Run(c.name, func(t *testing.T) {
			server, _ := nasLyricsServer(t, func(w http.ResponseWriter, r *http.Request) { w.Write(c.body) })
			ls, account := nasLyricsCatalog(t, server)
			l, err := ls.c.Lyrics(context.Background(), nasLyricsTrack(account, "", "歌 曲.flac"))
			checkLocalLyrics(t, l, err, true, "歌 曲.lrc", "中文歌词")
			if l.Language != "zh" {
				t.Errorf("language %q", l.Language)
			}
		})
	}
	// Bytes that are neither: no panic, and the online sources answer.
	server, _ := nasLyricsServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte{0x00, 0xFF, 0x80, 0x81, 0xFE, 0x00, 0x01})
	})
	ls, account := nasLyricsCatalog(t, server)
	ls.unison = status(http.StatusOK, unisonSynced)
	if l, err := ls.c.Lyrics(context.Background(), nasLyricsTrack(account, "", "歌 曲.flac")); err != nil || l.Source != "Unison" {
		t.Errorf("got %+v, %v", l, err)
	}
}

func TestNASLyricsErrors(t *testing.T) {
	server, gets := nasLyricsServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(nasSyncedLRC))
	})
	login := nasCredential{Folder: server.URL + "/music", Username: "user", Password: "secret"}
	account := NASAccount{login.Folder, login.Username}
	track := nasLyricsTrack(account, "音乐", "歌 曲.flac")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := nasLRC(ctx, server.Client().Transport, login, track.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}

	// Another account's track, and a name that climbs out of the root,
	// are refused before any request.
	other := media.ID(media.SourceNAS, (NASAccount{login.Folder, "other"}).key()+"."+base64.RawURLEncoding.EncodeToString([]byte("音乐/歌 曲.flac")))
	if _, _, err := nasLRCRequest(login, other); !errors.Is(err, ErrNASAccess) {
		t.Fatalf("other account: %v", err)
	}
	climb := media.ID(media.SourceNAS, account.key()+"."+base64.RawURLEncoding.EncodeToString([]byte("../歌 曲.flac")))
	if _, _, err := nasLRCRequest(login, climb); !errors.Is(err, ErrNASAddress) {
		t.Fatalf("climb: %v", err)
	}
	if _, _, err := nasLRCRequest(login, media.ID(media.SourceNAS, account.key()+"."+base64.RawURLEncoding.EncodeToString([]byte("歌 曲.lrc")))); !errors.Is(err, media.ErrBadID) {
		t.Fatalf("not audio: %v", err)
	}
	if n := gets.Load(); n != 0 {
		t.Errorf("%d requests were made for refused tracks", n)
	}
}

func TestNASLyricsTimeout(t *testing.T) {
	server, _ := nasLyricsServer(t, func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
	login := nasCredential{Folder: server.URL + "/music", Username: "user", Password: "secret"}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := nasLRC(ctx, server.Client().Transport, login, nasLyricsTrack(NASAccount{login.Folder, login.Username}, "", "歌 曲.flac").ID)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if time.Since(started) > 5*time.Second {
		t.Errorf("waited %v", time.Since(started))
	}
}

// The lyrics of a NAS track come from Catalog.Lyrics, which the panel and
// the taskbar read: a synced .lrc is final, plain gives way to synced
// online lyrics, and a missing .lrc leaves the online sources to answer.
func TestNASLyricsCatalogFallsBack(t *testing.T) {
	server, _ := nasLyricsServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".lrc") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	ls, account := nasLyricsCatalog(t, server)
	ls.unison = status(http.StatusOK, unisonSynced)
	l, err := ls.c.Lyrics(context.Background(), nasLyricsTrack(account, "专辑", "歌 曲.flac"))
	checkLocalLyrics(t, l, err, true, "Unison", "From Unison")
}

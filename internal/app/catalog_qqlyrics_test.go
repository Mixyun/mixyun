package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// qqLyricsServer answers the lyrics module of the QQ Music gateway: the
// lyrics the answers map a MID to, base64 in the module's record, and the
// module's code for the MIDs the map leaves out.
type qqLyricsServer struct {
	srv  *httptest.Server
	asks atomic.Int32
	mids atomic.Value // the MID of the last request
}

func newQQLyricsServer(t *testing.T, answer func(mid string) (int, string)) *qqLyricsServer {
	t.Helper()
	s := &qqLyricsServer{}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.asks.Add(1)
		var body struct {
			Req0 struct {
				Param struct {
					SongMID string `json:"songMID"`
					Crypt   int    `json:"crypt"`
				} `json:"param"`
			} `json:"req_0"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request: %v", err)
		}
		if body.Req0.Param.Crypt != 0 {
			t.Errorf("crypt = %d, want the plain lyrics", body.Req0.Param.Crypt)
		}
		s.mids.Store(body.Req0.Param.SongMID)
		code, lrc := answer(body.Req0.Param.SongMID)
		rec := map[string]any{"crypt": 0}
		if lrc != "" {
			rec["lyric"] = base64.StdEncoding.EncodeToString([]byte(lrc))
		}
		json.NewEncoder(w).Encode(map[string]any{
			"code":  0,
			"req_0": map[string]any{"code": code, "data": rec},
		})
	}))
	t.Cleanup(s.srv.Close)
	return s
}

// qqCatalog has the lyrics sources of a new lyricsSources ask QQ Music at
// srv.
func qqCatalog(t *testing.T, srv *qqLyricsServer) *lyricsSources {
	t.Helper()
	ls := newLyricsSources(t)
	ls.c.a.qq = &qqmusic.Client{BaseURL: srv.srv.URL}
	return ls
}

const (
	qqMIDOne = "003OUlho2HcRHA"
	qqMIDTwo = "004Z8Ihr0JIu5B"
)

func qqTrack(id string) media.Track {
	return media.Track{ID: id, Source: media.SourceQQMusic, Title: "Same Title",
		Artists: []media.Ref{{Name: "Artist"}}, Album: &media.Ref{Name: "Album"}, DurationMs: 200400}
}

// TestLyricsQQMusicOwn takes QQ Music's own lyrics of its recordings before
// any other source is asked, by the MID of the recording.
func TestLyricsQQMusicOwn(t *testing.T) {
	srv := newQQLyricsServer(t, func(string) (int, string) {
		return 0, "[00:01.00]From QQ Music\n[00:05.50]Second line"
	})
	ls := qqCatalog(t, srv)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	l, err := ls.c.Lyrics(context.Background(), qqTrack("qq:"+qqMIDOne))
	if err != nil || !l.Synced || l.Source != "QQ Music" || l.Lines[0].Text != "From QQ Music" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if got := srv.mids.Load(); got != qqMIDOne {
		t.Errorf("asked for MID %q, want %q", got, qqMIDOne)
	}
	if n := ls.lrcAsks.Load(); n != 0 {
		t.Errorf("LRCLIB asked %d times after QQ Music had the lyrics", n)
	}
	if n := ls.unisonAsks.Load(); n != 0 {
		t.Errorf("Unison asked %d times after QQ Music had the lyrics", n)
	}
	// Found once, they aren't asked for again.
	if _, err := ls.c.Lyrics(context.Background(), qqTrack("qq:"+qqMIDOne)); err != nil || srv.asks.Load() != 1 {
		t.Errorf("QQ Music asked %d times, %v", srv.asks.Load(), err)
	}

	// A queue entry of an older version, of the ID alone, is QQ Music's own
	// too.
	ls = qqCatalog(t, srv)
	srv.asks.Store(0)
	old := qqTrack("qq:" + qqMIDTwo)
	old.Source = ""
	if l, err := ls.c.Lyrics(context.Background(), old); err != nil || l.Source != "QQ Music" || srv.asks.Load() != 1 {
		t.Errorf("an older queue entry: %+v, %v; asked %d times", l, err, srv.asks.Load())
	}
}

// TestLyricsQQMusicOff asks QQ Music nothing for its recordings once the user
// turned it off, and shows what the other sources have.
func TestLyricsQQMusicOff(t *testing.T) {
	srv := newQQLyricsServer(t, func(string) (int, string) {
		return 0, "[00:01.00]From QQ Music\n[00:05.50]Second line"
	})
	ls := qqCatalog(t, srv)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	if err := ls.c.a.settings.Update(func(s *settings.Settings) error {
		s.SourcesOff = append(s.SourcesOff, settings.SourceQQMusic)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	l, err := ls.c.Lyrics(context.Background(), qqTrack("qq:"+qqMIDOne))
	if err != nil || l.Source != "LRCLIB" || l.Lines[0].Text != "From LRCLIB" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if n := srv.asks.Load(); n != 0 {
		t.Errorf("QQ Music, switched off, asked %d times", n)
	}

	// Turned back on, its own lyrics show, not those kept of it.
	if err := ls.c.a.settings.Update(func(s *settings.Settings) error {
		s.SourcesOff = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if l, err := ls.c.Lyrics(context.Background(), qqTrack("qq:"+qqMIDOne)); err != nil || l.Source != "QQ Music" {
		t.Errorf("after QQ Music was turned on: %+v, %v", l, err)
	}
	if n := srv.asks.Load(); n != 1 {
		t.Errorf("QQ Music asked %d times", n)
	}
}

// TestLyricsQQMusicNoLyrics falls back to the other sources for a recording
// QQ Music has no lyrics of, and doesn't keep that as its lyrics.
func TestLyricsQQMusicNoLyrics(t *testing.T) {
	srv := newQQLyricsServer(t, func(string) (int, string) { return 24001, "" })
	ls := qqCatalog(t, srv)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	l, err := ls.c.Lyrics(context.Background(), qqTrack("qq:"+qqMIDOne))
	if err != nil || l.Source != "LRCLIB" || srv.asks.Load() != 1 {
		t.Fatalf("lyrics = %+v, %v; QQ Music asked %d times", l, err, srv.asks.Load())
	}
}

// TestLyricsQQMusicVersionsApart keeps the lyrics of two recordings of the
// same title apart, by their MIDs.
func TestLyricsQQMusicVersionsApart(t *testing.T) {
	srv := newQQLyricsServer(t, func(mid string) (int, string) {
		return 0, "[00:01.00]" + mid + " first\n[00:04.00]" + mid + " second"
	})
	ls := qqCatalog(t, srv)
	for _, mid := range []string{qqMIDOne, qqMIDTwo, qqMIDOne} {
		l, err := ls.c.Lyrics(context.Background(), qqTrack("qq:"+mid))
		if err != nil || l.Lines[0].Text != mid+" first" {
			t.Fatalf("%s: lyrics = %+v, %v", mid, l, err)
		}
	}
	if n := srv.asks.Load(); n != 2 {
		t.Errorf("QQ Music asked %d times for two recordings", n)
	}
}

// TestLyricsQQMusicCancelled asks with a context that ended first: the
// lyrics can't load, and aren't kept as if QQ Music had answered.
func TestLyricsQQMusicCancelled(t *testing.T) {
	srv := newQQLyricsServer(t, func(string) (int, string) {
		return 0, "[00:01.00]From QQ Music\n[00:05.50]Second line"
	})
	ls := qqCatalog(t, srv)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if l, err := ls.c.Lyrics(ctx, qqTrack("qq:"+qqMIDOne)); err == nil || len(l.Lines) != 0 {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if n := srv.asks.Load(); n != 0 {
		t.Errorf("QQ Music asked %d times with the context ended", n)
	}

	// The next ask finds them: the failure wasn't kept.
	if l, err := ls.c.Lyrics(context.Background(), qqTrack("qq:"+qqMIDOne)); err != nil || l.Source != "QQ Music" {
		t.Errorf("after the failure: %+v, %v", l, err)
	}
}

// TestLyricsOfOtherSourcesNeverAskQQMusic keeps QQ Music's request count at
// zero for a track of another source with the same title, and for a plain
// track of YouTube Music.
func TestLyricsOfOtherSourcesNeverAskQQMusic(t *testing.T) {
	srv := newQQLyricsServer(t, func(string) (int, string) {
		return 0, "[00:01.00]From QQ Music\n[00:05.50]Second line"
	})
	ls := qqCatalog(t, srv)
	ls.lrclib = status(http.StatusOK, lrclibSynced)
	if l, err := ls.c.Lyrics(context.Background(), aSong); err != nil || l.Source != "LRCLIB" {
		t.Errorf("a YouTube Music track: %+v, %v", l, err)
	}
	if l, err := ls.c.Lyrics(context.Background(), media.Track{ID: media.PluginSourceID("test", "test", "1"), Source: media.PluginSource("test", "test"),
		Title: "Same Title", Artists: []media.Ref{{Name: "Artist"}}}); err != nil || l.Source != "LRCLIB" {
		t.Errorf("a plugin source track: %+v, %v", l, err)
	}
	if n := srv.asks.Load(); n != 0 {
		t.Errorf("QQ Music asked %d times for tracks of other sources", n)
	}
}

// TestLyricsQQMusicLateAnswerIsNotAnotherTracks asks for two recordings of
// the same title at once, the first answering only later: each keeps the
// lyrics of its own MID, and the one asked again keeps them too.
func TestLyricsQQMusicLateAnswerIsNotAnotherTracks(t *testing.T) {
	askedOne := make(chan struct{})
	releaseOne := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Req0 struct {
				Param struct {
					SongMID string `json:"songMID"`
				} `json:"param"`
			} `json:"req_0"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		mid := body.Req0.Param.SongMID
		if mid == qqMIDOne {
			close(askedOne)
			<-releaseOne
		}
		lrc := "[00:01.00]" + mid + " first\n[00:04.00]" + mid + " second"
		json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"req_0": map[string]any{"code": 0, "data": map[string]any{
				"crypt": 0,
				"lyric": base64.StdEncoding.EncodeToString([]byte(lrc)),
			}},
		})
	}))
	defer srv.Close()
	ls := newLyricsSources(t)
	ls.c.a.qq = &qqmusic.Client{BaseURL: srv.URL}

	ctx := context.Background()
	early := make(chan lyrics.Lyrics, 1)
	go func() {
		l, _ := ls.c.Lyrics(ctx, qqTrack("qq:"+qqMIDOne))
		early <- l
	}()
	<-askedOne
	if l, err := ls.c.Lyrics(ctx, qqTrack("qq:"+qqMIDTwo)); err != nil || l.Lines[0].Text != qqMIDTwo+" first" {
		t.Fatalf("the second recording: %+v, %v", l, err)
	}
	close(releaseOne)
	if l := <-early; l.Lines[0].Text != qqMIDOne+" first" {
		t.Errorf("the first recording, answering late: %+v", l)
	}
	// Asked again, each recording answers with its own lyrics.
	for _, mid := range []string{qqMIDOne, qqMIDTwo} {
		if l, err := ls.c.Lyrics(ctx, qqTrack("qq:"+mid)); err != nil || l.Lines[0].Text != mid+" first" {
			t.Errorf("%s again: %+v, %v", mid, l, err)
		}
	}
}

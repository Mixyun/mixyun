package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/lyricssources"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// qqTranslationServer answers the lyrics module of the QQ Music gateway with
// lyrics and, for the MIDs that have one, their translation, and counts the
// asks.
type qqTranslationServer struct {
	srv  *httptest.Server
	asks atomic.Int32
	// asksByMID counts the asks of each MID, so that one song's answer is
	// never another's.
	asksByMID atomic.Value // map[string]int
}

func newQQTranslationServer(t *testing.T, answer func(mid string) (lrc, trans string)) *qqTranslationServer {
	t.Helper()
	s := &qqTranslationServer{}
	counts := map[string]int{}
	s.asksByMID.Store(counts)
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.asks.Add(1)
		var body struct {
			Req0 struct {
				Param struct {
					SongMID string `json:"songMID"`
				} `json:"param"`
			} `json:"req_0"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request: %v", err)
			return
		}
		mid := body.Req0.Param.SongMID
		counts = cloneCounts(counts)
		counts[mid]++
		s.asksByMID.Store(counts)
		lrc, trans := answer(mid)
		rec := map[string]any{"crypt": 0}
		if lrc != "" {
			rec["lyric"] = base64.StdEncoding.EncodeToString([]byte(lrc))
		}
		if trans != "" {
			rec["trans"] = base64.StdEncoding.EncodeToString([]byte(trans))
		}
		json.NewEncoder(w).Encode(map[string]any{
			"code":  0,
			"req_0": map[string]any{"code": 0, "data": rec},
		})
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func cloneCounts(m map[string]int) map[string]int {
	out := make(map[string]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// qqTranslationCatalog has the catalog a new App has, asking QQ Music at srv
// and Unison at the server the count counts.
type qqTranslationCatalog struct {
	c          *Catalog
	unisonAsks *atomic.Int32
}

func newQQTranslationCatalog(t *testing.T, srv *qqTranslationServer) *qqTranslationCatalog {
	t.Helper()
	return qqTranslationApp(t, srv.srv.URL)
}

// qqTranslationApp is the catalog of newQQTranslationCatalog, asking QQ
// Music at baseURL.
func qqTranslationApp(t *testing.T, baseURL string) *qqTranslationCatalog {
	t.Helper()
	var unisonAsks atomic.Int32
	unison := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		unisonAsks.Add(1)
		var body struct {
			Lines []string `json:"lines"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		lines := make([]map[string]any, len(body.Lines))
		for i := range lines {
			lines[i] = map[string]any{"translation": fmt.Sprintf("Unison line %d", i), "needsTranslation": true}
		}
		json.NewEncoder(w).Encode(map[string]any{"lines": lines, "detectedLang": "Japanese"})
	}))
	t.Cleanup(unison.Close)
	a := &App{
		lyrics:       lyrics.New("test"),
		unison:       lyrics.NewUnison("test"),
		translations: newTranslations(t.TempDir()),
		lyricsMemo:   newMemo[lyrics.Lyrics](8),
		qqLyricsMemo: newMemo[qqmusic.SongLyrics](8),
		settings:     testSettings(t),
		matcher:      &match.Matcher{},
		qq:           &qqmusic.Client{BaseURL: baseURL},
	}
	a.unison.BaseURL = unison.URL
	return &qqTranslationCatalog{c: &Catalog{a: a}, unisonAsks: &unisonAsks}
}

const (
	// qqJa is a line of Japanese lyrics, a sample of the shape QQ Music
	// writes, not words of a song.
	qqJa = "[00:01.20]ああ サンプル\n[00:04.50]いい サンプル"
	// qqJaTrans is its translation into Chinese, timed with the same lines.
	qqJaTrans = "[00:01.20]啊 示例\n[00:04.50]好 示例"
)

// TestQQMusicTranslationOwn shows QQ Music's own translation of its lyrics
// under them, asked with the lyrics themselves: one answer holds both.
func TestQQMusicTranslationOwn(t *testing.T) {
	srv := newQQTranslationServer(t, func(string) (string, string) { return qqJa, qqJaTrans })
	cat := newQQTranslationCatalog(t, srv)
	ctx := context.Background()
	track := qqTrack("qq:" + qqMIDOne)

	l, err := cat.c.Lyrics(ctx, track)
	if err != nil || l.Source != "QQ Music" || len(l.Lines) != 2 {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	tr, err := cat.c.TranslateLyrics(ctx, track, l, "zh")
	if err != nil {
		t.Fatalf("translation: %v", err)
	}
	if len(tr.Lines) != 2 || tr.Lines[0].Text != "啊 示例" || tr.Lines[1].Text != "好 示例" {
		t.Errorf("translation = %+v", tr)
	}
	if tr.From != "ja" || tr.To != "zh" {
		t.Errorf("from %q to %q", tr.From, tr.To)
	}
	for i, line := range tr.Lines {
		if line.Romanized != "" {
			t.Errorf("line %d: romanized %q, though QQ Music's roma is encrypted", i, line.Romanized)
		}
	}
	if n := srv.asks.Load(); n != 1 {
		t.Errorf("QQ Music asked %d times for the lyrics and their translation", n)
	}
	if n := cat.unisonAsks.Load(); n != 0 {
		t.Errorf("Unison asked %d times, though QQ Music had the translation", n)
	}
}

// TestQQMusicTranslationAnotherLanguage leaves a translation into another
// language than QQ Music's own to Unison.
func TestQQMusicTranslationAnotherLanguage(t *testing.T) {
	srv := newQQTranslationServer(t, func(string) (string, string) { return qqJa, qqJaTrans })
	cat := newQQTranslationCatalog(t, srv)
	ctx := context.Background()
	track := qqTrack("qq:" + qqMIDOne)

	l, err := cat.c.Lyrics(ctx, track)
	if err != nil {
		t.Fatalf("lyrics: %v", err)
	}
	tr, err := cat.c.TranslateLyrics(ctx, track, l, "en")
	if err != nil {
		t.Fatalf("translation: %v", err)
	}
	if len(tr.Lines) != 2 || tr.Lines[0].Text != "Unison line 0" {
		t.Errorf("translation = %+v", tr)
	}
	if n := cat.unisonAsks.Load(); n != 1 {
		t.Errorf("Unison asked %d times for the translation", n)
	}
	if n := srv.asks.Load(); n != 1 {
		t.Errorf("QQ Music asked %d times, not the one the lyrics took", n)
	}
	// Traditional characters are another language than QQ Music's
	// simplified ones.
	if _, ok := cat.c.qqMusicTranslation(ctx, track, l, "zh-Hant"); ok {
		t.Error("a translation in simplified characters served as one in traditional")
	}
}

// TestQQMusicTranslationNoTranslation leaves a song QQ Music has no
// translation of to Unison, and one it answered nothing for to it too.
func TestQQMusicTranslationNoTranslation(t *testing.T) {
	srv := newQQTranslationServer(t, func(string) (string, string) { return qqJa, "" })
	cat := newQQTranslationCatalog(t, srv)
	ctx := context.Background()
	track := qqTrack("qq:" + qqMIDOne)
	l, err := cat.c.Lyrics(ctx, track)
	if err != nil || l.Source != "QQ Music" {
		t.Fatalf("lyrics = %+v, %v", l, err)
	}
	if tr, ok := cat.c.qqMusicTranslation(ctx, track, l, "zh"); ok {
		t.Errorf("translation = %+v, though QQ Music has none", tr)
	}
	tr, err := cat.c.TranslateLyrics(ctx, track, l, "zh")
	if err != nil || len(tr.Lines) != 2 || tr.Lines[0].Text != "Unison line 0" {
		t.Errorf("translation = %+v, %v", tr, err)
	}
	if n := cat.unisonAsks.Load(); n != 1 {
		t.Errorf("Unison asked %d times", n)
	}
}

// TestQQMusicTranslationOff asks QQ Music nothing for a translation once the
// user turned it off, and nothing for the lyrics of another source.
func TestQQMusicTranslationOff(t *testing.T) {
	srv := newQQTranslationServer(t, func(string) (string, string) { return qqJa, qqJaTrans })
	cat := newQQTranslationCatalog(t, srv)
	ctx := context.Background()
	track := qqTrack("qq:" + qqMIDOne)
	l, err := cat.c.Lyrics(ctx, track)
	if err != nil {
		t.Fatalf("lyrics: %v", err)
	}
	if err := cat.c.a.settings.Update(func(s *settings.Settings) error {
		s.SourcesOff = append(s.SourcesOff, settings.SourceQQMusic)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := cat.c.qqMusicTranslation(ctx, track, l, "zh"); ok {
		t.Error("a translation of QQ Music's, though it is off")
	}
	if n := srv.asks.Load(); n != 1 {
		t.Errorf("QQ Music asked %d times, not the one the lyrics took", n)
	}

	elsewhere := l
	elsewhere.Source = "LRCLIB"
	if _, ok := cat.c.qqMusicTranslation(ctx, track, elsewhere, "zh"); ok {
		t.Error("a translation of lyrics of elsewhere")
	}
	if n := srv.asks.Load(); n != 1 {
		t.Errorf("QQ Music asked %d times for the translation of lyrics of elsewhere", n)
	}
}

// TestQQMusicTranslationByMID keeps each recording's translation to it, for
// songs of one title, and doesn't keep a failure.
func TestQQMusicTranslationByMID(t *testing.T) {
	other := "[00:01.20]うう サンプル\n[00:04.50]ええ サンプル"
	otherTrans := "[00:01.20]呜 示例\n[00:04.50]诶 示例"
	srv := newQQTranslationServer(t, func(mid string) (string, string) {
		if mid == qqMIDTwo {
			return other, otherTrans
		}
		return qqJa, qqJaTrans
	})
	cat := newQQTranslationCatalog(t, srv)
	ctx := context.Background()
	for _, c := range []struct {
		mid         string
		want, want2 string
	}{
		{qqMIDOne, "啊 示例", "好 示例"},
		{qqMIDTwo, "呜 示例", "诶 示例"},
		{qqMIDOne, "啊 示例", "好 示例"},
	} {
		track := qqTrack("qq:" + c.mid)
		l, err := cat.c.Lyrics(ctx, track)
		if err != nil {
			t.Fatalf("%s: lyrics: %v", c.mid, err)
		}
		tr, ok := cat.c.qqMusicTranslation(ctx, track, l, "zh")
		if !ok || len(tr.Lines) != 2 || tr.Lines[0].Text != c.want || tr.Lines[1].Text != c.want2 {
			t.Errorf("%s: translation = %+v, %v", c.mid, tr, ok)
		}
	}
	if counts := srv.asksByMID.Load().(map[string]int); counts[qqMIDOne] != 1 || counts[qqMIDTwo] != 1 {
		t.Errorf("asks by MID = %v", counts)
	}

	// A failure to ask isn't kept: the translation is asked again, and the
	// song's lyrics still are QQ Music's.
	cat = newQQTranslationCatalog(t, srv)
	srv.asks.Store(0)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	track := qqTrack("qq:" + qqMIDOne)
	l, err := cat.c.Lyrics(cancelled, track)
	if err == nil {
		t.Fatal("lyrics with a context that ended")
	}
	l, err = cat.c.Lyrics(context.Background(), track)
	if err != nil || l.Source != "QQ Music" {
		t.Fatalf("lyrics after a failure: %+v, %v", l, err)
	}
	if tr, ok := cat.c.qqMusicTranslation(context.Background(), track, l, "zh"); !ok || tr.Lines[0].Text != "啊 示例" {
		t.Errorf("translation after a failure = %+v, %v", tr, ok)
	}
}

// TestQQMusicTranslationLateAnswer keeps a late translation to the recording
// it was asked of: songs of one title, switched between, each shows its own.
func TestQQMusicTranslationLateAnswer(t *testing.T) {
	first := "[00:01.20]ああ サンプル\n[00:04.50]いい サンプル"
	firstTrans := "[00:01.20]啊 示例\n[00:04.50]好 示例"
	second := "[00:01.20]うう サンプル\n[00:04.50]ええ サンプル"
	secondTrans := "[00:01.20]呜 示例\n[00:04.50]诶 示例"
	slow := make(chan struct{})
	var late atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Req0 struct {
				Param struct {
					SongMID string `json:"songMID"`
				} `json:"param"`
			} `json:"req_0"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		lrc, trans := first, firstTrans
		if body.Req0.Param.SongMID == qqMIDTwo {
			lrc, trans = second, secondTrans
		} else {
			// The first recording answers late, after the other one did.
			late.Store(true)
			<-slow
		}
		rec := map[string]any{"crypt": 0,
			"lyric": base64.StdEncoding.EncodeToString([]byte(lrc)),
			"trans": base64.StdEncoding.EncodeToString([]byte(trans))}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "req_0": map[string]any{"code": 0, "data": rec}})
	}))
	defer srv.Close()
	cat := qqTranslationApp(t, srv.URL)
	ctx := context.Background()
	one, two := qqTrack("qq:"+qqMIDOne), qqTrack("qq:"+qqMIDTwo)
	oneL, ok := lyricssources.ParseQQMusic(qqmusic.SongLyrics{LRC: first})
	if !ok {
		t.Fatal("no lyrics")
	}
	twoL, ok := lyricssources.ParseQQMusic(qqmusic.SongLyrics{LRC: second})
	if !ok {
		t.Fatal("no lyrics")
	}

	got := make(chan lyrics.Translation, 1)
	go func() {
		tr, ok := cat.c.qqMusicTranslation(ctx, one, oneL, "zh")
		if !ok {
			t.Error("the first recording's translation is missing")
		}
		got <- tr
	}()
	// The other song is switched to while the first one is still asked.
	for !late.Load() {
		time.Sleep(time.Millisecond)
	}
	trTwo, ok := cat.c.qqMusicTranslation(ctx, two, twoL, "zh")
	if !ok || trTwo.Lines[0].Text != "呜 示例" {
		t.Errorf("the second recording's translation = %+v, %v", trTwo, ok)
	}
	close(slow)
	trOne := <-got
	if trOne.Lines[0].Text != "啊 示例" || trOne.Lines[1].Text != "好 示例" {
		t.Errorf("the first recording's translation = %+v", trOne)
	}
	// Asked once each, the late one didn't serve the other.
	if trTwo.Lines[0].Text != "呜 示例" {
		t.Errorf("the second recording's translation changed = %+v", trTwo)
	}
}

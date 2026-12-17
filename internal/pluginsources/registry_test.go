package pluginsources

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

func registerTest(t *testing.T, r *Registry, search SearchFunc, resolve ResolveFunc) func() {
	t.Helper()
	if search == nil {
		search = func(context.Context, string) ([]media.Track, error) { return nil, nil }
	}
	if resolve == nil {
		resolve = func(context.Context, media.Track) (Audio, error) {
			return Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg"}, nil
		}
	}
	remove, err := r.Register("kugou", "Kugou", "kugou", "Kugou Music", []string{"*.kugou.com"}, search, resolve)
	if err != nil {
		t.Fatal(err)
	}
	return remove
}

func TestRegisterAndSearchSanitizes(t *testing.T) {
	r := New()
	remove := registerTest(t, r, func(_ context.Context, q string) ([]media.Track, error) {
		if q != "晴天" {
			t.Errorf("query = %q", q)
		}
		hash := "ABCDEF0123456789ABCDEF0123456789"
		return []media.Track{
			{ID: "pl:kugou/kugou:" + hash, Source: "youtube", Title: " 晴天 ", Artists: []media.Ref{{Name: "周杰伦"}},
				DurationMs: 1000, Artwork: []media.Image{{URL: "https://img.kugou.com/a.jpg"}, {URL: "file:///etc/passwd"}, {URL: "https://evil.example/a.jpg"}},
				URL: "https://www.kugou.com/song/" + hash},
			{ID: "pl:kugou/kugou:../bad", Title: "bad"},
			{ID: "pl:kugou/kugou:has:colon", Title: "bad"},
			{ID: "pl:other/kugou:" + hash, Title: "bad"},
			{ID: "pl:kugou/kugou:bad", Title: ""},
		}, nil
	}, nil)
	defer remove()
	source := media.PluginSource("kugou", "kugou")
	if !r.Has(source) {
		t.Fatal("source not registered")
	}
	if _, ok := r.Get(source); !ok {
		t.Fatal("Get failed")
	}
	tracks, err := r.Search(context.Background(), source, " 晴天 ")
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 1 {
		t.Fatalf("tracks = %+v", tracks)
	}
	got := tracks[0]
	if got.ID != "pl:kugou/kugou:ABCDEF0123456789ABCDEF0123456789" || got.Source != source || got.Title != "晴天" {
		t.Fatalf("track = %+v", got)
	}
	if len(got.Artwork) != 1 || got.Artwork[0].URL != "https://img.kugou.com/a.jpg" {
		t.Fatalf("artwork = %+v", got.Artwork)
	}
	if got.URL != "https://www.kugou.com/song/ABCDEF0123456789ABCDEF0123456789" {
		t.Fatalf("url = %q", got.URL)
	}
}

func TestSearchBlankAsksNothing(t *testing.T) {
	r := New()
	called := false
	remove := registerTest(t, r, func(context.Context, string) ([]media.Track, error) {
		called = true
		return nil, nil
	}, nil)
	defer remove()
	tracks, err := r.Search(context.Background(), media.PluginSource("kugou", "kugou"), "   ")
	if err != nil || len(tracks) != 0 || called {
		t.Fatalf("tracks=%v err=%v called=%v", tracks, err, called)
	}
}

func TestResolveValidatesAddressAndMime(t *testing.T) {
	r := New()
	bad := []struct{ url, mime string }{
		{"http://audio.kugou.com/a.mp3", "audio/mpeg"},
		{"https://user:pass@audio.kugou.com/a.mp3", "audio/mpeg"},
		{"https://audio.kugou.com:444/a.mp3", "audio/mpeg"},
		{"https://localhost/a.mp3", "audio/mpeg"},
		{"https://127.0.0.1/a.mp3", "audio/mpeg"},
		{"https://evil.example/a.mp3", "audio/mpeg"},
		{"https://kugou.com.evil.example/a.mp3", "audio/mpeg"},
		{"https://audio.kugou.com/../secret", "audio/mpeg"},
		{"https://audio.kugou.com/a.mp3#frag", "audio/mpeg"},
		{"file:///etc/passwd", "audio/mpeg"},
		{"https://audio.kugou.com/a.mp3", "text/html"},
		{"https://audio.kugou.com/a.mp3", ""},
	}
	for _, tc := range bad {
		remove, err := r.Register("kugou", "Kugou", "kugou", "Kugou", []string{"*.kugou.com"}, func(context.Context, string) ([]media.Track, error) { return nil, nil }, func(context.Context, media.Track) (Audio, error) {
			return Audio{URL: tc.url, MimeType: tc.mime}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.Resolve(context.Background(), media.Track{ID: "pl:kugou/kugou:ABC", Source: media.PluginSource("kugou", "kugou")})
		remove()
		if !errors.Is(err, ErrBadAudio) {
			t.Errorf("%s %q: err = %v", tc.url, tc.mime, err)
		}
	}
}

func TestResolveAndHoldDropOnUnregister(t *testing.T) {
	r := New()
	remove := registerTest(t, r, nil, func(_ context.Context, track media.Track) (Audio, error) {
		if track.ID != "pl:kugou/kugou:ABC" {
			t.Errorf("track = %+v", track)
		}
		return Audio{URL: "https://audio.kugou.com/a.mp3?sign=temp", MimeType: "audio/mpeg"}, nil
	})
	source := media.PluginSource("kugou", "kugou")
	track := media.Track{ID: "pl:kugou/kugou:ABC", Source: source, Title: "Song"}
	audio, err := r.Resolve(context.Background(), track)
	if err != nil || audio.URL != "https://audio.kugou.com/a.mp3?sign=temp" {
		t.Fatalf("audio = %+v, %v", audio, err)
	}
	token, err := r.Hold(track, audio)
	if err != nil || len(token) != 32 {
		t.Fatalf("token = %q, %v", token, err)
	}
	if held, ok := r.Held(token); !ok || held.Audio.URL != audio.URL || held.Audio.MimeType != audio.MimeType || held.Source != source {
		t.Fatalf("held = %+v, %v", held, ok)
	}
	remove()
	if _, ok := r.Held(token); ok {
		t.Fatal("held audio survived unregister")
	}
	if _, err := r.Resolve(context.Background(), track); !errors.Is(err, ErrDisabled) {
		t.Fatalf("resolve after unregister = %v", err)
	}
	if _, err := r.Hold(track, audio); !errors.Is(err, ErrDisabled) {
		t.Fatalf("hold after unregister = %v", err)
	}
}

func TestHostDeclarationRejectsLocalOrBroadPatterns(t *testing.T) {
	for _, hosts := range [][]string{
		nil,
		{""},
		{"*"},
		{"*.*.kugou.com"},
		{"localhost"},
		{"127.0.0.1"},
		{"*.local"},
		{"foo"},
		{"https://audio.kugou.com"},
	} {
		r := New()
		if _, err := r.Register("kugou", "Kugou", "kugou", "Kugou", hosts, func(context.Context, string) ([]media.Track, error) { return nil, nil },
			func(context.Context, media.Track) (Audio, error) { return Audio{}, nil }); err == nil {
			t.Errorf("hosts %v accepted", hosts)
		}
	}
}

func TestDuplicateSourceRejected(t *testing.T) {
	r := New()
	remove := registerTest(t, r, nil, nil)
	defer remove()
	if _, err := r.Register("kugou", "Kugou", "kugou", "Again", []string{"*.kugou.com"}, func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(context.Context, media.Track) (Audio, error) { return Audio{}, nil }); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("duplicate err = %v", err)
	}
}

func TestSourceOptionsQualityAndLyrics(t *testing.T) {
	r := New()
	asked := ""
	remove, err := r.Register("kugou", "Kugou", "kugou", "Kugou Music", []string{"*.kugou.com"},
		func(context.Context, string) ([]media.Track, error) { return nil, nil },
		func(ctx context.Context, _ media.Track) (Audio, error) {
			asked = Quality(ctx)
			return Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg"}, nil
		},
		Options{
			SelectQuality: true,
			Lyrics: func(_ context.Context, track media.Track) (lyrics.Lyrics, error) {
				if track.ID != "pl:kugou/kugou:ABC" {
					return lyrics.Lyrics{}, errors.New("unexpected track")
				}
				return lyrics.Lyrics{Synced: true, Lines: []lyrics.Line{{TimeMs: 1000, Text: "line"}}}, nil
			},
		})
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	source := media.PluginSource("kugou", "kugou")
	if entry, ok := r.Get(source); !ok || !entry.SelectQuality || !entry.Lyrics {
		t.Fatalf("entry = %+v, ok=%v", entry, ok)
	}
	info := source.Info()
	if !info.SelectQuality || !info.NativeLyrics {
		t.Fatalf("source info = %+v", info)
	}
	track := media.Track{ID: "pl:kugou/kugou:ABC", Source: source, Title: "Song"}
	if _, err := r.ResolveQuality(context.Background(), track, QualitySaver); err != nil {
		t.Fatal(err)
	}
	if asked != QualitySaver {
		t.Errorf("resolve saw quality %q, want %q", asked, QualitySaver)
	}
	l, has, err := r.Lyrics(context.Background(), track)
	if err != nil || !has || !l.Synced || l.Lines[0].Text != "line" || l.Source != "Kugou Music" {
		t.Fatalf("lyrics = %+v, has=%v, err=%v", l, has, err)
	}
	// A source without lyrics supplies none.
	remove()
	plain := New()
	removePlain := registerTest(t, plain, nil, nil)
	defer removePlain()
	if _, has, err := plain.Lyrics(context.Background(), track); has || err != nil {
		t.Errorf("plain source lyrics = has %v, err %v", has, err)
	}
}

func TestResolveRefusesMismatchedRecording(t *testing.T) {
	track := media.Track{ID: "pl:kugou/kugou:ABC", Source: media.PluginSource("kugou", "kugou"),
		Title: "晴天", DurationMs: 269000}
	cases := []struct {
		name  string
		audio Audio
		ok    bool
	}{
		{"identity match", Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg", TrackID: track.ID, Title: " 晴天 ", DurationMs: 270000}, true},
		{"no identity", Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg"}, true},
		{"other track id", Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg", TrackID: "pl:kugou/kugou:XYZ"}, false},
		{"other title", Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg", Title: "另一首"}, false},
		{"other duration", Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg", DurationMs: 300000}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := New()
			remove, err := r.Register("kugou", "Kugou", "kugou", "Kugou", []string{"*.kugou.com"},
				func(context.Context, string) ([]media.Track, error) { return nil, nil },
				func(context.Context, media.Track) (Audio, error) { return tc.audio, nil })
			if err != nil {
				t.Fatal(err)
			}
			defer remove()
			audio, err := r.Resolve(context.Background(), track)
			if tc.ok {
				if err != nil || audio.URL != "https://audio.kugou.com/a.mp3" {
					t.Fatalf("resolve = %+v, %v", audio, err)
				}
				if audio.TrackID != "" || audio.Title != "" || audio.DurationMs != 0 {
					t.Errorf("identity fields stayed on resolved audio: %+v", audio)
				}
			} else if !errors.Is(err, ErrMismatch) {
				t.Errorf("resolve err = %v, want ErrMismatch", err)
			}
		})
	}
}

func TestResolveValidatesAudioHeaders(t *testing.T) {
	track := media.Track{
		ID:     "pl:kugou/kugou:ABC",
		Source: media.PluginSource("kugou", "kugou"),
		Title:  "Song",
	}
	cases := []struct {
		name    string
		headers map[string]string
		ok      bool
		wantRef string
	}{
		{"allowed referer and ua", map[string]string{"referer": "https://www.kugou.com/", "user-agent": "TestAgent/1.0"}, true, "https://www.kugou.com/"},
		{"allowed origin", map[string]string{"Origin": "https://y.qq.com"}, true, ""},
		{"disallowed cookie", map[string]string{"Cookie": "a=b"}, false, ""},
		{"disallowed authorization", map[string]string{"Authorization": "Bearer x"}, false, ""},
		{"http referer rejected", map[string]string{"Referer": "http://www.kugou.com/"}, false, ""},
		{"local referer rejected", map[string]string{"Referer": "https://localhost/"}, false, ""},
		{"crlf rejected", map[string]string{"User-Agent": "ok\r\nX-Bad: 1"}, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := New()
			remove, err := r.Register("kugou", "Kugou", "kugou", "Kugou", []string{"*.kugou.com"},
				func(context.Context, string) ([]media.Track, error) { return nil, nil },
				func(context.Context, media.Track) (Audio, error) {
					return Audio{URL: "https://audio.kugou.com/a.mp3", MimeType: "audio/mpeg", Headers: tc.headers}, nil
				})
			if err != nil {
				t.Fatal(err)
			}
			defer remove()
			audio, err := r.Resolve(context.Background(), track)
			if tc.ok {
				if err != nil {
					t.Fatalf("resolve err = %v", err)
				}
				if tc.wantRef != "" && audio.Headers["Referer"] != tc.wantRef {
					t.Errorf("Referer = %q, want %q", audio.Headers["Referer"], tc.wantRef)
				}
			} else if !errors.Is(err, ErrBadAudio) {
				t.Errorf("resolve err = %v, want ErrBadAudio", err)
			}
		})
	}
}

package main

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

func TestBackdropWashHasNoHorizontalSeams(t *testing.T) {
	s := &shell{}
	white := style.RGB(255, 255, 255)
	s.lk.bg = white
	s.set.CoverBackdropVeil = 0.5
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 0)))
		s.backdropWash(ambient{Background: white})
	}
	img := ui.NewTester(view, 48, 640).Image()
	prev := img.RGBAAt(24, 0).R
	for y := 1; y < 640; y++ {
		cur := img.RGBAAt(24, y).R
		if delta := int(cur) - int(prev); delta < -1 || delta > 2 {
			t.Fatalf("backdrop seam at row %d: %d to %d", y, prev, cur)
		}
		prev = cur
	}
	if prev <= img.RGBAAt(24, 0).R {
		t.Fatal("expected the wash to brighten toward the bottom")
	}
}

// solidWhiteCover is a cover of one colour, for the backdrop fade to draw.
func solidWhiteCover(n int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 255, 255, 255, 255
	}
	return img
}

// Frame zero, intermediate colours and the exact deadline all refer to
// the pixels drawn on screen. A late paint must not restart the fade.
func TestFadeBackdropFrames(t *testing.T) {
	for _, tc := range []struct {
		fps   int
		still bool
	}{{0, false}, {0, true}, {1, false}, {37, false}, {37, true}} {
		still := tc.still
		s := newTestShell(t)
		s.set.CoverBackdropFPS = tc.fps
		s.set.CoverBackdropVeil = 0
		s.lk.bg = style.RGB(0, 0, 0)
		track := ui.NewSignal("a")
		for i, url := range []string{"a", "b"} {
			img := solidWhiteCover(24)
			if i == 1 {
				for j := 0; j < len(img.Pix); j += 4 {
					img.Pix[j], img.Pix[j+1], img.Pix[j+2] = 0, 0, 0
				}
			}
			s.art.m[artKey{url: url, px: backdropPixels, backdrop: true}] = &artEntry{bmp: ui.NewBitmap(img), palette: extractFlowPalette(img)}
		}
		tt := ui.NewTesterWith(func() {
			ui.Dynamic(func() { s.flowBackdrop([]media.Image{{URL: track.Get(), Width: 96}}, pageBackdrop, 0) })
		}, 48, 48, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: still}})
		defer tt.Close()
		red := func() uint8 { return tt.Image().RGBAAt(24, 1).R }
		white := red()
		if white < 220 {
			t.Fatalf("first cover: %d", white)
		}
		track.Set("b")
		tt.Frame()
		if still {
			if got := red(); got > 3 {
				t.Fatalf("reduced motion kept old cover: %d", got)
			}
			continue
		}
		if got := red(); got != white {
			t.Fatalf("first fade frame: %d, want %d", got, white)
		}
		tt.Advance(750 * time.Millisecond)
		if got := red(); tc.fps == 1 {
			if got != white {
				t.Fatalf("1 fps updated too soon: %d", got)
			}
		} else if got < 100 || got > 150 {
			t.Fatalf("midpoint: %d", got)
		}
		tt.Advance(750 * time.Millisecond)
		if got := red(); got > 3 || !s.backdrop.fadeAt.IsZero() {
			t.Fatalf("unfinished at 1.5s: %d", got)
		}
	}
}

// TestFollowArtworkPaletteIsNotStale checks that while a new cover's
// palette loads, or when it fails, the previous cover's palette is not
// taken for the new one.
func TestFollowArtworkPaletteIsNotStale(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = []byte{0x20, 0x60, 0xe0, 0xff}[i%4]
	}
	var cover bytes.Buffer
	if err := png.Encode(&cover, img); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/b.png":
			<-release
			w.Write(cover.Bytes())
		case "/gone.png":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Write(cover.Bytes())
		}
	}))
	t.Cleanup(srv.Close)
	s := newTestShell(t)
	s.svc.System.Artwork().HTTP = srv.Client()
	s.set.DynamicAccent = true
	play := func(path string) media.Track {
		tr := testTracks[0]
		tr.ID = "yt:" + path
		tr.Artwork = []media.Image{{URL: srv.URL + path, Width: 544, Height: 544}}
		s.p.PlayTracks([]media.Track{tr}, 0)
		s.settle(t, func(st player.State) bool {
			cur, ok := st.Current()
			return ok && cur.Track.ID == tr.ID && st.Playing
		})
		s.st = s.p.State()
		return tr
	}
	frame := func() {
		s.followArtwork()
		time.Sleep(5 * time.Millisecond)
		s.drain()
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !ok(); {
			if time.Now().After(deadline) {
				t.Fatalf("waiting for %s", what)
			}
			frame()
		}
	}

	a := play("/a.png")
	keyA := paletteKey(artworkURL(a.Artwork, 120), s.lk.dark)
	wait("the first cover's palette", func() bool { return s.artPaletteOK && s.artPaletteKey == keyA })

	// The next cover's palette is still loading: the first cover's palette
	// is not the new cover's.
	b := play("/b.png")
	frame()
	if !s.artPaletteOK || s.artPaletteKey != keyA {
		t.Fatalf("while the next palette loads the old one was dropped or replaced: ok %v key %q", s.artPaletteOK, s.artPaletteKey)
	}
	if amb := s.ambientOf(b.Artwork); amb.FromCover {
		t.Errorf("the previous cover's palette was used for the new cover while loading: %+v", amb)
	}
	unblock()
	keyB := paletteKey(artworkURL(b.Artwork, 120), s.lk.dark)
	wait("the second cover's palette", func() bool { return s.artPaletteOK && s.artPaletteKey == keyB })
	if amb := s.ambientOf(b.Artwork); !amb.FromCover {
		t.Errorf("the new cover's palette was not used once loaded: %+v", amb)
	}

	// A cover whose palette fails to load gets no palette of its own, not
	// the last cover's.
	c := play("/gone.png")
	keyC := paletteKey(artworkURL(c.Artwork, 120), s.lk.dark)
	wait("the missing cover to be asked for", func() bool { return s.artPaletteAsk == keyC })
	if amb := s.ambientOf(c.Artwork); amb.FromCover {
		t.Errorf("a cover whose palette failed used a stale palette: %+v", amb)
	}
}

func TestBackdropSkipsUnseenArtwork(t *testing.T) {
	s := newTestShell(t)
	s.set.CoverBackdrop = true
	s.navigate("/now-playing")
	const a, b, c = "https://covers.test/a", "https://covers.test/b", "https://covers.test/c"
	key := func(url string) artKey {
		return artKey{url: url, px: backdropPixels, backdrop: true, phosphor: s.art.phosphor}
	}
	white := solidWhiteCover(24)
	ready := &artEntry{bmp: ui.NewBitmap(white), palette: extractFlowPalette(white)}
	s.art.m[key(a)] = ready
	s.art.m[key(b)] = &artEntry{loading: true}
	s.art.m[key(c)] = &artEntry{loading: true}
	tt := ui.NewTester(func() {
		s.usePlayback(ui.Current())
		s.coverBackdrop()
	}, 120, 80)
	showCover := func(url string) {
		track := testTracks[0]
		track.Artwork = []media.Image{{URL: url, Width: 96, Height: 96}}
		s.st = player.State{Queue: []player.Item{{Track: track}}}
		if s.playback != nil {
			s.playback.Track.Set(playbackui.TrackSnapshot{Present: true, Track: track})
		}
		tt.Frame()
	}
	showCover(a)
	showCover(b)
	showCover(c)
	loaded := s.art.m[key(b)]
	loaded.loading = false
	loaded.bmp, loaded.palette = ready.bmp, ready.palette
	loaded.bump()
	tt.Frame()
	if s.backdrop.url != a {
		t.Fatalf("while C loads, fading from %q; B was skipped before it loaded", s.backdrop.url)
	}
	failed := s.art.m[key(c)]
	failed.loading = false
	failed.fails = 1
	failed.retryAt = time.Now().Add(time.Hour)
	failed.bump()
	defer failed.cancelRetry()
	tt.Frame()
	if s.backdrop.url != "" {
		t.Fatal("failed cover kept the old song's background")
	}
}

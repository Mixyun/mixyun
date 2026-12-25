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

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

func TestBackdropWashHasNoHorizontalSeams(t *testing.T) {
	s := &shell{}
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	white := style.Color{R: 255, G: 255, B: 255, A: 255}
	s.lk.bg = white
	s.set.CoverBackdropVeil = 0.5
	view := func() {
		// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Color{A: 255}))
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
func solidWhiteCover(n int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 255, 255, 255, 255
	}
	return img
}

// TestFadeBackdropFrames checks frame by frame that the previous cover
// starts at full opacity, fades through values between, and releases
// itself once done; and that less motion drops it at once without drawing
// it.
func TestFadeBackdropFrames(t *testing.T) {
	const prevURL = "https://covers.test/prev.jpg"
	tok := (&look{radius: 20, radiusSm: 10, scale: 1}).tokens()
	// The faded cover is white over a black ground: its grey level is the
	// opacity it is drawn at.
	opacity := func(tt *ui.Tester) float32 {
		return float32(tt.Image().RGBAAt(24, 24).R) / 255
	}
	newFaded := func(prefs ui.Preferences) (*shell, *ui.Tester) {
		s := &shell{art: newArtworks(func(func()) {}, nil)}
		s.backdrop.prevURL = prevURL
		key := artKey{url: prevURL, px: backdropPixels, backdrop: true}
		s.art.m[key] = &artEntry{bmp: ui.NewBitmap(solidWhiteCover(24)), size: 24 * 24 * 4}
		view := func() {
			// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Color{A: 255}))
			s.fadeBackdrop(prevURL, tok)
		}
		return s, ui.NewTesterWith(view, 48, 48, ui.TesterOptions{Preferences: prefs})
	}

	s, tt := newFaded(ui.Preferences{})
	if got := opacity(tt); got < 0.99 {
		t.Fatalf("the first frames draw the previous cover at opacity %.2f, want full", got)
	}
	if s.backdrop.prevURL != prevURL {
		t.Fatalf("the previous cover was released before it faded: %q", s.backdrop.prevURL)
	}
	sawMiddle := false
	for range 40 {
		tt.Advance(16 * time.Millisecond)
		if op := opacity(tt); op > 0.02 && op < 0.98 {
			sawMiddle = true
		}
	}
	if !sawMiddle {
		t.Errorf("the fade jumped from full to nothing without frames between: opacity %.2f", opacity(tt))
	}
	if s.backdrop.prevURL != "" {
		t.Errorf("the previous cover stayed after the fade: %q", s.backdrop.prevURL)
	}
	if got := opacity(tt); got > 0.01 {
		t.Errorf("opacity after the fade = %.2f, want 0", got)
	}

	// Less motion drops the previous cover at once, without drawing it.
	s, tt = newFaded(ui.Preferences{ReduceMotion: true})
	if s.backdrop.prevURL != "" {
		t.Errorf("with less motion the previous cover stayed: %q", s.backdrop.prevURL)
	}
	if got := opacity(tt); got != 0 {
		t.Errorf("with less motion the previous cover was drawn at opacity %.2f", got)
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
	ready := &artEntry{bmp: ui.NewBitmap(solidWhiteCover(24))}
	s.art.m[key(a)] = ready
	s.art.m[key(b)] = &artEntry{loading: true}
	s.art.m[key(c)] = &artEntry{loading: true}
	tt := ui.NewTester(s.coverBackdrop, 120, 80)
	showCover := func(url string) {
		track := testTracks[0]
		track.Artwork = []media.Image{{URL: url, Width: 96, Height: 96}}
		s.st = player.State{Queue: []player.Item{{Track: track}}}
		tt.Frame()
	}
	showCover(a)
	showCover(b)
	showCover(c)
	s.art.m[key(b)] = ready
	tt.Frame()
	if s.backdrop.url != a {
		t.Fatalf("while C loads, fading from %q; B was skipped before it loaded", s.backdrop.url)
	}
	s.art.m[key(c)] = &artEntry{fails: 1, retryAt: time.Now().Add(time.Hour)}
	tt.Frame()
	if s.backdrop.url != "" {
		t.Fatal("failed cover kept the old song's background")
	}
}

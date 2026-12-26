package main

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

type coverMap map[string]image.Image

func (m coverMap) Image(_ context.Context, rawURL string) (image.Image, error) {
	if img, ok := m[rawURL]; ok {
		return img, nil
	}
	return nil, errors.New("missing cover: " + rawURL)
}

func solidCover(w, h int, c color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// TestPhoneExportCoverUsesSaveCopy writes the cover PNG to a temporary file
// and hands it to Dialog.SaveCopy on phones instead of Dialog.Save (which
// shows no picker on phones), cleans up the temp file afterwards, and shows
// the clean filename in the confirmation toast rather than the content URI.
func TestPhoneExportCoverUsesSaveCopy(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true

	wasDialog := saveFileDialog
	saveFileDialog = func(mygo.SaveDialogOptions) (string, error) {
		t.Error("phone cover export called Dialog.Save instead of Dialog.SaveCopy")
		return "", nil
	}
	t.Cleanup(func() { saveFileDialog = wasDialog })

	type call struct {
		path, name string
		bounds     image.Rectangle
	}
	calls := make(chan call, 2)
	wasCopy := saveFileCopy
	var reply string
	saveFileCopy = func(path, name string) (string, error) {
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			return "", err
		}
		calls <- call{path: path, name: name, bounds: img.Bounds()}
		return reply, nil
	}
	t.Cleanup(func() { saveFileCopy = wasCopy })

	s := newTestShell(t)
	tr := testTracks[0]
	tr.Artwork = []media.Image{{URL: "https://covers.test/full.jpg", Width: 600, Height: 600}}
	s.art.src = coverMap{"https://covers.test/full.jpg": solidCover(64, 64, color.NRGBA{R: 20, G: 140, B: 220, A: 255})}
	album := media.Album{ID: "al-cover", Title: "Cover Test", Source: media.SourceYouTube, Tracks: []media.Track{tr}}
	s.loads["album:al-cover"] = &loaded[media.Album]{done: true, value: album}

	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/album/al-cover")

	// Saved via SAF content URI.
	reply = "content://com.android.externalstorage.documents/document/primary%3APictures%2Fcover.png"
	if err := tt.RightClick(tr.Title); err != nil {
		t.Fatal(err)
	}
	// A phone draws its menus in the window, not in the system's.
	if err := tt.Click(locales.PanelExportCover()); err != nil {
		t.Fatalf("%v: menu holds %q", err, tt.Menu())
	}
	var got call
	select {
	case got = <-calls:
	case <-time.After(5 * time.Second):
		t.Fatal("saveFileCopy was not called")
	}
	wantName := cardFileName(tr.ArtistNames() + " - " + tr.Title)
	if got.name != wantName {
		t.Errorf("saveFileCopy name = %q, want %q", got.name, wantName)
	}
	if got.bounds.Dx() != 64 || got.bounds.Dy() != 64 {
		t.Errorf("exported PNG bounds = %v, want 64x64", got.bounds)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(s.notes) == 0 && time.Now().Before(deadline) {
		s.drain()
		time.Sleep(10 * time.Millisecond)
	}
	if len(s.notes) != 1 || s.notes[0].Message != locales.ShareSaved(wantName) {
		t.Fatalf("notes = %+v, want %q", s.notes, locales.ShareSaved(wantName))
	}
	if _, err := os.Stat(got.path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("temp cover %q still exists after SaveCopy (err=%v)", got.path, err)
	}

	// Canceled: no toast and temp file removed.
	s.notes = nil
	reply = ""
	s.exportCover(tr)
	select {
	case got = <-calls:
	case <-time.After(5 * time.Second):
		t.Fatal("saveFileCopy was not called on cancel case")
	}
	time.Sleep(50 * time.Millisecond)
	s.drain()
	if len(s.notes) != 0 {
		t.Errorf("canceled export showed notes: %+v", s.notes)
	}
	if _, err := os.Stat(got.path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("temp cover %q still exists after cancel (err=%v)", got.path, err)
	}
}

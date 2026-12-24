package main

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/fzn0x/mixmusic/internal/remote"
)

func TestCoverInput(t *testing.T) {
	const raw = "https://example.com/art.png"
	track := trackFromRemote(remote.Track{Artwork: raw})
	if len(track.Artwork) != 1 || track.Artwork[0].URL != raw {
		t.Fatal("lost desktop cover")
	}
	for _, url := range []string{"file:///cover.png", "localart:secret", "https://127.0.0.1/art", "http://example.com/art"} {
		if coverLoader(nil)(t.Context(), url) != nil {
			t.Fatalf("accepted %q", url)
		}
	}
	for _, width := range []int{16, 4097} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, 8))); err != nil {
			t.Fatal(err)
		}
		if got := decodeCover(t.Context(), &buf); (got != nil) != (width == 16) {
			t.Fatalf("unexpected decoding result for width %d", width)
		}
	}
}

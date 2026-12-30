package pluginsources

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestProviderQRImage(t *testing.T) {
	r := New()
	defer registerTest(t, r, nil, nil)()
	source := media.PluginSource("kugou", "kugou")
	entry, err := r.entry(source)
	if err != nil {
		t.Fatal(err)
	}
	challenge := QRChallenge{Key: "test"}
	entry.auth.Start = func(context.Context) (QRChallenge, error) { return challenge, nil }
	encode := func(w, h int) []byte {
		img := image.NewGray(image.Rect(0, 0, w, h))
		img.SetGray(1, 2, color.Gray{Y: 255})
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	valid := encode(111, 111)
	challenge.PNG = valid
	qr, err := r.QRStart(t.Context(), source, entry.Generation)
	if err != nil || len(qr.Matrix) != 111 || qr.Matrix[2][1] || !qr.Matrix[1][2] {
		t.Fatalf("QR pixels or orientation lost: %v", err)
	}
	for _, raw := range [][]byte{valid[:40], encode(133, 133), encode(21, 22), make([]byte, 32769), valid} {
		challenge.PNG = raw
		if bytes.Equal(raw, valid) {
			challenge.URL = "https://music.kugou.com/login"
		}
		if _, err := r.QRStart(t.Context(), source, entry.Generation); err == nil {
			t.Fatal("accepted invalid or ambiguous image")
		}
	}
}

func TestScaledProviderQR(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 150, 150))
	for y := range 150 {
		for x := range 150 {
			i, j := x*29/150, y*29/150
			dark := i == 12 && j == 17
			for _, corner := range [][2]int{{0, 0}, {22, 0}, {0, 22}} {
				a, b := i-corner[0], j-corner[1]
				if d := min(a, b, 6-a, 6-b); d >= 0 {
					dark = d != 1
				}
			}
			if !dark {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	m := qrPixels(buf.Bytes())
	if len(m) != 29 || !m[17][12] || m[12][17] {
		t.Fatal("lost module or changed orientation")
	}
}

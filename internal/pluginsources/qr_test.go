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

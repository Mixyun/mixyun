package main

import (
	"bytes"
	"context"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	_ "golang.org/x/image/webp"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/tui"
)

// Only the local index may translate an artwork reference to a file.
// Online covers stay on the original public HTTPS host, including redirects.
func coverLoader(backend tui.Backend) func(context.Context, string) image.Image {
	return func(ctx context.Context, raw string) image.Image {
		if localfiles.IsArt(raw) {
			b, ok := backend.(*StandaloneBackend)
			if !ok {
				return nil
			}
			idx := b.getLocalFiles()
			if idx == nil {
				return nil
			}
			path, ok := idx.ArtFile(raw)
			if !ok {
				return nil
			}
			f, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer f.Close()
			return decodeCover(ctx, f)
		}
		u, err := url.Parse(raw)
		if err != nil {
			return nil
		}
		hosts := []string{strings.ToLower(u.Hostname())}
		address, err := pluginsources.ValidateAudioURL(raw, hosts)
		if err != nil {
			return nil
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return nil
		}
		client := pluginsources.DefaultAudioClient(hosts)
		defer client.CloseIdleConnections()
		res, err := client.Do(req)
		if err != nil {
			return nil
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil
		}
		return decodeCover(ctx, res.Body)
	}
}

func decodeCover(ctx context.Context, r io.Reader) image.Image {
	const maxBytes = 8 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil || len(data) > maxBytes || ctx.Err() != nil {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 9_000_000 {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return img
}

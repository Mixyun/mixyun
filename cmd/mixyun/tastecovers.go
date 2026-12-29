package main

import (
	"context"
	"image"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/taste"
)

// Unlike the ordinary cover loader, a cache miss must not start a request
// for each artist in a user's history.
type tasteCache struct{ store *artwork.Store }

func (c tasteCache) Image(_ context.Context, url string) (image.Image, error) {
	return c.store.CachedImage(url)
}

// One worker per visible map, with a bounded lifetime and no retry loop.
func (s *shell) tasteCovers(plot ui.Element, m *taste.Map, set func([]*ui.Bitmap)) {
	visible := plot.InView(ui.InViewOptions{})
	ui.Watch(visible.Get, func(on, _ bool) {
		if !on {
			set(nil)
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		covers := make([]*ui.Bitmap, min(taste.CoverStars, len(m.Stars)))
		var missing []int
		for i := range covers {
			for _, art := range m.Stars[i].Cover {
				if covers[i] = s.art.cached(art.URL, 96); covers[i] != nil {
					break
				}
			}
			if covers[i] == nil && len(m.Stars[i].Cover) > 0 {
				missing = append(missing, i)
			}
		}
		set(covers)
		if len(missing) == 0 {
			return
		}
		src := keptArt{s.localArt, tasteCache{s.svc.System.Artwork()}}
		phosphor := s.art.phosphor
		go func() {
			loaded := map[string]*ui.Bitmap{}
			for _, i := range missing {
				for _, art := range m.Stars[i].Cover {
					if ctx.Err() != nil {
						return
					}
					b, ok := loaded[art.URL]
					if !ok {
						if img, err := src.Image(ctx, art.URL); err == nil {
							img = scaleDown(img, 96)
							if phosphor {
								img = phosphorize(img)
							}
							b = ui.NewBitmap(img)
						}
						loaded[art.URL] = b
					}
					if b != nil {
						s.postUI(func() {
							if ctx.Err() == nil {
								covers[i] = b
								set(covers)
							}
						})
						break
					}
				}
			}
		}()
	})
}

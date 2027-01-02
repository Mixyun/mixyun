package main

import (
	"context"
	"errors"
	"image"
	"math/rand/v2"
	"net/url"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"github.com/mixyun/mixyun/internal/artwork"
)

const (
	// artBudget bounds the pixels of the artwork kept, in bytes: what shows
	// fits, and some of what showed.
	artBudget = 20 << 20
	// artFirstRetry is how long an image that couldn't load waits at
	// first, doubling with each failure up to artMaxRetry; an address that
	// gives no image waits artMissingRetry.
	artFirstRetry   = 2 * time.Second
	artMaxRetry     = 2 * time.Minute
	artMissingRetry = 30 * time.Minute
)

// artKey names the artwork at a size and its theme and backdrop variants.
type artKey struct {
	url      string
	px       int
	phosphor bool
	backdrop bool
}

type artEntry struct {
	// Only mounted, visible views hold a reference. One deadline is shared
	// by all consumers of a failed rendition, including other windows.
	refs     int
	rev      *ui.Signal[uint64]
	retry    *time.Timer
	palette  *flowPalette
	bmp      *ui.Bitmap
	size     int
	original bool // unscaled pixels can serve other buckets without resampling
	used     uint64
	// host is the address's host.
	host    string
	loading bool
	// fails counts the failures in a row, and retryAt is when the image
	// tries again; temporary is set when the last failure may pass, as
	// the network's does.
	fails     int
	retryAt   time.Time
	temporary bool
	notBefore time.Time
}

// artSource downloads the images, and keeps them: the app's
// artwork.Store, which both windows share.
type artSource interface {
	Image(ctx context.Context, rawURL string) (image.Image, error)
}

// Concurrent sizes and effects share the decoded source until the first
// rendition finishes. Only the finished bitmaps belong in the cache.
type artDecode struct {
	image func() (image.Image, error)
}

// artworks fetches the artwork the interface shows, scaled down to the
// sizes it shows it at, and keeps the most recently shown. An image that
// couldn't load tries again after a few seconds, then less often, and at
// once when another of its host loads (#73). Its maps belong to the main
// thread; images download and scale beside it.
type artworks struct {
	// update runs a function on the main thread, then redraws.
	update      func(func())
	src         artSource
	m           map[artKey]*artEntry
	decoding    map[string]*artDecode
	bytes       int
	clock       uint64
	evictQueued bool
	// phosphor tints the artwork as the theme asks.
	phosphor bool
	// failing are the hosts whose images failed, until one loads.
	failing map[string]bool
	// now is time.Now, and jitter picks a wait from half of d to d: tests
	// replace them.
	now    func() time.Time
	jitter func(d time.Duration) time.Duration
}

func newArtworks(update func(func()), src artSource) *artworks {
	return &artworks{
		update:   update,
		src:      src,
		m:        map[artKey]*artEntry{},
		decoding: make(map[string]*artDecode),
		failing:  map[string]bool{},
		now:      time.Now,
		jitter:   func(d time.Duration) time.Duration { return d/2 + rand.N(d/2+1) },
	}
}

// get returns the image at rawURL, scaled to about px pixels across, or nil
// while it loads, or when it can't. Unowned lookups don't pin pixels.
func (a *artworks) get(rawURL string, px int) *ui.Bitmap {
	return a.bitmap(artKey{url: rawURL, px: bucket(px), phosphor: a.phosphor})
}

// bitmap looks up a rendition in the shared artwork cache, or starts loading it.
func (a *artworks) bitmap(k artKey) *ui.Bitmap { return a.lookup(k, false) }

// cached reads already decoded pixels without starting a load or a retry.
func (a *artworks) cached(url string, px int) *ui.Bitmap {
	if url == "" {
		return nil
	}
	k := artKey{url: url, px: bucket(px), phosphor: a.phosphor}
	if e := a.m[k]; e != nil && e.bmp != nil {
		return e.bmp
	}
	if e := a.originalCover(k); e != nil {
		return e.bmp
	}
	return nil
}

// watch belongs inside a tracked view. Dynamic disposes its owner on
// visibility changes, replacement and unmount, even without another frame.
func (a *artworks) watch(url string, px int) *ui.Bitmap {
	return a.lookup(artKey{url: url, px: bucket(px), phosphor: a.phosphor}, true)
}

func (a *artworks) lookup(k artKey, mounted bool) *ui.Bitmap {
	if k.url == "" {
		return nil
	}
	a.clock++
	e, ok := a.m[k]
	if !ok || (e.bmp == nil && !e.loading) {
		if same := a.originalCover(k); same != nil {
			if ok {
				e.cancelRetry()
				delete(a.m, k)
				e.bump()
			}
			same.used = a.clock
			return a.observe(k, same, mounted)
		}
	}
	if !ok {
		e = &artEntry{}
		if u, err := url.Parse(k.url); err == nil {
			e.host = u.Hostname()
		}
		a.m[k] = e
	}
	e.used = a.clock
	switch now := a.now(); {
	case e.bmp != nil, e.loading:
	case now.Before(e.retryAt):
	default:
		e.cancelRetry()
		e.loading = true
		decode := a.decoding[k.url]
		if decode == nil {
			decode = &artDecode{image: sync.OnceValues(func() (image.Image, error) {
				return a.src.Image(context.Background(), k.url)
			})}
			a.decoding[k.url] = decode
		}
		go a.fetch(k, e, decode)
	}
	return a.observe(k, e, mounted)
}

func (a *artworks) observe(k artKey, e *artEntry, mounted bool) *ui.Bitmap {
	if !mounted {
		return e.bmp
	}
	if e.rev == nil {
		e.rev = ui.NewSignal(uint64(0))
	}
	e.rev.Get()
	e.refs++
	ui.OnCleanup(func() {
		e.refs--
		if e.refs == 0 {
			e.cancelRetry()
			// A Dynamic can immediately reattach the same entry. Wait until
			// this batch of cleanups and mounts has finished before eviction.
			if a.bytes > artBudget && !a.evictQueued {
				a.evictQueued = true
				a.update(func() {
					a.evictQueued = false
					a.evict()
				})
			}
		}
	})
	a.schedule(k, e)
	return e.bmp
}

func (e *artEntry) cancelRetry() {
	if e.retry != nil {
		e.retry.Stop()
		e.retry = nil
	}
}

func (a *artworks) schedule(k artKey, e *artEntry) {
	if e.refs == 0 || e.retry != nil || e.loading || e.bmp != nil || e.fails == 0 {
		return
	}
	// Timer callbacks only post to the UI thread. A canceled timer may
	// already have posted when a view changes or the host recovers.
	deadline := e.retryAt
	e.retry = time.AfterFunc(deadline.Sub(a.now()), func() {
		a.update(func() {
			if a.m[k] != e || e.refs == 0 || e.retry == nil || e.retryAt != deadline || e.loading {
				return
			}
			e.cancelRetry()
			a.bitmap(k)
		})
	})
}

var artBuckets = [...]int{64, 96, 128, 192, 256, 384, 512, 768, 1024}

// bucket rounds a size up to one of the few sizes images are kept at.
func bucket(px int) int {
	for _, b := range artBuckets {
		if px <= b {
			return b
		}
	}
	return artBuckets[len(artBuckets)-1]
}

func (a *artworks) fetch(k artKey, e *artEntry, decode *artDecode) {
	img, err := decode.image()
	var bmp *ui.Bitmap
	var palette *flowPalette
	var original bool
	if err == nil {
		img, original = renderCover(img, k)
		if blurred, ok := img.(*image.RGBA); k.backdrop && ok {
			palette = extractFlowPalette(blurred)
		}
		bmp = ui.NewBitmap(img)
	}
	a.update(func() {
		if a.decoding[k.url] == decode {
			delete(a.decoding, k.url)
		}
		e.loading = false
		if a.m[k] != e {
			return // dropped meanwhile
		}
		if err != nil {
			e.fails++
			now := a.now()
			e.retryAt = now.Add(a.retryIn(e.fails, err))
			var ae *artwork.Error
			e.temporary = !errors.As(err, &ae) || ae.Temporary
			e.notBefore = time.Time{}
			if ae != nil && ae.RetryAfter > 0 {
				e.notBefore = now.Add(ae.RetryAfter)
			}
			a.failing[e.host] = true
			a.schedule(k, e)
			e.bump()
			return
		}
		if original {
			if same := a.originalCover(k); same != nil {
				same.used = max(same.used, e.used)
				delete(a.m, k)
				e.bump()
				return
			}
			e.original = true
		}
		e.palette = palette
		w, h := bmp.Size()
		e.bmp, e.size, e.fails, e.retryAt = bmp, w*h*4, 0, time.Time{}
		a.bytes += e.size
		a.evict()
		e.bump()
		if a.failing[e.host] {
			// The host answers again: the images that failed as the
			// network did try again at once.
			delete(a.failing, e.host)
			for other, o := range a.m {
				if o.host == e.host && o.bmp == nil && !o.loading && o.temporary {
					o.cancelRetry()
					o.retryAt = o.notBefore
					a.schedule(other, o)
				}
			}
		}
	})
}

// retryIn is how long an image waits to load again after fails failures in
// a row, the last err: 1 to 2 seconds at first, doubling up to a minute or
// two, at least what the host asked for, and half an hour for an address
// that gives no image.
func (a *artworks) retryIn(fails int, err error) time.Duration {
	var ae *artwork.Error
	if errors.As(err, &ae) && !ae.Temporary {
		return artMissingRetry
	}
	d := artMaxRetry
	if fails < 8 {
		d = min(artFirstRetry<<(fails-1), artMaxRetry)
	}
	d = a.jitter(d)
	if ae != nil {
		d = max(d, ae.RetryAfter)
	}
	return d
}

// artColorWait is how long the accent waits to ask again for the colour
// of artwork whose image couldn't load with err: artColorRetry, at least
// what the host asked for, and half an hour, as a cover, for an address
// that gives no image.
func artColorWait(err error) time.Duration {
	var ae *artwork.Error
	switch {
	case !errors.As(err, &ae):
		return artColorRetry
	case !ae.Temporary:
		return artMissingRetry
	}
	return max(artColorRetry, ae.RetryAfter)
}

// renderCover reads the shared source without modifying its pixels.
func renderCover(src image.Image, k artKey) (image.Image, bool) {
	b := src.Bounds()
	original := !k.backdrop && max(b.Dx(), b.Dy()) <= k.px
	img := scaleDown(src, k.px)
	if k.phosphor {
		img = phosphorize(img)
	}
	if k.backdrop {
		img = blurBackdrop(img)
	}
	return img, original
}

// A source smaller than both requests produces identical pixels. Keep one
// bitmap (and GPU texture) even when two sizes finish loading together.
func (a *artworks) originalCover(k artKey) *artEntry {
	if k.backdrop {
		return nil
	}
	for _, px := range artBuckets {
		other := k
		other.px = px
		if other == k {
			continue
		}
		if e := a.m[other]; e != nil && e.original {
			w, h := e.bmp.Size()
			if max(w, h) <= k.px {
				return e
			}
		}
	}
	return nil
}

// CatmullRom's scratch buffer takes 32 bytes per output column per
// source row (about 9 MiB for 600px to 512px). Limit concurrent resizes
// across windows without serializing downloads or hits in the cache.
var artScales = make(chan struct{}, 2)

// scaleDown scales img so that its longer side is at most px.
func scaleDown(img image.Image, px int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= px && h <= px {
		return img
	}
	if w >= h {
		w, h = px, max(1, h*px/w)
	} else {
		w, h = max(1, w*px/h), px
	}
	artScales <- struct{}{}
	defer func() { <-artScales }()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// trim releases idle pixels, including in auxiliary windows that never
// run the main window's frame hook.
func (a *artworks) trim() {
	for k, e := range a.m {
		if e.refs == 0 && !e.loading && (e.bmp != nil || !a.now().Before(e.retryAt)) {
			a.bytes -= e.size
			delete(a.m, k)
		}
	}
}

// evict drops the images shown least recently, past the budget.
func (a *artworks) evict() {
	for a.bytes > artBudget {
		var oldest artKey
		var found bool
		var min uint64
		for k, e := range a.m {
			if e.refs == 0 && e.bmp != nil && (!found || e.used < min) {
				oldest, min, found = k, e.used, true
			}
		}
		if !found {
			return
		}
		a.bytes -= a.m[oldest].size
		delete(a.m, oldest)
	}
}

func (e *artEntry) bump() {
	if e.rev != nil {
		e.rev.Set(e.rev.Peek() + 1)
	}
}

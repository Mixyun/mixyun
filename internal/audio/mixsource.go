package audio

import (
	"context"
	"fmt"
	"io"
	"os"
)

// MixSource opens an independent cursor on a playing or preloaded track.
// Local files use ReadAt. A proxy exposes only bytes already received.
// Range-only providers may use a separate bounded reader when allowed.
func (e *Engine) MixSource(ctx context.Context, url string, tail, allowRanges bool) (io.ReadSeeker, func(), string, error) {
	e.mu.Lock()
	i := e.active
	if !tail {
		i = 1 - i
	}
	d := e.decks[i]
	e.mu.Unlock()
	if d == nil || d.url != url {
		return nil, nil, "", errUnsupported
	}
	d.mu.Lock()
	src := d.src
	ready := d.ready
	d.mu.Unlock()
	if src == nil || !ready {
		return nil, nil, "", io.ErrUnexpectedEOF
	}
	if f, ok := src.(interface {
		io.ReaderAt
		Stat() (os.FileInfo, error)
	}); ok {
		info, err := f.Stat()
		if err != nil {
			return nil, nil, "", err
		}
		reader := io.NewSectionReader(f, 0, info.Size())
		version := fmt.Sprintf("%d/%d", info.Size(), info.ModTime().UnixNano())
		if part, ok := src.(Ranged); ok {
			return mixPart{reader, part}, func() {}, version, nil
		}
		return reader, func() {}, version, nil
	}
	if b, ok := src.(interface{ Buffered() io.ReadSeeker }); ok {
		if r := b.Buffered(); r != nil {
			return &mixBuffered{ReadSeeker: r}, func() {}, d.cacheKey(), nil
		}
		return nil, nil, "", io.ErrUnexpectedEOF
	}
	if !allowRanges {
		return nil, nil, "", errUnsupported
	}
	r := &mixRanges{ctx: ctx, url: url, open: e.open, budget: 16 << 20}
	return r, r.close, "", nil
}

// A decoder can translate a hole in the buffer to a format or network
// error. Remember the cause so only a growing buffer is retried.
type mixBuffered struct {
	io.ReadSeeker
	missing bool
}

func (b *mixBuffered) Read(p []byte) (int, error) {
	n, err := b.ReadSeeker.Read(p)
	if err == io.ErrUnexpectedEOF {
		b.missing = true
	}
	return n, err
}

type mixPart struct {
	io.ReadSeeker
	Ranged
}

// Delay opening until a cache miss. Keep the analysis cursor separate
// from the playback cursor, including its cancellation and prefetch state.
type mixRanges struct {
	ctx    context.Context
	url    string
	open   Opener
	src    Source
	budget int
}

func (r *mixRanges) ensure() error {
	if r.src != nil {
		return nil
	}
	src, err := r.open(r.ctx, r.url, func() bool { return r.ctx.Err() != nil })
	if err != nil {
		return err
	}
	r.src = src
	return nil
}

func (r *mixRanges) Read(p []byte) (int, error) {
	if r.budget <= 0 {
		return 0, errUnsupported
	}
	if err := r.ensure(); err != nil {
		return 0, err
	}
	n, err := r.src.Read(p[:min(len(p), r.budget)])
	r.budget -= n
	return n, err
}

func (r *mixRanges) Seek(offset int64, whence int) (int64, error) {
	if err := r.ensure(); err != nil {
		return 0, err
	}
	return r.src.Seek(offset, whence)
}

func (r *mixRanges) close() {
	if r.src != nil {
		r.src.Close()
	}
}

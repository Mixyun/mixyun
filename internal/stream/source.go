package stream

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// jumpAhead is how far beyond the download a read waits for it: farther
// on, the download starts again there with a range request, as an audio
// element's does when it seeks.
const jumpAhead = 512 << 10

// sourceMemory is the largest stream normally buffered in Go.
const sourceMemory = chunkSize

var (
	// ErrInterrupted is returned by a Read that stopped waiting for bytes.
	ErrInterrupted = errors.New("stream: read interrupted")
	errClosed      = errors.New("stream: source closed")
	// errDropped stops a download the source no longer needs.
	errDropped = errors.New("stream: download dropped")
	// errLoad is why a download failed, when the proxy didn't say.
	errLoad = errors.New("the network failed while loading the audio")
)

// Source is the audio of a video as MixMusic's own player reads it: what
// the proxy serves at the video's path, from the cache or YouTube, which it
// downloads from the start in the background and buffers, so reading again
// and seeking back need no network. A read far beyond the download has it
// start again there. A track it downloads whole from its start goes to
// the cache, as one the page played to its end did.
type Source struct {
	p       *Proxy
	videoID string
	// path is what the source asks the proxy for: the video's Path, or its
	// SurroundPath.
	path        string
	ctx         context.Context
	cancel      context.CancelFunc
	interrupted func() bool

	mu   sync.Mutex
	cond *sync.Cond
	// spans are the ranges that came, in order, apart from one another.
	spans    []span
	cacheKey string // keep range reads on the same quality as the first answer
	stream   *Stream
	size     int64     // from the first answer, or -1
	dl       *download // the download under way, or nil
	err      error     // why a download failed
	closed   bool
	pos      int64
	// Once file is set, spans index offsets in it and no longer own bytes.
	file       *os.File
	buffered   int64
	spoolTried bool
	bufferErr  error

	// first is the download from the start, which goes on beside dl once
	// whole is set and a read far ahead started dl (KeepWhole).
	first *download
	whole bool

	// local is set when the last download's audio came from this
	// computer: from what is kept, as a download, or from the cache.
	local bool
}

// span is a received range of the audio. data holds it until it moves to disk.
type span struct {
	off   int64
	limit int64
	data  []byte
}

func (s span) end() int64 {
	if s.data != nil {
		return s.off + int64(len(s.data))
	}
	return s.limit
}

// download is a request of the audio from start; at is where its next
// bytes go.
type download struct {
	start, at int64
	cancel    context.CancelFunc
}

// Open starts downloading the audio of a video, and returns once the proxy
// answered: with why it couldn't, in plain words, as Failure tells. A Read
// waiting for bytes returns ErrInterrupted when interrupted, if not nil,
// returns true; Wake makes such a Read check it again.
func (p *Proxy) Open(ctx context.Context, videoID string, interrupted func() bool) (*Source, error) {
	return p.open(ctx, videoID, Path(videoID), interrupted)
}

// OpenSurround is Open for a video's 5.1 surround audio, which it fails
// with why when YouTube has none of the video.
func (p *Proxy) OpenSurround(ctx context.Context, videoID string, interrupted func() bool) (*Source, error) {
	return p.open(ctx, videoID, SurroundPath(videoID), interrupted)
}

func (p *Proxy) open(ctx context.Context, videoID, path string, interrupted func() bool) (*Source, error) {
	ctx, cancel := context.WithCancel(ctx)
	s := &Source{p: p, videoID: videoID, path: path, ctx: ctx, cancel: cancel, interrupted: interrupted, size: -1}
	s.cond = sync.NewCond(&s.mu)
	s.mu.Lock()
	w, served := s.fetch(0)
	s.mu.Unlock()
	<-w.ready
	if w.status >= 400 {
		// The proxy says why once it returned.
		<-served
		s.Close()
		if why := p.Failure(videoID); why != "" {
			return nil, errors.New(why)
		}
		return nil, errLoad
	}
	return s, nil
}

// fetch starts downloading from off, in place of the download under way:
// beside it, when it is the download from the start the source keeps
// whole. Its caller holds mu.
func (s *Source) fetch(off int64) (*sourceWriter, chan struct{}) {
	switch d := s.dl; {
	case d == nil:
	case s.whole && s.first == nil && d.start == 0 && off > 0:
		s.first = d
	default:
		d.cancel()
	}
	ctx, cancel := context.WithCancel(s.ctx)
	d := &download{start: off, at: off, cancel: cancel}
	s.dl = d
	w := &sourceWriter{s: s, d: d, header: http.Header{}, ready: make(chan struct{}), cacheKey: s.cacheKey, stream: s.stream}
	served := make(chan struct{})
	go func() {
		defer close(served)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.path, nil)
		if err == nil {
			if off > 0 {
				req.Header.Set("Range", "bytes="+strconv.FormatInt(off, 10)+"-")
			}
			s.p.ServeHTTP(w, req)
		}
		w.answer(http.StatusBadGateway) // when nothing was written
		s.finish(d)
	}()
	return w, served
}

// finish takes in the end of a download: one that stopped before the end
// of the audio, unless the rest came already, failed.
func (s *Source) finish(d *download) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.first == d {
		// What it brought is kept; another serves the reads.
		s.first = nil
		return
	}
	if s.dl != d {
		return // closed, or another took over
	}
	s.dl = nil
	if s.size < 0 || s.reach(d.at) != s.size {
		if why := s.p.Failure(s.videoID); why != "" {
			s.err = errors.New(why)
		} else {
			s.err = errLoad
		}
	}
	s.cond.Broadcast()
}

// put keeps b, the bytes from off, with those that came: what it holds
// already is dropped.
func (s *Source) put(off int64, b []byte) {
	if len(b) == 0 || s.bufferErr != nil {
		return
	}
	end := off + int64(len(b))
	if !s.spoolTried && max(s.size, s.buffered+int64(len(b))) > sourceMemory {
		s.spoolTried = true
		s.spill()
	}
	// The first span that ends at off or after.
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].end() >= off })
	insert := i == len(s.spans) || s.spans[i].off > off
	sp := span{off: off, limit: off}
	j := i
	if !insert {
		j++
		sp = s.spans[i]
	}
	if end <= sp.end() {
		return
	}
	start := sp.end()
	b = b[start-off:]
	if s.file != nil {
		if _, err := s.file.WriteAt(b, start); err != nil {
			// A full disk can refuse a write while the existing audio is
			// still readable. Continue in memory in that case.
			if restoreErr := s.restoreBuffer(); restoreErr != nil {
				s.bufferErr = errors.Join(err, restoreErr)
				return
			}
			if !insert {
				sp = s.spans[i]
			}
		}
	}
	if s.file == nil {
		sp.data = append(sp.data, b...)
	}
	sp.limit = end
	if !s.spoolTried {
		s.buffered += int64(len(b))
	}
	// Merge any later spans this write reached. Their tail already lives at
	// the right offset in the file.
	for j < len(s.spans) && s.spans[j].off <= sp.end() {
		if next := s.spans[j]; next.end() > sp.end() {
			if s.file == nil {
				sp.data = append(sp.data, next.data[sp.end()-next.off:]...)
			}
			sp.limit = next.end()
		}
		j++
	}
	if insert && i == j {
		s.spans = slices.Insert(s.spans, i, sp)
	} else {
		s.spans[i] = sp
		s.spans = slices.Delete(s.spans, i+1, j)
	}
}

// spill keeps the existing in-memory buffer if temporary storage cannot
// be opened or written. A successful spill releases those byte slices.
func (s *Source) spill() {
	var dir string
	if s.p != nil && s.p.Cache != nil {
		// Write a playback file only for streams the audio cache can hold.
		if limit := s.p.Cache.limitBytes(); limit <= 0 || s.size > limit {
			return
		}
		if os.MkdirAll(s.p.Cache.Dir, 0o755) == nil {
			dir = s.p.Cache.Dir
		}
	}
	f, err := openSourceBuffer(dir)
	if err != nil && dir != "" {
		f, err = openSourceBuffer("")
	}
	if err != nil {
		return
	}
	for _, sp := range s.spans {
		if _, err := f.WriteAt(sp.data, sp.off); err != nil {
			f.Close()
			return
		}
	}
	s.file = f
	for i := range s.spans {
		sp := &s.spans[i]
		sp.limit = sp.end()
		sp.data = nil
	}
}

func (s *Source) restoreBuffer() error {
	spans := slices.Clone(s.spans)
	for i := range spans {
		sp := &spans[i]
		sp.data = make([]byte, sp.limit-sp.off)
		if _, err := s.file.ReadAt(sp.data, sp.off); err != nil {
			return err
		}
	}
	s.file.Close()
	s.file = nil
	s.spans = spans
	return nil
}

// reach returns where the bytes that came from off end: off itself when
// the byte at off hasn't come.
func (s *Source) reach(off int64) int64 {
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].end() > off })
	if i < len(s.spans) && s.spans[i].off <= off {
		return s.spans[i].end()
	}
	return off
}

// Buffered returns an independent cursor. Its reads never seek the
// decoder, wait for a download, or issue a range request.
func (s *Source) Buffered() io.ReadSeeker {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.size <= 0 || s.closed {
		return nil
	}
	return io.NewSectionReader(bufferedAudio{s}, 0, s.size)
}

type bufferedAudio struct{ s *Source }

func (b bufferedAudio) ReadAt(p []byte, off int64) (int, error) {
	s := b.s
	s.mu.Lock()
	defer s.mu.Unlock()
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].end() > off })
	if i == len(s.spans) || s.spans[i].off > off {
		return 0, io.ErrUnexpectedEOF
	}
	sp := s.spans[i]
	n := min(int64(len(p)), sp.end()-off)
	if s.file != nil {
		if got, err := s.file.ReadAt(p[:n], off); err != nil {
			return got, err
		}
	} else {
		copy(p[:n], sp.data[off-sp.off:])
	}
	if n < int64(len(p)) {
		return int(n), io.ErrUnexpectedEOF
	}
	return int(n), nil
}

// Read reads the audio, waiting for bytes that haven't come yet.
func (s *Source) Read(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		if s.closed {
			return 0, errClosed
		}
		if s.size >= 0 && s.pos >= s.size {
			return 0, io.EOF
		}
		if s.bufferErr != nil {
			return 0, s.bufferErr
		}
		i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].end() > s.pos })
		if i < len(s.spans) && s.spans[i].off <= s.pos {
			sp := s.spans[i]
			var n int
			var err error
			if s.file == nil {
				n = copy(b, sp.data[s.pos-sp.off:])
			} else {
				n, err = s.file.ReadAt(b[:min(int64(len(b)), sp.end()-s.pos)], s.pos)
				if err != nil {
					s.bufferErr = err
				}
			}
			s.pos += int64(n)
			return n, err
		}
		if s.err != nil {
			return 0, s.err
		}
		if s.interrupted != nil && s.interrupted() {
			return 0, ErrInterrupted
		}
		// The download goes on to pos unless it ended, or is past it or far
		// from it; one asked for pos, which may send the audio from its
		// start, goes on.
		if d := s.dl; d == nil || (d.start != s.pos && (d.at > s.pos || s.pos-d.at > jumpAhead)) {
			s.fetch(s.pos)
		}
		s.cond.Wait()
	}
}

// Seek moves where Read reads.
func (s *Source) Seek(offset int64, whence int) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += s.pos
	case io.SeekEnd:
		if s.size < 0 {
			return 0, errors.New("stream: the size is unknown")
		}
		offset += s.size
	default:
		return 0, errors.New("stream: invalid whence")
	}
	if offset < 0 {
		return 0, errors.New("stream: negative position")
	}
	s.pos = offset
	return offset, nil
}

// KeepWhole has the source download its audio from the start to its end
// from now on, as audio.Whole asks: a read far ahead starts a download
// there beside it, rather than in its place, so that the track goes to
// the cache as one played through does. The engine asks it of a track it
// passes over parts of (#548).
func (s *Source) KeepWhole() {
	s.mu.Lock()
	s.whole = true
	s.mu.Unlock()
}

// Wake makes a Read that waits check its interrupted function again.
func (s *Source) Wake() {
	s.mu.Lock()
	s.cond.Broadcast()
	s.mu.Unlock()
}

// Close stops the download.
func (s *Source) Close() error {
	s.cancel()
	s.mu.Lock()
	s.closed = true
	s.dl, s.first = nil, nil
	f := s.file
	s.file, s.spans = nil, nil
	s.cond.Broadcast()
	s.mu.Unlock()
	if f != nil {
		return f.Close()
	}
	return nil
}

// sourceWriter is the response the proxy writes a download to.
type sourceWriter struct {
	cacheKey string
	stream   *Stream
	s        *Source
	d        *download
	header   http.Header
	status   int
	once     sync.Once
	ready    chan struct{}

	// here is set while the proxy serves the download from this
	// computer, as fromHere does.
	here bool
}

func (w *sourceWriter) Header() http.Header { return w.header }

func (w *sourceWriter) WriteHeader(status int) { w.answer(status) }

// answer takes the proxy's status, once, and where its bytes start: the
// whole audio may come for a range.
func (w *sourceWriter) answer(status int) {
	w.once.Do(func() {
		w.status = status
		s := w.s
		s.mu.Lock()
		switch status {
		case http.StatusOK:
			w.d.at = 0
			if n, err := strconv.ParseInt(w.header.Get("Content-Length"), 10, 64); err == nil && s.size < 0 {
				s.size = n
			}
		case http.StatusPartialContent:
			if from, size, ok := contentRange(w.header.Get("Content-Range")); ok {
				w.d.at = from
				if s.size < 0 {
					s.size = size
				}
			}
		}
		if s.dl == w.d && (status == http.StatusOK || status == http.StatusPartialContent) {
			s.local = w.here
			s.cacheKey = w.cacheKey
			s.stream = w.stream
		}
		s.mu.Unlock()
		close(w.ready)
	})
}

// fromHere has serve answer w from audio on this computer, as a download
// or the cache, and reports whether it had it: a Source the proxy answers
// learns so before the first of its bytes.
func fromHere(w http.ResponseWriter, serve func() bool) bool {
	sw, ok := w.(*sourceWriter)
	if ok {
		sw.here = true
	}
	served := serve()
	if ok && !served {
		sw.here = false
	}
	return served
}

// CacheKey identifies the representation opened by the decoder, even
// after the preferred quality or network state has changed.
func (s *Source) CacheKey() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cacheKey
}

// Local reports whether a read failure is local, as audio.Local: audio
// from a download or the cache, or a temporary playback file that failed.
func (s *Source) Local() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.local || s.bufferErr != nil
}

func (w *sourceWriter) Write(b []byte) (int, error) {
	w.answer(http.StatusOK)
	s, d := w.s, w.d
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.first == d
	if s.dl != d && !kept {
		return 0, errDropped // closed, or another took over: the proxy stops
	}
	if w.status != http.StatusOK && w.status != http.StatusPartialContent {
		return len(b), nil // the text of an error
	}
	s.put(d.at, b)
	s.cond.Broadcast()
	if s.bufferErr != nil {
		return 0, s.bufferErr
	}
	d.at += int64(len(b))
	if !kept && d.at < s.size && s.reach(d.at) == s.size {
		return len(b), errDropped // the rest came already
	}
	return len(b), nil
}

func (w *sourceWriter) Flush() {}

// contentRange reads the first byte and the size of a Content-Range, as
// "bytes 100-199/1000".
func contentRange(h string) (from, size int64, ok bool) {
	spec, found := strings.CutPrefix(h, "bytes ")
	first, rest, found2 := strings.Cut(spec, "-")
	_, total, found3 := strings.Cut(rest, "/")
	from, err1 := strconv.ParseInt(first, 10, 64)
	size, err2 := strconv.ParseInt(total, 10, 64)
	return from, size, found && found2 && found3 && err1 == nil && err2 == nil
}

package audio

// A loop captures one pass from the decoder. The decoder can keep filling
// the ring with the music following it. Only the render thread touches this
// buffer. WSOLA sees a monotonic input cursor, the UI sees track time.
type loopBuffer struct {
	pcm                                 []float32
	base, from, length, extra, repeated int64
}

func newLoop(n int64, ch int, passes int) *loopBuffer {
	return &loopBuffer{pcm: make([]float32, n*int64(ch)), length: n, extra: n * int64(passes-1)}
}

func (r *ring) virtualRead() int64 {
	n := r.read.Load()
	if r.loop != nil {
		n += r.loop.base + r.loop.repeated
	}
	return n
}

func (r *ring) virtualWrite() int64 {
	n := r.write.Load()
	if l := r.loop; l != nil {
		if n >= l.from+l.length {
			n += l.extra
		}
		n += l.base
	}
	return n
}

func (r *ring) ended() bool {
	return r.done.Load() && (r.loop == nil || r.loop.repeated == r.loop.extra || r.write.Load() < r.loop.from+r.loop.length)
}

func (r *ring) trackFrame(pos int64) int64 {
	l := r.loop
	if l == nil {
		return pos
	}
	pos -= l.base
	if pos < l.from {
		return pos
	}
	if pos >= l.from+l.length+l.extra {
		return pos - l.extra
	}
	return l.from + (pos-l.from)%l.length
}

func (l *loopBuffer) read(r *ring, dst []float32) int {
	ch := r.channels
	got := 0
	for len(dst) > 0 {
		pos := r.read.Load() - l.from
		if l.repeated == l.extra {
			return got + r.take(dst)
		}
		if pos < l.length {
			want := min(int64(len(dst)/ch), l.length-pos)
			n := r.take(dst[:int(want)*ch])
			if n == 0 {
				break
			}
			copy(l.pcm[int(pos)*ch:], dst[:n*ch])
			dst = dst[n*ch:]
			got += n
			continue
		}
		offset := l.repeated % l.length
		n := min(int64(len(dst)/ch), l.length-offset)
		samples := int(n) * ch
		copy(dst[:samples], l.pcm[int(offset)*ch:])
		// Ease the restart from the last sample over 10 ms without shortening
		// the bar on every pass.
		for i := int64(0); i < n && offset+i < Rate/100; i++ {
			w := float32(offset+i) / (Rate / 100)
			for c, v := range l.pcm[len(l.pcm)-ch:] {
				j := int(i)*ch + c
				dst[j] = v + (dst[j]-v)*w
			}
		}
		dst = dst[samples:]
		got += int(n)
		l.repeated += n
		if l.repeated == l.extra {
			l.pcm = nil
		}
	}
	return got
}

// pitchReader changes the outgoing pitch by fractional resampling after
// time stretching. The inverse speed factor keeps its beat clock intact.
type pitchReader struct {
	target, phase float64
	buf           [maxChannels * (2*quantum + 2)]float32
	have          int
}

func (p *pitchReader) read(d *deck, r *ring, dst []float32, ratio float64) int {
	ch := r.channels
	need := int(p.phase+ratio*quantum) + 2
	p.have += d.stretch.read(r, p.buf[p.have*ch:need*ch], clampSpeed(d.rate()/ratio))
	n := 0
	for n < quantum && int(p.phase)+1 < p.have {
		base := int(p.phase)
		w := float32(p.phase - float64(base))
		for c := range ch {
			j := base*ch + c
			dst[n*ch+c] = p.buf[j] + w*(p.buf[j+ch]-p.buf[j])
		}
		n++
		p.phase += ratio
	}
	used := min(p.have, int(p.phase))
	p.phase -= float64(used)
	copy(p.buf[:], p.buf[used*ch:p.have*ch])
	p.have -= used
	return n
}

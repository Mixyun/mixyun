package audio

import (
	"context"
	"io"
	"math"
	"time"
)

// FileAnalysis measures decoded samples at the file's own rate. The columns
// cover consecutive intervals of FramesPerColumn (the last may be shorter).
// Spectrum values are peak bin levels, from 0 (-100 dBFS or below) to 255
// (0 dBFS), low frequencies first. Wave holds the extrema of each channel.
type FileAnalysis struct {
	Format                                     Format
	Frames, FramesPerColumn                    int64
	Columns                                    []AnalysisColumn
	PeakDB, RMSDB, IntegratedLUFS, Correlation float64
	HasLoudness, HasCorrelation                bool
	CutoffHz                                   int
	LowByteZero                                bool
}

const (
	analysisFFT   = 2048
	analysisHop   = analysisFFT / 2
	analysisWidth = 2048
	SpectrumBands = analysisFFT / 4
)

type AnalysisColumn struct {
	Spectrum [SpectrumBands]byte
	Wave     [8]struct{ Min, Max float32 }
}

// AnalyseFile reads the file from its start, or the requested CUE interval
// (end zero means EOF). It never opens an output or changes a playing deck.
func AnalyseFile(ctx context.Context, src io.ReadSeeker, start, end time.Duration) (*FileAnalysis, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if start < 0 || end < 0 || end != 0 && end <= start {
		return nil, errUnsupported
	}
	src = scanReader{src, ctx}
	kind, err := sniff(src)
	if err != nil {
		return nil, err
	}
	if kind == mp3File {
		return scanMP3(ctx, src, start, end)
	}
	tr, tm, err := openTrackKind(src, kind, nil)
	if err != nil {
		return nil, err
	}
	f := describe(tr)
	if tm.live || f.SampleRate <= 0 {
		return nil, errUnsupported
	}
	stride := tr.channels()
	if p, ok := tr.(*pcmTrack); ok {
		stride = p.in
	}
	if f.Channels == 0 {
		f.Channels = stride
	}
	if f.Channels > stride || f.Channels < 1 || stride > 8 {
		return nil, errUnsupported
	}
	rate := int64(f.SampleRate)
	first := framesAt(start+tm.delay, rate)
	limit := int64(math.MaxInt64)
	if end != 0 {
		limit = framesAt(end+tm.delay, rate)
	}
	if err := tr.seek(start); err != nil {
		return nil, err
	}
	a := newFileMeter(f)
	var next int64
	initial := true
	for next < limit {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p, err := nativePacket(tr)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if initial {
			next = p.at
			initial = false
		}
		lo, hi := max(int64(p.from), first-next), min(int64(p.to), limit-next)
		if lo < hi {
			a.write(p.pcm[lo*int64(stride):hi*int64(stride)], stride)
		}
		next += int64(len(p.pcm) / stride)
	}
	if a.Frames == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	return a.finish(), nil
}

// MP3 readers may scan the entire file before returning their first packet.
type scanReader struct {
	io.ReadSeeker
	ctx context.Context
}

func (r scanReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.ReadSeeker.Read(p)
}

// Keep the original channel layout too. The Opus decoders already run at
// their native 48 kHz and account for the final packet's discard padding.
func nativePacket(tr track) (decoded, error) {
	switch t := tr.(type) {
	case *pcmTrack:
		pcm, err := t.codec.read()
		return decoded{pcm: pcm, at: t.next, to: len(pcm) / t.in}, err
	case *mp4Track:
		if err := t.read(); err != nil {
			return decoded{}, err
		}
		n, err := t.decodeFrame()
		if err != nil {
			return decoded{}, err
		}
		return decoded{pcm: t.frame[:n*int64(t.ch)], at: framesAt(t.p.Time, t.rate), to: int(n)}, nil
	default:
		if err := tr.read(); err != nil {
			return decoded{}, err
		}
		return tr.decode()
	}
}

type fileMeter struct {
	*FileAnalysis
	buf         [8][analysisFFT]float32
	filled      int
	fft         spectrumFFT
	energy      [analysisHop]float64
	sum         [8]float64
	peak, cross float64
	loud        *integratedMeter
	// Smallest power that could raise each quantized display level.
	nextLevel [256]float64
}

func newFileMeter(f Format) *fileMeter {
	a := &fileMeter{FileAnalysis: &FileAnalysis{
		Format: f, FramesPerColumn: analysisHop,
		Columns:     make([]AnalysisColumn, 0, analysisWidth),
		LowByteZero: f.BitDepth == 24 && !f.Float,
	}}
	a.fft.init()
	for i := range a.nextLevel {
		a.nextLevel[i] = math.Pow(10, (float64(i)+0.5-255)/25.5)
	}
	if f.Channels <= 2 && f.SampleRate >= 8000 {
		a.loud = newIntegratedMeter(f.SampleRate, f.Channels)
	}
	return a
}

// Merge keeps the peaks across both intervals, for file compaction and display.
func (c *AnalysisColumn) Merge(d *AnalysisColumn) {
	for k, v := range d.Spectrum {
		c.Spectrum[k] = max(c.Spectrum[k], v)
	}
	for k, v := range d.Wave {
		c.Wave[k].Min = min(c.Wave[k].Min, v.Min)
		c.Wave[k].Max = max(c.Wave[k].Max, v.Max)
	}
}

// Compact adjacent time intervals in pairs as the file grows. This bounds
// memory even when the container has no duration or reports a wrong one.
func (a *fileMeter) column() *AnalysisColumn {
	i := a.Frames / a.FramesPerColumn
	if i == analysisWidth {
		for j := range analysisWidth / 2 {
			c, d := &a.Columns[j], &a.Columns[2*j+1]
			*c = a.Columns[2*j]
			c.Merge(d)
		}
		a.Columns = a.Columns[:analysisWidth/2]
		a.FramesPerColumn *= 2
		i /= 2
	}
	if i == int64(len(a.Columns)) {
		a.Columns = append(a.Columns, AnalysisColumn{})
	}
	return &a.Columns[i]
}

func (a *fileMeter) write(pcm []float32, stride int) {
	ch := a.Format.Channels
	for len(pcm) > 0 {
		col := a.column()
		n := min(analysisFFT-a.filled, len(pcm)/stride, int(a.FramesPerColumn-a.Frames%a.FramesPerColumn))
		block := pcm[:n*stride]
		for c := range ch {
			w := &col.Wave[c]
			if a.Frames%a.FramesPerColumn == 0 {
				w.Min, w.Max = block[c], block[c]
			}
			for i := range n {
				v := block[i*stride+c]
				w.Min = min(w.Min, v)
				w.Max = max(w.Max, v)
				a.buf[c][a.filled+i] = v
				a.sum[c] += float64(v) * float64(v)
				if a.LowByteZero && v*32768 != float32(int32(v*32768)) {
					a.LowByteZero = false
				}
			}
			a.peak = max(a.peak, math.Abs(float64(w.Min)), math.Abs(float64(w.Max)))
		}
		if ch == 2 {
			for i := 0; i < len(block); i += stride {
				a.cross += float64(block[i]) * float64(block[i+1])
			}
		}
		if a.loud != nil {
			a.loud.write(block, stride)
		}
		a.filled += n
		a.Frames += int64(n)
		pcm = pcm[len(block):]
		if a.filled == analysisFFT {
			a.spectrum(false)
			for c := range ch {
				copy(a.buf[c][:], a.buf[c][analysisHop:])
			}
			a.filled = analysisHop
		}
	}
}

func (a *fileMeter) spectrum(padded bool) {
	var power [analysisHop]float64
	for c := 0; c < a.Format.Channels; c += 2 {
		a.fft.add(&power, &a.buf[c], &a.buf[c+1])
	}
	// Assign the window to its centre. For a short tail, use the final column.
	x := min(int64(len(a.Columns)-1), max(0, a.Frames-int64(a.filled)+analysisHop)/a.FramesPerColumn)
	col := &a.Columns[x]
	for i := range SpectrumBands {
		p := max(power[2*i], power[2*i+1])
		if p >= a.nextLevel[col.Spectrum[i]] {
			col.Spectrum[i] = byte(min(255, 255+25.5*math.Log10(p)+0.5))
		}
	}
	if !padded {
		for i, p := range power {
			a.energy[i] += p
		}
	}
}

func (a *fileMeter) finish() *FileAnalysis {
	if a.filled > analysisHop || a.Frames <= analysisHop {
		for c := range a.Format.Channels {
			clear(a.buf[c][a.filled:])
		}
		a.spectrum(true)
	}
	if len(a.Columns) > 1 && a.FramesPerColumn == analysisHop {
		a.Columns[0].Spectrum = a.Columns[1].Spectrum
	}
	rate := int64(a.Format.SampleRate)
	a.Format.Duration = time.Duration(a.Frames/rate)*time.Second + durationAt(a.Frames%rate, rate)
	a.PeakDB = 20 * math.Log10(a.peak)
	var total float64
	for _, v := range a.sum {
		total += v
	}
	a.RMSDB = 10 * math.Log10(total/float64(a.Frames)/float64(a.Format.Channels))
	if a.Format.Channels == 2 && a.sum[0] > 0 && a.sum[1] > 0 {
		a.HasCorrelation = true
		a.Correlation = max(-1, min(1, a.cross/math.Sqrt(a.sum[0]*a.sum[1])))
	}
	if a.loud != nil {
		a.IntegratedLUFS, a.HasLoudness = a.loud.result()
	}
	a.LowByteZero = a.LowByteZero && a.peak > 0 && a.Frames >= rate
	if a.Frames >= rate {
		a.CutoffHz = highCutoff(a.energy, a.Format.SampleRate)
	}
	return a.FileAnalysis
}

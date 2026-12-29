package audio

import (
	"context"
	"io"
	"math"
	"time"
)

// MixPoints describes one edge of a recording. Downbeat is an anchor for
// the four-beat grid, in track time even when the scan started mid-song.
type MixPoints struct {
	Length, First, Last, Downbeat time.Duration
	BPM, Confidence               float64
	Key                           int // 0..11 major, 12..23 minor, C first
	KeyConfidence                 float64
}

// Valid bounds data read back from the on-disk cache before grid arithmetic.
func (p MixPoints) Valid() bool {
	return p.Length >= 45*time.Second && p.Length <= 24*time.Hour &&
		p.First >= 0 && p.First <= p.Last && p.Last <= p.Length &&
		p.Downbeat >= -time.Second && p.Downbeat <= p.Length &&
		p.Confidence >= 0 && p.Confidence <= 1 && (p.Confidence == 0 || p.BPM >= 40 && p.BPM <= 220) &&
		p.Key >= 0 && p.Key < 24 && p.KeyConfidence >= 0 && p.KeyConfidence <= 1
}

const envelopeStep = 5 * time.Millisecond

// MeasureMix reads at most the opening 45 or final 70 seconds. Only the
// envelope, one decimated FFT window and the pitch-class totals survive a packet.
func MeasureMix(ctx context.Context, src io.ReadSeeker, tail bool) (MixPoints, error) {
	points, err := measureEdge(ctx, src, tail)
	if b, ok := src.(*mixBuffered); ok && err != nil && b.missing {
		return MixPoints{}, io.ErrUnexpectedEOF
	}
	return points, err
}

func measureEdge(ctx context.Context, src io.ReadSeeker, tail bool) (MixPoints, error) {
	s, err := OpenStretches(scanReader{src, ctx})
	if err != nil {
		return MixPoints{}, err
	}
	if part, ok := src.(Ranged); ok {
		start, end := part.Range()
		s.tr, s.tm = ranged(s.tr, s.tm, start, end)
	}
	length := s.Length()
	if length < 45*time.Second || length > 24*time.Hour {
		return MixPoints{}, errUnsupported
	}
	from, to := time.Duration(0), 45*time.Second
	if tail {
		from, to = max(0, length-70*time.Second), length
	}
	var meter mixMeter
	meter.fft.init()
	if err := s.Read(from, to, meter.write); err != nil {
		return MixPoints{}, err
	}
	if err := ctx.Err(); err != nil {
		return MixPoints{}, err
	}
	if time.Duration(len(meter.energy))*envelopeStep+100*time.Millisecond < to-from {
		return MixPoints{}, io.ErrUnexpectedEOF
	}
	return meter.points(length, from, to), nil
}

type mixMeter struct {
	energy []float64
	sum    float64
	count  int
	fft    spectrumFFT
	window [analysisFFT]float32
	chroma [12]float64
}

func (m *mixMeter) write(samples []float32) {
	// Average eight samples per FFT input for 2.93 Hz bins at 6 kHz.
	const stride = 8
	for _, v := range samples {
		i := m.count / stride % analysisFFT
		m.window[i] += v / stride
		m.sum += float64(v) * float64(v)
		m.count++
		if m.count%(Rate/200) == 0 {
			m.energy = append(m.energy, m.sum/(Rate/200))
			m.sum = 0
		}
		if m.count%(stride*analysisFFT) == 0 {
			var spectrum [analysisHop]float64
			m.fft.add(&spectrum, &m.window, &m.window)
			clear(m.window[:])
			for bin := 35; bin < 550; bin++ {
				p := spectrum[bin]
				if p < 1e-8 || p < spectrum[bin-1] || p <= spectrum[bin+1] {
					continue
				}
				hz := float64(bin) * Rate / (stride * analysisFFT)
				note := int(math.Round(69 + 12*math.Log2(hz/440)))
				m.chroma[note%12] += math.Sqrt(p)
			}
		}
	}
}

func (m *mixMeter) points(length, from, to time.Duration) MixPoints {
	p := MixPoints{Length: length, Last: to, First: from}
	first, last := -1, 0
	onset := make([]float64, len(m.energy))
	var previous float64
	for i, e := range m.energy {
		if e > 1e-5 { // -50 dBFS
			if first < 0 {
				first = i
			}
			last = i + 1
		}
		level := math.Sqrt(e)
		onset[i] = max(0, level-previous)
		previous = max(level, previous*0.90)
	}
	if first < 0 {
		return p
	}
	if leading := time.Duration(first) * envelopeStep; leading >= time.Second {
		p.First = from + leading
	}
	if end := from + time.Duration(last)*envelopeStep; to-end >= time.Second {
		p.Last = end
	}
	p.BPM, p.Downbeat, p.Confidence = beatGrid(onset)
	p.Downbeat += from
	p.Key, p.KeyConfidence = estimateKey(m.chroma)
	return p
}

// Find the strongest periodic attacks, then fit their times to a grid.
// Penalize missing beats and prefer the first peak over its multiples.
func beatGrid(onset []float64) (float64, time.Duration, float64) {
	var power, sum float64
	for _, v := range onset {
		sum += v
		power += v * v
	}
	if power < 1e-6 || len(onset) < 600 {
		return 0, 0, 0
	}
	// Split attacks straddle adjacent bins. Integrating both bins keeps
	// fractional periods competitive with their integer multiples.
	// Onsets are nonnegative. Remove the correlation expected at any
	// lag from their mean, or even stationary noise looks periodic.
	mean := sum / float64(len(onset))
	var correlations [302]float64
	for lag := 53; lag <= 301; lag++ {
		for i, v := range onset[lag:] {
			correlations[lag] += v * onset[i]
		}
		correlations[lag] -= mean * mean * float64(len(onset)-lag)
	}
	best, period := 0.0, 0
	for lag := 54; lag <= 300; lag++ {
		score := (correlations[lag] + 0.8*(correlations[lag-1]+correlations[lag+1])) / power
		if score > best*1.15 {
			best, period = score, lag
		}
	}
	if best < 0.16 {
		return 0, 0, 0
	}
	// Fractional periods (e.g. 128 BPM) drift by many frames over a minute.
	// Refine using correlations across several beats before folding by phase.
	step := float64(period)
	for _, beats := range []int{4, 12, 24} {
		center := int(math.Round(float64(beats) * step))
		if center > len(onset)/2 {
			break
		}
		peak := 0.0
		for lag := center - 4; lag <= center+4; lag++ {
			var dot float64
			for i, v := range onset[lag:] {
				dot += v * onset[i]
			}
			if dot > peak {
				peak, step = dot, float64(lag)/float64(beats)
			}
		}
	}
	if step < 12000.0/220-0.1 || step > 300.1 {
		return 0, 0, 0
	}
	var phases [1204]float64
	for i, v := range onset {
		j := int(math.Round(math.Mod(float64(i), step*4)))
		phases[j] += v * v
	}
	anchor, strongest := 0, 0.0
	for i := 0; i < int(step*4); i++ {
		var score float64
		for j := -2; j <= 2; j++ {
			score += phases[(i+j+int(math.Round(4*step)))%int(math.Round(4*step))]
		}
		score += phases[i] * 0.05
		if score > strongest {
			anchor, strongest = i, score
		}
	}
	// Regress the peak nearest each expected beat. Energy off the grid
	// lowers confidence even for strongly autocorrelated noise.
	var n, sx, sy, sxx, sxy, aligned float64
	for k := -4; ; k++ {
		center := anchor + int(math.Round(float64(k)*step))
		if center >= len(onset) {
			break
		}
		if center < 0 {
			continue
		}
		peak := center
		for j := max(0, center-4); j < min(len(onset), center+5); j++ {
			aligned += onset[j] * onset[j]
			if onset[j] > onset[peak] {
				peak = j
			}
		}
		if onset[peak]*onset[peak] < power/float64(len(onset)) {
			continue
		}
		x, y := float64(k), float64(peak)
		n++
		sx += x
		sy += y
		sxx += x * x
		sxy += x * y
	}
	if n < 8 {
		return 0, 0, 0
	}
	step = (n*sxy - sx*sy) / (n*sxx - sx*sx)
	phase := (sy - step*sx) / n
	confidence := min(1, math.Sqrt(min(1, best)*aligned/power)*1.25)
	return min(220, max(40, 12000/step)), time.Duration(phase * float64(envelopeStep)), confidence
}

// Correlate the chroma histogram with major and minor key profiles.
func estimateKey(chroma [12]float64) (int, float64) {
	profiles := [2][12]float64{{6.35, 2.23, 3.48, 2.33, 4.38, 4.09, 2.52, 5.19, 2.39, 3.66, 2.29, 2.88}, {6.33, 2.68, 3.52, 5.38, 2.60, 3.53, 2.54, 4.75, 3.98, 2.69, 3.34, 3.17}}
	normalize := func(x [12]float64) [12]float64 {
		var mean, norm float64
		for _, v := range x {
			mean += v / 12
		}
		for i := range x {
			x[i] -= mean
			norm += x[i] * x[i]
		}
		for i := range x {
			x[i] /= math.Sqrt(norm + 1e-20)
		}
		return x
	}
	chroma = normalize(chroma)
	key, best, second := 0, 0.0, 0.0
	for mode, profile := range profiles {
		profile = normalize(profile)
		for tonic := range 12 {
			var score float64
			for i, v := range profile {
				score += v * chroma[(i+tonic)%12]
			}
			if score > best {
				second, best, key = best, score, mode*12+tonic
			} else {
				second = max(second, score)
			}
		}
	}
	return key, min(best, 4*(best-second))
}

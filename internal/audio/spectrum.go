package audio

import (
	"math"
	"math/bits"
)

// A Hann-windowed radix-2 transform. Pack two real channels as the real
// and imaginary inputs of one FFT; combine their power, never their PCM
// (an out-of-phase pair would otherwise disappear).
type spectrumFFT struct {
	window  [analysisFFT]float64
	reverse [analysisFFT]int
	twiddle [analysisHop]complex128
	data    [analysisFFT]complex128
}

func (f *spectrumFFT) init() {
	for i := range analysisFFT {
		angle := 2 * math.Pi * float64(i) / analysisFFT
		f.window[i] = (0.5 - 0.5*math.Cos(angle)) * 4 / analysisFFT
		f.reverse[i] = int(bits.Reverse16(uint16(i)) >> (16 - bits.TrailingZeros(analysisFFT)))
		if i < analysisHop {
			f.twiddle[i] = complex(math.Cos(angle), -math.Sin(angle))
		}
	}
}

func (f *spectrumFFT) add(power *[analysisHop]float64, l, r *[analysisFFT]float32) {
	x := &f.data
	for i, w := range f.window[:] {
		x[f.reverse[i]] = complex(float64(l[i])*w, float64(r[i])*w)
	}
	// Fuse adjacent radix-2 stages. In the second butterfly the other
	// twiddle is a quarter-turn from the first. The final stage is unpaired.
	for half := 1; half < analysisHop; half *= 4 {
		step := analysisHop / (2 * half)
		for base := 0; base < analysisFFT; base += 4 * half {
			for j := range half {
				i := base + j
				w := f.twiddle[j*step*2]
				a, b := x[i], x[i+half]*w
				c, d := x[i+2*half], x[i+3*half]*w
				w = f.twiddle[j*step]
				p, q := (c+d)*w, (c-d)*w
				q = complex(imag(q), -real(q))
				x[i], x[i+2*half] = a+b+p, a+b-p
				x[i+half], x[i+3*half] = a-b+q, a-b-q
			}
		}
	}
	for i, w := range f.twiddle[:] {
		a, b := x[i], x[i+analysisHop]*w
		x[i], x[i+analysisHop] = a+b, a-b
	}
	// The two sides of the complex spectrum sum to twice the power of
	// the two real signals. Take the stronger channel at each frequency.
	for i := range analysisHop {
		p, q := x[i], x[(-i)&(analysisFFT-1)]
		l1, l2 := real(p)+real(q), imag(p)-imag(q)
		r1, r2 := imag(p)+imag(q), real(p)-real(q)
		v := max(l1*l1+l2*l2, r1*r1+r2*r2) * 0.25
		if i == 0 {
			v *= 0.25
		}
		power[i] = max(power[i], v)
	}
}

// Look for a broad populated band followed by a sustained drop. A lone
// harmonic, a narrow notch or a gradual roll-off isn't a cutoff. This is
// evidence of filtering, never proof of a previous lossy encode.
func highCutoff(power [analysisHop]float64, rate int) int {
	var peak float64
	for _, v := range power {
		peak = max(peak, v)
	}
	if peak == 0 {
		return 0
	}
	width := max(6, analysisFFT*600/rate)
	var above float64
	for i := analysisHop - 1; i >= max(2*width, analysisFFT*10000/rate); i-- {
		above = max(above, power[i])
		if i+width >= analysisHop {
			continue
		}
		// Allow a transition of a few bins on either side of the edge.
		guard := max(2, width/5)
		var sum float64
		for _, v := range power[i-width-guard : i-guard] {
			sum += v
		}
		mean := sum / float64(width)
		if mean < peak*1e-6 || above > mean*0.003 {
			continue
		}
		occupied := 0
		for _, v := range power[i-width-guard : i-guard] {
			if v > mean*0.1 {
				occupied++
			}
		}
		if occupied*4 >= width*3 {
			edge := i
			for edge > i-width && power[edge-1] < mean*0.01 {
				edge--
			}
			return edge * rate / analysisFFT
		}
	}
	return 0
}

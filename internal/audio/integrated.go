package audio

import "math"

// BS.1770 integrated loudness for mono/stereo. Keep only 100 ms sums and
// the energies of complete 400 ms blocks above the absolute gate.
type integratedMeter struct {
	shelf, highpass               biquad
	channels, step, filled, steps int
	quarters                      [4]float64
	blocks                        []float64
	scratch                       [2 * analysisFFT]float32
}

func newIntegratedMeter(rate, channels int) *integratedMeter {
	m := &integratedMeter{channels: channels, step: (rate + 5) / 10}
	// K-weighting, with the shelf and RLB poles mapped to the native rate.
	k := math.Tan(math.Pi * 1681.974450955533 / float64(rate))
	const q = 0.7071752369554196
	vh := math.Pow(10, 3.999843853973347/20)
	vb := math.Pow(vh, 0.4996667741545416)
	m.shelf.normalize(vh+vb*k/q+k*k, 2*(k*k-vh), vh-vb*k/q+k*k, 1+k/q+k*k, 2*(k*k-1), 1-k/q+k*k)
	k = math.Tan(math.Pi * 38.13547087602444 / float64(rate))
	const rq = 0.5003270373238773
	a0 := 1 + k/rq + k*k
	m.highpass.normalize(1, -2, 1, 1, 2*(k*k-1)/a0, (1-k/rq+k*k)/a0)
	return m
}

func (m *integratedMeter) write(block []float32, stride int) {
	b := m.scratch[:len(block)/stride*m.channels]
	if stride == m.channels {
		copy(b, block)
	} else {
		for i := range b {
			b[i] = block[i*stride]
		}
	}
	m.shelf.process(b, m.channels)
	m.highpass.process(b, m.channels)
	for len(b) > 0 {
		n := min(len(b)/m.channels, m.step-m.filled)
		slot := m.steps % 4
		for _, v := range b[:n*m.channels] {
			m.quarters[slot] += float64(v) * float64(v)
		}
		b = b[n*m.channels:]
		m.filled += n
		if m.filled == m.step {
			m.steps++
			m.filled = 0
			if m.steps >= 4 {
				var energy float64
				for _, e := range m.quarters {
					energy += e
				}
				energy /= float64(4 * m.step)
				if energy > 1.1724653e-7 { // -70 LUFS
					m.blocks = append(m.blocks, energy)
				}
			}
			m.quarters[m.steps%4] = 0
		}
	}
}

func (m *integratedMeter) result() (float64, bool) {
	var sum float64
	for _, e := range m.blocks {
		sum += e
	}
	if len(m.blocks) == 0 {
		return 0, false
	}
	gate := sum / float64(len(m.blocks)) * 0.1 // 10 LU below the absolute-gated mean
	sum = 0
	n := 0
	for _, e := range m.blocks {
		if e > gate {
			sum += e
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return -0.691 + 10*math.Log10(sum/float64(n)), true
}

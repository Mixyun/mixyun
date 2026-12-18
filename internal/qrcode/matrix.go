package qrcode

import "fmt"

// Matrix encodes s into a standard ISO/IEC 18004 QR code matrix (EC level L,
// byte mode, versions 1..6) without quiet-zone border.
func Matrix(s string) ([][]bool, error) {
	data := []byte(s)
	type spec struct {
		ver, size, dataBytes, eccBytes, blocks int
		align                                  []int
	}
	specs := []spec{
		{1, 21, 19, 7, 1, nil},
		{2, 25, 34, 10, 1, []int{6, 18}},
		{3, 29, 55, 15, 1, []int{6, 22}},
		{4, 33, 80, 20, 1, []int{6, 26}},
		{5, 37, 108, 26, 1, []int{6, 30}},
		{6, 41, 136, 18, 2, []int{6, 34}},
	}
	var sp spec
	found := false
	for _, c := range specs {
		// 4 bits mode + 8 bits len + 8*N data + 4 bits terminator <= dataBytes*8
		if 12+8*len(data) <= c.dataBytes*8 {
			sp, found = c, true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("qr: input too long (%d bytes)", len(data))
	}

	// Build bit stream: Byte mode (0100), 8-bit count, payload, terminator, pad bytes.
	bits := make([]bool, 0, sp.dataBytes*8)
	push := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, (v>>i)&1 == 1)
		}
	}
	push(0b0100, 4)
	push(len(data), 8)
	for _, b := range data {
		push(int(b), 8)
	}
	for i := 0; i < 4 && len(bits) < sp.dataBytes*8; i++ {
		bits = append(bits, false)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	codewords := make([]byte, sp.dataBytes)
	for i := 0; i < len(bits)/8; i++ {
		var b byte
		for j := 0; j < 8; j++ {
			if bits[i*8+j] {
				b |= 1 << (7 - j)
			}
		}
		codewords[i] = b
	}
	for i, pad := len(bits)/8, 0; i < sp.dataBytes; i, pad = i+1, pad+1 {
		if pad%2 == 0 {
			codewords[i] = 0xEC
		} else {
			codewords[i] = 0x11
		}
	}

	// Split into blocks and compute Reed-Solomon ECC.
	blockSize := sp.dataBytes / sp.blocks
	dataBlocks := make([][]byte, sp.blocks)
	eccBlocks := make([][]byte, sp.blocks)
	for b := 0; b < sp.blocks; b++ {
		dataBlocks[b] = codewords[b*blockSize : (b+1)*blockSize]
		eccBlocks[b] = rsECC(dataBlocks[b], sp.eccBytes)
	}
	stream := make([]byte, 0, sp.dataBytes+sp.eccBytes*sp.blocks)
	for i := 0; i < blockSize; i++ {
		for b := 0; b < sp.blocks; b++ {
			stream = append(stream, dataBlocks[b][i])
		}
	}
	for i := 0; i < sp.eccBytes; i++ {
		for b := 0; b < sp.blocks; b++ {
			stream = append(stream, eccBlocks[b][i])
		}
	}

	n := sp.size
	grid := make([][]bool, n)
	fixed := make([][]bool, n)
	for i := range grid {
		grid[i] = make([]bool, n)
		fixed[i] = make([]bool, n)
	}
	setFixed := func(r, c int, v bool) {
		grid[r][c] = v
		fixed[r][c] = true
	}
	drawFinder := func(r0, c0 int) {
		for dr := -1; dr <= 7; dr++ {
			for dc := -1; dc <= 7; dc++ {
				r, c := r0+dr, c0+dc
				if r < 0 || r >= n || c < 0 || c >= n {
					continue
				}
				in := dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6
				dark := in && (dr == 0 || dr == 6 || dc == 0 || dc == 6 || (dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4))
				setFixed(r, c, dark)
			}
		}
	}
	drawFinder(0, 0)
	drawFinder(0, n-7)
	drawFinder(n-7, 0)

	// Timing patterns.
	for i := 8; i < n-8; i++ {
		setFixed(6, i, i%2 == 0)
		setFixed(i, 6, i%2 == 0)
	}
	// Alignment patterns.
	for _, r0 := range sp.align {
		for _, c0 := range sp.align {
			if fixed[r0][c0] {
				continue
			}
			for dr := -2; dr <= 2; dr++ {
				for dc := -2; dc <= 2; dc++ {
					dark := dr == -2 || dr == 2 || dc == -2 || dc == 2 || (dr == 0 && dc == 0)
					setFixed(r0+dr, c0+dc, dark)
				}
			}
		}
	}
	// Dark module and format reservations.
	setFixed(4*sp.ver+9, 8, true)
	for i := 0; i < 9; i++ {
		if i != 6 {
			fixed[8][i] = true
			fixed[i][8] = true
		}
	}
	for i := 0; i < 8; i++ {
		fixed[8][n-1-i] = true
		fixed[n-1-i][8] = true
	}

	// Place data bits zig-zag from bottom-right.
	bitIdx, totalBits := 0, len(stream)*8
	up := true
	for col := n - 1; col > 0; col -= 2 {
		if col == 6 {
			col--
		}
		for step := 0; step < n; step++ {
			r := n - 1 - step
			if !up {
				r = step
			}
			for dc := 0; dc < 2; dc++ {
				c := col - dc
				if fixed[r][c] {
					continue
				}
				var v bool
				if bitIdx < totalBits {
					v = (stream[bitIdx/8]>>(7-bitIdx%8))&1 == 1
					bitIdx++
				}
				grid[r][c] = v
			}
		}
		up = !up
	}

	// Try all 8 masks, pick lowest penalty.
	bestScore := 1 << 30
	var best [][]bool
	for mask := 0; mask < 8; mask++ {
		cand := make([][]bool, n)
		for r := 0; r < n; r++ {
			cand[r] = make([]bool, n)
			for c := 0; c < n; c++ {
				v := grid[r][c]
				if !fixed[r][c] && qrMaskBit(mask, r, c) {
					v = !v
				}
				cand[r][c] = v
			}
		}
		applyFormat(cand, mask)
		if sc := qrPenalty(cand); sc < bestScore {
			bestScore, best = sc, cand
		}
	}
	return best, nil
}

func qrMaskBit(mask, r, c int) bool {
	switch mask {
	case 0:
		return (r+c)%2 == 0
	case 1:
		return r%2 == 0
	case 2:
		return c%3 == 0
	case 3:
		return (r+c)%3 == 0
	case 4:
		return (r/2+c/3)%2 == 0
	case 5:
		return (r*c)%2+(r*c)%3 == 0
	case 6:
		return ((r*c)%2+(r*c)%3)%2 == 0
	case 7:
		return ((r+c)%2+(r*c)%3)%2 == 0
	}
	return false
}

func applyFormat(g [][]bool, mask int) {
	// EC level L = 01, 5-bit data = (01 << 3) | mask.
	data := (0b01 << 3) | mask
	rem := data << 10
	for i := 14; i >= 10; i-- {
		if (rem>>i)&1 == 1 {
			rem ^= 0b10100110111 << (i - 10)
		}
	}
	fmtBits := ((data << 10) | rem) ^ 0b101010000010010
	n := len(g)
	bit := func(i int) bool { return (fmtBits>>i)&1 == 1 }
	for i := 0; i <= 5; i++ {
		g[8][i] = bit(14 - i)
	}
	g[8][7] = bit(8)
	g[8][8] = bit(7)
	g[7][8] = bit(6)
	for i := 0; i <= 5; i++ {
		g[5-i][8] = bit(5 - i)
	}
	for i := 0; i <= 6; i++ {
		g[n-1-i][8] = bit(14 - i)
	}
	for i := 0; i <= 7; i++ {
		g[8][n-8+i] = bit(7 - i)
	}
}

func qrPenalty(g [][]bool) int {
	n := len(g)
	score := 0
	// Rule 1: 5+ same color in a row/col.
	for r := 0; r < n; r++ {
		run, prev := 0, false
		for c := 0; c < n; c++ {
			if c == 0 || g[r][c] != prev {
				if run >= 5 {
					score += 3 + (run - 5)
				}
				run, prev = 1, g[r][c]
			} else {
				run++
			}
		}
		if run >= 5 {
			score += 3 + (run - 5)
		}
	}
	for c := 0; c < n; c++ {
		run, prev := 0, false
		for r := 0; r < n; r++ {
			if r == 0 || g[r][c] != prev {
				if run >= 5 {
					score += 3 + (run - 5)
				}
				run, prev = 1, g[r][c]
			} else {
				run++
			}
		}
		if run >= 5 {
			score += 3 + (run - 5)
		}
	}
	// Rule 2: 2x2 blocks.
	for r := 0; r < n-1; r++ {
		for c := 0; c < n-1; c++ {
			v := g[r][c]
			if g[r][c+1] == v && g[r+1][c] == v && g[r+1][c+1] == v {
				score += 3
			}
		}
	}
	return score
}

func rsECC(data []byte, eccLen int) []byte {
	gfMul := func(a, b byte) byte {
		var p byte
		for i := 0; i < 8; i++ {
			if b&1 == 1 {
				p ^= a
			}
			hi := a & 0x80
			a <<= 1
			if hi != 0 {
				a ^= 0x1D
			}
			b >>= 1
		}
		return p
	}
	gen := []byte{1}
	alpha := byte(1)
	for i := 0; i < eccLen; i++ {
		next := make([]byte, len(gen)+1)
		for j, g := range gen {
			next[j] ^= g
			next[j+1] ^= gfMul(g, alpha)
		}
		gen = next
		alpha = gfMul(alpha, 2)
	}
	rem := make([]byte, len(data)+eccLen)
	copy(rem, data)
	for i := 0; i < len(data); i++ {
		coef := rem[i]
		if coef == 0 {
			continue
		}
		for j := 0; j < len(gen); j++ {
			rem[i+j] ^= gfMul(gen[j], coef)
		}
	}
	return rem[len(data):]
}

package main

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The line sung now of lyrics synced word by word lights up word by word:
// each word fills with the accent from its start to its end, from the side
// its line reads from, behind a soft edge that fades from the accent to
// the colour of the words to come. Words sung stay lit, and words to come
// keep the colour of the lines to come. Under Reduce Motion, a word lights
// whole as it starts.
//
// The line is a text as the others are, which MyGo lays out, sizes and
// reads to screen readers, but in a clear colour: its Draw paints its
// glyphs from a layout of its own of the same text, in the same font and
// width, cut where the song is, the part sung in the accent. The song's
// time moves on from where the player last told it was, at the speed the
// track plays at, so the words fill between the player's reports, every
// 250 ms, in frames that only paint again: the view isn't built for them.

// lyricsText is the text of a line of lyrics, at size and weight in ink,
// with padX and padY around it. The words given, those of the line sung
// now, light up as they are sung, with the per-track offset shift.
func (s *shell) lyricsText(k *look, text string, size float32, weight int, ink style.Color, words []lyrics.Word, shift time.Duration, padX, padY float32) ui.Element {
	return s.lyricsTextIn(k, k.body, text, size, weight, ink, words, shift, padX, padY)
}

// lyricsTextIn is lyricsText set in family, which the custom lyrics style
// gives the now playing page and the lyrics sheet.
func (s *shell) lyricsTextIn(k *look, family, text string, size float32, weight int, ink style.Color, words []lyrics.Word, shift time.Duration, padX, padY float32) ui.Element {
	e := ui.Text(text).Style(style.Font(family), style.FontSize(size), style.FontWeight(style.Weight(weight)), style.TextColor(ink), style.Padding(padY, padX))
	if len(words) == 0 {
		return e
	}
	return s.sungText(e, text, ui.Font{Family: family, Size: size, Weight: weight}, ink, k.text, words, shift, padX, padY)
}

// lyricsPageWeight is the weight of the now playing page's lyrics, which
// are set large: semibold, as a thin face at that size reads faint, the
// more so in Chinese, Japanese and Korean.
const lyricsPageWeight = 600

// sungText makes e, the text element of a line of lyrics in font, light
// its words up as they are sung: the part sung in lit, the rest in dim. A
// line in Latin letters under its line lights so too (lyricsromanize.go).
// shift is the per-track offset, before the speed-dependent output delay.
func (s *shell) sungText(e ui.Element, text string, font ui.Font, lit, dim style.Color, words []lyrics.Word, shift time.Duration, padX, padY float32) ui.Element {
	return s.sungTextWith(e, text, font, lit, dim, words, padX, padY, sungOptions{shift: shift})
}

// sungOptions say what more a line lit word by word does. Its zero value is
// what sungText does.
type sungOptions struct {
	// ball has a ball hop over the words as they are sung: the line tells the
	// ball's rig where they lie (lyricsballrig.go), and an overlay paints it.
	ball *ballFeed
	// state is the state of a player the line follows, in place of the real
	// one: the preview in Settings plays a made-up song.
	state *player.State
	// stateFn gives the state of a player the line follows, reactively:
	// the preview's made-up song follows its clock signal.
	stateFn func() player.State
	// shift is the per-track offset. Positive values show lyrics earlier.
	shift time.Duration
}

// sungTextWith is sungText for the options o.
func (s *shell) sungTextWith(e ui.Element, text string, font ui.Font, lit, dim style.Color, words []lyrics.Word, padX, padY float32, o sungOptions) ui.Element {
	c := ui.Current()
	l := &sungLine{}
	dir := ui.Untrack(c.Direction)
	state := func() player.State {
		switch {
		case o.stateFn != nil:
			return o.stateFn()
		case o.state != nil:
			return *o.state
		case s.playback != nil:
			return player.State{
				Playing:   s.playback.Playing.Get(),
				Buffering: s.playback.Buffering.Get(),
				Loading:   s.playback.Loading.Get(),
				Waiting:   s.playback.Waiting.Get(),
				Position:  s.playback.Position.Get(),
				Speed:     s.playback.Source.Get().Speed,
			}
		default:
			return s.st
		}
	}
	// Keep progress in player time. A speed-dependent output delay changes
	// the displayed position without starting a new progress interval.
	var clock songClock
	ui.Effect(func() {
		st := state()
		clock = l.follow(st, ui.Current().Now())
		clock.pos += o.shift
		if o.state == nil && o.stateFn == nil {
			s.watchLyricsTiming()
			clock.pos += s.outputLyricsShift(clock.speed)
		}
		e.Repaint()
	})
	return e.Style(style.Font(font.Family), style.FontWeight(style.Weight(font.Weight)), style.TextColor(lit.Alpha(0))).Draw(func(p *ui.Painter, r ui.Rect) {
		g := l.layout(sungKey{text, font, r.W - 2*padX, dir}, words)
		at := clock.at(p.Now())
		still := p.ReduceMotion()
		fill, next := l.light(words, at, still)
		g.paint(p, r.X+padX, r.Y+padY, fill, lit, dim, &l.buf)
		wake := next
		if o.ball != nil {
			// The ball asks for frames while it moves, and wakes the line for
			// its next hop.
			// Where the line lies is read from the frame before, in the window's
			// DIPs: what it paints is in its layer's own while it fades.
			if box := e.Bounds(); box.W > 0 {
				if b := l.publishBall(p, g, box.X+padX, box.Y+padY, font, dir, words, clock, o.ball, still); b >= 0 && (wake < 0 || b < wake) {
					wake = b
				}
			}
		}
		clock.repaint(p, wake)
	})
}

// sungLine is what the line sung now keeps from frame to frame: the song's
// time it last saw, its layout, and buffers of what it paints.
type sungLine struct {
	clock  songClock
	shaped *sungLayout
	fill   []float32
	buf    stretches
	// spots is where the words lie, for the ball (lyricsballrig.go), and
	// nextShaped and nextSpots the layout of the next line, and where its first
	// word lies.
	spots      []ballPoint
	nextShaped *sungLayout
	nextSpots  []ballPoint
}

// songClock is the time of the song, as the view last saw the player tell
// it, and when: it moves on from there, at speed, while the track plays.
type songClock struct {
	pos    time.Duration
	seen   time.Time
	speed  float64
	moving bool
	// Elapsed wall and song time at the last speed change since seen.
	elapsed, played time.Duration
}

// glide is how far past the time the player last told the song's time
// moves on: the player tells it every 250 ms, and a Spotify device's every
// second. Past that, the track stalled.
const glide = 1500 * time.Millisecond

// follow takes in what the player does, as the view built at now sees
// it, and returns the song's clock.
func (l *sungLine) follow(st player.State, now time.Time) songClock {
	moving := st.Playing && !st.Buffering && !st.Loading && !st.Waiting
	speed := st.Speed
	if speed <= 0 {
		speed = 1
	}
	c := &l.clock
	if c.seen.IsZero() || st.Position != c.pos || moving != c.moving {
		*c = songClock{pos: st.Position, seen: now, moving: moving, speed: speed}
	} else if speed != c.speed {
		// Finish the previous interval at its own rate. Only a fresh progress
		// report can extend the glide window.
		c.played = c.at(now) - c.pos
		c.elapsed = c.sinceReport(now)
		c.speed = speed
	}
	return *c
}

func (c songClock) sinceReport(now time.Time) time.Duration {
	return min(max(now.Sub(c.seen), 0), glide)
}

// at returns the song's time at now.
func (c songClock) at(now time.Time) time.Duration {
	if !c.moving {
		return c.pos
	}
	d := max(c.sinceReport(now)-c.elapsed, 0)
	return c.pos + c.played + time.Duration(float64(d)*c.speed)
}

// Once at stops advancing, only a new player report can change the drawing.
func (c songClock) advancing(now time.Time) bool {
	return c.moving && now.Sub(c.seen) < glide
}

// repaint follows the word fill or ball until the clock freezes. A timed
// change beyond that point will be rescheduled by the next player report.
func (c songClock) repaint(p *ui.Painter, wake time.Duration) {
	now := p.Now()
	if wake < 0 || !c.advancing(now) {
		return
	}
	if wake == 0 {
		playbackFrame(p, 60)
	} else if delay := time.Duration(float64(wake) / c.speed); delay <= glide-now.Sub(c.seen) {
		p.RepaintAfter(delay)
	}
}

// light returns how much of each word is lit at the song's time at: 1
// for the words sung, 0 for those to come, and the part sung of those
// being sung, which Reduce Motion (still) lights whole. It returns too in
// how long of the song the light changes next: 0 while words fill, -1
// when it doesn't.
func (l *sungLine) light(words []lyrics.Word, at time.Duration, still bool) ([]float32, time.Duration) {
	l.fill = slices.Grow(l.fill[:0], len(words))[:len(words)]
	next, filling := time.Duration(-1), false
	for i, w := range words {
		start, end := ms(w.StartMs), ms(w.EndMs)
		switch {
		case at < start:
			l.fill[i] = 0
			if next < 0 || start-at < next {
				next = start - at
			}
		case at >= end || still:
			l.fill[i] = 1
		default:
			l.fill[i] = float32(at-start) / float32(end-start)
			filling = true
		}
	}
	if filling {
		next = 0
	}
	return l.fill, next
}

// layout returns the layout of the line, made again when what it's made of
// changed.
func (l *sungLine) layout(key sungKey, words []lyrics.Word) *sungLayout {
	if l.shaped == nil || l.shaped.key != key || !l.shaped.matchesWords(words) {
		l.shaped = shapeSung(key, words)
	}
	return l.shaped
}

// A different provider can split the same line into different words. Each
// cell indexes the current fill slice, so the boundaries must still match.
func (g *sungLayout) matchesWords(words []lyrics.Word) bool {
	if len(g.parts) != len(words) {
		return false
	}
	for i, w := range words {
		if g.parts[i] != w.Text {
			return false
		}
	}
	return true
}

// sungKey is what the layout of a line sung word by word is made of: its
// text, its font, the width it wraps at and the direction of the view.
type sungKey struct {
	text  string
	font  ui.Font
	width float32
	dir   ui.Direction
}

// sungLayout is the layout of a line sung word by word, as its text lays
// it out, and where its words are on its rows.
type sungLayout struct {
	key   sungKey
	tl    *ui.TextLayout
	rows  []sungRow
	parts []string
	// width is that of each word, on all its rows, and rise how high the
	// tallest letter of each stands over its row's baseline, against the size
	// of the font.
	width []float32
	rise  []float32
}

// sungRow is a row of the layout: its box, the y of its baseline, whether it
// reads right to left, and the parts of words on it, in the order it reads.
type sungRow struct {
	box      ui.Rect
	baseline float32
	rtl      bool
	cells    []sungCell
}

// sungCell is the part of a word on a row: the word, the left and right
// of its glyphs, and how wide the word is on the rows before.
type sungCell struct {
	word           int
	x0, x1, before float32
}

// shapeSung lays out the line of key, with its words.
func shapeSung(key sungKey, words []lyrics.Word) *sungLayout {
	g := &sungLayout{key: key, width: make([]float32, len(words)), rise: make([]float32, len(words))}
	g.parts = make([]string, len(words))
	for i, w := range words {
		g.parts[i] = w.Text
		g.rise[i] = glyphRise(w.Text)
	}
	fontStyle := style.Of(
		style.Font(key.font.Family),
		style.FontSize(key.font.Size),
		style.FontWeight(style.Weight(key.font.Weight)),
		style.Italic(key.font.Italic),
		style.FontFeatures(key.font.Features),
	)
	g.tl = ui.ShapeRichTextWith([]ui.Span{{Text: key.text}}, fontStyle, ui.TextShape{Width: key.width, RTL: key.dir == ui.RightToLeft})
	for _, line := range g.tl.Lines {
		g.rows = append(g.rows, sungRow{
			box:      ui.Rect{X: line.X, Y: line.Y, W: line.Width, H: line.Height},
			baseline: line.Baseline,
			rtl:      line.RTL,
		})
	}
	// The layout counts in runes.
	from, runes := 0, 0
	for i, w := range words {
		at := strings.Index(key.text[from:], w.Text)
		if at < 0 {
			break
		}
		start := runes + utf8.RuneCountInString(key.text[from:from+at])
		end := start + utf8.RuneCountInString(w.Text)
		from += at + len(w.Text)
		runes = end
		for _, r := range g.tl.Selection(start, end) {
			if row := g.rowAt(r.Y + r.H/2); row >= 0 {
				g.rows[row].cells = append(g.rows[row].cells, sungCell{word: i, x0: r.X, x1: r.X + r.W, before: g.width[i]})
				g.width[i] += r.W
			}
		}
	}
	for i := range g.rows {
		row := &g.rows[i]
		slices.SortStableFunc(row.cells, func(a, b sungCell) int {
			if row.rtl {
				return cmp.Compare(b.x1, a.x1)
			}
			return cmp.Compare(a.x0, b.x0)
		})
	}
	return g
}

// rowAt returns the row at y, -1 when none is.
func (g *sungLayout) rowAt(y float32) int {
	for i, row := range g.rows {
		if y >= row.box.Y && y < row.box.Y+row.box.H {
			return i
		}
	}
	return -1
}

// paint draws the line from (x, y), each word as much lit as fill says:
// the part lit in lit, the rest in dim. buf holds the stretches of its
// rows.
func (g *sungLayout) paint(p *ui.Painter, x, y float32, fill []float32, lit, dim style.Color, buf *stretches) {
	// Glyphs reach past their boxes, as an italic's or an accent's.
	reach := g.key.font.Size
	buf.on = false
	for i := range g.rows {
		top, bottom := g.rows[i].box.Y, g.rows[i].box.Y+g.rows[i].box.H
		if i == 0 {
			top -= reach
		}
		if i == len(g.rows)-1 {
			bottom += reach
		}
		g.stretchesOf(i, fill, reach, buf)
		for _, st := range buf.out {
			ink := dim.Mix(lit, st.lit)
			p.Clip(ui.Rect{X: x + st.x0, Y: y + top, W: st.x1 - st.x0, H: bottom - top}, 0, func() { p.Text(g.tl, x, y, ink) })
		}
	}
}

// stretches are those of a row painted lit or not, and whether the last
// is lit.
type stretches struct {
	out []stretch
	on  bool
}

// stretch is a stretch of a row from x0 to x1, painted as lit as lit
// says: 1 in the colour of the words sung, 0 in that of those to come,
// and between them on the soft edge of the word being sung.
type stretch struct {
	x0, x1 float32
	lit    float32
}

// The soft edge of the word being sung is sungFeather of the font's size
// wide, in sungSteps stretches from lit to dim.
const (
	sungFeather = 0.5
	sungSteps   = 6
)

// add adds the stretch from x0 to x1, which goes on the last when they
// touch and light alike.
func (s *stretches) add(x0, x1, lit float32) {
	if x1 <= x0 {
		return
	}
	s.on = lit > 0.5
	if n := len(s.out); n > 0 && s.out[n-1].lit == lit && (s.out[n-1].x1 == x0 || s.out[n-1].x0 == x1) {
		last := &s.out[n-1]
		last.x0, last.x1 = min(last.x0, x0), max(last.x1, x1)
		return
	}
	s.out = append(s.out, stretch{x0, x1, lit})
}

// stretchesOf makes s the stretches of row i, as lit as fill says, reaching
// out past its glyphs by reach: each word's goes from its start to the
// next word's, so what lies between words lights with the word before,
// and a row's start with its first word. The word being sung is lit up to
// a soft edge, which leads the light by its width, so that it has left
// the word once the word is sung. A row without words is as lit as what
// came before it, as s.on tells.
func (g *sungLayout) stretchesOf(i int, fill []float32, reach float32, s *stretches) {
	s.out = s.out[:0]
	row := g.rows[i]
	left, right := row.box.X-reach, row.box.X+row.box.W+reach
	if len(row.cells) == 0 {
		lit := float32(0)
		if s.on {
			lit = 1
		}
		s.add(left, right, lit)
		return
	}
	edge := g.key.font.Size * sungFeather
	for k, c := range row.cells {
		f := fill[c.word]
		// How far into the word's part on this row the edge leads.
		part := f*(g.width[c.word]+edge) - c.before
		if row.rtl {
			from, to := c.x1, left
			if k == 0 {
				from = right
			}
			if k+1 < len(row.cells) {
				to = row.cells[k+1].x1
			}
			lead := c.x1 - part
			switch {
			case f >= 1:
				s.add(to, from, 1)
			case part <= 0:
				s.add(to, from, 0)
			default:
				in := func(x float32) float32 { return min(max(x, to), c.x1) }
				s.add(in(lead+edge), from, 1)
				for n := range sungSteps {
					a, b := lead+edge*float32(sungSteps-n-1)/sungSteps, lead+edge*float32(sungSteps-n)/sungSteps
					s.add(in(a), in(b), 1-(float32(n)+0.5)/sungSteps)
				}
				s.add(to, in(lead), 0)
			}
			continue
		}
		from, to := c.x0, right
		if k == 0 {
			from = left
		}
		if k+1 < len(row.cells) {
			to = row.cells[k+1].x0
		}
		lead := c.x0 + part
		switch {
		case f >= 1:
			s.add(from, to, 1)
		case part <= 0:
			s.add(from, to, 0)
		default:
			in := func(x float32) float32 { return min(max(x, c.x0), to) }
			s.add(from, in(lead-edge), 1)
			for n := range sungSteps {
				a, b := lead-edge*float32(sungSteps-n)/sungSteps, lead-edge*float32(sungSteps-n-1)/sungSteps
				s.add(in(a), in(b), 1-(float32(n)+0.5)/sungSteps)
			}
			s.add(in(lead), to, 0)
		}
	}
}

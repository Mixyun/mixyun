package main

import (
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/lyrics"
)

// stageLine is a line of lyrics as the stage shows it.
type stageLine struct {
	// style is the style the stage is in.
	style lyricStyle
	// index is the line's place, and active the place of the line sung now:
	// -1 before the first is sung.
	index, active int
	line          lyrics.Line
	// text, roman and meaning are what the line shows: its words, those in
	// Latin letters under it, and its translation (lyricsExtra.line).
	text, roman, meaning string
	// words are the line's words with their times, while it is the one sung
	// now.
	words, romanWords []lyrics.Word
	// synced tells whether the lyrics follow the song, and reading whether
	// the user scrolled them lately, to read back.
	synced, reading bool
	// ball is set when the ball is on and the lyrics have words with times:
	// every line keeps room for it, and the line sung has it.
	ball bool
	// motionFn, when set, reads the ball's motion between lines now.
	motionFn func() settings.LyricBallMotion
	// next is the line after, which the ball goes on to.
	next ballNext
	// shift is the per-track offset before output delay.
	shift time.Duration
	// live, when set, makes the line follow the line sung, its fade and its
	// blur through signals rather than the values fixed as the row is made.
	live *stageLineLive
}

// stageLineLive is what lets one stage line follow the song without the
// list remaking its row: the line sung now, and whether the user reads back.
type stageLineLive struct {
	index  int
	style  lyricStyle
	scale  float32
	synced bool
	active *ui.Memo[int]
	read   *ui.Signal[bool]
}

func (l *stageLineLive) isActive() bool {
	return l != nil && l.synced && l.active.Get() == l.index
}

func (l *stageLineLive) distance() int {
	dist := l.index - l.active.Get()
	return max(dist, -dist)
}

func (l *stageLineLive) opacity() float32 {
	if !l.synced {
		return 0.92
	}
	o := l.style.opacity(l.distance())
	if l.read.Get() {
		o = max(o, 0.7)
	}
	return o
}

func (l *stageLineLive) blur() float32 {
	if !l.synced {
		return 0
	}
	if l.read.Get() {
		return 0
	}
	return l.style.blurAt(l.distance()) * l.scale
}

// ballNext is the line after the one sung, as the ball goes on to it: set
// where that line has its words timed, with the text it shows and its first
// word.
type ballNext struct {
	ok   bool
	text string
	word lyrics.Word
}

// stageLine shows a line of lyrics in the style: the line sung now whole,
// lit word by word with a glow, where the style has one, and the others
// dimmer and blurrier the farther they lie from it. A line the user clicks
// plays the song from there.
func (s *shell) stageLine(a stageLine) {
	opacity, blur, focus := float32(0.92), float32(0), float32(1)
	if a.live != nil {
		// Its fade and blur follow the live line through bindings.
	} else if a.synced {
		// Before the first line is sung, all lie ahead: the first is the
		// nearest.
		dist := a.index - a.active
		if dist < 0 {
			dist = -dist
		}
		opacity, blur = a.style.opacity(dist), a.style.blurAt(dist)
		if a.reading {
			// The user reads back: nothing blurs, and all can be read.
			opacity, blur = max(opacity, 0.7), 0
		} else if a.active >= 0 {
			focus = lyricFocusScale(dist)
		}
	}
	col := s.stageLineView(stageLineView{
		style: a.style, scale: s.stage.lineScale(), text: a.text, roman: a.roman, meaning: a.meaning,
		words: a.words, romanWords: a.romanWords, active: a.live == nil && a.synced && a.index == a.active,
		opacity: opacity, blur: blur, focus: focus, ball: a.ball,
		rig: &s.stage.ball, line: a.index, motion: s.set.LyricsBallMotion, motionFn: a.motionFn, next: a.next, shift: a.shift,
		live: a.live,
	})
	if a.synced {
		col.Style(mygostyle.Cursor(mygostyle.CursorPointer))
		col.OnClick(func() {
			loading := s.st.Loading
			if s.playback != nil {
				loading = s.playback.Loading.Peek()
			}
			if !loading {
				s.seekLine(a.line, a.shift+s.outputLyricsShift(s.playbackSpeed()))
			}
		})
	}
}

// stageLineView is what a line of lyrics looks like in the stage's styles,
// wherever it shows: the stage's lyrics, and the preview in Settings.
type stageLineView struct {
	style lyricStyle
	// scale multiplies the line's sizes, its blur and its glow: 1 on the
	// stage, less in the preview.
	scale                float32
	text, roman, meaning string
	// words are the words of the line sung, with their times.
	words, romanWords []lyrics.Word
	active            bool
	// opacity and blur are where the line's distance from the line sung puts
	// it, which it moves to, rather than jumps.
	opacity, blur, focus float32
	// state is the state of a player to follow in place of the real one.
	state *player.State
	// stateFn gives the state of a player to follow reactively, as the
	// preview's made-up song follows its clock.
	stateFn func() player.State
	// key, when set, keys the line, so that it keeps what it moves to (its
	// fade and blur) while the lines around it change places.
	key any
	// ball is set when every line keeps room above it for the ball, and the
	// line sung has it hop over its words, for the rig to paint (rig), in the
	// motion between lines the user chose, from the line's place, line, to the
	// line after, next.
	ball     bool
	rig      *ballRig
	line     int
	motion   settings.LyricBallMotion
	motionFn func() settings.LyricBallMotion
	next     ballNext
	// feed is what the line gives the rig, set as the line is built.
	feed *ballFeed
	// shift is the per-track offset, zero in the preview.
	shift time.Duration
	// live makes the line follow the line sung through signals.
	live *stageLineLive
}

// stageLineView builds a line of lyrics in the style, and returns it. The
// fade and the blur move to where the distance puts them as the lyrics
// glide, rather than jump; a line built for the first time starts there.
// With the ball on, every line keeps room above it for the ball, so that
// the lyrics don't change height as the line sung changes.
func (s *shell) stageLineView(v stageLineView) ui.Element {
	k, st := &s.lk, v.style
	size := k.size(st.size*float32(s.set.LyricsSize)) * v.scale
	pad := 0.14 * size
	top := pad
	if v.ball {
		top += 0.42 * size
	}
	col := ui.Column().Style(mygostyle.Padding(top, 28*v.scale, pad))
	if v.key != nil {
		col = col.Key(v.key)
	}
	opacityTarget := func() float32 {
		if v.live != nil {
			return v.live.opacity()
		}
		return v.opacity
	}
	blurTarget := func() float32 {
		if v.live != nil {
			return v.live.blur()
		}
		return v.blur * v.scale
	}
	focusTarget := func() float32 {
		// Keep the words aligned with the ball's flight path.
		if v.ball {
			return 1
		}
		if v.live == nil {
			return v.focus
		}
		if !v.live.synced || v.live.read.Get() || v.live.active.Get() < 0 {
			return 1
		}
		return lyricFocusScale(v.live.distance())
	}
	focus := ui.AnimateTo(focusTarget, ui.Animation{Duration: stageFade, Ease: ui.EaseInOut})
	opacity := ui.AnimateTo(opacityTarget, ui.Animation{Duration: stageFade})
	blur := ui.AnimateTo(blurTarget, ui.Animation{Duration: stageFade})
	col.Children(func() {
		line := ui.Column().Style(mygostyle.AlignSelf(mygostyle.Start), mygostyle.Scale(focus.Get), ui.LiveOpacity(opacity))
		line.Blur(func() float64 { return float64(blur.Get()) })
		content := func(active bool) {
			vv := v
			vv.active = active
			vv.feed = nil
			if active && v.ball && v.rig != nil {
				vv.feed = &ballFeed{
					rig: v.rig, look: ballLook{ink: stageInk, radius: min(max(0.11*size, 4), 12)},
					line: v.line, motion: v.motion, motionFn: v.motionFn, top: top, col: col,
					hasNext: v.next.ok, nextText: v.next.text, nextWord: v.next.word,
				}
			}
			ui.Column().Style(mygostyle.Gap(0.1 * size)).Children(func() {
				s.stageLineText(vv, size)
				if v.roman != "" {
					font := ui.Font{Family: st.family, Size: 0.55 * size, Weight: 400}
					e := ui.Text(v.roman).Style(mygostyle.Font(font.Family), mygostyle.FontSize(font.Size), mygostyle.FontWeight(mygostyle.Weight(font.Weight)), mygostyle.TextColor(stageDim))
					if active && len(v.romanWords) > 0 {
						s.sungTextWith(e, v.roman, font, stageInk, stageInk.Alpha(0.5), v.romanWords, 0, 0, sungOptions{state: v.state, stateFn: v.stateFn, shift: v.shift})
					}
				}
				if v.meaning != "" {
					ui.Text(v.meaning).Style(mygostyle.Font(st.family), mygostyle.FontSize(0.5*size), mygostyle.FontWeight(400), mygostyle.TextColor(stageDim))
				}
			})
		}
		if v.live != nil {
			line.Children(func() {
				ui.Dynamic(func() { content(v.live.isActive()) })
			})
		} else {
			line.Children(func() { content(v.active) })
		}
	})
	return col
}

// stageLineText is the words of a line, size big. The line sung now lights
// word by word when its words have times (sungText), has the ball hop over
// them when the ball is on, and, where the style has a glow, has a blurred
// copy of its lit part under it, as the Terminal theme's headings have,
// which a blur of the line's own drawing (Blur) makes: the glow follows the
// words as they light. The ball is the crisp copy's alone.
func (s *shell) stageLineText(v stageLineView, size float32) {
	st := v.style
	font := ui.Font{Family: st.family, Size: size, Weight: st.weight}
	plain := func(ink mygostyle.Color) ui.Element {
		return ui.Text(v.text).Style(mygostyle.Font(st.family), mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(st.weight)), mygostyle.LineHeight(st.leading), mygostyle.TextColor(ink))
	}
	if !v.active {
		plain(stageInk)
		return
	}
	// draw is the line with its sung part in lit and the rest in dim. Its
	// layout of the words has no letter spacing, nor does the line's text.
	draw := func(lit, dim mygostyle.Color, ball bool) ui.Element {
		if len(v.words) == 0 {
			return plain(lit)
		}
		e := ui.Text(v.text).Style(mygostyle.FontSize(size), mygostyle.LineHeight(st.leading), mygostyle.TextColor(lit))
		o := sungOptions{state: v.state, stateFn: v.stateFn, shift: v.shift}
		if ball && v.feed != nil {
			o.ball = v.feed
		}
		return s.sungTextWith(e, v.text, font, lit, dim, v.words, 0, 0, o)
	}
	ui.Box().Children(func() {
		if st.glow > 0 {
			// The glow is the blur's Gaussian, of half the glow's reach, as a
			// text-shadow's is.
			draw(stageInk.Alpha(0.6), mygostyle.Color{}, false).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Right(0), mygostyle.Left(0)).Blur(st.glow * v.scale / 2).PassThrough(true)
		}
		draw(stageInk, stageInk.Alpha(0.5), true)
	})
}

package main

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The floating lyrics' window at 100%, and the least it resizes to.
const floatWidth, floatHeight, floatMinWidth, floatMinHeight = 460, 128, 240, 64

// floatHideAfter is how long the progress and the transport stay after
// the pointer leaves the window.
const floatHideAfter = 1500 * time.Millisecond

// floatArtMax is the most DIPs across the cover is shown at: it is fetched
// so once, and drawn smaller as the window shrinks, rather than fetched
// again at each size.
const floatArtMax = 320

// floatPollEvery is how often a locked floating window, which lets the
// pointer through, looks where the pointer is (floatLock).
const floatPollEvery = 100 * time.Millisecond

// floatLock is the floating window's lock: whether the window is locked as
// the setting FloatLocked says (applied), whether the pointer is over it
// (hover) and over its unlock button (overButton), where that button was
// the frame before, and stop, which ends the polling of the pointer.
type floatLock struct {
	applied, hover, overButton bool
	button                     ui.Rect
	stop                       func()
	init                       bool
	// Signals mirror the lock and pointer checks for the retained view.
	lockedSig, hoverSig, overSig ui.Signal[bool]
}

// OpenFloat opens the floating lyrics: a clear window with no frame over
// the others, which resizes, with the cover of what plays, the line of its
// lyrics sung now and the one under it, and the song and the transport
// under them, as the window has room for.
func OpenFloat(a *app.App) *mygo.Window {
	registerFonts()
	s := newShell(a, a.GoPlayer())
	s.attach(mygo.NewWindow(mygo.WindowOptions{
		Title:             locales.FloatWindowTitle(),
		Width:             floatWidth,
		Height:            floatHeight,
		MinWidth:          floatMinWidth,
		MinHeight:         floatMinHeight,
		Frameless:         true,
		Transparent:       true,
		DisableShadow:     true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		StateKey:          "float",
		Content:           ui.View(s.floatView),
	}))
	trackPointer(s.win)
	s.follow(func() { s.pollFloatPointer(false) })
	return s.win
}

// floatLayout is what the floating lyrics show at a window's size: the
// cover where it is wide enough, the line under the one sung where it is
// tall enough, and the song and the transport under them where it is
// taller still.
type floatLayout struct {
	pad, art, size           float32
	second, bar, meta, times bool
}

// floatLayoutOf is the layout of a window w by h DIPs; bar is whether
// the progress and the transport show over it on hover. The cover gives its
// room up first, so that the progress beside the transport stays long
// enough to seek with, and then the progress's times.
func floatLayoutOf(w, h float32) floatLayout {
	l := floatLayout{pad: 14}
	if h < 90 {
		l.pad = 10
	}
	inner := h - 2*l.pad
	l.bar = h >= 110
	l.second = h >= 84
	room := w - 3*l.pad - 330 // what the column, at its least, leaves the cover
	if !l.bar {
		room = w - 3*l.pad - 200
	}
	if a := min(inner, w*0.28, floatArtMax, room); a >= 40 {
		l.art = a
	}
	column := w - 2*l.pad - l.art
	if l.art > 0 {
		column -= l.pad
	}
	// The words grow with the room the window gives them, so that a large
	// window is not mostly empty: about a third of its height with the line
	// under, half without, and narrow enough to show a few words across.
	share := float32(0.3)
	if !l.second {
		share = 0.5
	}
	l.size = max(15, min(inner*share, column*0.09, 64))
	l.meta = h >= 100
	l.times = column >= 290
	return l
}

// floatView draws the floating lyrics. Dragging it anywhere but its
// buttons moves the window, and its edges resize it; its menu, on a right
// click, plays or pauses, opens MixMusic, locks it or closes it. It has
// no ground but under the pointer, its words white on a dark edge. Locked
// (followFloatLock), it shows the lyrics alone, and its unlock button
// while the pointer is over it.
func (s *shell) floatView() {
	c := ui.Current()
	m := s.usePlayback(c)
	// TODO(mygo 1.0): followArtwork still reads s.st.Current; it needs the
	// artwork accent state to follow playbackui signals.
	s.followArtwork()
	k := &s.lk
	t := k.theme
	t.Background = style.Transparent
	c.SetTheme(&t)
	if !s.fl.init {
		s.fl.init = true
		s.fl.lockedSig.Set(s.set.FloatLocked)
		s.fl.hoverSig.Set(s.fl.hover)
		s.fl.overSig.Set(s.fl.overButton)
	}
	locked := &s.fl.lockedSig
	s.followFloatLock(locked.Peek())
	ui.Watch(locked.Get, func(on, _ bool) { s.followFloatLock(on) })
	layout := ui.NewMemo(func() floatLayout {
		sz := c.Size().Get()
		l := floatLayoutOf(sz.Width, sz.Height)
		if locked.Get() {
			l.art, l.bar, l.meta = 0, false, false
		}
		return l
	})
	hover := ui.NewSignal(false)
	seeking := ui.NewSignal(false)
	hoverSig := ui.NewMemo(func() bool { return hover.Get() || seeking.Get() })
	bar := ui.NewAnimated(0, ui.Smooth)
	ui.Watch(func() bool { return layout.Get().bar && hoverSig.Get() }, func(on, _ bool) {
		a := ui.Smooth
		if !on {
			a.Delay = floatHideAfter
		}
		bar.Animate(b2f(on), a)
	})
	ground := ui.NewAnimated(0, ui.Smooth)
	ui.Watch(hoverSig.Get, func(on, _ bool) {
		a := ui.Smooth
		if !on {
			a.Delay = floatHideAfter
		}
		ground.Animate(b2f(on), a)
	})
	rise := ui.NewMemo(func() float32 {
		if c.Preferences().ReduceMotion {
			return 0
		}
		return 8
	})
	unlock := ui.NewAnimated(0, ui.Smooth)
	ui.Watch(func() bool { return locked.Get() && (s.fl.hoverSig.Get() || s.fl.overSig.Get()) }, func(on, _ bool) {
		a := ui.Smooth
		if !on {
			a.Delay = floatHideAfter
		}
		unlock.Animate(b2f(on), a)
	})
	// A dark edge round the white words, crisp over any desktop; a blurred
	// shadow alone reads as a smudge on white.
	root := ui.Row().Style(
		style.Width(style.Fill), style.Height(style.Fill), style.Radius(22),
		style.Padding(func() float32 { return layout.Get().pad }),
		style.Gap(func() float32 { return layout.Get().pad }),
		style.Align(style.Center), style.TextColor(style.RGB(255, 255, 255)), style.Font(k.body),
		ui.TextStroke(3, style.RGBA(0, 0, 0, 0.6)),
		ui.TextShadow(0, 1, 2, style.RGBA(0, 0, 0, 0.35)),
		style.Dynamic(func() style.Attr {
			if locked.Get() {
				return style.Attr{}
			}
			// A ground under the pointer alone, to see the window to drag and
			// resize; never clear, as a window's clear pixels let clicks through.
			return style.Background(k.bg.Alpha(max(0.01, 0.55*ground.Get())))
		}),
	).DragWindow()
	root.OnHover(func(in bool) { hover.Set(in) })
	root.ContextMenu(func(menu *ui.Menu) {
		// The menu plays and pauses too: the transport shows only on hover.
		if _, ok := m.CurrentTrack(); ok {
			menu.Item(playbackui.ToggleLabel(m)).OnClick(func() {
				m.Toggle()
			})
		}
		menu.Item(locales.MiniRowOpen()).OnClick(func() {
			go s.svc.System.ShowMainWindow()
		})
		menu.Item(locales.FloatLock()).OnClick(func() {
			s.lockFloat(true)
		})
		menu.Item(locales.FloatClose()).OnClick(func() {
			go s.win.Close()
		})
	})
	reduce := ui.NewMemo(func() bool { return c.Preferences().ReduceMotion })
	root.Children(func() {
		ui.Show(func() bool { return locked.Get() && unlock.Get() > 0.01 }, func() {
			b := s.miniButton("float-unlock", "unlock", locales.FloatUnlock(), false, 28, 16)
			b.Style(
				style.Position(style.Absolute), style.Top(4), style.Right(4),
				style.Background(k.surface),
				style.Opacity(func() float32 { return unlock.Get() }),
			)
			b.OnClick(func() { s.lockFloat(false) })
			ui.AfterFrame(func() {
				if b.Valid() {
					s.fl.button = b.Bounds()
				}
			})
		}, func() {
			s.fl.button = ui.Rect{}
		})
		ui.Show(func() bool { return layout.Get().art > 0 }, func() {
			s.floatCover(m, layout)
		})
		ui.Column().Style(style.Grow(1), style.AlignSelf(style.Stretch), style.MinWidth(0)).Children(func() {
			ui.Show(func() bool { return layout.Get().meta }, func() {
				meta := func() float32 { return max(11, layout.Get().size*0.38) }
				ui.Row().Style(style.Gap(6), style.MinWidth(0)).Children(func() {
					ui.Text(func() string {
						if t := m.Track.Get(); t.Present {
							return t.Track.Title
						}
						return k.words(locales.MiniRowNothingPlaying())
					}).Style(
						style.FontSize(meta), style.FontWeight(600), style.SingleLine(true), style.NoShrink(true),
						style.MaxWidth(func() float32 { return meta() * 16 }),
					)
					ui.Text(func() string {
						if t := m.Track.Get(); t.Present {
							return names(t.Track.Artists)
						}
						return locales.MiniRowPlaySomething()
					}).Style(
						style.FontSize(meta), style.TextColor(style.RGB(255, 255, 255).Alpha(0.85)),
						style.SingleLine(true), style.MinWidth(0),
					)
				})
			})
			ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Justify(style.Center), style.Overflow(style.Clip)).Children(func() {
				s.floatLyricView(m, layout, bar, seeking, reduce)
			})
			ui.Show(func() bool { return bar.Get() > 0.01 }, func() {
				// The progress under the lyrics, the transport at the far end.
				ui.Row().Key("float-bar").Style(
					style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0),
					style.Gap(10), style.Align(style.Center),
					style.Opacity(func() float32 { return bar.Get() }),
					style.Y(func() float32 { return (1 - bar.Get()) * rise.Get() }),
				).Children(func() {
					s.floatProgress(m, layout, seeking, reduce)
					s.floatControls(m)
				})
			})
		})
	})
}

// floatLyricAt is the floating lyric at the line at, with the next line
// or the one under it, for the synced lines lines.
func floatLyricAt(lines []lyrics.Line, latin []string, how string, at int, shift time.Duration) floatLyric {
	if at < 0 {
		return floatLyric{at: -1, first: "♪", second: notchLine(lines, latin, how, 0), shift: shift}
	}
	if at >= len(lines) {
		at = len(lines) - 1
	}
	f := floatLyric{at: at, first: notchLine(lines, latin, how, at), second: notchUnder(latin, how, at), shift: shift}
	if f.second == "" && at+1 < len(lines) {
		f.second = notchLine(lines, latin, how, at+1)
	}
	f.from, f.to = ms(lines[at].TimeMs), ms(lines[at].TimeMs)+5*time.Second
	if at+1 < len(lines) {
		f.to = ms(lines[at+1].TimeMs)
	} else if w := lines[at].Words; len(w) > 0 {
		f.to = ms(w[len(w)-1].EndMs)
	}
	if f.first == lines[at].Text {
		f.words = lines[at].Words
	}
	return f
}

// floatLyricNote is a one-line floating lyric note, as "♪" or why there
// are no timed lyrics.
func floatLyricNote(text string) floatLyric {
	return floatLyric{at: -2, first: text}
}

// floatLyricView is the line sung now, lit word by word when the lyrics
// time their words, over the line under it, as opaque as under. A new
// line grows out of the line under the last, where it was, as the last
// rises out: by transforms and opacity alone, so the window lays nothing
// out on the way. The line keeps to one row: one longer than the window
// scrolls across it as it is sung (floatScrollBy).
func (s *shell) floatLyricView(m *playbackui.Model, layout *ui.Memo[floatLayout], bar *ui.Animated, seeking *ui.Signal[bool], reduce *ui.Memo[bool]) {
	k := &s.lk
	ui.DynamicOn(func() string {
		t := m.Track.Get()
		if !t.Present {
			return ""
		}
		return t.Track.ID
	}, func(id string) {
		if id == "" {
			f := floatLyricNote("♪")
			s.floatLyricBlock(m, media.Track{}, nil, nil, &f, layout, bar, reduce)
			return
		}
		t := m.Track.Peek().Track
		if t.IsEpisode() {
			f := floatLyricNote("♪")
			s.floatLyricBlock(m, media.Track{}, nil, nil, &f, layout, bar, reduce)
			return
		}
		l := fetch(s, "lyrics:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
		// TODO(mygo 1.0): fetch's loaded result is not a signal yet; an
		// asynchronous lyrics answer does not update this branch by itself.
		note := ""
		switch {
		case !l.done:
			note = locales.NotchPanelLyricsLooking()
		case l.err != nil:
			note = "♪"
		case l.value.Instrumental:
			note = locales.NotchPanelInstrumental()
		case !l.value.Synced || len(l.value.Lines) == 0:
			note = locales.NotchPanelNoTimed()
		}
		if note != "" {
			f := floatLyricNote(note)
			s.floatLyricBlock(m, media.Track{}, nil, nil, &f, layout, bar, reduce)
			return
		}
		ly := l.value
		lines := ly.Lines
		latin, how := s.latinLines(t, ly)
		at := ui.NewMemo(func() int {
			pos := playbackLyricsAt(s, m, t, ly)
			return sort.Search(len(lines), func(i int) bool { return ms(lines[i].TimeMs) > pos }) - 1
		})
		shift := lyricsTimingShift(s, m.Source.Peek().Speed, t, ly)
		type lineKey struct {
			id   string
			at   int
			size float32
		}
		ui.DynamicOn(func() lineKey {
			return lineKey{id: id, at: at.Get(), size: layout.Get().size}
		}, func(key lineKey) {
			f := floatLyricAt(lines, latin, how, key.at, shift)
			s.floatLyricBlock(m, t, &ly, lines, &f, layout, bar, reduce)
		})
		_ = k
	})
}

// floatLyricBlock builds one line of floating lyrics and the line under
// it, with Enter/Exit transitions.
func (s *shell) floatLyricBlock(m *playbackui.Model, t media.Track, ly *lyrics.Lyrics, lines []lyrics.Line, f *floatLyric, layout *ui.Memo[floatLayout], bar *ui.Animated, reduce *ui.Memo[bool]) {
	k := &s.lk
	lyric := *f
	text := lyric.first
	small := func() float32 { return max(11, layout.Get().size*0.62) }
	down := func() float32 { return (layout.Get().size+small())*0.6 + 2 }
	ui.Column().Style(style.Gap(2), style.MinWidth(0)).Children(func() {
		// No ground under them: the cover's colours could be the wallpaper's.
		white := style.RGB(255, 255, 255)
		second := white.Alpha(0.85)
		view := ui.Box().Style(
			style.MinWidth(0), style.Align(style.Start), style.Origin(0, 0.5),
			style.Dynamic(func() style.Attr {
				if reduce.Get() {
					return style.Attr{}
				}
				size := layout.Get().size
				downV := down()
				return style.Of(
					ui.Animate(&ui.Transition{Animation: lyricsSpring, Pose: true, Opacity: true}),
					style.Enter(style.Y(downV), style.Scale(small()/size), style.Opacity(0.5)),
					style.Exit(style.Y(-downV), style.Scale(0.9), style.Opacity(0)),
				)
			}),
		)
		var line ui.Element
		view.Children(func() {
			textEl := func() ui.Element {
				return ui.Text(text).Style(
					style.FontSize(func() float32 { return layout.Get().size }),
					style.FontWeight(700), style.NoWrap(true),
				)
			}
			if len(lyric.words) == 0 {
				line = textEl().Style(style.TextColor(white))
			} else {
				// A line lit word by word paints its glyphs in Draw, under its
				// own text's edge and shadow: those come from a clear copy
				// behind it, and it takes none.
				line = ui.Box().Children(func() {
					textEl().Style(style.TextColor(style.Transparent))
					// TODO(mygo 1.0): sungText/lyricswords.go still uses
					// ui.Local and reads s.st for the song clock; it needs its
					// own signal-based migration.
					s.sungText(textEl(), text,
						ui.Font{Family: k.body, Size: layout.Peek().size, Weight: 700},
						white, white.Alpha(0.55), lyric.words, lyric.shift, 0, 0).
						Style(
							style.Position(style.Absolute), style.Top(0), style.Left(0),
							ui.TextStroke(0, style.Transparent),
							ui.TextShadow(0, 0, 0, style.Transparent),
						)
				})
			}
			line.Style(style.NoWrap(true), style.NoShrink(true))
			// The widths are the frame before's: a new line starts unscrolled.
			lineW := ui.NewSignal(float32(0))
			viewW := ui.NewSignal(float32(0))
			ui.AfterFrame(func() {
				lw := line.LayoutBounds().W
				vw := view.LayoutBounds().W
				if lw != lineW.Peek() {
					lineW.Set(lw)
				}
				if vw != viewW.Peek() {
					viewW.Set(vw)
				}
			})
			// Only a line wider than the window clips: a clip that grows with
			// the line costs the GPU a mask each frame of the way.
			view.Style(style.Dynamic(func() style.Attr {
				if lineW.Get() > viewW.Get() {
					return style.Overflow(style.Clip)
				}
				return style.Attr{}
			}))
			if lines != nil && ly != nil && lyric.to > lyric.from {
				// TODO(mygo 1.0): scroll uses the time-fraction position; the
				// word-based sungX needs persuade from migrated lyricswords.
				scroll := ui.AnimateTo(func() float32 {
					lw, vw := lineW.Get(), viewW.Get()
					if lw <= vw {
						return 0
					}
					at := playbackLyricsAt(s, m, t, *ly)
					x := lw * min(max(float32(at-lyric.from)/float32(lyric.to-lyric.from), 0), 1)
					return -floatScrollBy(x, lw, vw)
				}, ui.Animation{Duration: 250 * time.Millisecond, Ease: ui.Linear})
				line.Style(style.X(func() float32 { return scroll.Get() }))
			}
		})
		ui.Show(func() bool { return layout.Get().second && lyric.second != "" }, func() {
			ui.Text(lyric.second).Style(
				style.FontSize(small), style.TextColor(second), style.SingleLine(true), style.MinWidth(0),
				style.Opacity(func() float32 { return 1 - bar.Get() }),
				style.Dynamic(func() style.Attr {
					if reduce.Get() {
						return style.Attr{}
					}
					return style.Of(
						ui.Animate(&ui.Transition{Animation: lyricsSpring, Pose: true, Opacity: true}),
						style.Enter(style.Y(small()), style.Opacity(0)),
						style.Exit(style.Opacity(0)),
					)
				}),
			)
		})
	})
}

// floatLineKey tells one line of the floating lyrics from the next, and
// from the same line of another song.
type floatLineKey struct {
	id string
	at int
}

// floatUnderKey is floatLineKey for the line under it.
type floatUnderKey floatLineKey

// floatCover is the cover of what plays, size DIPs across.
func (s *shell) floatCover(m *playbackui.Model, layout *ui.Memo[floatLayout]) {
	size := func() float32 { return layout.Get().art }
	bmp := func() *ui.Bitmap {
		t := m.Track.Get()
		if !t.Present {
			return nil
		}
		return s.art.get(s.artAt(t.Track.Artwork, floatArtMax), s.artPixels(floatArtMax))
	}
	art := ui.Box().Key("float-art").Style(
		style.Width(size), style.Height(size), style.NoShrink(true),
		style.Radius(func() float32 { return min(12, size()/5) }),
		style.Overflow(style.Clip),
		style.Dynamic(func() style.Attr {
			if bmp() == nil {
				return style.Background(s.lk.surface3)
			}
			return style.Attr{}
		}),
	)
	art.Children(func() {
		// TODO(mygo 1.0): artwork cache loads are not signals yet.
		ui.Dynamic(func() {
			if b := bmp(); b != nil {
				ui.Image(b).Fit(ui.Cover).Style(style.Width(size), style.Height(size))
			}
		})
	})
}

// floatKnobStyle paints a floating seek slider's knob in the theme's look.
func floatKnobStyle(t *ui.Theme, k ui.Rect, held float32, focus bool) func(p *ui.Painter) {
	face, rim, drop := style.RGB(255, 255, 255), style.RGBA(0, 0, 0, 0.22), style.RGBA(0, 0, 0, 0.14)
	if t.Dark {
		face, rim, drop = style.RGB(224, 225, 225), style.RGBA(0, 0, 0, 0.7), style.RGBA(0, 0, 0, 0.3)
	}
	rad := k.H / 2
	return func(p *ui.Painter) {
		if held > 0 {
			p.Shadow(k, rad, 0, 8, 14, -3, drop.Alpha(held))
		}
		if held < 1 {
			p.Shadow(k, rad, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.08*(1-held)))
			p.Shadow(k, rad, 0, 1.5, 7, 0, style.RGBA(0, 0, 0, 0.1*(1-held)))
			p.Fill(k, face.Alpha(1-held), rad)
		}
		if held > 0 {
			p.Border(k, rim.Alpha(held), 1, rad)
			p.Border(ui.Rect{X: k.X + 1, Y: k.Y + 1, W: k.W - 2, H: k.H - 2}, style.RGBA(255, 255, 255, 0.25*held), 1, rad-1)
		}
		if focus {
			p.FocusRing(k, rad)
		}
	}
}

// floatProgress is where the track is, between its time and its length,
// and seeks once the user lets go, as the player bar's progress does. A
// live stream, or a track that loads, has no seeking.
func (s *shell) floatProgress(m *playbackui.Model, layout *ui.Memo[floatLayout], seeking *ui.Signal[bool], reduce *ui.Memo[bool]) {
	c := ui.Current()
	k := &s.lk
	seekVal := ui.NewSignal(m.Position.Peek().Seconds())
	hover := ui.NewSignal(false)
	focus := ui.NewSignal(false)
	ui.Watch(func() float64 { return m.Position.Get().Seconds() }, func(pos, _ float64) {
		if !seeking.Peek() {
			seekVal.Set(pos)
		}
	})
	dur := func() time.Duration { return playbackDuration(m) }
	hi := func() float64 { return max(dur().Seconds(), 1) }
	at := func() time.Duration {
		return time.Duration(seekVal.Get() * float64(time.Second))
	}
	ui.Row().Style(style.Grow(1), style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
		ui.Show(func() bool { return layout.Get().times }, func() {
			ui.Text(func() string { return clock(at()) }).Style(
				style.FontSize(10), style.TextColor(k.muted), style.FontFeatures("tnum"), style.NoShrink(true),
			)
		})
		t := c.Theme()
		kw := t.Space(5)
		seek := ui.SliderBase(seekVal, 0, hi).Key("float-seek").Style(
			style.Grow(1), style.MinWidth(0), style.Height(t.Space(5)),
			style.Padding(0, kw/2, 0, kw/2),
		).FocusRing(false).Label(locales.PlayerSeek()).
			Disabled(func() bool {
				return !m.Current.Get().Present || m.Loading.Get() || m.Source.Get().Live
			})
		seek.OnHover(func(in bool) { hover.Set(in) })
		seek.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				seeking.Set(true)
			case ui.PointerRelease, ui.PointerCancel:
				if seeking.Peek() {
					seeking.Set(false)
					if m.Current.Get().Present && !m.Source.Get().Live {
						m.Seek(time.Duration(seekVal.Peek() * float64(time.Second)))
					}
				}
			}
		})
		seek.OnChange(func() {
			if !seeking.Peek() && m.Current.Get().Present && !m.Source.Get().Live {
				m.Seek(time.Duration(seekVal.Peek() * float64(time.Second)))
			}
		})
		ui.Watch(func() bool { return seek.FocusVisible() }, func(v, _ bool) { focus.Set(v) })
		rtl := ui.NewMemo(func() bool { return c.Direction() == ui.RightToLeft })
		rise := ui.AnimateTo(func() float32 {
			if !s.set.WavyProgress {
				return 0
			}
			return b2f(m.Playing.Get() && !m.Loading.Get())
		}, ui.Animation{Duration: max(waveEase, time.Millisecond), Ease: ui.EaseOut})
		heldV := ui.AnimateTo(func() float32 {
			if seeking.Get() {
				return 1
			}
			return 0
		}, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut})
		var points [][2]float32
		seek.Draw(func(p *ui.Painter, r ui.Rect) {
			d := playbackDuration(m)
			rightToLeft := rtl.Peek()
			still := reduce.Peek()
			fracV := float32(0)
			if d > 0 {
				fracV = float32(min(max(seekVal.Peek()/max(d.Seconds(), 1), 0), 1))
			}
			riseV, held := rise.Peek(), heldV.Peek()
			h := t.Space(1.5)
			cy := r.Y + t.Space(2.5)
			track := ui.Rect{X: r.X, Y: cy - h/2, W: r.W, H: h}
			mirror := func(x float32) float32 {
				if rightToLeft {
					return r.X + r.W - (x - r.X)
				}
				return x
			}
			x := r.X + kw/2 + (r.W-kw)*fracV
			kh, kww := t.Space(4), t.Space(5)
			g := 1 + 0.35*held
			knob := ui.Rect{X: mirror(x) - kww*g/2, Y: cy - kh*g/2, W: kww * g, H: kh * g}
			if held > 0 {
				p.Fill(knob, style.RGBA(255, 255, 255, 0.1*held), knob.H/2)
			}
			played := x - track.X
			waving := s.set.WavyProgress && riseV > 0 && played > h
			if !waving {
				p.Fill(track, style.Palette.Border, h/2)
				p.Fill(ui.Rect{X: min(mirror(track.X), mirror(x)), Y: track.Y, W: played, H: h}, style.Palette.Accent, h/2)
			} else {
				rest := ui.Rect{X: x - h/2, Y: track.Y, W: track.X + track.W - (x - h/2), H: h}
				if rightToLeft {
					rest.X = mirror(track.X + track.W)
				}
				p.Fill(rest, style.Palette.Border, h/2)
				strokeWave(p, &points, track.X+h/2, x-h/2, cy, h, riseV*waveHeight, still, mirror, style.Palette.Accent)
			}
			// TODO(mygo 1.0): paintMarks still reads s.st.Parts/Highlight.
			s.paintMarks(p, ui.Rect{X: r.X + kw/2, Y: track.Y, W: r.W - kw, H: h}, d, rightToLeft)
			floatKnobStyle(t, knob, held, focus.Peek())(p)
		})
		ui.Effect(func() {
			seekVal.Get()
			seeking.Get()
			focus.Get()
			hover.Get()
			m.Duration.Get()
			m.Track.Get()
			rtl.Get()
			reduce.Get()
			rise.Get()
			heldV.Get()
			seek.Repaint()
		})
		ui.Show(func() bool { return layout.Get().times }, func() {
			ui.Text(func() string { return clockLength(dur()) }).Style(
				style.FontSize(10), style.TextColor(k.muted), style.FontFeatures("tnum"), style.NoShrink(true),
			)
		})
	})
}

// floatControls are the transport, with the like button, as the mini
// player has them.
func (s *shell) floatControls(m *playbackui.Model) {
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		s.miniButton("float-previous", "previous", locales.PlayerPrevious(), false, 30, 18).OnClick(func() {
			s.prevTrack()
		})
		pulse := playbackPulse(func() bool { return playbackPulses(m) })
		toggle := s.playbackToggleButton("float-toggle", m, 34, 16, func() bool { return playbackToggleDisabled(m) })
		toggle.Style(ui.LiveOpacity(pulse))
		s.miniButton("float-next", "next", locales.PlayerNext(), false, 30, 18).OnClick(func() {
			s.nextTrack()
		})
		ui.Show(func() bool { return m.Track.Get().Present }, func() {
			ui.Dynamic(func() {
				if t := m.Track.Get(); t.Present {
					s.likeButton("float-like", t.Track, 16)
				}
			})
		})
		s.miniButton("float-lock", "lock", locales.FloatLock(), false, 30, 16).OnClick(func() {
			s.lockFloat(true)
		})
	})
}

// lockFloat locks the floating window, or unlocks it, in the settings,
// which every window follows: the floating one with followFloatLock, the
// tray's and the player bar's items with their checks.
func (s *shell) lockFloat(on bool) {
	s.set.FloatLocked = on
	s.save()
	s.fl.lockedSig.Set(on)
}

// followFloatLock locks the floating window, or unlocks it, once the
// setting changed. Locked, the window lets the pointer through, and shows
// no ground on hover; it looks where the pointer is every floatPollEvery
// to show its unlock button, and lets the pointer in over that button
// alone (pollFloatPointer).
func (s *shell) followFloatLock(on bool) {
	if on == s.fl.applied || s.win == nil {
		return
	}
	s.fl.applied = on
	w := s.win
	w.SetIgnoreMouseEvents(on)
	if !on {
		s.pollFloatPointer(false)
		return
	}
	if s.fl.stop != nil {
		s.fl.stop()
		s.fl.stop = nil
	}
	t, done := time.NewTicker(floatPollEvery), make(chan struct{})
	go func() {
		defer t.Stop()
		for {
			select {
			case <-t.C:
				mygo.RunOnMain(func() { s.pollFloatPointer(true) })
			case <-done:
				return
			}
		}
	}()
	s.fl.stop = sync.OnceFunc(func() { close(done) })
}

// pollFloatPointer looks where the pointer is over the locked floating
// window: over the window, it shows the unlock button, and over that
// button, it lets the pointer in, to click it. Called with on false, it
// stops looking, as the window unlocks or closes. Main thread.
func (s *shell) pollFloatPointer(on bool) {
	if !on {
		if s.fl.stop != nil {
			s.fl.stop()
			s.fl.stop = nil
		}
		// A poll queued on the main thread before may still run: it finds
		// the window unlocked, or closed, and looks no more.
		s.fl.applied, s.fl.hover, s.fl.overButton = false, false, false
		s.fl.hoverSig.Set(false)
		s.fl.overSig.Set(false)
		return
	}
	if !s.fl.applied {
		return
	}
	x, y, in := cursorIn(s.win)
	if over := in && s.fl.button.Contains(ui.Point{X: x, Y: y}); over != s.fl.overButton {
		s.fl.overButton = over
		s.fl.overSig.Set(over)
		s.win.SetIgnoreMouseEvents(!over)
	}
	if in != s.fl.hover {
		s.fl.hover = in
		s.fl.hoverSig.Set(in)
	}
}

// floatLyric is what the floating lyrics show of the lyrics: the line
// sung now, its index (-1 before the first, -2 for a note in place of
// lyrics), its words when the lyrics time them, the line under it, and
// when the line is sung from and to, and how far the user moved the
// lyrics (lyricsShift).
type floatLyric struct {
	at            int
	first, second string
	words         []lyrics.Word
	from, to      time.Duration
	shift         time.Duration
}

// floatScrollBy is how far a line lineW wide scrolls in a window viewW
// wide once it is sung x into it: none until x is 40% into the window,
// then as far as keeps x there, and no further than the line's end.
func floatScrollBy(x, lineW, viewW float32) float32 {
	return min(max(x-0.4*viewW, 0), max(lineW-viewW, 0))
}

// sungX is how far into the first row of the line the words are sung at
// at: the end of the last word sung, or the part sung of the one being
// sung, as sungLine.light lights them.
func (g *sungLayout) sungX(words []lyrics.Word, at time.Duration) float32 {
	if len(g.rows) == 0 {
		return 0
	}
	var x float32
	for _, cell := range g.rows[0].cells {
		w := words[cell.word]
		start, end := ms(w.StartMs), ms(w.EndMs)
		if at < start {
			continue
		}
		f := float32(1)
		if at < end {
			f = float32(at-start) / float32(end-start)
		}
		x = max(x, cell.x0+(cell.x1-cell.x0)*f)
	}
	return x
}

// floatLines are the lines of lyrics the floating lyrics show of t, from
// the lyrics Catalog.Lyrics keeps (floatText), or why there are none.
func (s *shell) floatLines(t media.Track) floatLyric {
	note := func(text string) floatLyric { return floatLyric{at: -2, first: text} }
	if t.IsEpisode() {
		return note("♪")
	}
	l := fetch(s, "lyrics:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	switch {
	case !l.done:
		return note(locales.NotchPanelLyricsLooking())
	case l.err != nil:
		return note("♪")
	case l.value.Instrumental:
		return note(locales.NotchPanelInstrumental())
	case !l.value.Synced || len(l.value.Lines) == 0:
		return note(locales.NotchPanelNoTimed())
	}
	lines := l.value.Lines
	latin, how := s.latinLines(t, l.value)
	st := s.p.State()
	shift := lyricsTimingShift(s, st.Speed, t, l.value)
	pos := st.Position + lyricsLead(st.Speed) + shift
	f := floatText(lines, latin, how, pos)
	f.shift = shift
	if f.at >= 0 && f.first == lines[f.at].Text {
		f.words = lines[f.at].Words
	}
	return f
}

// floatText is the line of synced lyrics sung at pos, with the line in
// Latin letters under it when the user shows them so, or else the next
// line; before the first line, a note over it.
func floatText(lines []lyrics.Line, latin []string, how string, pos time.Duration) floatLyric {
	at := sort.Search(len(lines), func(i int) bool { return ms(lines[i].TimeMs) > pos }) - 1
	if at < 0 {
		return floatLyric{at: -1, first: "♪", second: notchLine(lines, latin, how, 0)}
	}
	f := floatLyric{at: at, first: notchLine(lines, latin, how, at), second: notchUnder(latin, how, at)}
	if f.second == "" && at+1 < len(lines) {
		f.second = notchLine(lines, latin, how, at+1)
	}
	f.from, f.to = ms(lines[at].TimeMs), ms(lines[at].TimeMs)+5*time.Second
	if at+1 < len(lines) {
		f.to = ms(lines[at+1].TimeMs)
	} else if w := lines[at].Words; len(w) > 0 {
		f.to = ms(w[len(w)-1].EndMs)
	}
	return f
}

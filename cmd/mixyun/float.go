package main

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	s.st = s.p.State()
	s.followArtwork()
	k := &s.lk
	t := k.theme
	t.Background = style.Transparent
	c.SetTheme(&t)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	l := floatLayoutOf(c.Size())
	locked := s.followFloatLock()
	if locked {
		l.art, l.bar, l.meta = 0, false, false
	}
	cur, ok := s.st.Current()
	title, artists := k.words(locales.MiniRowNothingPlaying()), locales.MiniRowPlaySomething()
	ly := floatLyric{at: -2, first: "♪"}
	if ok {
		title, artists = cur.Track.Title, names(cur.Track.Artists)
		ly = s.floatLines(cur.Track)
	}
	// A dark edge round the white words, crisp over any desktop; a blurred
	// shadow alone reads as a smudge on white.
	// TODO(mygo 1.0): .Padding(l.pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(l.pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Font(k.body) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(22), style.Padding(l.pad), style.Gap(l.pad), style.Align(style.Center), style.TextColor(style.RGB(255, 255, 255)), style.Font(k.body), ui.TextStroke(3, style.RGBA(0, 0, 0, 0.6)), ui.TextShadow(0, 1, 2, style.RGBA(0, 0, 0, 0.35))).DragWindow()

	root.ContextMenu(func(m *ui.Menu) {
		// The menu plays and pauses too: the transport shows only on hover.
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if _, label := toggleOf(s.st); ok && m.Item(label).Chosen() {
			s.p.Toggle()
		}
		m.Item(locales.MiniRowOpen()).OnClick(func() {
			go s.svc.System.ShowMainWindow()
		})
		m.Item(locales.FloatLock()).OnClick(func() {
			s.lockFloat(true)
		})
		m.Item(locales.FloatClose()).OnClick(func() {
			go s.win.Close()
		})
	})
	// The progress and the transport show while the pointer is over the
	// window, or drags the progress, over the line under the one sung.
	// They hide floatHideAfter after the pointer leaves.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hover := root.Hovered() || s.seeking
	anim := ui.Smooth
	if !hover {
		anim.Delay = floatHideAfter
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	bar := root.AnimateTo("bar", b2f(l.bar && hover), anim)
	if !locked {
		// A ground under the pointer alone, to see the window to drag and
		// resize; never clear, as a window's clear pixels let clicks through.
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		root.Background(k.bg.Alpha(max(0.01, 0.55*root.AnimateTo("ground", b2f(hover), anim))))
	}
	rise := float32(8)
	if c.Preferences().ReduceMotion {
		rise = 0
	}
	unlock := float32(0)
	if locked {
		// It stays as the progress does once the pointer leaves.
		on := s.fl.hover || s.fl.overButton
		a := ui.Smooth
		if !on {
			a.Delay = floatHideAfter
		}
		unlock = root.AnimateTo("unlock", b2f(on), a)
	}
	root.Children(func() {
		if unlock > 0.01 {
			// TODO(mygo 1.0): .Background(k.surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := s.miniButton("float-unlock", "unlock", locales.FloatUnlock(), false, 28, 16).
				Style(style.Position(style.Absolute), style.Top(4), style.Right(4), style.Background(k.surface), style.Opacity(unlock))
			s.fl.button = b.Bounds()
			b.OnClick(func() {
				s.lockFloat(false)
			})
		} else {
			s.fl.button = ui.Rect{}
		}
		if l.art > 0 {
			s.floatCover(cur.Track, ok, l.art)
		}
		ui.Column().Style(style.Grow(1), style.AlignSelf(style.Stretch), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if l.meta {
				meta := max(11, l.size*0.38)
				ui.Row().Style(style.Gap(6), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(meta) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .MaxWidth(meta * 16) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).Style(style.FontSize(meta), style.FontWeight(600), style.SingleLine(true), style.NoShrink(true), style.MaxWidth(meta*16))
					// TODO(mygo 1.0): .FontSize(meta) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(style.RGB(255, 255, 255).Alpha(0.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(artists).Style(style.FontSize(meta), style.TextColor(style.RGB(255, 255, 255).Alpha(0.85)), style.SingleLine(true), style.MinWidth(0))
				})
			}
			ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Justify(style.Center), style.Overflow(style.Clip)).Children(func() {
				s.floatLyricView(cur.Track.ID, ly, l, 1-bar)
			})
			if bar < 0.01 {
				return
			}
			// The progress under the lyrics, the transport at the far end.
			// TODO(mygo 1.0): .Opacity(bar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			ui.Row().Key("float-bar").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Gap(10), style.Align(style.Center), style.Opacity(bar)).Translate(0, (1-bar)*rise).Children(func() {
				s.floatProgress(ok, l.times)
				s.floatControls(cur.Track, ok)
			})
		})
	})
}

// floatLyricView is the line sung now, lit word by word when the lyrics
// time their words, over the line under it, as opaque as under. A new
// line grows out of the line under the last, where it was, as the last
// rises out: by transforms and opacity alone, so the window lays nothing
// out on the way. The line keeps to one row: one longer than the window
// scrolls across it as it is sung (floatScrollBy).
func (s *shell) floatLyricView(id string, ly floatLyric, l floatLayout, under float32) {
	c := ui.Current()
	k := &s.lk
	small := max(11, l.size*0.62)
	// From the middle of the line to that of the line under it, about.
	down := (l.size+small)*0.6 + 2
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	tr := ui.ElementTransition{
		Animation: &lyricsSpring,
		Enter:     &ui.Motion{Y: down, Scale: small / l.size, Opacity: 0.5},
		Exit:      &ui.Motion{Y: -down, Scale: 0.9, Opacity: 0},
	}
	underTr := ui.ElementTransition{
		Animation: &lyricsSpring,
		Enter:     &ui.Motion{Y: small, Opacity: 0},
		Exit:      &ui.Motion{Opacity: 0}, // the new line grows over it
	}
	if c.Preferences().ReduceMotion {
		tr = ui.ElementTransition{Duration: -1}
		underTr = tr
	}
	ui.Column().Style(style.Gap(2), style.MinWidth(0)).Children(func() {
		// No ground under them: the cover's colours could be the wallpaper's.
		white := style.RGB(255, 255, 255)
		second := white.Alpha(0.85)
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
		view := ui.Box().Key(floatLineKey{id, ly.at}).Style(style.MinWidth(0), style.Align(style.Start)).
			TransformOrigin(0, 0.5).Transition(tr)
		view.Children(func() {
			var line, sung ui.Element
			text := func() ui.Element {
				// TODO(mygo 1.0): .FontSize(l.size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				return ui.Text(ly.first).Style(style.FontSize(l.size), style.FontWeight(700), style.NoWrap(true))
			}
			if len(ly.words) == 0 {
				line = text().TextColor(white)
				sung = line
			} else {
				// A line lit word by word paints its glyphs in Draw, under its
				// own text's edge and shadow: those come from a clear copy
				// behind it, and it takes none.
				line = ui.Box().Children(func() {
					text().TextColor(style.Transparent)
					sung = s.sungText(text(), ly.first, ui.Font{Family: k.body, Size: l.size, Weight: 700}, white, white.Alpha(0.55), ly.words, ly.shift, 0, 0).
						Style(style.Position(style.Absolute), style.Top(0), style.Left(0), ui.TextStroke(0, style.Transparent), ui.TextShadow(0, 0, 0, style.Transparent))
				})
			}
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .NoWrap is an attribute now: put s.NoWrap(true) in the element's Style, given a signal or a function of the state
			line.NoWrap().Shrink(0)
			// The widths are the frame before's: a new line starts unscrolled.
			lineW, viewW := line.Bounds().W, view.Bounds().W
			// Only a line wider than the window clips: a clip that grows with
			// the line costs the GPU a mask each frame of the way.
			if lineW > viewW {
				// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
				view.Clip()
			}
			if lineW <= viewW || ly.to <= ly.from {
				return
			}
			// TODO(mygo 1.0): .follow is not in 1.0: see docs/ui/migration.md
			// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
			clock := ui.Local(view, "clock", func() sungLine { return sungLine{} }).follow(s.st, c.Now())
			if clock.advancing(c.Now()) {
				// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
				view.Loop("scroll", time.Second, ui.Linear) // a frame each, while it scrolls
			}
			at := clock.at(c.Now()) + lyricsLead(s.st.Speed) + ly.shift
			// Where it is sung: by its words, as they light (sungTextWith
			// keeps their layout on the line), or else by its time.
			x := lineW * min(max(float32(at-ly.from)/float32(ly.to-ly.from), 0), 1)
			g := ui.Local(sung, "sung", func() sungLine { return sungLine{} }).shaped
			if len(ly.words) > 0 && g != nil && g.key.text == ly.first && g.matchesWords(ly.words) {
				x = g.sungX(ly.words, at)
			}
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			line.Translate(-floatScrollBy(x, lineW, viewW), 0)
		})
		if l.second && ly.second != "" {
			// TODO(mygo 1.0): .FontSize(small) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(second) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(ly.second).Key(floatUnderKey{id, ly.at}).Style(style.FontSize(small), style.TextColor(second), style.SingleLine(true), style.MinWidth(0), style.Opacity(under)).Transition(underTr)
		}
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
func (s *shell) floatCover(t media.Track, ok bool, size float32) {
	var b *ui.Bitmap
	if ok {
		b = s.art.get(s.artAt(t.Artwork, floatArtMax), s.artPixels(floatArtMax))
	}
	art := ui.Box().Key("float-art").Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(min(12, size/5)), style.Overflow(style.Clip))
	if b == nil {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		art.Background(s.lk.surface3)
	}
	art.Children(func() {
		if b != nil {
			ui.Image(b).Fit(ui.Cover).Style(style.Width(size), style.Height(size))
		}
	})
}

// floatProgress is where the track is, between its time and its length,
// and seeks once the user lets go, as the player bar's progress does. A
// live stream, or a track that loads, has no seeking.
func (s *shell) floatProgress(ok, times bool) {
	k := &s.lk
	dur := s.miniDuration()
	if !s.seeking {
		s.seekTo = s.st.Position.Seconds()
	}
	ui.Row().Style(style.Grow(1), style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
		if times {
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(clock(time.Duration(s.seekTo*float64(time.Second)))).Style(style.FontSize(10), style.TextColor(k.muted), style.FontFeatures("tnum"), style.NoShrink(true))
		}
		seek := s.seekSlider(&s.seekTo, max(dur.Seconds(), 1), false).Style(style.Grow(1), style.MinWidth(0)).
			Label(locales.PlayerSeek()).Disabled(!ok || s.st.Loading || s.st.Live)
		// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
		_, _, held := seek.Dragged()
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if ok && !s.st.Live && !held && (s.seeking || seek.Changed()) {
			s.p.Seek(time.Duration(s.seekTo * float64(time.Second)))
		}
		s.seeking = held
		if times {
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(clockLength(dur)).Style(style.FontSize(10), style.TextColor(k.muted), style.FontFeatures("tnum"), style.NoShrink(true))
		}
	})
}

// floatControls are the transport, with the like button, as the mini
// player has them.
func (s *shell) floatControls(t media.Track, ok bool) {
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		s.miniButton("float-previous", "previous", locales.PlayerPrevious(), false, 30, 18).OnClick(func() {
			s.prevTrack()
		})
		name, label := toggleOf(s.st)
		toggle := s.round("float-toggle", name, label, true, s.st.Loading || !ok && len(s.st.Queue) == 0, 34, 16)
		if pulses(s.st) {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
			toggle.Style(ui.LiveOpacity(0.55 + 0.45*toggle.Loop("busy", 900*time.Millisecond, ui.EaseInOut)))
		}
		toggle.OnClick(func() {
			s.p.Toggle()
		})
		s.miniButton("float-next", "next", locales.PlayerNext(), false, 30, 18).OnClick(func() {
			s.nextTrack()
		})
		if ok {
			s.likeButton("float-like", t, 16)
		}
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
}

// followFloatLock locks the floating window, or unlocks it, once the
// setting changed, and reports whether it is locked. Locked, the window
// lets the pointer through, and shows no ground on hover; it looks where
// the pointer is every floatPollEvery to show its unlock button, and lets
// the pointer in over that button alone (pollFloatPointer).
func (s *shell) followFloatLock() bool {
	on := s.set.FloatLocked
	if on == s.fl.applied || s.win == nil {
		return on
	}
	s.fl.applied = on
	w := s.win
	w.SetIgnoreMouseEvents(on)
	if !on {
		s.pollFloatPointer(false)
		return on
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
	return on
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
		return
	}
	if !s.fl.applied {
		return
	}
	x, y, in := cursorIn(s.win)
	if over := in && s.fl.button.Contains(x, y); over != s.fl.overButton {
		s.fl.overButton = over
		s.win.SetIgnoreMouseEvents(!over)
	}
	if in != s.fl.hover {
		s.fl.hover = in
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		s.win.Invalidate()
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
	shift := s.lyricsShift(t, l.value)
	f := floatText(lines, latin, how, s.lyricsAt(t, l.value))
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

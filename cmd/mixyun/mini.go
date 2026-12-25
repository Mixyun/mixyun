package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// miniArt is the size the mini player's artwork loads at: the tallest
	// the window grows, so that resizing it loads no other image.
	miniArt = 180
	// miniRoom is the width the mini player keeps beside its artwork: the
	// title with the window's buttons, the artists with the panels'
	// buttons, and the transport with the like, dislike and volume
	// buttons, which miniRowOf fits in it. At the size it opens at, the
	// artwork still takes the window's height, on Windows too, where the
	// frameless window's borders take 8 DIPs of it at the sides and the
	// foot.
	miniRoom = 280
	// The mini player's window at 100%: the size it opens at, scaled by
	// the zoom (miniSize), and the least it takes.
	miniWidth, miniHeight       = 420, 132
	miniMinWidth, miniMinHeight = 340, 112
)

// OpenMini opens the native interface's mini player: a small window over
// the others that shows what plays and controls it, as the web
// interface's does.
func OpenMini(a *app.App) *mygo.Window {
	registerFonts()
	s := newShell(a, a.GoPlayer())
	w, h, minW, minH, maxH := miniSize(s.set.Zoom)
	s.attach(mygo.NewWindow(mygo.WindowOptions{
		Title:       locales.MiniWindowTitle(),
		Width:       w,
		Height:      h,
		MinWidth:    minW,
		MinHeight:   minH,
		MaxHeight:   maxH,
		Frameless:   true,
		AlwaysOnTop: true,
		// The whole window drags it: a double click on it doesn't spread
		// it across the screen.
		DisableMaximize: true,
		BackgroundColor: hexColor(s.lk.bg),
		StateKey:        "mini",
		Content:         ui.View(s.miniView),
	}))
	s.mini.win = nativeMini{s.win}
	// Closed with its panel open, the window keeps the player's size for
	// the next time, which opens the panel again.
	s.follow(append(s.followMiniPanel(), mygo.App.OnLocaleChanged(func(string) { s.win.SetTitle(locales.MiniWindowTitle()) }), s.win.OnClose(func(*mygo.CloseEvent) { s.compactMini() }))...)
	s.captureMiniFromEnv()
	return s.win
}

// miniView builds the mini player: the artwork the height of the player,
// what plays with the buttons of the panels and the transport beside it,
// buttons that open MixMusic or close the window, and the progress along
// its foot, which seeks. The panel shows above or below it, where the
// window grows for it (minipanel.go). Dragging it anywhere but its
// controls moves the window.
func (s *shell) miniView() {
	c := ui.Current()
	s.st = s.p.State()
	s.applyMiniZoom()
	// The mini player runs no shortcuts (#38) but the zoom's, and Escape,
	// which closes its panel: pointerKeys leaves its controls no keys.
	s.plainKeys = s.plainKeys[:0]
	s.runZoomShortcuts()
	s.followArtwork()
	c.SetTheme(&s.lk.theme)
	s.toasts()
	s.beginMini()
	k := &s.lk
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	part, room := s.miniHeights(h)
	// The artwork is square, but narrower in a narrow window, which it
	// leaves the transport.
	side := min(part, max(w-miniRoom, 0))
	_, ok := s.st.Current()
	// A click in it leaves the focus where it was: the mini player runs no
	// shortcuts (#38), and Space would press the button clicked last again.
	// TODO(mygo 1.0): .Background(k.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Font(k.body) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(k.bg), style.TextColor(k.text), style.Font(k.body)).DragWindow().KeepFocus().DrawOver(s.notePixels)
	// The panel above the player comes after it, for Tab, as below it.
	if !s.mini.below {
		// TODO(mygo 1.0): .Reverse is an attribute now: put s.Reverse(true) in the element's Style, given a signal or a function of the state
		root.Reverse()
	}
	// Its menu, on a right click, holds the buttons the window has no
	// room for, and sets the speed of what plays.
	root.ContextMenu(s.miniMenu)
	s.ground(root)
	root.Children(func() {
		// TODO(mygo 1.0): .Height(part) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("mini-player").Style(style.Height(part), style.NoShrink(true)).Children(func() {
			s.miniArtwork(side, part)
			s.miniBody(w - side)
			if ok && !s.st.Live {
				s.miniSeek(w)
			}
		})
		if room > 0 {
			s.miniPanel(w, room)
		}
	})
	s.miniEscape()
	s.moveMini()
	s.miniPages()
	if s.mini.win != nil {
		// What the menus of the queue's entries show and ask, as a
		// track's Track info and a new mix's name.
		s.questionDialog()
		s.trackInfoDialog()
		s.promptDialog()
	}
	s.overlay()
}

// miniArtwork is the artwork of what plays, side wide and as tall as the
// player.
func (s *shell) miniArtwork(side, h float32) {
	art := ui.Box().Key("mini-art").Style(style.Width(side), style.Height(h), style.NoShrink(true), style.Overflow(style.Clip))
	var b *ui.Bitmap
	if cur, ok := s.st.Current(); ok {
		b = s.art.get(s.artAt(cur.Track.Artwork, miniArt), s.artPixels(miniArt))
	}
	if b == nil {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		art.Background(s.lk.surface3)
	}
	art.Children(func() {
		if b != nil {
			ui.Image(b).Fit(ui.Cover).Style(style.Width(side), style.Height(h))
		}
	})
}

// miniBody is what the mini player shows beside its artwork, w wide: the
// title with the window's buttons, the artists and the time with the
// panels' buttons, and the transport.
func (s *shell) miniBody(w float32) {
	k := &s.lk
	cur, ok := s.st.Current()
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.PaddingStart(12), style.PaddingEnd(4), style.Gap(4), style.Justify(style.Center)).Padding(2, 0, miniSeekRoom-4).
		Children(func() {
			title, line := k.words(locales.MiniRowNothingPlaying()), locales.MiniRowPlaySomething()
			if ok {
				title, line = cur.Track.Title, names(cur.Track.Artists)
			}
			if ok && s.st.Waiting {
				line = locales.PlayerWaiting(line)
			}
			ui.Column().Style(style.MinWidth(0)).Children(func() {
				ui.Row().Style(style.Gap(2), style.Align(style.Center), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.size(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .LetterSpacing(k.tracking(-0.02, k.size(1.25))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).Style(style.FontSize(k.size(1.25)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LetterSpacing(k.tracking(-0.02, k.size(1.25))), style.SingleLine(true), style.Grow(1), style.MinWidth(0), style.PaddingEnd(6))
					// Both close this window once this frame is drawn: on Linux
					// the frame draws in the window's GL area, and GTK crashed
					// finishing it once the window was gone (#37).
					s.miniButton("mini-open", "mini", locales.MiniRowOpen(), false, 26, 15).OnClick(func() {
						go s.svc.System.ShowMainWindow()
					})
					s.miniButton("mini-close", "close", locales.MiniRowClose(), false, 26, 15).OnClick(func() {
						go s.win.Close()
					})
				})
				ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
					if ok {
						s.sourceMark(cur.Track.Source, false)
					}
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
					// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					switch {
					case ok && s.st.Live:
						// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(k.sentence(locales.PlayerLive())).Style(style.FontSize(k.captionSize()), style.TextColor(k.accent), style.NoShrink(true), style.SingleLine(true))
					case ok:
						// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(clock(s.st.Position)+" / "+clockLength(s.miniDuration())).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true))
					}
					s.miniPanelButtons()
				})
			})
			s.miniControls(w - 16)
		})
}

// miniControls are the mini player's transport, with shuffle and repeat,
// its like and dislike buttons, and its volume, in a row w wide, which
// leaves out the buttons it has no room for (miniRowOf): the mini player's
// menu holds them then.
func (s *shell) miniControls(w float32) {
	cur, ok := s.st.Current()
	r := miniRowOf(w, ok)
	s.mini.hidden = r.hidden
	// TODO(mygo 1.0): .Gap(r.groupGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Gap(r.groupGap), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Gap(r.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(r.gap), style.Align(style.Center)).Children(func() {
			if r.shows(miniShuffle) {
				shuffle := s.miniButton("mini-shuffle", "shuffle", locales.PlayerShuffle(), s.st.Shuffle, 28, 16)
				// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
				shuffle.Role(ui.RoleToggleButton).Checked(s.st.Shuffle).Size(28, 32).OnClick(func() {
					s.p.ToggleShuffle()
				})
			}
			s.miniButton("mini-previous", "previous", locales.PlayerPrevious(), false, 30, 18).Style(style.Width(30), style.Height(32)).OnClick(func() {
				s.prevTrack()
			})
			name, label := toggleOf(s.st)
			toggle := s.round("mini-toggle", name, label, true, s.st.Loading || !ok && len(s.st.Queue) == 0, 40, 18)
			if pulses(s.st) {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
				toggle.Style(ui.LiveOpacity(0.55 + 0.45*toggle.Loop("busy", 900*time.Millisecond, ui.EaseInOut)))
			}
			toggle.OnClick(func() {
				s.p.Toggle()
			})
			s.miniButton("mini-next", "next", locales.PlayerNext(), false, 30, 18).Style(style.Width(30), style.Height(32)).OnClick(func() {
				s.nextTrack()
			})
			if r.shows(miniRepeat) {
				name, label := repeatOf(s.st.Repeat)
				s.miniButton("mini-repeat", name, label, s.st.Repeat != player.RepeatOff, 28, 16).Style(style.Width(28), style.Height(32)).OnClick(func() {
					s.p.CycleRepeat()
				})
			}
		})
		ui.Row().Children(func() {
			if r.shows(miniLike) {
				s.likeButton("mini-like", cur.Track, 16)
			}
			if r.shows(miniDislike) {
				s.dislikeButton("mini-dislike", cur.Track, 16)
			}
			s.miniVolume()
		})
	})
}

// miniButton is an iconButton of the mini player, size wide and high, its
// icon glyph high.
func (s *shell) miniButton(key, name, label string, on bool, size, glyph float32) ui.Element {
	// TODO(mygo 1.0): .Radius(s.lk.round(size)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return s.iconButton(key, name, label, on, glyph).Style(style.Width(size), style.Height(size), style.Radius(s.lk.round(size)))
}

// repeatOf is the icon and the label of the repeat button, which tell
// what it repeats.
func repeatOf(r player.Repeat) (name, label string) {
	switch r {
	case player.RepeatAll:
		return "repeat", locales.PlayerRepeatAll()
	case player.RepeatOne:
		return "repeatOne", locales.PlayerRepeatOne()
	}
	return "repeat", locales.PlayerRepeatOff()
}

// miniDuration is the length of the track playing: the engine's, or the
// catalog's until the engine knows.
func (s *shell) miniDuration() time.Duration {
	if s.st.Duration > 0 {
		return s.st.Duration
	}
	if cur, ok := s.st.Current(); ok {
		return ms(cur.Track.DurationMs)
	}
	return 0
}

// applyMiniZoom zooms the mini player by the zoom chosen, and its window
// with it, so that it looks as at 100%, only larger or smaller. A change
// made in the mini player is read out rather than told in a toast, which
// would cover its controls: the window growing or shrinking shows it. The
// main window, which hears of it, doesn't toast it either (miniChose).
func (s *shell) applyMiniZoom() {
	c := ui.Current()
	z, was := s.set.Zoom, s.zoom
	s.zoom = z
	c.SetZoom(float32(z))
	if s.zoomToast {
		s.zoomToast = false
		c.Announce(locales.MenuZoomTitle(percent(z)))
	}
	if z == was || s.win == nil {
		return
	}
	// As it opens, the window has the size its last run left, which suits
	// the zoom that run ended at, or its size at this zoom when it keeps
	// none (OpenMini): scaled from that zoom, it suits this one (#717).
	from := was
	if from == 0 {
		from = s.set.MiniZoom
	}
	// After the frame, as closing it is (#37), and in turn with the moves
	// of the panel's window, which read its size.
	win := s.win
	mygo.App.WhenReady(func() { fitMini(win, from, z, s.miniLimits()) })
	s.keepMiniZoom(z)
}

// keepMiniZoom keeps the zoom z the mini player's window is now sized
// for, which the size the window keeps for its next run suits (#717).
func (s *shell) keepMiniZoom(z float64) {
	if s.set.MiniZoom != z {
		s.set.MiniZoom = z
		s.save()
	}
}

// miniSize is the size of the mini player's window at the zoom z, and its
// least and largest, which it opens at when it keeps no size of its own,
// as the first time it opens (#717).
func miniSize(z float64) (w, h, minW, minH, maxH int) {
	if z <= 0 {
		z = 1
	}
	scale := func(n float32) int { return int(float64(n)*z + 0.5) }
	return scale(miniWidth), scale(miniHeight), scale(miniMinWidth), scale(miniMinHeight), scale(miniArt)
}

// fitMini sizes the mini player's window for the zoom z, from the zoom
// was its size suits, 0 for one not known: it keeps the size then, but
// for its least and largest. Those heights are lim's, at 100%.
func fitMini(win *mygo.Window, was, z float64, lim miniLimit) {
	scale := func(n float32) int { return int(float64(n)*z + 0.5) }
	win.SetMinimumSize(scale(miniMinWidth), scale(lim.min))
	win.SetMaximumSize(0, scale(lim.max))
	w, h := win.ContentSize()
	if was > 0 {
		w, h = int(float64(w)*z/was+0.5), int(float64(h)*z/was+0.5)
	}
	w = max(w, scale(miniMinWidth))
	h = max(h, scale(lim.min))
	if lim.max > 0 {
		h = min(h, scale(lim.max))
	}
	if cw, ch := win.ContentSize(); cw != w || ch != h {
		win.SetContentSize(w, h)
	}
}

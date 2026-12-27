package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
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

// miniPlayback is the mini player's playback model. A test shares one shell
// among several testers; each tester then gets a fresh model reading the
// player's current state, while a real mini window keeps the shell's.
func (s *shell) miniPlayback(c *ui.Context) *playbackui.Model {
	if s.playback != nil && s.win == nil {
		m := playbackui.New(s.p, c.Post)
		ui.OnCleanup(m.Close)
		return m
	}
	return s.usePlayback(c)
}

// miniLayout is the geometry of the mini player at a window size.
type miniLayout struct {
	w, h, part, room, side float32
}

// miniFrameOf computes the mini player's layout from its content size and
// its panel state.
func (s *shell) miniFrameOf(w, h float32) miniLayout {
	part, room := h, float32(0)
	if s.mini.shownSig.Get() != "" && s.mini.part > 0 {
		part = min(s.mini.part, h)
		room = h - part
	}
	return miniLayout{w: w, h: h, part: part, room: room, side: min(part, max(w-miniRoom, 0))}
}

// miniView builds the mini player: the artwork the height of the player,
// what plays with the buttons of the panels and the transport beside it,
// buttons that open MixMusic or close the window, and the progress along
// its foot, which seeks. The panel shows above or below it, where the
// window grows for it (minipanel.go). Dragging it anywhere but its
// controls moves the window.
func (s *shell) miniView() {
	c := ui.Current()
	m := s.miniPlayback(c)
	s.applyMiniZoom()
	// The mini player runs no shortcuts (#38) but the zoom's, and Escape,
	// which closes its panel: pointerKeys leaves its controls no keys.
	s.plainKeys = s.plainKeys[:0]
	s.runZoomShortcuts()
	s.followArtwork()
	c.SetTheme(&s.lk.theme)
	s.toasts()
	s.beginMini()
	type failureKey struct {
		uid     string
		err     string
		loading bool
	}
	ui.Watch(func() failureKey {
		return failureKey{uid: m.Current.Get().UID, err: m.Error.Get(), loading: m.Loading.Get()}
	}, func(_, _ failureKey) {
		s.mini.failureRev.Update(func(n uint64) uint64 { return n + 1 })
	})
	k := &s.lk
	layout := ui.NewMemo(func() miniLayout {
		sz := c.Size().Get()
		return s.miniFrameOf(sz.Width, sz.Height)
	})
	below := func() bool {
		_ = layout.Get()
		return s.mini.belowSig.Get()
	}
	row := ui.NewMemo(func() miniRow {
		l := layout.Get()
		return miniRowOf(l.w-l.side-16, m.Current.Get().Present)
	})
	ui.Watch(row.Get, func(r, _ miniRow) {
		s.mini.hidden = r.hidden
		s.mini.hiddenSig.Set(r.hidden)
	})
	// A click in it leaves the focus where it was: the mini player runs no
	// shortcuts (#38), and Space would press the button clicked last again.
	root := ui.Column().Style(
		style.Width(style.Fill), style.Height(style.Fill), style.Background(k.bg),
		style.TextColor(k.text), style.Font(k.body),
		style.Reverse(func() bool { return !below() }),
	).DragWindow().KeepFocus().DrawOver(s.notePixels)
	// Its menu, on a right click, holds the buttons the window has no
	// room for, and sets the speed of what plays.
	root.ContextMenu(func(menu *ui.Menu) { s.miniMenuState(menu, m) })
	s.ground(root)
	root.Children(func() {
		ui.Row().Key("mini-player").Style(style.Height(func() float32 { return layout.Get().part }), style.NoShrink(true)).Children(func() {
			s.miniArtwork(m, layout)
			s.miniBody(m, layout, row)
			ui.Show(func() bool {
				return m.Current.Get().Present && !m.Source.Get().Live
			}, func() {
				s.miniSeek(func() float32 { return layout.Get().w }, m)
			})
		})
		ui.Show(func() bool { return layout.Get().room > 0 }, func() {
			s.miniPanel(m,
				func() float32 { return layout.Get().w },
				func() float32 { return layout.Get().room },
				below,
			)
		})
	})
	s.miniEscape()
	s.moveMini()
	s.miniPages()
	if s.mini.win != nil {
		// What the menus of the queue's entries show and ask, as a
		// track's Track info and a new mix's name.
		s.questionDialog()
		ui.DynamicOn(func() uint64 { return s.loadRev() }, func(_ uint64) {
			s.trackInfoDialog()
		})
		s.promptDialog()
	}
	s.overlay()
}

// miniArtBitmap is the artwork of what plays for the mini player.
func (s *shell) miniArtBitmap(m *playbackui.Model) *ui.Bitmap {
	t := m.Track.Get()
	if !t.Present {
		return nil
	}
	return s.art.watch(s.artAt(t.Track.Artwork, miniArt), s.artPixels(miniArt))
}

// miniArtwork is the artwork of what plays, side wide and as tall as the
// player.
func (s *shell) miniArtwork(m *playbackui.Model, layout *ui.Memo[miniLayout]) {
	w := func() float32 { return layout.Get().side }
	h := func() float32 { return layout.Get().part }
	bmp := ui.NewMemo(func() *ui.Bitmap { return s.miniArtBitmap(m) })
	art := ui.Box().Key("mini-art").Style(
		style.Width(w), style.Height(h), style.NoShrink(true), style.Overflow(style.Clip),
		style.Dynamic(func() style.Attr {
			if bmp.Get() == nil {
				return style.Background(s.lk.surface3)
			}
			return style.Attr{}
		}),
	)
	art.Children(func() {
		ui.Dynamic(func() {
			b := bmp.Get()
			if b != nil {
				ui.Image(b).Fit(ui.Cover).Style(style.Width(w), style.Height(h))
			}
		})
	})
}

// miniBody is what the mini player shows beside its artwork: the title
// with the window's buttons, the artists and the time with the panels'
// buttons, and the transport.
func (s *shell) miniBody(m *playbackui.Model, layout *ui.Memo[miniLayout], row *ui.Memo[miniRow]) {
	k := &s.lk
	title := func() string {
		if t := m.Track.Get(); t.Present {
			return t.Track.Title
		}
		return k.words(locales.MiniRowNothingPlaying())
	}
	line := func() string {
		t := m.Track.Get()
		if !t.Present {
			return locales.MiniRowPlaySomething()
		}
		s := names(t.Track.Artists)
		if m.Waiting.Get() {
			return locales.PlayerWaiting(s)
		}
		return s
	}
	ui.Column().Style(
		style.Grow(1), style.MinWidth(0), style.Gap(4), style.Justify(style.Center),
		style.Padding(2, 0, miniSeekRoom-4), style.PaddingStart(12), style.PaddingEnd(4),
	).Children(func() {
		ui.Column().Style(style.MinWidth(0)).Children(func() {
			ui.Row().Style(style.Gap(2), style.Align(style.Center), style.MinWidth(0)).Children(func() {
				ui.Text(title).Style(
					style.FontSize(k.size(1.25)), style.FontWeight(style.Weight(k.titleWeight())),
					style.Font(k.display), style.LetterSpacing(k.tracking(-0.02, k.size(1.25))),
					style.SingleLine(true), style.Grow(1), style.MinWidth(0), style.PaddingEnd(6),
				)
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
				ui.Dynamic(func() {
					if t := m.Track.Get(); t.Present {
						s.sourceMark(t.Track.Source, false)
					}
				})
				ui.Text(line).Style(
					style.FontSize(k.smallSize()), style.TextColor(k.muted),
					style.SingleLine(true), style.Grow(1), style.MinWidth(0),
				)
				ui.Show(func() bool {
					t := m.Track.Get()
					return t.Present && m.Source.Get().Live
				}, func() {
					ui.Text(func() string { return k.sentence(locales.PlayerLive()) }).Style(
						style.FontSize(k.captionSize()), style.TextColor(k.accent),
						style.NoShrink(true), style.SingleLine(true),
					)
				}, func() {
					ui.Show(func() bool { return m.Current.Get().Present }, func() {
						ui.Text(func() string {
							return clock(m.Position.Get()) + " / " + clockLength(playbackDuration(m))
						}).Style(
							style.FontSize(k.captionSize()), style.TextColor(k.muted),
							style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true),
						)
					})
				})
				s.miniPanelButtons(m)
			})
		})
		s.miniControls(m, layout, row)
	})
}

// miniControls are the mini player's transport, with shuffle and repeat,
// its like and dislike buttons, and its volume, in a row, which leaves
// out the buttons it has no room for (miniRowOf): the mini player's menu
// holds them then.
func (s *shell) miniControls(m *playbackui.Model, layout *ui.Memo[miniLayout], row *ui.Memo[miniRow]) {
	ui.Row().Style(
		style.Gap(func() float32 { return row.Get().groupGap }),
		style.Align(style.Center),
	).Children(func() {
		ui.Row().Style(
			style.Gap(func() float32 { return row.Get().gap }),
			style.Align(style.Center),
		).Children(func() {
			ui.Show(func() bool { return row.Get().shows(miniShuffle) }, func() {
				shuffle := s.miniButtonOf("mini-shuffle",
					func() string { return "shuffle" },
					func() string { return locales.PlayerShuffle() },
					func() bool { return m.Queue.Get().Shuffle }, 28, 16)
				shuffle.Role(ui.RoleToggleButton).
					Checked(func() bool { return m.Queue.Get().Shuffle }).
					Style(style.Width(28), style.Height(32)).
					OnClick(func() { m.ToggleShuffle() })
			})
			s.miniButtonOf("mini-previous",
				func() string { return "previous" },
				func() string { return locales.PlayerPrevious() },
				func() bool { return false }, 30, 18).
				Style(style.Width(30), style.Height(32)).
				OnClick(func() { s.prevTrack() })
			pulse := playbackPulse(func() bool { return playbackPulses(m) })
			toggle := s.playbackToggleButton("mini-toggle", m, 40, 18, func() bool { return playbackToggleDisabled(m) })
			toggle.Style(ui.LiveOpacity(pulse))
			s.miniButtonOf("mini-next",
				func() string { return "next" },
				func() string { return locales.PlayerNext() },
				func() bool { return false }, 30, 18).
				Style(style.Width(30), style.Height(32)).
				OnClick(func() { s.nextTrack() })
			ui.Show(func() bool { return row.Get().shows(miniRepeat) }, func() {
				s.miniButtonOf("mini-repeat",
					func() string { name, _ := repeatOf(m.Queue.Get().Repeat); return name },
					func() string { _, label := repeatOf(m.Queue.Get().Repeat); return label },
					func() bool { return m.Queue.Get().Repeat != player.RepeatOff }, 28, 16).
					Style(style.Width(28), style.Height(32)).
					OnClick(func() { m.CycleRepeat() })
			})
		})
		ui.Row().Children(func() {
			ui.Show(func() bool { return row.Get().shows(miniLike) }, func() {
				ui.Dynamic(func() {
					if t := m.Track.Get(); t.Present {
						s.miniLikeButton("mini-like", t.Track, 16)
					}
				})
			})
			ui.Show(func() bool { return row.Get().shows(miniDislike) }, func() {
				ui.Dynamic(func() {
					if t := m.Track.Get(); t.Present {
						s.miniDislikeButton("mini-dislike", t.Track, 16)
					}
				})
			})
			s.miniVolume(m)
		})
	})
}

// miniLikeButton likes a track, or no longer, and follows the change at
// once in its icon and label.
func (s *shell) miniLikeButton(key string, t media.Track, size float32) {
	on := ui.NewSignal(s.a.IsLiked(t.ID))
	label := func() string {
		if on.Get() {
			return locales.PlayerUnlike()
		}
		return locales.PlayerLike()
	}
	s.miniRating(key, "heart", label, on, size, func() {
		next := !on.Peek()
		on.Set(next)
		s.setLiked(t, next)
	})
}

// miniDislikeButton dislikes a track, or no longer, as miniLikeButton
// likes it.
func (s *shell) miniDislikeButton(key string, t media.Track, size float32) {
	on := ui.NewSignal(s.a.IsDisliked(t.ID))
	label := func() string {
		if on.Get() {
			return locales.PlayerUndislike()
		}
		return locales.PlayerDislike()
	}
	s.miniRating(key, "dislike", label, on, size, func() {
		next := !on.Peek()
		on.Set(next)
		s.setDisliked(t, next)
	})
}

// miniRating is a rating button of the mini player, whose icon and colour
// follow the on signal.
func (s *shell) miniRating(key, name string, label func() string, on *ui.Signal[bool], size float32, click func()) {
	k := &s.lk
	b := s.buttonBase().Key(key).Style(
		style.Width(32), style.Height(32), style.Radius(k.round(32)), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(k.hover), style.TextColor(k.text)),
	).Label(label).Tooltip(label).OnClick(click)
	b.Children(func() {
		ui.DynamicOn(on.Get, func(v bool) {
			svg := icons[name]
			ink := k.muted
			if v {
				svg = solidIcons[name]
				ink = k.accent
			}
			ui.Icon(svg).Style(style.FontSize(size), style.TextColor(ink))
		})
	})
}

// miniButtonOf is an iconButton of the mini player whose icon, label and
// on state may follow signals; miniButton is its constant form.
func (s *shell) miniButtonOf(key string, name, label func() string, on func() bool, size, glyph float32) ui.Element {
	k := &s.lk
	b := s.buttonBase().Key(key).Style(
		style.Width(size), style.Height(size), style.Radius(k.round(size)),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(k.hover)),
		style.Pressed(style.Background(k.press)),
	).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(func() *ui.SVG { return icon(name()) }).Style(
			style.FontSize(glyph),
			style.TextColor(func() style.Color {
				if on() {
					return k.accent
				}
				return k.muted
			}),
		)
	})
	return b
}

// miniButton is an iconButton of the mini player, size wide and high, its
// icon glyph high.
func (s *shell) miniButton(key, name, label string, on bool, size, glyph float32) ui.Element {
	return s.miniButtonOf(key,
		func() string { return name },
		func() string { return label },
		func() bool { return on }, size, glyph)
}

// playbackToggleButton is a round play/pause button whose icon, label and
// disabled state follow the playback model.
func (s *shell) playbackToggleButton(key string, m *playbackui.Model, size, glyph float32, disabled func() bool) ui.Element {
	k := &s.lk
	hover := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	label := func() string { return playbackui.ToggleLabel(m) }
	b := s.buttonBase().Key(key).Style(
		style.Width(size), style.Height(size), style.Radius(size/2),
		style.Cursor(style.CursorPointer),
		style.Dynamic(func() style.Attr {
			off := disabled()
			moving := k.moves()
			var bg style.Color
			switch {
			case off:
				if k.tonal {
					bg = k.accent
				} else {
					bg = k.text
				}
			case pressed.Get() && moving:
				if k.tonal {
					bg = k.accent.Mix(k.bg, 0.14)
				} else {
					bg = k.hover
				}
			case hover.Get():
				if k.tonal {
					bg = k.accent.Mix(k.text, 0.14)
				} else {
					bg = k.accent
				}
			case k.tonal:
				bg = k.accent
			default:
				bg = k.text
			}
			return style.Of(style.Background(bg), style.When(off, style.Opacity(0.45)))
		}),
		style.When(k.moves(), style.Pressed(style.Scale(0.94)), ui.Animate(&ui.Transition{Animation: k.spring(true), Pose: true})),
	).Label(label).Tooltip(label).Disabled(disabled).DimDisabled(false)
	b.OnHover(func(in bool) { hover.Set(in) })
	b.OnPress(func(down bool) { pressed.Set(down) })
	b.OnClick(func() {
		s.tick(feelLight)
		m.Toggle()
	})
	b.Children(func() {
		ui.Icon(func() *ui.SVG { return icon(playbackui.ToggleIcon(m)) }).Style(
			style.FontSize(glyph),
			style.TextColor(func() style.Color {
				switch {
				case disabled():
					if k.tonal {
						return k.accentText
					}
					return k.bg
				case hover.Get() || pressed.Get():
					return k.accentText
				case k.tonal:
					return k.accentText
				default:
					return k.bg
				}
			}),
		)
	})
	return b
}

// miniMenuState is the mini player's context menu, reading the playback
// model when it opens: the buttons its window has no room for, and the
// speed of what plays.
func (s *shell) miniMenuState(menu *ui.Menu, m *playbackui.Model) {
	r := miniRow{hidden: s.mini.hiddenSig.Peek()}
	q := m.Queue.Peek()
	hid := false
	if !r.shows(miniShuffle) {
		hid = true
		menu.Item(locales.PlayerShuffle()).Checked(q.Shuffle).OnClick(func() {
			m.ToggleShuffle()
		})
	}
	if !r.shows(miniRepeat) {
		hid = true
		_, label := repeatOf(q.Repeat)
		menu.Item(label).OnClick(func() {
			m.CycleRepeat()
		})
	}
	if cur, ok := q.Current(); ok && !r.shows(miniLike) {
		hid = true
		liked := s.a.IsLiked(cur.Track.ID)
		menu.Item(locales.PlayerLike()).Checked(liked).OnClick(func() {
			s.setLiked(cur.Track, !liked)
		})
	}
	if cur, ok := q.Current(); ok && !r.shows(miniDislike) {
		hid = true
		disliked := s.a.IsDisliked(cur.Track.ID)
		menu.Item(locales.PlayerDislike()).Checked(disliked).OnClick(func() {
			s.setDisliked(cur.Track, !disliked)
		})
	}
	if hid {
		menu.Separator()
	}
	s.speedItems(menu)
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
	if m := s.playback; m != nil {
		return playbackDuration(m)
	}
	st := s.p.State()
	if st.Duration > 0 {
		return st.Duration
	}
	if cur, ok := st.Current(); ok {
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
	ui.Watch(func() zoomKey {
		var chrome uint64
		if s.chromeRev != nil {
			chrome = s.chromeRev.Get()
		}
		return zoomKey{chrome: chrome, chosen: s.set.Zoom}
	}, func(k, _ zoomKey) {
		z, was := k.chosen, s.zoom
		if z <= 0 {
			z = 1
		}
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
	})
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

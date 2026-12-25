package main

import (
	"context"
	"errors"
	"math"
	"sort"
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

// The panel's motion: it grows from the housing, and shrinks back, its
// contents fading in once it grows.
var (
	notchGrow   = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut}
	notchShrink = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut}
	notchFadeIn = ui.Animation{Duration: 160 * time.Millisecond, Delay: 60 * time.Millisecond}
	notchFade   = ui.Animation{Duration: 100 * time.Millisecond}
)

// The colours of the player around the notch: black with white text,
// whatever the theme, as it extends the camera housing.
var (
	notchBlack = style.RGB(0, 0, 0)
	notchWhite = style.RGB(255, 255, 255)
	notchMuted = style.RGBA(255, 255, 255, 0.6)
	// notchClear is the white of the contents faded out: its hue stays
	// as AnimateColor fades it in.
	notchClear = style.RGBA(255, 255, 255, 0)
	notchTheme = func() *ui.Theme {
		t := *ui.DarkTheme()
		t.Background = style.Transparent
		t.Text, t.TextMuted = notchWhite, notchMuted
		t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = notchWhite, notchWhite, notchMuted, notchBlack
		// White while another app has the keyboard, as it mostly does.
		t.InactiveAccent = notchWhite
		t.Focus = notchWhite
		t.Font, t.FontSize = "", 13
		return &t
	}()
	// notchCollapse is the arrow that closes the panel, in the small
	// cover's place.
	notchCollapse = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="square" stroke-linejoin="miter"><path d="M5.5 14.5 12 8l6.5 6.5"/></svg>`))
)

// notchHost is what the system does for the window around the notch
// beside MyGo: AppKit's part on macOS (notch_darwin.go).
type notchHost interface {
	// keyboard gives the window the keyboard, as the panel opens, or gives
	// it back to the app the user was in, as it closes. It returns at once.
	keyboard(take bool)
	// close undoes what the host set up, as the window closes.
	close()
}

// notchFocus tracks whether any control of the open panel shows the
// keyboard's focus, which keeps the panel open.
type notchFocus struct {
	count int
	sig   ui.Signal[bool]
}

// notch is the player around the notch (#46): a window of its own, with a
// shell of its own, as the mini player has. Compact, it widens the camera
// housing with the cover and bars that move with the music; open, a panel
// grows down from it with the player and the lyrics.
type notch struct {
	s       *shell
	housing housing
	host    notchHost
	// place moves and sizes the window, after the frame.
	place func(mygo.Rectangle)
	// open is set while the panel is open, or opening; big while the
	// window has the open size, from the panel's opening until it shrank
	// back.
	open, big bool
	// away closes the open panel once the pointer stayed away.
	away countdown
	// keyFocus is set when a control of the panel showed the keyboard's
	// focus in the frame before, which keeps the panel open.
	keyFocus bool
	// seeking and seekTo are the progress bar while the user drags it.
	seeking bool
	seekTo  float64
	// artOf is the track whose artwork artURL is.
	artOf, artURL string
	// lyricsOf is the track whose line lyricsAt the lyrics went to last.
	lyricsOf string
	lyricsAt int

	// Signals mirroring the panel state for the retained view.
	viewInit bool
	openSig  ui.Signal[bool]
	bigSig   ui.Signal[bool]
	hoverSig ui.Signal[bool]
	seekSig  ui.Signal[bool]
	focus    *notchFocus
}

// notchArtPixels is the size the covers load at: the large cover's, at
// twice its points, as the screens with a notch have.
const notchArtPixels = 128

// OpenNotch opens the player around the notch of a MacBook's screen, or
// returns nil where no screen has a camera housing: other Macs, external
// displays, a closed lid, Windows and Linux.
func OpenNotch(a *app.App) *mygo.Window {
	h, ok := findHousing()
	if !ok || a.GoPlayer() == nil {
		return nil
	}
	registerFonts()
	n := &notch{s: newShell(a, a.GoPlayer()), housing: h}
	r := h.compact()
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  locales.NotchPanelWindowTitle(),
		X:      r.X,
		Y:      r.Y,
		Width:  r.Width,
		Height: r.Height,
		// Shown once AppKit has it over the menu bar.
		Hidden:        true,
		Panel:         true,
		Frameless:     true,
		Transparent:   true,
		DisableResize: true,
		DisableMove:   true,
		DisableShadow: true,
		Content:       ui.View(n.view),
	})
	n.s.attach(win)
	n.host = newNotchHost(win)
	// After the frame, as closing a window is (#37), and in the order
	// asked: a panel opened as it shrinks back gets the open size last.
	n.place = func(r mygo.Rectangle) { mygo.App.WhenReady(func() { win.SetBounds(r) }) }
	win.SetBounds(r)
	win.SetVisibleOnAllWorkspaces(true)
	n.s.follow(n.host.close, mygo.App.OnLocaleChanged(func(string) { win.SetTitle(locales.NotchPanelWindowTitle()) }))
	win.ShowInactive()
	return win
}

// toggle opens the panel, or closes it.
func (n *notch) toggle() {
	if n.open {
		n.close()
		return
	}
	n.open, n.big = true, true
	n.openSig.Set(true)
	n.bigSig.Set(true)
	n.away.hold()
	n.place(n.housing.open())
	n.host.keyboard(true)
}

// close closes the panel, which shrinks back into the housing, and gives
// the keyboard back.
func (n *notch) close() {
	if !n.open {
		return
	}
	n.open = false
	n.openSig.Set(false)
	n.away.hold()
	n.host.keyboard(false)
}

// openMixMusic shows MixMusic's main window, at the page of path unless
// it's "", and closes the panel.
func (n *notch) openMixMusic(path string) {
	n.s.svc.System.OpenMainWindow(path)
	n.close()
}

// trackFocus follows el's keyboard focus ring for the panel's stay-open
// condition.
func (n *notch) trackFocus(el ui.Element) {
	if n.focus == nil {
		return
	}
	f := n.focus
	prev := false
	ui.Watch(func() bool { return el.FocusVisible() }, func(v, _ bool) {
		if v == prev {
			return
		}
		prev = v
		if v {
			f.count++
		} else if f.count > 0 {
			f.count--
		}
		f.sig.Set(f.count > 0)
	})
	ui.OnCleanup(func() {
		if prev {
			prev = false
			if f.count > 0 {
				f.count--
			}
			f.sig.Set(f.count > 0)
		}
	})
}

// view draws the player around the notch: the black around the housing,
// and the panel growing from it. The window keeps the open size while the
// panel moves, and only the black drawn in it grows or shrinks; once it
// shrank back, the window takes the compact size again.
func (n *notch) view() {
	c := ui.Current()
	s := n.s
	m := s.usePlayback(c)
	if !n.viewInit {
		n.viewInit = true
		n.openSig.Set(n.open)
		n.bigSig.Set(n.big)
		n.seekSig.Set(n.seeking)
	}
	s.notes = s.notes[:0]
	// Whatever the theme, the covers aren't tinted.
	s.art.phosphor = false
	c.SetTheme(notchTheme)
	ui.Watch(func() bool { return m.Current.Get().Present }, func(present, _ bool) {
		if !present {
			n.close()
		}
	})
	n.focus = &notchFocus{}
	ui.Show(func() bool { return m.Current.Get().Present }, func() {
		n.viewContent(c, m)
	})
}

// viewContent builds the retained player for the current track.
func (n *notch) viewContent(c *ui.Context, m *playbackui.Model) {
	h := n.housing
	open, big := &n.openSig, &n.bigSig
	reduce := ui.NewMemo(func() bool { return c.Preferences().ReduceMotion })
	grow := ui.NewAnimated(b2f(open.Peek()), pick(open.Peek(), notchGrow, notchShrink))
	ink := ui.NewAnimatedColor(pick(open.Peek(), notchWhite, notchClear), pick(open.Peek(), notchFadeIn, notchFade))
	// moving is set from the moment open changes until its animations have
	// begun, so the panel doesn't close before it starts to shrink.
	moving := ui.NewSignal(false)
	nextFrame := func(fn func()) {
		ui.AfterFrame(func() { ui.AfterFrame(fn) })
	}
	ui.Watch(open.Get, func(on, _ bool) {
		moving.Set(true)
		nextFrame(func() {
			if open.Peek() != on {
				return
			}
			if on {
				grow.Animate(1, notchGrow)
			} else {
				grow.Animate(0, notchShrink)
			}
			ink.Animate(pick(on, notchWhite, notchClear), pick(on, notchFadeIn, notchFade))
			moving.Set(false)
		})
	})
	fillTarget := func() style.Color {
		if reduce.Get() && !open.Get() {
			return style.Transparent
		}
		return notchBlack
	}
	fill := ui.NewAnimatedColor(fillTarget(), pick(open.Peek(), notchFadeIn, notchFade))
	ui.Watch(fillTarget, func(col, _ style.Color) {
		nextFrame(func() {
			if fillTarget() != col {
				return
			}
			fill.Animate(col, pick(open.Peek(), notchFadeIn, notchFade))
		})
	})
	alpha := func() float32 { return float32(ink.Get().A) / 255 }
	cw := float32(h.compact().Width)
	hh := float32(h.H)
	o := h.open()
	ow, oh := float32(o.Width), float32(o.Height)
	geom := func() (pw, ph, pr float32) {
		if reduce.Get() {
			return ow, oh, h.openRadius()
		}
		g := grow.Get()
		return lerp(cw, ow, g), lerp(hh, oh, g), lerp(h.compactRadius(), h.openRadius(), g)
	}
	root := ui.Box().Key("notch").Style(style.Width(style.Fill), style.Height(style.Fill))
	cr := h.compactRadius()
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		center := r.X + r.W/2
		if reduce.Peek() {
			p.Clip(ui.Rect{X: center - cw/2, Y: r.Y - 2*cr, W: cw, H: hh + 2*cr}, cr, func() {
				p.Fill(ui.Rect{X: center - cw/2, Y: r.Y, W: cw, H: hh}, notchBlack, 0)
			})
		}
		fc := fill.Peek()
		if fc.A > 0 {
			pw, ph, pr := geom()
			// Square at the top, against the screen's edge: the rounded
			// rectangle starts two radii above the window, so its top
			// corners miss it. A radius above, as before, macOS drew their
			// curve a few pixels into the window, softening the black.
			p.Clip(ui.Rect{X: center - pw/2, Y: r.Y - 2*pr, W: pw, H: ph + 2*pr}, pr, func() {
				p.Fill(ui.Rect{X: center - pw/2, Y: r.Y, W: pw, H: ph}, fc, 0)
			})
		}
	})
	ui.Effect(func() {
		grow.Get()
		ink.Get()
		fill.Get()
		reduce.Get()
		root.Repaint()
	})
	n.closing(root)
	root.Children(func() {
		// The top row first, as Tab goes, then the panel's body below it,
		// cut to the black as it grows.
		n.topRow(c, m, ink)
		ui.Show(func() bool {
			return big.Get() && (open.Get() || ink.Get().A > 0)
		}, func() {
			cx := func() float32 { return c.Size().Get().Width / 2 }
			panel := ui.Box().Key("notch-panel").Style(
				style.Position(style.Absolute),
				style.Left(func() float32 { pw, _, _ := geom(); return cx() - pw/2 }),
				style.Top(hh),
				style.Width(func() float32 { pw, _, _ := geom(); return pw }),
				style.Height(func() float32 { _, ph, _ := geom(); return max(ph-hh, 0) }),
				style.Overflow(style.Clip),
				style.Dynamic(func() style.Attr {
					_, _, pr := geom()
					return style.Radius(0, 0, pr, pr)
				}),
			)
			panel.Children(func() {
				body := ui.Row().Key("notch-body").Style(
					style.Position(style.Absolute),
					style.Left(func() float32 { pw, _, _ := geom(); return (pw - ow) / 2 }),
					style.Top(0), style.Width(ow), style.Height(notchBody),
					style.Padding(6, 18, 16, 18), style.Gap(16),
					style.Opacity(alpha),
				).Disabled(func() bool { return !open.Get() })
				body.Children(func() {
					type bodyKey struct {
						id  string
						rev uint64
					}
					ui.DynamicOn(func() bodyKey {
						t := m.Track.Get()
						k := bodyKey{}
						if t.Present {
							k.id = t.Track.ID
						}
						if n.s.chromeRev != nil {
							k.rev = n.s.chromeRev.Get()
						}
						return k
					}, func(k bodyKey) {
						if k.id == "" {
							return
						}
						n.body(m, m.Track.Peek().Track)
					})
				})
			})
		})
	})
	// Once the panel shrank back, and wasn't opened again, the window
	// takes the compact size.
	ui.Watch(func() bool {
		return big.Get() && !open.Get() && !moving.Get() && grow.Settled() && ink.Settled() && fill.Settled()
	}, func(done, _ bool) {
		if !done {
			return
		}
		n.big = false
		big.Set(false)
		n.place(h.compact())
	})
}

// closing closes the open panel on Escape, and once the pointer stayed
// away from it for two seconds while no drag or keyboard focus holds it.
func (n *notch) closing(root ui.Element) {
	c := ui.Current()
	root.OnHover(func(in bool) { n.hoverSig.Set(in) })
	ui.Shortcut(0, ui.KeyEscape, func() {
		if n.openSig.Peek() {
			n.close()
		}
	})
	hold := ui.NewMemo(func() bool {
		keys := n.focus != nil && n.focus.sig.Get()
		return n.hoverSig.Get() || n.seekSig.Get() || keys
	})
	var cancelAway func()
	ui.OnCleanup(func() {
		if cancelAway != nil {
			cancelAway()
			cancelAway = nil
		}
	})
	ui.Watch(func() bool { return n.openSig.Get() && !hold.Get() }, func(waiting, _ bool) {
		if cancelAway != nil {
			cancelAway()
			cancelAway = nil
		}
		if !waiting {
			n.away.hold()
			return
		}
		cancelAway = c.After(notchAway, func() {
			cancelAway = nil
			if n.openSig.Peek() && !hold.Peek() {
				n.close()
			}
		})
	})
	_ = n.keyFocus
}

// topRow draws what sits beside the housing: on the left the small cover,
// or the arrow that closes the panel in its place, with the button that
// opens MixMusic left of it; on the right the bars that move with the
// music, or a spinner while the track loads. Nothing is drawn under the
// camera. Clicking either side opens the panel, or closes it.
func (n *notch) topRow(c *ui.Context, m *playbackui.Model, ink *ui.AnimatedColor) {
	s := n.s
	h := n.housing
	hw, hh := float32(h.W), float32(h.H)
	wing, art := float32(h.wing()), float32(h.art())
	top := (hh - art) / 2
	alpha := func() float32 { return float32(ink.Get().A) / 255 }
	cx := func() float32 { return c.Size().Get().Width / 2 }
	ui.Show(func() bool { return alpha() > 0 }, func() {
		open := s.buttonBase().Key("notch-main").Style(
			style.Position(style.Absolute),
			style.Left(func() float32 { return cx() - hw/2 - wing - notchOpenRoom + 6 }),
			style.Top((hh-28)/2),
			style.Width(28), style.Height(28), style.Radius(14),
			style.Cursor(style.CursorPointer),
			style.Opacity(alpha),
		).Label(locales.NotchPanelOpenMixMusic()).Disabled(func() bool { return !n.openSig.Get() })
		n.buttonLook(open, false, false)
		n.trackFocus(open)
		open.Children(func() { ui.Icon(icon("mini")).Style(style.FontSize(15), style.TextColor(notchWhite)) })
		open.OnClick(func() { n.openMixMusic("") })
	})
	left := s.buttonBase().Key("notch-left").Style(
		style.Position(style.Absolute),
		style.Left(func() float32 { return cx() - hw/2 - wing }),
		style.Top(0), style.Width(wing), style.Height(hh),
		style.Cursor(style.CursorPointer),
	).Label(func() string {
		if n.openSig.Get() {
			return locales.NotchPanelClosePlayer()
		}
		return locales.NotchPanelOpenPlayer()
	})
	n.buttonLook(left, false, false)
	n.trackFocus(left)
	left.Children(func() {
		ui.Show(func() bool { return alpha() < 1 }, func() {
			n.cover(m, "notch-small", art).Style(
				style.Position(style.Absolute), style.Left(notchInset), style.Top(top),
				style.Radius(art/5), style.Opacity(func() float32 { return 1 - alpha() }),
			)
		})
		ui.Show(func() bool { return alpha() > 0 }, func() {
			ui.Box().Style(
				style.Position(style.Absolute), style.Left(notchInset), style.Top(top),
				style.Width(art), style.Height(art), style.Align(style.Center), style.Justify(style.Center),
				style.Opacity(alpha),
			).Children(func() {
				ui.Icon(notchCollapse).Style(style.FontSize(art*0.8), style.TextColor(notchWhite))
			})
		})
	})
	left.OnClick(func() { n.toggle() })
	// The right side opens and closes the panel too, for the pointer: the
	// left is the keyboard's.
	right := ui.Box().Key("notch-right").Style(
		style.Position(style.Absolute),
		style.Left(func() float32 { return cx() + hw/2 }),
		style.Top(0), style.Width(wing), style.Height(hh),
		style.Cursor(style.CursorPointer),
	)
	right.Children(func() {
		box := ui.Box().Style(
			style.Position(style.Absolute), style.Left(wing-notchInset-art), style.Top(top),
			style.Width(art), style.Height(art), style.Align(style.Center), style.Justify(style.Center),
		)
		box.Children(func() {
			ui.Show(func() bool {
				src := m.Source.Get()
				return m.Loading.Get() || m.Waiting.Get() && src.WillPlay
			}, func() {
				ui.Spinner().Style(style.FontSize(art*0.7), style.TextColor(notchWhite)).Label(locales.PlayerLoading())
			}, func() {
				bars := ui.Box().Style(style.Width(art), style.Height(art))
				bars.Label(func() string {
					if m.Playing.Get() {
						return locales.NotchPanelPlaying()
					}
					return locales.NotchPanelPaused()
				})
				bars.Draw(func(p *ui.Painter, r ui.Rect) {
					playing := m.Playing.Peek()
					moving := playing && !p.ReduceMotion()
					drawBars(p, r, playing, moving)
				})
				ui.Effect(func() {
					m.Playing.Get()
					m.Loading.Get()
					m.Waiting.Get()
					m.Source.Get()
					_ = c.Preferences().ReduceMotion
					bars.Repaint()
				})
			})
		})
	})
	right.OnClick(func() { n.toggle() })
}

// barsStill are the heights of the bars while the music plays under
// Reduce Motion, where they don't move.
var barsStill = [...]float32{0.45, 0.8, 0.6, 0.9, 0.5}

// drawBars draws five bars in r that move with the music while it plays,
// from p.Now() alone, and rest while it doesn't.
func drawBars(p *ui.Painter, r ui.Rect, playing, moving bool) {
	const bars = 5
	gap := r.W / 12
	bw := (r.W - (bars-1)*gap) / bars
	t := float64(p.Now().UnixNano()%int64(time.Hour)) / float64(time.Second)
	for i := range bars {
		f := float32(0.18)
		switch {
		case moving:
			// Each bar at a pace of its own, so that they never move as one.
			v := 0.5 + 0.5*math.Sin(2*math.Pi*(t*(1.1+0.37*float64(i)))+float64(i)*1.7)
			f = 0.25 + 0.75*float32(v)
		case playing:
			f = barsStill[i]
		}
		bh := max(r.H*f, bw)
		p.Fill(ui.Rect{X: r.X + float32(i)*(bw+gap), Y: r.Y + (r.H-bh)/2, W: bw, H: bh}, notchWhite, bw/2)
	}
	if moving {
		p.AnimationFrameRate(30)
	}
}

// body is the open panel below the housing: the cover, what plays, the
// progress and the transport on the left, and the lyrics on the right.
func (n *notch) body(m *playbackui.Model, t media.Track) {
	s := n.s
	ui.Column().Style(style.Width(232), style.NoShrink(true), style.Gap(8)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			cover := s.buttonBase().Key("notch-cover").Style(
				style.Width(64), style.Height(64), style.Radius(10), style.Overflow(style.Clip),
				style.NoShrink(true), style.Cursor(style.CursorPointer),
			).Label(locales.NotchPanelShowPlays())
			n.trackFocus(cover)
			cover.Children(func() { n.cover(m, "notch-large", 64) })
			cover.OnClick(func() {
				n.openMixMusic("/now-playing")
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(func() string {
					if cur := m.Track.Get(); cur.Present {
						return cur.Track.Title
					}
					return t.Title
				}).Style(
					style.FontSize(14), style.FontWeight(600), style.TextColor(notchWhite),
					style.SingleLine(true), style.MinWidth(0),
				)
				ui.Text(func() string {
					if cur := m.Track.Get(); cur.Present {
						return names(cur.Track.Artists)
					}
					return names(t.Artists)
				}).Style(
					style.FontSize(12), style.TextColor(notchMuted), style.SingleLine(true), style.MinWidth(0),
				)
			})
		})
		n.progress(m, t)
		ui.Row().Style(style.Gap(14), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			n.transport("notch-previous", func() string { return "previous" },
				func() string { return locales.PlayerPrevious() }, false, func() bool { return false }).
				OnClick(func() { s.prevTrack() })
			n.transport("notch-toggle",
				func() string { return playbackui.ToggleIcon(m) },
				func() string { return playbackui.ToggleLabel(m) }, true,
				func() bool { return m.Loading.Get() }).
				OnClick(func() { m.Toggle() })
			n.transport("notch-next", func() string { return "next" },
				func() string { return locales.PlayerNext() }, false, func() bool { return false }).
				OnClick(func() { s.nextTrack() })
		})
	})
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Center), style.Gap(4)).Children(func() {
		n.lyrics(m, t)
	})
}

// cover is the artwork of what plays, side points wide, or a grey square
// while it loads.
func (n *notch) cover(m *playbackui.Model, key string, side float32) ui.Element {
	s := n.s
	bmp := func() *ui.Bitmap {
		t := m.Track.Get()
		if !t.Present {
			return nil
		}
		return s.art.get(artworkURL(t.Track.Artwork, notchArtPixels), notchArtPixels)
	}
	box := ui.Box().Key(key).Style(
		style.Width(side), style.Height(side), style.NoShrink(true), style.Overflow(style.Clip),
		style.Dynamic(func() style.Attr {
			if bmp() == nil {
				return style.Background(style.RGB(40, 40, 40))
			}
			return style.Attr{}
		}),
	)
	box.Children(func() {
		ui.Dynamic(func() {
			if b := bmp(); b != nil {
				ui.Image(b).Fit(ui.Cover).Style(style.Width(side), style.Height(side))
			}
		})
	})
	return box
}

// transport is a button of the panel's transport: the main one a white
// circle, the others a glyph.
func (n *notch) transport(key string, name func() string, label func() string, main bool, disabled func() bool) ui.Element {
	size, ink := float32(32), notchWhite
	if main {
		size, ink = 38, notchBlack
	}
	b := n.s.buttonBase().Key(key).Style(
		style.Width(size), style.Height(size), style.Radius(size/2), style.Cursor(style.CursorPointer),
	).Label(label).Disabled(disabled)
	n.buttonLook(b, main, false)
	n.trackFocus(b)
	b.Children(func() {
		ui.Icon(func() *ui.SVG { return icon(name()) }).Style(
			style.FontSize(18), style.TextColor(ink),
		)
	})
	return b
}

// buttonLook styles a button of the panel: a white circle when main, a
// tint while hovered or pressed otherwise, dimmed when disabled. A focus
// that came from the keyboard keeps the panel open.
func (n *notch) buttonLook(b ui.Element, main, disabled bool) {
	if main {
		b.Style(style.Background(notchWhite), style.Hover(style.Background(notchWhite)), style.Pressed(style.Background(notchWhite)))
	} else {
		b.Style(
			style.Hover(style.Background(style.RGBA(255, 255, 255, 0.12))),
			style.Pressed(style.Background(style.RGBA(255, 255, 255, 0.24))),
		)
	}
	b.Style(style.Disabled(style.Opacity(0.45))).DimDisabled(false)
	_ = disabled
}

// progress is the thin bar of how far the track played, between the time
// played and its length: dragging it, or its arrow keys, seek, once the
// drag ends. Dragging it keeps the panel open.
func (n *notch) progress(m *playbackui.Model, t media.Track) {
	seekVal := ui.NewSignal(m.Position.Peek().Seconds())
	hover := ui.NewSignal(false)
	focus := ui.NewSignal(false)
	seeking := &n.seekSig
	ui.Watch(func() float64 { return m.Position.Get().Seconds() }, func(pos, _ float64) {
		if !seeking.Peek() {
			seekVal.Set(pos)
		}
	})
	dur := func() time.Duration { return playbackDuration(m) }
	durPeek := func() time.Duration {
		d := m.Duration.Peek()
		if d <= 0 {
			d = ms(t.DurationMs)
		}
		return d
	}
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		captionStyle := []style.Attr{
			style.FontSize(11), style.TextColor(notchMuted), style.FontFeatures("tnum"),
			style.Width(34), style.TextAlign(style.Center), style.NoShrink(true),
		}
		ui.Text(func() string {
			if m.Source.Get().Live {
				return locales.PlayerLive()
			}
			return clock(time.Duration(seekVal.Get() * float64(time.Second)))
		}).Style(captionStyle...)
		seek := ui.SliderBase(seekVal, 0, func() float64 { return max(dur().Seconds(), 1) }).
			Key("notch-seek").Style(
			style.Grow(1), style.MinWidth(0), style.Height(14), style.Padding(0, 4, 0, 4),
		).Label(locales.PlayerSeek()).
			Disabled(func() bool { return m.Source.Get().Live || m.Loading.Get() })
		seek.OnHover(func(in bool) { hover.Set(in) })
		seek.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				seeking.Set(true)
			case ui.PointerRelease, ui.PointerCancel:
				if seeking.Peek() {
					seeking.Set(false)
					m.Seek(time.Duration(seekVal.Peek() * float64(time.Second)))
				}
			}
		})
		seek.OnChange(func() {
			if !seeking.Peek() {
				m.Seek(time.Duration(seekVal.Peek() * float64(time.Second)))
			}
		})
		ui.Watch(func() bool { return seek.FocusVisible() }, func(v, _ bool) { focus.Set(v) })
		n.trackFocus(seek)
		seek.Draw(func(p *ui.Painter, r ui.Rect) {
			x, y, w := r.X+4, r.Y+r.H/2, r.W-8
			d := durPeek()
			live := m.Source.Peek().Live
			done := float32(0)
			if !live {
				done = float32(min(max(seekVal.Peek()/max(d.Seconds(), 1), 0), 1))
			}
			p.Fill(ui.Rect{X: x, Y: y - 1.5, W: w, H: 3}, style.RGBA(255, 255, 255, 0.25), 1.5)
			p.Fill(ui.Rect{X: x, Y: y - 1.5, W: w * done, H: 3}, notchWhite, 1.5)
			if !live {
				s := n.s
				s.paintMarks(p, ui.Rect{X: x, Y: y - 1.5, W: w, H: 3}, d, false)
			}
			thumb := seeking.Peek() || focus.Peek() || hover.Peek()
			if thumb {
				p.Fill(ui.Rect{X: x + w*done - 4.5, Y: y - 4.5, W: 9, H: 9}, notchWhite, 4.5)
			}
		})
		ui.Effect(func() {
			seekVal.Get()
			seeking.Get()
			focus.Get()
			hover.Get()
			m.Duration.Get()
			m.Source.Get()
			seek.Repaint()
		})
		ui.Text(func() string {
			if m.Source.Get().Live {
				return ""
			}
			return clockLength(dur())
		}).Style(captionStyle...)
	})
	_ = n.seeking
	_ = n.seekTo
}

// lyrics shows the line of the track's timed lyrics sung now, with the
// lines before and after it, following the music; plain lyrics or none
// say why, and a lookup that failed can be tried again. They come from
// Catalog.Lyrics, which keeps them: opening the panel doesn't ask again.
func (n *notch) lyrics(m *playbackui.Model, t media.Track) {
	type lyricKey struct {
		id  string
		rev uint64
	}
	ui.DynamicOn(func() lyricKey {
		return lyricKey{id: t.ID, rev: n.s.loadRev()}
	}, func(lyricKey) { n.lyricsNow(m, t) })
}

// lyricsNow is lyrics for one answer of the lyrics load, remade as fetch's
// answer lands.
func (n *notch) lyricsNow(m *playbackui.Model, t media.Track) {
	if t.IsEpisode() {
		// An episode has its chapters in their place (episodedetails.go).
		n.chapters(t)
		return
	}
	s := n.s
	note := func(text string) {
		ui.Text(text).Style(style.FontSize(12), style.TextColor(notchMuted), style.MaxLines(3))
	}
	l := fetch(s, "lyrics:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	switch {
	case !l.done:
		note(locales.NotchPanelLyricsLooking())
		return
	case l.err != nil:
		note(l.err.Error())
		// A track without lyrics stays so; a failure may pass.
		if !errors.Is(l.err, lyrics.ErrNotFound) {
			again := s.buttonBase().Key("notch-lyrics-retry").Style(
				style.Padding(4, 10), style.Radius(12), style.BorderWidth(1),
				style.BorderColor(notchMuted), style.AlignSelf(style.Start),
				style.Cursor(style.CursorPointer),
			).Label(locales.WidgetsTryAgain())
			n.buttonLook(again, false, false)
			again.Children(func() { ui.Text(locales.WidgetsTryAgain()).Style(style.FontSize(12), style.TextColor(notchWhite)) })
			again.OnClick(func() {
				s.forget("lyrics:" + t.ID)
				s.refreshDialogs()
			})
		}
		return
	case l.value.Instrumental:
		note(locales.NotchPanelInstrumental())
		return
	case !l.value.Synced || len(l.value.Lines) == 0:
		note(locales.NotchPanelNoTimed())
		return
	}
	ly := l.value
	lines := ly.Lines
	// In Latin letters, as the user shows the lyrics of their language
	// (lyricsromanize.go).
	latin, how := s.latinLines(t, ly)
	at := ui.NewMemo(func() int {
		s.watchLyricsTiming()
		pos := playbackLyricsAt(s, m, t, ly)
		return sort.Search(len(lines), func(i int) bool { return ms(lines[i].TimeMs) > pos }) - 1
	})
	// As tall as the body inside its padding, so that the lines scroll in it.
	const tall = notchBody - 6 - 16
	list := ui.ScrollView().Key("notch-lyrics").Style(
		style.Height(tall), style.NoShrink(true), style.Padding(tall/2, 0),
	).Scrollbars(false)
	rows := map[int]ui.Element{}
	indices := make([]int, len(lines)+1)
	for i := range indices {
		indices[i] = i - 1
	}
	list.Children(func() {
		ui.For(indices, func(i int) int { return i }, func(i int) {
			row := ui.Column().Key(notchLyric(i)).Style(
				style.Gap(2), style.MinWidth(0), style.Origin(0, 0.5),
				style.Scale(func() float32 {
					if at.Get() == i {
						return 1
					}
					return notchAside
				}),
				style.TextColor(func() style.Color {
					a := at.Get()
					alpha := float32(0.3)
					switch max(i-a, a-i) {
					case 0:
						alpha = 1
					case 1:
						alpha = 0.6
					}
					return notchWhite.Alpha(alpha)
				}),
				ui.Animate(&ui.Transition{Animation: lyricsSpring, Pose: true, Colors: true}),
			)
			rows[i] = row
			row.Children(func() {
				ui.Text(notchLine(lines, latin, how, i)).Style(
					style.FontSize(15), style.FontWeight(600), style.MaxLines(2), style.MinWidth(0),
				)
				if under := notchUnder(latin, how, i); under != "" {
					ui.Text(under).Style(style.FontSize(13), style.SingleLine(true), style.MinWidth(0))
				}
			})
		})
	})
	ui.Watch(at.Get, func(cur, _ int) {
		fresh := list.Bounds().H == 0
		prevID, prevAt := n.lyricsOf, n.lyricsAt
		glide := !fresh && t.ID == prevID && cur != prevAt && cur-prevAt <= 2 && prevAt-cur <= 2
		moved := fresh || t.ID != prevID || cur != prevAt
		n.lyricsOf, n.lyricsAt = t.ID, cur
		if !moved {
			return
		}
		row, ok := rows[cur]
		if !ok {
			return
		}
		o := ui.ScrollIntoViewOptions{Align: style.Center}
		if glide {
			o.Animation = &lyricsSpring
		}
		row.ScrollIntoView(o)
	})
}

// notchLyric keys a line of the notch's lyrics.
type notchLyric int

// notchAside is the size of the lines around the one sung, of its: 12
// points of 15.
const notchAside float32 = 0.8

// lerp is the value t of the way from a to b.
func lerp(a, b, t float32) float32 { return a + (b-a)*t }

// b2f is 1 for true, 0 for false.
func b2f(v bool) float32 {
	if v {
		return 1
	}
	return 0
}

// pick is a when v, else b.
func pick[T any](v bool, a, b T) T {
	if v {
		return a
	}
	return b
}

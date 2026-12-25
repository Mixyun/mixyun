package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/cmd/mixyun/internal/playbackui"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// The player the cover of the taskbar's lyrics expands, on Windows: a
// panel over the taskbar's lyrics, with the
// cover, the title, the artists and the service, the transport, and the
// progress, which seeks. It closes as it loses the keyboard, as a flyout
// of the taskbar does, on Escape, and on another click on the cover.

const (
	taskbarPlayerWidth  = 400
	taskbarPlayerHeight = 156
	// taskbarPlayerGap is how far it stays from the taskbar and the
	// screen's edge.
	taskbarPlayerGap = 12
	taskbarPlayerArt = 84
)

// OpenTaskbarPlayer opens the player above the primary display's taskbar,
// over the middle of its lyrics, or at its left end without them.
func OpenTaskbarPlayer(a *app.App) *mygo.Window {
	registerFonts()
	s := newShell(a, a.GoPlayer())
	d := mygo.Screen.PrimaryDisplay()
	work := d.WorkArea
	x := work.X + taskbarPlayerGap
	if r := a.TaskbarLyricsBounds(); !r.Empty() && d.ScaleFactor > 0 {
		// The lyrics' pixels in the DIPs of the primary display, whose
		// pixels start at the screen's origin.
		mid := d.Bounds.X + int(float64(r.Min.X+r.Max.X)/2/d.ScaleFactor)
		x = min(max(mid-taskbarPlayerWidth/2, work.X+taskbarPlayerGap), work.X+work.Width-taskbarPlayerWidth-taskbarPlayerGap)
	}
	s.attach(mygo.NewWindow(mygo.WindowOptions{
		Title:           locales.MiniWindowTitle(),
		X:               x,
		Y:               work.Y + work.Height - taskbarPlayerHeight - taskbarPlayerGap,
		Width:           taskbarPlayerWidth,
		Height:          taskbarPlayerHeight,
		UseContentSize:  true,
		Frameless:       true,
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		CornerRadius:    8,
		DisableResize:   true,
		DisableMove:     true,
		DisableMinimize: true,
		DisableMaximize: true,
		BackgroundColor: hexColor(s.lk.bg),
		Content:         ui.View(s.taskbarPlayerView),
	}))
	s.follow(s.win.OnBlur(func() { mygo.App.WhenReady(func() { s.win.Close() }) }))
	s.win.Focus()
	return s.win
}

// taskbarPlayerView builds the player above the taskbar.
func (s *shell) taskbarPlayerView() {
	c := ui.Current()
	m := s.usePlayback(c)
	s.followArtwork()
	c.SetTheme(&s.lk.theme)
	ui.Shortcut(0, ui.KeyEscape, func() {
		go s.win.Close()
	})
	k := &s.lk
	ui.Column().Style(
		style.Width(style.Fill), style.Height(style.Fill),
		style.Background(k.bg), style.TextColor(k.text), style.Font(k.body),
		style.Padding(16), style.Gap(10),
	).Children(func() {
		ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			artBmp := func() *ui.Bitmap {
				t := m.Track.Get()
				if !t.Present {
					return nil
				}
				return s.art.get(s.artAt(t.Track.Artwork, taskbarPlayerArt), s.artPixels(taskbarPlayerArt))
			}
			art := ui.Box().Key("art").Style(
				style.Width(taskbarPlayerArt), style.Height(taskbarPlayerArt),
				style.NoShrink(true), style.Radius(8), style.Overflow(style.Clip),
				style.Dynamic(func() style.Attr {
					if artBmp() == nil {
						return style.Background(k.surface3)
					}
					return style.Attr{}
				}),
			)
			art.Children(func() {
				// TODO(mygo 1.0): artwork cache loads are not signals yet.
				ui.Dynamic(func() {
					if b := artBmp(); b != nil {
						ui.Image(b).Fit(ui.Cover).Style(
							style.Width(taskbarPlayerArt), style.Height(taskbarPlayerArt),
						)
					}
				})
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				title := func() string {
					if t := m.Track.Get(); t.Present {
						return t.Track.Title
					}
					return k.words(locales.MiniRowNothingPlaying())
				}
				line := func() string {
					if t := m.Track.Get(); t.Present {
						return names(t.Track.Artists)
					}
					return locales.MiniRowPlaySomething()
				}
				ui.Text(title).Style(
					style.FontSize(k.size(1.15)), style.FontWeight(style.Weight(k.titleWeight())),
					style.Font(k.display), style.SingleLine(true),
				)
				ui.Text(line).Style(
					style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true),
				)
				ui.Show(func() bool { return m.Track.Get().Present }, func() {
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Dynamic(func() {
							if t := m.Track.Get(); t.Present {
								s.sourceMark(t.Track.Source, false)
							}
						})
						ui.Text(func() string {
							if t := m.Track.Get(); t.Present {
								return sourceName(t.Track.Source)
							}
							return ""
						}).Style(
							style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true),
						)
					})
				})
			})
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				bo := s.barOptions()
				playbackui.PreviousButton(m, bo).Style(style.Width(38), style.Height(38), style.Radius(19))
				playbackui.ToggleButton(m, bo).Style(style.Width(48), style.Height(48), style.Radius(24))
				playbackui.NextButton(m, bo).Style(style.Width(38), style.Height(38), style.Radius(19))
			})
		})
		s.taskbarProgress(m)
	})
}

// taskbarProgress is the taskbar player's progress: where the track is,
// between its time and its length, and seeks once the user lets go.
func (s *shell) taskbarProgress(m *playbackui.Model) {
	k := &s.lk
	seekVal := ui.NewSignal(m.Position.Peek().Seconds())
	held := ui.NewSignal(false)
	ui.Watch(func() float64 { return m.Position.Get().Seconds() }, func(pos, _ float64) {
		if !held.Peek() {
			seekVal.Set(pos)
		}
	})
	ui.Show(func() bool { return m.Source.Get().Live }, func() {
		ui.Row().Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
			ui.Text(k.sentence(locales.PlayerLive())).Style(
				style.FontSize(k.captionSize()), style.TextColor(k.accent), style.Width(44), style.TextAlign(style.End),
			)
			ui.Slider(ui.NewSignal(1.0), 0, 1).Key("seek").Style(style.Grow(1), style.MinWidth(0)).
				Label(locales.PlayerNoSeeking()).Disabled(true)
			ui.Box().Style(style.Width(44))
		})
	}, func() {
		ui.DynamicOn(func() time.Duration { return playbackDuration(m) }, func(dur time.Duration) {
			hi := max(dur.Seconds(), 1)
			ui.Row().Style(
				style.Gap(8), style.Width(style.Fill), style.MaxWidth(640), style.Align(style.Center),
			).Children(func() {
				ui.Text(func() string {
					return clock(time.Duration(seekVal.Get() * float64(time.Second)))
				}).Style(
					style.FontSize(k.captionSize()), style.TextColor(k.muted),
					style.FontFeatures("tnum"), style.Width(44), style.SingleLine(true), style.TextAlign(style.End),
				)
				seek := ui.Slider(seekVal, 0, hi).Key("seek").Style(style.Grow(1), style.MinWidth(0)).
					KeepFocus().Label(locales.PlayerSeek()).Disabled(func() bool { return m.Loading.Get() })
				seek.OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						held.Set(true)
					case ui.PointerRelease, ui.PointerCancel:
						if held.Peek() {
							held.Set(false)
							m.Seek(time.Duration(seekVal.Peek() * float64(time.Second)))
						}
					}
				})
				seek.OnChange(func() {
					if !held.Peek() {
						m.Seek(time.Duration(seekVal.Peek() * float64(time.Second)))
					}
				})
				playbackui.Length(m).Style(
					style.FontSize(k.captionSize()), style.TextColor(k.muted),
					style.FontFeatures("tnum"), style.Width(44), style.SingleLine(true),
				)
			})
		})
	})
}

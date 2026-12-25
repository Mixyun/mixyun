package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	s.st = s.p.State()
	s.followArtwork()
	c.SetTheme(&s.lk.theme)
	ui.Shortcut(0, ui.KeyEscape, func() {
		go s.win.Close()
	})
	k := &s.lk
	cur, ok := s.st.Current()
	// TODO(mygo 1.0): .Background(k.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Font(k.body) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(k.bg), style.TextColor(k.text), style.Font(k.body), style.Padding(16), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			art := ui.Box().Key("art").Style(style.Width(taskbarPlayerArt), style.Height(taskbarPlayerArt), style.NoShrink(true), style.Radius(8), style.Overflow(style.Clip))
			var b *ui.Bitmap
			if ok {
				b = s.art.get(s.artAt(cur.Track.Artwork, taskbarPlayerArt), s.artPixels(taskbarPlayerArt))
			}
			if b == nil {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				art.Background(k.surface3)
			}
			art.Children(func() {
				if b != nil {
					ui.Image(b).Fit(ui.Cover).Style(style.Width(taskbarPlayerArt), style.Height(taskbarPlayerArt))
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				title, line := k.words(locales.MiniRowNothingPlaying()), locales.MiniRowPlaySomething()
				if ok {
					title, line = cur.Track.Title, names(cur.Track.Artists)
				}
				// TODO(mygo 1.0): .FontSize(k.size(1.15)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(k.size(1.15)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.SingleLine(true))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ok {
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						s.sourceMark(cur.Track.Source, false)
						// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(sourceName(cur.Track.Source)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
					})
				}
			})
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				s.roundButton("previous", "previous", locales.PlayerPrevious(), false, !ok).OnClick(func() {
					s.prevTrack()
				})
				name, label := toggleOf(s.st)
				s.roundButton("toggle", name, label, true, s.st.Loading || !ok && len(s.st.Queue) == 0).OnClick(func() {
					s.p.Toggle()
				})
				s.roundButton("next", "next", locales.PlayerNext(), false, !ok).OnClick(func() {
					s.nextTrack()
				})
			})
		})
		s.progress()
	})
}

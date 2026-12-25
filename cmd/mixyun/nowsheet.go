package main

// The phone's now playing sheet (#890): the player bar of the phone's
// layout opens it, full height, over the page. Its three pages, which a
// finger swipes between or its chips choose, hold the cover and the
// controls, the lyrics, and the queue. A swipe down, a tap above it and
// back close it.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// sheetPagerState holds the horizontal pager state of the now playing sheet.
type sheetPagerState struct {
	Page   int
	offset ui.Point
	width  float32
	last   int
}

// The sheet's pages, in their order.
const (
	sheetPlaying = iota
	sheetLyrics
	sheetQueue
	sheetPages
)

// sheetGap is the room the sheet leaves above it, under the status bar.
const sheetGap = 8

// openNowSheet opens the now playing sheet over the page shown, at its
// first page.
func (s *shell) openNowSheet() {
	s.phone.timingTrack = ""
	s.phone.sheet, s.phone.sheetAt = true, s.router.Location()
	s.phone.pages.Page = sheetPlaying
}

// nowSheet is the now playing sheet, while it's open: as tall as the
// window under its status bar. A link in it to another page, as an
// album's, closes it as that page shows.
func (s *shell) nowSheet() {
	c := ui.Current()
	if s.phone.sheet && s.router.Location() != s.phone.sheetAt {
		s.phone.sheet = false
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	if h <= 0 {
		return
	}
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	top, _, _, _ := c.SafeArea()
	tall := max((h-top-sheetGap)/h, 0.5)
	bg := s.lk.bg
	mobile.Sheet(&s.phone.sheet, mobile.SheetOptions{Detents: []float32{tall}, Background: &bg, Label: locales.NowPlayingTitle()}, func() {
		s.nowSheetContent()
	})
}

// nowSheetContent is what the sheet holds: a way to close it and the chips
// of its pages, over the pages.
func (s *shell) nowSheetContent() {
	pg := &s.phone.pages
	titles := []string{locales.NowPlayingTitle(), s.lyricsTitle(), locales.PanelUpNext()}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Padding(0, 12, 8).Children(func() {
		closeBtn := s.iconButton("sheet-close", "chevronDown", locales.PanelClose(locales.NowPlayingTitle()), false, 20)
		if s.set.FrostedGlass {
			closeBtn.Material(s.phoneFrost())
		}
		// TODO(mygo 1.0): this handler changes s.phone.sheet, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		closeBtn.OnClick(func() {
			s.phone.sheet = false
		})
		ui.Row().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			words := make([]string, len(titles))
			for i, t := range titles {
				words[i] = s.lk.words(t)
			}
			before := pg.Page
			s.chips(words, nil, &pg.Page)
			if pg.Page != before {
				s.tick(feelSelection)
			}
		})
	})
	s.sheetPager(pg, sheetPages, func(i int) {
		switch i {
		case sheetPlaying:
			s.sheetPlayingPage()
		case sheetLyrics:
			s.sheetLyricsPage()
		case sheetQueue:
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				ui.Row().Style(style.NoShrink(true), style.Justify(style.End)).Padding(0, 20, 4).Children(func() { s.clearQueueButton() })
				s.queueEntries()
			})
		}
	}).Style(style.Grow(1), style.MinHeight(0))
}

// sheetPager slides between the now playing sheet's pages without reading
// DragOffset each frame, so MyGo translates the track on the compositor
// without rebuilding all pages during the drag or settle spring. It snaps
// across past a 25% threshold and updates Page immediately so rapid swipes
// never stall on the previous page.
func (s *shell) sheetPager(st *sheetPagerState, count int, page func(i int)) ui.Element {
	c := ui.Current()
	box := ui.Box().Key("sheet-pager").Style(style.Overflow(style.Clip)).Role(ui.RoleGroup)
	width := box.Bounds().W
	if width <= 0 {
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
		return box
	}
	if count <= 0 {
		return box
	}
	st.Page = max(0, min(st.Page, count-1))
	box.Children(func() {
		points := make([]ui.Point, count)
		for i := range points {
			points[i] = ui.Point{X: -float32(i) * width}
		}
		// TODO(mygo 1.0): .Width(width * float32(count)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		track := ui.Row().Key("sheet-pager-track").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(width*float32(count)))
		if st.width != width {
			st.width = width
			st.offset = points[st.Page]
		}
		if st.last != st.Page {
			st.last = st.Page
			st.offset = points[st.Page]
		}
		track.Draggable(&st.offset, ui.DraggableOptions{
			Axis:      ui.Horizontal,
			Bounds:    &ui.Rect{X: -float32(count-1) * width, W: float32(count-1) * width},
			Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}},
			Snap: func(p ui.Point) ui.Point {
				origin := points[st.Page].X
				delta := p.X - origin
				to := st.Page
				switch {
				case delta <= -0.25*width && st.Page+1 < count:
					to = st.Page + 1
				case delta >= 0.25*width && st.Page > 0:
					to = st.Page - 1
				}
				if to != st.Page {
					s.tick(feelSelection)
				}
				st.Page, st.last = to, to
				return points[to]
			},
		})
		track.Children(func() {
			for i := range count {
				// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				cell := ui.Box().Key(i).Style(style.Width(width), style.NoShrink(true), style.Height(style.Fill))
				cell.Children(func() { page(i) })
			}
		})
	})
	return box
}

// sheetPlayingPage is the sheet's first page: the cover, the title and the
// artists of what plays, where it is in the track, and its controls, or
// that nothing plays. On a screen taller than they need, the title, the
// seek bar and the buttons go to the foot, and the cover to the middle of
// the room over them, as the player apps of phones lay them out, rather
// than leave the foot empty (#1036); on a shorter one, the page scrolls.
func (s *shell) sheetPlayingPage() {
	c := ui.Current()
	k := &s.lk
	cur, ok := s.st.Current()
	page := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill))
	page.Children(func() {
		// TODO(mygo 1.0): .MinHeight(page.Bounds().H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		col := ui.Column().Padding(8, 24, 24).Style(style.Gap(16), style.Align(style.Center), style.MinHeight(page.Bounds().H))
		col.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !ok {
				// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.words(locales.NowPlayingNothing())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent), style.TextAlign(style.Center))
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.NowPlayingEmpty()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.TextAlign(style.Center))
				return
			}
			t := cur.Track
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			w, h := c.Size()
			size := max(min(w-48, h*0.42), 120)
			ui.Box().Key("sheet-room-above").Style(style.Grow(1))
			// The picture of the music video that plays, or the clip of
			// the album that loops, as the now playing page shows them
			// (#904); else the cover.
			if !s.sheetSleeve(t, size) {
				s.cover("sheet-cover", t.Artwork, size, false)
			}
			ui.Box().Key("sheet-room").Style(style.Grow(1))
			ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				title := ui.Text(t.Title).Style(style.FontSize(k.subtitleSize()), style.Font(k.display), style.MaxLines(2))
				k.labelWeight(title)
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					s.sourceMark(t.Source, false)
					s.artistLinks("sheet-artists", t.Artists, k.muted)
				})
			})
			s.progress()
			s.transport()
			actions := ui.Row().Style(style.Gap(4), style.Align(style.Center))
			if s.set.FrostedGlass {
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				actions.Padding(4, 10).Radius(24).Material(s.phoneFrost())
			}
			actions.Children(func() {
				s.likeButton("sheet-like", t, 20)
				s.dislikeButton("sheet-dislike", t, 20)
				// An episode has details, not lyrics: nothing to show full screen.
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if !t.IsEpisode() && s.iconButton("sheet-stage", "expand", locales.LyricsFullScreen(), false, 20).Clicked() {
					s.toggleStage()
				}
			})
		})
	})
}

// sheetSleeve shows, size wide, the picture of the music video that plays,
// or the clip of t's album that loops, as the now playing page's sleeve
// does, with the box over it that keeps fingers from the page and opens the
// track's menu: false when it shows neither.
func (s *shell) sheetSleeve(t media.Track, size float32) bool {
	if rec, ok := s.videoTrack(); ok {
		s.videoSleeve(t, rec, size)
		return true
	}
	return s.clipSleeve(t, size)
}

func (s *shell) sheetStageButton() {
	s.iconButton("sheet-lyrics-stage", "expand", locales.LyricsFullScreen(), false, 18).Style(style.Width(44), style.Height(44)).OnClick(func() {
		s.toggleStage()
	})
}

func (s *shell) sheetLyricsPage() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		s.lyricsWith(lyricsOptions{large: true, sheet: true})
	})
}

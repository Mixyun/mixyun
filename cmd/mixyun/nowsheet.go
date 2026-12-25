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
	Page   *ui.Signal[int]
	offset *ui.Signal[ui.Point]
	width  float32
	last   int
	open   *ui.Signal[bool]
}

func (st *sheetPagerState) pageSignal() *ui.Signal[int] {
	if st.Page == nil {
		st.Page = ui.NewSignal(0)
	}
	return st.Page
}

func (st *sheetPagerState) offsetSignal() *ui.Signal[ui.Point] {
	if st.offset == nil {
		st.offset = ui.NewSignal(ui.Point{})
	}
	return st.offset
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

func (s *shell) sheetOpenSignal() *ui.Signal[bool] {
	open := s.phone.pages.open
	if open == nil {
		open = ui.NewSignal(s.phone.sheet)
		s.phone.pages.open = open
	}
	return open
}

// openNowSheet opens the now playing sheet over the page shown, at its
// first page.
func (s *shell) openNowSheet() {
	s.phone.timingTrack = ""
	s.phone.sheet, s.phone.sheetAt = true, s.router.Location()
	s.sheetOpenSignal().Set(true)
	s.phone.pages.pageSignal().Set(sheetPlaying)
}

// nowSheet is the now playing sheet, while it's open: as tall as the
// window under its status bar. A link in it to another page, as an
// album's, closes it as that page shows.
func (s *shell) nowSheet() {
	c := ui.Current()
	open := s.sheetOpenSignal()
	ui.Watch(func() string { return s.router.Location() }, func(loc, _ string) {
		if open.Peek() && loc != s.phone.sheetAt {
			open.Set(false)
		}
	})
	ui.Watch(open.Get, func(on, _ bool) {
		// TODO(mygo 1.0): phoneState.sheet is still a bool read by
		// phoneshell.go and shell.go; migrate those to sheetOpenSignal.
		s.phone.sheet = on
	})
	size := c.Size()
	safe := c.SafeArea()
	mobile.Sheet(open, mobile.SheetOptions{
		DetentsFunc: func() []float32 {
			h := size.Get().Height
			if h <= 0 {
				return []float32{0.5}
			}
			top := safe.Get().Top
			tall := max((h-top-sheetGap)/h, 0.5)
			return []float32{tall}
		},
		Background: s.lk.bg,
		Label:      locales.NowPlayingTitle(),
	}, func() {
		s.nowSheetContent()
	})
}

// nowSheetContent is what the sheet holds: a way to close it and the chips
// of its pages, over the pages.
func (s *shell) nowSheetContent() {
	pg := &s.phone.pages
	page := pg.pageSignal()
	titles := []string{locales.NowPlayingTitle(), s.lyricsTitle(), locales.PanelUpNext()}
	ui.Row().Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center), style.Padding(0, 12, 8)).Children(func() {
		closeBtn := s.iconButton("sheet-close", "chevronDown", locales.PanelClose(locales.NowPlayingTitle()), false, 20)
		if s.set.FrostedGlass {
			closeBtn.Material(s.phoneFrost())
		}
		closeBtn.OnClick(func() {
			s.sheetOpenSignal().Set(false)
		})
		ui.Row().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			words := make([]string, len(titles))
			for i, t := range titles {
				words[i] = s.lk.words(t)
			}
			s.sheetChips(words, page)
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
				ui.Row().Style(style.NoShrink(true), style.Justify(style.End), style.Padding(0, 20, 4)).Children(func() { s.clearQueueButton() })
				s.queueEntries()
			})
		}
	}).Style(style.Grow(1), style.MinHeight(0))
}

// sheetChips switch the sheet's pages, as the settings chips do.
func (s *shell) sheetChips(pivots []string, selected *ui.Signal[int]) {
	k := &s.lk
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		for i, p := range pivots {
			attrs := []style.Attr{
				style.Height(32), style.Padding(0, 16, 0, 16), style.Gap(6), style.Radius(k.round(32)),
				style.Cursor(style.CursorPointer),
				style.Background(func() style.Color {
					if selected.Get() == i {
						return k.selected
					}
					return k.surface2
				}),
				style.TextColor(func() style.Color {
					if selected.Get() == i {
						return k.selectedText
					}
					return k.text
				}),
				style.Pressed(style.Background(k.surface3)),
			}
			if i != selected.Peek() {
				attrs = append(attrs, style.Hover(style.Background(k.surface2.Mix(k.text, 0.08))))
			}
			b := s.buttonBase().Key("sheet-chip-" + p).Style(attrs...).Label(p)
			b.OnClick(func() {
				if selected.Peek() != i {
					selected.Set(i)
					s.tick(feelSelection)
				}
			})
			s.pressMotion(b, 0.95)
			b.Children(func() {
				t := ui.Text(k.sentence(p)).Style(style.FontSize(k.smallSize()), style.SingleLine(true))
				k.labelWeight(t)
			})
		}
	})
}

// sheetPager slides between the now playing sheet's pages without reading
// DragOffset each frame, so MyGo translates the track on the compositor
// without rebuilding all pages during the drag or settle spring. It snaps
// across past a 25% threshold and updates Page immediately so rapid swipes
// never stall on the previous page.
func (s *shell) sheetPager(st *sheetPagerState, count int, page func(i int)) ui.Element {
	box := ui.Box().Key("sheet-pager").Style(style.Overflow(style.Clip)).Role(ui.RoleGroup)
	size := box.Size()
	ui.DynamicOn(func() float32 { return size.Get().Width }, func(width float32) {
		if width <= 0 || count <= 0 {
			return
		}
		pg := st.pageSignal()
		st.width = width
		points := make([]ui.Point, count)
		for i := range points {
			points[i] = ui.Point{X: -float32(i) * width}
		}
		offset := st.offsetSignal()
		ui.Watch(pg.Get, func(p, _ int) {
			p = max(0, min(p, count-1))
			if offset.Peek() != points[p] {
				offset.Set(points[p])
			}
		})
		box.Children(func() {
			track := ui.Row().Key("sheet-pager-track").Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0),
				style.Width(width*float32(count)),
			)
			track.Draggable(offset, ui.DraggableOptions{
				Axis:      style.Horizontal,
				Bounds:    &ui.Rect{X: -float32(count-1) * width, W: float32(count-1) * width},
				Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}},
				Snap: func(p ui.Point) ui.Point {
					cur := pg.Peek()
					origin := points[cur].X
					delta := p.X - origin
					to := cur
					switch {
					case delta <= -0.25*width && cur+1 < count:
						to = cur + 1
					case delta >= 0.25*width && cur > 0:
						to = cur - 1
					}
					if to != cur {
						s.tick(feelSelection)
						pg.Set(to)
					}
					st.last = to
					return points[to]
				},
			})
			track.Children(func() {
				for i := range count {
					cell := ui.Box().Key(i).Style(style.Width(width), style.NoShrink(true), style.Height(style.Fill))
					cell.Children(func() { page(i) })
				}
			})
		})
	})
	return box
}

type sheetPlayingKey struct {
	uid, artwork string
	w, h         float32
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
	ui.DynamicOn(func() sheetPlayingKey {
		key := sheetPlayingKey{}
		sz := c.Size().Get()
		key.w, key.h = sz.Width, sz.Height
		if cur, ok := s.currentTrack(); ok {
			key.uid = cur.ID
			key.artwork = artworkURL(cur.Artwork, 64)
		}
		return key
	}, func(key sheetPlayingKey) {
		page := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill))
		page.Children(func() {
			col := ui.Column().Style(
				style.Gap(16), style.Align(style.Center), style.Padding(8, 24, 24),
				style.MinHeight(func() float32 { return page.Size().Get().Height }),
			)
			col.Children(func() {
				if key.uid == "" {
					ui.Text(k.words(locales.NowPlayingNothing())).Style(
						style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())),
						style.Font(k.display), style.TextColor(k.accent), style.TextAlign(style.Center),
					)
					ui.Text(locales.NowPlayingEmpty()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.TextAlign(style.Center))
					return
				}
				t, ok := s.currentTrackPeek()
				if !ok {
					return
				}
				w, h := key.w, key.h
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
					actions.Style(style.Padding(4, 10), style.Radius(24)).Material(s.phoneFrost())
				}
				actions.Children(func() {
					s.likeButton("sheet-like", t, 20)
					s.dislikeButton("sheet-dislike", t, 20)
					// An episode has details, not lyrics: nothing to show full screen.
					if !t.IsEpisode() {
						s.iconButton("sheet-stage", "expand", locales.LyricsFullScreen(), false, 20).OnClick(func() {
							s.toggleStage()
						})
					}
				})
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

package main

// The phone's now playing sheet (#890): the player bar of the phone's
// layout opens it, full height, over the page. Its three pages, which a
// finger swipes between or its tabs choose, hold the cover and the
// controls, the lyrics, and the queue. A swipe down, a tap above it and
// back close it.

import (
	"time"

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
func (s *shell) nowSheet(c *ui.Context) {
	if s.phone.sheet && s.router.Location() != s.phone.sheetAt {
		s.phone.sheet = false
	}
	_, h := c.Size()
	if h <= 0 {
		return
	}
	top, _, _, _ := c.SafeArea()
	tall := max((h-top-sheetGap)/h, 0.5)
	bg := s.lk.bg
	mobile.Sheet(c, &s.phone.sheet, mobile.SheetOptions{Detents: []float32{tall}, Background: &bg, Label: locales.NowPlayingTitle()}, func() {
		s.nowSheetContent(c)
	})
}

// nowSheetContent is what the sheet holds: a way to close it and the tabs
// of its pages, over the pages.
func (s *shell) nowSheetContent(c *ui.Context) {
	pg := &s.phone.pages
	k := &s.lk
	titles := []string{locales.NowPlayingTitle(), s.lyricsTitle(), locales.PanelUpNext()}
	ui.Row(c).Shrink(0).Gap(4).Padding(0, 12, 8).AlignItems(ui.Center).Children(func() {
		closeBtn := s.iconButton(c, "sheet-close", "chevronDown", locales.PanelClose(locales.NowPlayingTitle()), false, 20).Size(44, 44).Shrink(0)
		if s.set.FrostedGlass {
			closeBtn.Radius(k.round(44)).Material(s.phoneFrost())
		}
		if closeBtn.Clicked() {
			s.phone.sheet = false
		}
		ui.Row(c).Grow(1).MinWidth(0).Role(ui.RoleTabList).Radius(k.round(44)).Background(k.surface2).Padding(3).Children(func() {
			for i, title := range titles {
				label := k.words(title)
				selected := i == pg.Page
				tab := s.buttonBase(c.Key(i)).Grow(1).MinWidth(0).Height(38).PaddingX(3).
					Radius(k.round(38)).Role(ui.RoleTab).Label(label).Checked(selected)
				ink := k.muted
				if selected {
					ink = k.selectedText
					tab.Background(k.selected)
				}
				if tab.Clicked() && !selected {
					pg.Page = i
					s.tick(feelSelection)
				}
				tab.Children(func() {
					k.labelWeight(ui.Text(c, k.sentence(label)).FontSize(k.smallSize()).TextColor(ink).MinWidth(0).SingleLine())
				})
			}
		})
	})
	s.sheetPager(c, pg, sheetPages, func(i int, height float32) {
		switch i {
		case sheetPlaying:
			s.sheetPlayingPage(c, height)
		case sheetLyrics:
			s.sheetLyricsPage(c)
		case sheetQueue:
			ui.Column(c).Fill().Children(func() {
				if count := s.upcoming(); count > 0 {
					ui.Row(c).Shrink(0).AlignItems(ui.Center).PaddingX(20).Children(func() {
						ui.Text(c, locales.LibraryTrackCount(count)).FontSize(k.smallSize()).TextColor(k.muted).MinWidth(0).SingleLine()
						ui.Spacer(c)
						s.clearQueueButton(c)
					})
				}
				s.queueEntries(c)
			})
		}
	}).Grow(1).MinHeight(0)
	if _, ok := s.st.Current(); ok && pg.Page != sheetPlaying {
		ui.Row(c.Key("sheet-controls")).Shrink(0).Justify(ui.Center).Padding(8, 16).Children(func() { s.transport(c) })
	}
}

// sheetPager slides between the now playing sheet's pages without reading
// DragOffset each frame, so MyGo translates the track on the compositor
// without rebuilding all pages during the drag or settle spring. It snaps
// across past a 25% threshold and updates Page immediately so rapid swipes
// never stall on the previous page.
func (s *shell) sheetPager(c *ui.Context, st *sheetPagerState, count int, page func(i int, height float32)) ui.Element {
	box := ui.Box(c.Key("sheet-pager")).Clip().Role(ui.RoleGroup)
	bounds := box.LayoutBounds()
	width := bounds.W
	if width <= 0 {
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
		track := ui.Row(c.Key("sheet-pager-track")).Absolute().Left(0).Top(0).Bottom(0).Width(width * float32(count))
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
				cell := ui.Box(c.Key(i)).Width(width).Shrink(0).FillHeight()
				cell.AccessHidden(i != st.Page).Children(func() { page(i, bounds.H) })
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
func (s *shell) sheetPlayingPage(c *ui.Context, height float32) {
	k := &s.lk
	cur, ok := s.st.Current()
	// A scroll view extends underneath Android's navigation bar. Its pager
	// cell measures only the usable area above that inset.
	page := ui.Scroll(c).Fill()
	page.Children(func() {
		col := ui.Column(c).Padding(0, 24, 12).Gap(12).AlignItems(ui.Center).MinHeight(height)
		col.Children(func() {
			if !ok {
				ui.Text(c, k.words(locales.NowPlayingNothing())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).
					TextColor(k.accent).TextAlign(ui.Center)
				ui.Text(c, locales.NowPlayingEmpty()).FontSize(k.bodySize()).TextColor(k.muted).TextAlign(ui.Center)
				return
			}
			t := cur.Track
			// Give the controls their measured height before sizing the cover.
			// The scroll view takes over when even a small cover won't fit.
			room := ui.Box(c.Key("sheet-room")).Grow(1).Basis(0).MinHeight(120).FillWidth().Center()
			bounds := room.LayoutBounds()
			size := min(bounds.W, bounds.H)
			room.Children(func() {
				if size <= 0 {
					c.Invalidate()
					return
				}
				if !s.sheetSleeve(c, t, size) {
					art := s.buttonBase(c.Key("show-lyrics")).Size(size, size).Label(s.lyricsTitle())
					if art.Clicked() {
						s.phone.pages.Page = sheetLyrics
					}
					art.Children(func() { s.cover(c, "sheet-cover", t.Artwork, size, false) })
				}
			})
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				title := ui.Text(c, t.Title).FontSize(k.subtitleSize()).Font(k.display).MaxLines(2)
				k.labelWeight(title)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					s.sourceMark(c, t.Source, false)
					s.artistLinks(c, "sheet-artists", t.Artists, k.muted)
				})
			})
			ui.Column(c).FillWidth().Gap(2).Children(func() { s.progressRow(c, true) })
			s.transport(c)
			actions := ui.Row(c).Gap(12).AlignItems(ui.Center)
			if s.set.FrostedGlass {
				actions.Padding(4, 10).Radius(24).Material(s.phoneFrost())
			}
			actions.Children(func() {
				s.likeButton(c, "sheet-like", t, 20)
				s.dislikeButton(c, "sheet-dislike", t, 20)
				// An episode has details, not lyrics: nothing to show full screen.
				if s.phone.pages.Page == sheetPlaying && !t.IsEpisode() && s.iconButton(c, "sheet-stage", "expand", locales.LyricsFullScreen(), false, 20).Size(44, 44).Clicked() {
					s.toggleStage()
				}
				more := s.iconButton(c, "sheet-more", "more", locales.TracksMoreFor(t.Title), false, 20).Size(44, 44)
				s.trackActionsButton(more, t, cur.UID, nil)
			})
		})
	})
}

func (s *shell) sheetTransportButton(c *ui.Context, key, name, label string, main, disabled bool) ui.Element {
	if main {
		return s.round(c, key, name, label, true, disabled, 60, 28)
	}
	return s.round(c, key, name, label, false, disabled, 46, 22)
}

// sheetSleeve shows, size wide, the picture of the music video that plays,
// or the clip of t's album that loops, as the now playing page's sleeve
// does, with the box over it that keeps fingers from the page and opens the
// track's menu: false when it shows neither.
func (s *shell) sheetSleeve(c *ui.Context, t media.Track, size float32) bool {
	if rec, ok := s.videoTrack(); ok {
		s.videoSleeve(c, t, rec, size)
		return true
	}
	return s.clipSleeve(c, t, size)
}

func (s *shell) sheetStageButton(c *ui.Context) {
	if s.iconButton(c, "sheet-lyrics-stage", "expand", locales.LyricsFullScreen(), false, 18).Size(44, 44).Clicked() {
		s.toggleStage()
	}
}

func (s *shell) sheetLyricsPage(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		s.lyricsWith(c, lyricsOptions{large: true, sheet: true})
	})
}

// Keep the track and queue identity across frames. The queue can change
// while the user reads the sheet, including moves of duplicate tracks.
type phoneTrackActions struct {
	open     bool
	track    media.Track
	uid      string
	location string
	menu     func(*ui.Menu)
}

func (s *shell) trackActionsButton(button ui.Element, t media.Track, uid string, menu func(*ui.Menu)) {
	if !s.phone.on {
		button.Menu(menu)
		return
	}
	if button.Size(44, 44).Shrink(0).Clicked() {
		s.phone.actions = phoneTrackActions{open: true, track: t, uid: uid, location: s.router.Location(), menu: menu}
	}
}

func (s *shell) phoneTrackSheet(c *ui.Context) {
	a := &s.phone.actions
	if a.location == "" {
		return
	}
	t, k := a.track, &s.lk
	index := -1
	if a.uid != "" {
		for i, it := range s.st.Queue {
			if it.UID == a.uid {
				index = i
				break
			}
		}
		if index < 0 {
			a.open = false
		}
	}
	if s.router.Location() != a.location {
		a.open = false
	}
	_, h := c.Size()
	_, _, bottom, _ := c.SafeArea()
	upcoming := a.uid != "" && index > s.st.Index
	album := t.Album != nil && t.Album.ID != ""
	artist := media.Ref{}
	for _, ref := range t.Artists {
		if ref.ID != "" {
			artist = ref
			break
		}
	}
	rows := 2
	if upcoming || a.uid == "" {
		rows += 2
	}
	if album {
		rows++
	}
	if artist.ID != "" {
		rows++
	}
	height := min(0.9, (float32(rows*52+110)+bottom)/max(h, 1))
	drawn := false
	mobile.Sheet(c, &a.open, mobile.SheetOptions{Detents: []float32{height}, Label: t.Title, Background: &k.bg}, func() {
		drawn = true
		ui.Row(c).Height(76).Shrink(0).AlignItems(ui.Center).PaddingX(16).Gap(12).Children(func() {
			s.cover(c, "actions-cover", t.Artwork, 52, false)
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				k.labelWeight(ui.Text(c, t.Title).FontSize(k.bodySize()).TextColor(k.text).SingleLine())
				ui.Text(c, s.artistsLine(t)).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
			})
			s.likeButton(c, "actions-like", t, 22)
		})
		ui.Scroll(c).Grow(1).MinHeight(0).Padding(0, 12, 12).Children(func() {
			action := func(key, glyph, label string) ui.Element {
				b := s.buttonBase(c.Key(key)).Height(52).PaddingX(12).Justify(ui.Start).Gap(16).Label(label)
				if b.Pressed() {
					b.Background(k.press)
				}
				b.Children(func() {
					ui.Icon(c, icon(glyph)).FontSize(21).TextColor(k.accent).Shrink(0)
					ui.Text(c, k.sentence(label)).FontSize(k.bodySize()).TextColor(k.text).SingleLine().MinWidth(0)
				})
				return b
			}
			if upcoming || a.uid == "" {
				if action("next", "next", locales.PanelPlayNext()).Clicked() {
					a.open = false
					if upcoming {
						s.p.PlayNextEntry(a.uid)
					} else {
						s.playNextTrack(t)
					}
				}
				if a.uid == "" && action("queue", "queue", locales.PanelAddToQueue()).Clicked() {
					a.open = false
					s.queueTrack(t)
				}
				if upcoming && action("remove", "close", locales.PanelRemoveFromQueue()).Clicked() {
					a.open = false
					s.p.RemoveEntry(a.uid)
				}
			}
			mix := action("mix", "plus", locales.ExploreAddToMix())
			mix.PopoverMenuButton(func(m *ui.Menu) { s.mixItems(m, []media.Track{t}) }, s.phoneMenuOptions(mix))
			if album && action("album", "disc", locales.PanelGoToAlbum()).Clicked() {
				a.open = false
				s.navigate(albumPath(t.Album.ID))
			}
			if artist.ID != "" && action("artist", "user", locales.PanelGoToArtist(artist.Name)).Clicked() {
				a.open = false
				s.navigate(artistPath(artist.ID))
			}
			more := action("more", "more", locales.CollectionMore())
			menu := a.menu
			if menu == nil {
				menu = func(m *ui.Menu) { s.trackMenuAt(m, t, index) }
			}
			more.PopoverMenuButton(menu, s.phoneMenuOptions(more))
		})
	})
	if !drawn {
		*a = phoneTrackActions{}
	}
}

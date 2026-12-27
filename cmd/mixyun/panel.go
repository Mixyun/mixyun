package main

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The queue keeps its width while the panel slides open.
func (s *shell) sidePanel(c *ui.Context, open float32) {
	k := &s.lk
	w := s.panelWidth(c)
	panel := ui.Column(c).Width(w * open).Shrink(0).Background(k.surface)
	if k.floating || open < 1 {
		panel.Clip()
	}
	if k.floating {
		panel.Margin(0, floatMargin, floatMargin, 0).Radius(k.radius)
	} else {
		panel.BorderWidth(0, 0, 0, 1).BorderColor(k.border)
	}
	panel.Children(func() {
		shown := ui.Column(c.Key("queue")).Grow(1).MinHeight(0)
		if open < 1 {
			// shortcut: the panel closing still takes clicks and the focus
			// for its few frames, as mygo makes no element inert; mark it
			// so once it does.
			shown.Width(w).Shrink(0).Opacity(max(open, 0))
		}
		shown.Children(func() { s.queuePanel(c) })
	})
}

// panelHead titles the panel, with its actions and a close button.
func (s *shell) panelHead(c *ui.Context, title string, actions func()) {
	k := &s.lk
	title = k.words(title)
	size := k.pivotSize()
	if k.headings != headingsLight {
		size = 22 * k.scale
	}
	ui.Row(c).Padding(16, 16, 12, 24).Gap(8).Shrink(0).Children(func() {
		ui.Text(c, title).FontSize(size).FontWeight(k.titleWeight()).Font(k.display).LetterSpacing(k.tracking(-0.02, size)).
			SingleLine().Grow(1).MinWidth(0)
		if actions != nil {
			actions()
		}
		s.closeQueueButton(c, title)
	})
}

// queuePanel lists the track playing, and what plays next.
func (s *shell) queuePanel(c *ui.Context) {
	s.panelHead(c, locales.PanelUpNext(), func() { s.clearQueueButton(c) })
	s.queueEntries(c)
}

// The deck already shows the current song. Give the first upcoming track
// the album art and let the remaining tracks read like a numbered set list.
func (s *shell) playbackQueue(c *ui.Context, stacked bool) {
	k := &s.lk
	w, _ := c.Size()
	top := float32(0)
	if !stacked && s.nowControls.active {
		top = max(48, c.TitleBar().Height)
	}
	panel := ui.Column(c.Key("now-queue")).Grow(1).MinHeight(0).FillWidth().Padding(top, 0, 0).Clip()
	panel.Children(func() {
		title := k.words(locales.PanelUpNext())
		ui.Row(c).Shrink(0).Padding(6, 0, 6, 8).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, title).FontSize(k.size(1.1)).FontWeight(k.titleWeight()).SingleLine().MinWidth(0)
			if w >= 800 {
				ui.Text(c, locales.LibraryTrackCount(s.upcoming())).FontSize(k.smallSize()).TextColor(withAlpha(k.text, 0.68)).SingleLine().MinWidth(0)
			}
			ui.Spacer(c)
			s.clearQueueButton(c)
			s.closeQueueButton(c, title)
		})
		s.queueScroll(c, true)
	})
}

func (s *shell) closeQueueButton(c *ui.Context, title string) {
	if s.iconButton(c, "close-panel", "close", locales.PanelClose(title), false, 16).Clicked() {
		s.showPanel("")
	}
}

// upcoming is how many entries of the queue come after the one playing.
func (s *shell) upcoming() int {
	if q, at := s.st.Queue, s.st.Index; at+1 < len(q) {
		return len(q) - at - 1
	}
	return 0
}

// clearQueueButton clears what plays next, while something does.
func (s *shell) clearQueueButton(c *ui.Context) {
	k := &s.lk
	if s.upcoming() == 0 {
		return
	}
	clear := s.buttonBase(c.Key("clear-queue")).Label(locales.PanelClearQueue()).Cursor(ui.CursorPointer)
	if s.phone.on {
		clear.MinWidth(44).Height(44)
	}
	if clear.Clicked() {
		s.p.ClearUpcoming()
	}
	ink := k.accent
	if s.desktopPlaying() {
		ink = withAlpha(k.text, 0.8)
		if clear.Hovered() {
			ink = k.text
		}
	}
	clear.Children(func() { ui.Text(c, k.words(locales.PanelClear())).FontSize(k.smallSize()).TextColor(ink) })
}

// queueEntries is the track playing and what plays next, as the queue panel
// and the phone's now playing sheet list them.
func (s *shell) queueEntries(c *ui.Context) {
	s.queueScroll(c, false)
}

func (s *shell) queueScroll(c *ui.Context, upcomingOnly bool) {
	k := &s.lk
	q, at := s.st.Queue, s.st.Index
	upcoming := s.upcoming()
	scroll := ui.Scroll(c).Grow(1).MinHeight(0).Padding(0, 12, 24)
	if upcomingOnly {
		scroll.Padding(0, 0, 16)
	}
	scroll.Children(func() {
		if cur, ok := s.st.Current(); ok && !upcomingOnly {
			ui.Text(c, k.words(locales.NowPlayingTitle())).FontSize(k.smallSize()).TextColor(k.accent).Padding(0, 8, 6)
			s.queueRow(c, at, cur, true)
		}
		if upcoming == 0 {
			text := locales.PanelQueueEmpty()
			if at < 0 {
				text = locales.PanelQueueStart()
			}
			ui.Text(c, text).FontSize(k.bodySize()).TextColor(k.muted).Padding(16, 8)
			return
		}
		// The queue of a long playlist holds thousands of entries: those
		// near the view are built, and the others take their room.
		if upcomingOnly {
			at++
			s.queueRow(c, at, q[at], false)
			upcoming--
			ui.Box(c).Height(1).Margin(4, 8, 8).Background(withAlpha(k.text, 0.19))
		}
		list := ui.Column(c.Key("queue-upcoming"))
		if !upcomingOnly {
			list.Margin(12, 0, 0)
		}
		from, to := s.nearRows(c, "queue-upcoming", list, upcoming, queueRowHeight)
		list.Children(func() {
			if from > 0 {
				ui.Box(c).Height(float32(from) * queueRowHeight)
			}
			for i := at + 1 + from; i < at+1+to; i++ {
				s.queueRow(c, i, q[i], false)
			}
			if to < upcoming {
				ui.Box(c).Height(float32(upcoming-to) * queueRowHeight)
			}
		})
	})
}

// queueRowHeight is the height of an entry of the queue.
const queueRowHeight = 56

// queueRow is an entry of the queue; the current one floods with the
// accent, and one the queue passes over is muted.
func (s *shell) queueRow(c *ui.Context, i int, it player.Item, current bool) {
	k := &s.lk
	t := it.Track
	playback := s.desktopPlaying()
	lead := playback && i == s.st.Index+1
	w, _ := c.Size()
	narrow := playback && w < 760
	artSize := float32(40)
	row := ui.Row(c.Key("q-"+it.UID)).Height(queueRowHeight).Padding(0, 8).Gap(10).Radius(k.radiusSm).Cursor(ui.CursorDefault)
	if playback {
		row.Radius(7).Gap(12).AlignItems(ui.Center)
		artSize = 36
		if narrow {
			row.Gap(6).Padding(0, 4)
			artSize = 28
		}
		if lead {
			artSize = min(84, max(44, (w-500)*0.14))
			row.Height(artSize + 28)
		}
	}
	ink, sub := k.text, k.muted
	skipped := it.Skip != "" && !current
	missing := s.missingFile(t)
	if skipped || missing {
		ink = k.muted
	}
	switch {
	case playback:
		sub = withAlpha(k.text, 0.65)
		if hovers(c, row) {
			row.Background(withAlpha(k.text, 0.07))
		}
	case current:
		row.Background(k.selected)
		ink, sub = k.selectedText, k.selectedSub
	case hovers(c, row):
		row.Background(k.hover)
	}
	menu := func(m *ui.Menu) { s.trackMenuAt(m, t, i) }
	row.ContextMenu(menu)
	if s.phone.on {
		row.Gap(6).Padding(0, 4).AlignItems(ui.Center)
	}
	if !current && (row.DoubleClicked() || s.phone.on && row.Clicked()) {
		s.p.PlayEntry(it.UID)
	}
	if !current {
		s.queueDropTarget(row, it.UID)
		if !s.phone.on {
			row.Drag(queueDrag{it.UID})
			if row.Dragging() {
				row.Opacity(0.4)
			}
		}
	}
	hovered := hovers(c, row)
	row.Children(func() {
		if s.phone.on && !current {
			grip := s.gripDrag(c, "q-grip-"+it.UID, queueDrag{it.UID})
			// Keep the sheet dismissal gesture from taking a vertical grip drag.
			grip.Draggable(nil, ui.DraggableOptions{Axis: ui.Vertical, Bounds: &ui.Rect{}, Rigid: true})
			if grip.Dragging() {
				row.Opacity(0.4)
			}
		}
		art := s.buttonBase(c.Key("q-art-"+it.UID)).Size(artSize, artSize).Shrink(0).Label(locales.PanelPlayTrack(t.Title)).Cursor(ui.CursorPointer)
		if art.Clicked() {
			if current {
				s.p.Toggle()
			} else {
				s.p.PlayEntry(it.UID)
			}
		}
		art.Children(func() {
			if playback && !lead {
				ui.Box(c).Fill().Center().Children(func() {
					if hovered || art.FocusVisible() {
						ui.Icon(c, icon("play")).FontSize(16).TextColor(k.text)
					} else {
						n := strconv.Itoa(i - s.st.Index)
						if len(n) < 2 {
							n = "0" + n
						}
						ui.Text(c, n).FontFeatures("tnum").FontSize(k.smallSize()).TextColor(sub).SingleLine()
					}
				})
				return
			}
			if playback && len(t.Artwork) == 0 {
				ui.Box(c).Size(artSize, artSize).Radius(6).Background(withAlpha(k.text, 0.06)).Center().Children(func() {
					ui.Icon(c, icon("disc")).FontSize(artSize / 2).TextColor(k.muted)
				})
			} else {
				s.cover(c, "q-cover-"+it.UID, t.Artwork, artSize, false)
			}
			if hovered && !current {
				ui.Box(c).Absolute().Top(0).Left(0).Size(artSize, artSize).Background(k.scrim).Radius(k.scrimRadius()).Center().Children(func() {
					ui.Icon(c, icon("play")).FontSize(14).TextColor(k.text)
				})
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			if playback && !skipped {
				size, weight := k.size(1.03), k.leadWeight()
				if narrow {
					size = k.bodySize()
				}
				if lead {
					size, weight = k.size(min(1.5, max(1.05, artSize/52))), k.titleWeight()
				}
				text := ui.Text(c, t.Title).FontSize(size).FontWeight(weight).TextColor(ink).Tooltip(t.Title)
				if lead {
					text.MaxLines(2)
				} else {
					text.SingleLine()
				}
			} else {
				s.queueTitle(c, t, skipped && it.Skip == player.SkipExplicit, ink, sub)
			}
			ui.Row(c).Gap(6).MinWidth(0).Children(func() {
				if !playback {
					s.sourceMark(c, t.Source, current)
					s.downloadMark(c, "q-dl-"+it.UID, t, current)
				}
				line := names(t.Artists)
				if it.Radio {
					line = locales.PanelRadioLine(line)
				}
				if !playback && s.st.Roaming && !skipped && !missing {
					if reason := s.roamReasonLabel(t.ID); reason != "" {
						line = locales.RoamQueueLine(line, reason)
					}
				}
				switch {
				case missing:
					line = locales.PanelFileNotFound()
				case skipped && it.Skip == player.SkipMadeWithAI:
					// A click still plays it.
					line = locales.PanelMadeWithAI(line)
				case skipped && it.Skip == player.SkipExplicit:
					line = locales.PanelHiddenNote(line)
				case skipped:
					line = locales.PanelSkipped(line)
				}
				ui.Text(c, line).FontSize(k.smallSize()).TextColor(sub).SingleLine().MinWidth(0)
			})
		})
		if playback {
			ui.Row(c).Width(40).Shrink(0).Justify(ui.End).Children(func() {
				if !current && hovered {
					s.removeQueueButton(c, it, i)
				} else if t.DurationMs > 0 {
					ui.Text(c, clockLength(ms(t.DurationMs))).FontSize(k.captionSize()).TextColor(sub).FontFeatures("tnum")
				}
			})
			return
		}
		if t.DurationMs > 0 {
			ui.Text(c, clockLength(ms(t.DurationMs))).FontSize(k.captionSize()).TextColor(sub).FontFeatures("tnum")
		}
		if s.phone.on {
			more := s.iconButton(c, "q-more-"+it.UID, "more", locales.TracksMoreFor(t.Title), false, 20)
			s.trackActionsButton(more.Size(44, 44).Shrink(0), t, it.UID, nil)
		} else if !current && hovered {
			s.removeQueueButton(c, it, i)
		}
	})
}

func (s *shell) removeQueueButton(c *ui.Context, it player.Item, i int) {
	if s.iconButton(c, "q-remove-"+it.UID, "close", locales.PanelRemoveTrack(it.Track.Title), false, 14).Clicked() {
		s.p.RemoveAt(i)
	}
}

// queueDrag is an entry of the queue dragged, by its UID: what plays may
// move it meanwhile.
type queueDrag struct{ uid string }

// The entire row accepts a drop, even when only its grip starts a drag.
func (s *shell) queueDropTarget(row ui.Element, uid string) {
	if _, over := ui.DragOver[queueDrag](row); over {
		row.InsetShadow(0, 2, 0, 0, s.lk.accent)
	}
	if d, ok := ui.Drop[queueDrag](row); ok && d.uid != uid {
		s.p.MoveEntry(d.uid, uid)
		s.tick(feelSelection)
	}
}

// Each lyrics view keeps its own scroll position.
type lyricsState struct {
	page lyricsScroll
	// sheet is the phone's now playing sheet's (nowsheet.go).
	sheet lyricsScroll
	// stage is the full-screen lyrics' (lyricsstage.go).
	stage lyricsScroll
	// previewAt is when the preview's made-up song started, in Settings
	// (lyricspreview.go), and previewBall what its line tells its ball.
	previewAt   time.Time
	previewBall ballRig
	// system is the system's language, and languages the choices of the
	// language lyrics translate to, once asked for.
	system    string
	languages []string
	// romaji is what they know of the romaji of Japanese lyrics.
	romaji romajiView
	// local is what they know of the lyrics romanized on the computer.
	local romanizeView
	// room is the height the page's lyrics took, the window's under its head:
	// the page only compares it, to redraw once a resize settles.
	room float32
	// The current line can rewrap without the song advancing.
	pageLayout  lyricPageLayout
	sheetLayout lyricPageLayout
}

type lyricPageLayout struct {
	index                int
	width, height, size  float32
	text, roman, meaning string
}

// lyricsScroll is where a lyrics view scrolled, the line it last scrolled
// to, and when the user last scrolled it (lyricsNow).
type lyricsScroll struct {
	track        string
	list         ui.ListState
	scrolled     int
	userAt       time.Time
	seekRevision uint64
}

// Recenter when padding or wrapping changes, leaving line changes to the glide.
func (view *lyricsScroll) centerOnResize(last *lyricPageLayout, layout lyricPageLayout) {
	if last.index == layout.index && *last != layout {
		view.list.ScrollTo(layout.index, ui.Center)
	}
	*last = layout
}

// lyricsNow is the clock of the user's scrolling of lyrics; tests set the
// Tester's.
var lyricsNow = time.Now

// lyricsPause is how long lyrics the user scrolled don't follow the song:
// longer on a phone or a tablet, whose finger scrolls ahead to read the
// lines to come, then rests as its user reads them, which tells nothing.
// Four seconds there pulled the lyrics back to the line sung while they
// were still read (#1053).
func lyricsPause() time.Duration {
	if onPhone {
		return 10 * time.Second
	}
	return 4 * time.Second
}

// readingLyrics tells whether the user scrolled view to read in it, and
// it doesn't follow the song yet.
func readingLyrics(view *lyricsScroll) bool {
	return lyricsNow().Sub(view.userAt) <= lyricsPause()
}

// The lines of synced lyrics other than the line sung are drawn at
// restScale of their size, and those still to come at restOpacity too,
// each moving there over rankMotion as the song goes from line to line.
const (
	restScale   = 0.9
	restOpacity = 0.75
	rankMotion  = 300 * time.Millisecond
)

// lineRank sets line i of synced lyrics apart from the line sung, active,
// while on: smaller, and fainter when it's still to come, as the line sung
// grows back to its size. The line is scaled as it's drawn, not laid out
// again, so the lines keep their places as the song moves on: about the
// start of its words, padX in from its edge, halfway down.
func lineRank(c *ui.Context, line ui.Element, on bool, i, active int, padX float32) {
	scale, opacity := float32(1), float32(1)
	if on && i != active {
		scale = restScale
		if i > active {
			opacity = restOpacity
		}
	}
	scale = line.Animate("rank-scale", scale, rankMotion)
	opacity = line.Animate("rank-opacity", opacity, rankMotion)
	if scale != 1 {
		x, dx := float32(0), padX*(1-scale)
		if c.Direction() == ui.RightToLeft {
			x, dx = 1, -dx
		}
		line.TransformOrigin(x, 0.5).Scale(scale, scale).Translate(dx, 0)
	}
	if opacity != 1 {
		line.Opacity(opacity)
	}
}

// lyricsOptions say how lyricsWith shows the lyrics.
type lyricsOptions struct {
	// large sets them at the size of the now playing page.
	large bool
	// pageWidth includes the choices rail, but excludes the sleeve and grid gap.
	pageWidth float32
	// sheet shows them in the phone's now playing sheet, which keeps
	// where they scrolled apart from the page's (nowsheet.go).
	sheet bool
	// stage, when set, shows them as the full-screen lyrics do
	// (lyricsstage.go), each line drawn in the style: with no switches,
	// share bar or note above them, and no way to choose lines to share.
	stage *lyricStyle
}

// lyricsWith follows the playing track and highlights synchronized lines.
func (s *shell) lyricsWith(c *ui.Context, o lyricsOptions) {
	k := &s.lk
	ls := &s.lyricsView
	view, where := &ls.page, "page"
	switch {
	case o.stage != nil:
		view, where = &ls.stage, "stage"
	case o.sheet:
		view, where = &ls.sheet, "sheet"
	}
	cur, ok := s.st.Current()
	if !ok {
		s.lyricsEmpty(c, o, locales.LyricsPlayToSee())
		return
	}
	t := cur.Track
	if t.IsEpisode() {
		// An episode has its details in their place (episodedetails.go); the
		// full-screen lyrics close for it (lyricsstage.go).
		if o.stage == nil {
			s.episodeDetails(c, t, o.large)
		}
		return
	}
	l := fetch(s, "lyrics:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	switch {
	case !l.done:
		s.lyricsEmpty(c, o, locales.LyricsLooking())
		return
	case l.err != nil:
		if where == "page" {
			if errors.Is(l.err, lyrics.ErrNotFound) {
				s.pageLyricsStatus(c, t, locales.LyricsNotFound(), nil)
			} else {
				s.pageLyricsStatus(c, t, locales.LyricsLoadFailed(), l.err)
			}
			return
		}
		s.lyricsEmpty(c, o, l.err.Error())
		// A track without lyrics stays so; a failure may pass. The
		// full-screen lyrics refresh with the page (F5) instead.
		if !errors.Is(l.err, lyrics.ErrNotFound) && o.stage == nil {
			ui.Row(c).Padding(0, 24, 8).Children(func() {
				if s.button(c, "lyrics-retry-"+where, locales.WidgetsTryAgain(), false).Clicked() {
					s.forget("lyrics:" + t.ID)
				}
			})
		}
		return
	case l.value.Instrumental:
		s.lyricsEmpty(c, o, locales.LyricsInstrumental())
		return
	}
	ly := l.value
	synced := ly.Synced && !s.set.LyricsPlain
	seeked := view.seekRevision != s.st.SeekRevision
	view.seekRevision = s.st.SeekRevision
	if view.track != t.ID || (synced && seeked) {
		view.track, view.scrolled, view.userAt = t.ID, -1, time.Time{}
		view.list.ScrollTo(0, ui.Start)
	}
	x := s.lyricsChoicesWith(c, t, ly, where, lyricsChoiceOptions{quiet: o.stage != nil})
	if o.stage == nil {
		s.lyricsShareBar(c, t, ly, where)
		if ly.Note != "" {
			s.lyricsNote(c, ly.Note)
		}
	}
	// The lyrics' time is the song's, moved by their timing (lyricsoffset.go).
	shift := s.lyricsShift(t, ly)
	active := -1
	if synced {
		active = activeLyric(ly.Lines, s.lyricsAt(t, ly))
	}
	size, sub, weight := k.bodySize(), k.smallSize(), k.leadWeight()
	largePage := where == "page"
	var padX, gap float32 = 24, 2
	if largePage {
		// Leave room for the controls and a full line of CJK lyrics.
		padX = min(12, o.pageWidth*0.02)
		measure := o.pageWidth - lyricsRailWidth - 2*padX
		size = min(max(k.size(1.25), measure/16), k.size(2.6))
		gap = 0.16 * size
		sub = max(k.bodySize(), size*0.5)
		weight = lyricsPageWeight
	} else if o.sheet {
		w, _ := c.Size()
		size = min(max(k.size(1.4), (w-2*padX)/13), k.size(2))
		gap = size * 0.2
		sub = max(k.bodySize(), size*0.6)
		weight = lyricsPageWeight
	} else if o.large {
		size = min(max(k.size(2), s.paneWidth(c)/40), k.size(3))
		sub = k.bodySize() * size / k.size(2)
		weight = lyricsPageWeight
	}
	// Followed lyrics glide to the line sung now, as Apple Music's do: a
	// row the list has built glides there, one far off shows at once, as
	// do a new track's. The full-screen lyrics glide their own way, below.
	if synced && active < 0 && !readingLyrics(view) {
		view.list.ScrollTo(0, ui.Start)
		view.scrolled = -1
	}
	following := synced && active >= 0 && !readingLyrics(view)
	glideTo := -1
	if o.stage == nil && following && active != view.scrolled {
		first, last := view.list.Visible()
		if view.scrolled >= 0 && active >= first && active <= last {
			glideTo = active
		} else {
			view.list.ScrollTo(active, ui.Center)
		}
		view.scrolled = active
	}
	origin := float32(0)
	if c.Direction() == ui.RightToLeft {
		origin = 1
	}
	// The full-screen lyrics glide to the line sung when the song goes on to
	// it from a line near; from afar, or at first, they jump (lyricsstage.go).
	glide := false
	reading := readingLyrics(view)
	if d := active - view.scrolled; o.stage != nil && active >= 0 && view.scrolled >= 0 && d != 0 && d >= -4 && d <= 4 && !reading {
		glide = true
	}
	// The ball, and the room each line keeps for it, are for synced lyrics with
	// words timed: the others have no ball to keep room for.
	ball := o.stage != nil && s.lyricsBallOn() && synced && slices.ContainsFunc(ly.Lines, func(l lyrics.Line) bool { return len(l.Words) > 0 })
	n := len(ly.Lines) + 1
	list := ui.List(c.Key("lyrics-"+where+"-"+t.ID), &view.list, n, func(i int) {
		if i == len(ly.Lines) {
			if o.stage != nil {
				s.stageCredit(c, ly)
			} else {
				s.lyricsCredit(c, ly)
			}
			return
		}
		line := ly.Lines[i]
		text, roman, meaning := x.line(i, line.Text)
		if text == "" {
			text = "♪"
		}
		ink := k.text
		switch {
		case synced && i == active:
			ink = k.accent
		case synced && i < active:
			ink = k.muted
		}
		// The line sung now lights word by word, when its words have times
		// (lyricswords.go), and so does its romanization made on the
		// computer (lyricsromanize.go).
		var words, romanWords []lyrics.Word
		if synced && i == active {
			words, romanWords = x.words(i, line, text, roman)
			if largePage && len(words) == 0 && s.onBackdrop() && len(t.Artwork) > 0 {
				ink = mixUI(k.text, s.ambientOf(t.Artwork).Accent, 0.23)
			}
		}
		if o.stage != nil {
			// The ball goes on from the line sung to the next, if its words have
			// times.
			var next ballNext
			if ball && synced && i == active && i+1 < len(ly.Lines) {
				nl := ly.Lines[i+1]
				ntext, nroman, _ := x.line(i+1, nl.Text)
				if ntext == "" {
					ntext = "♪"
				}
				if shown, _ := x.words(i+1, nl, ntext, nroman); len(shown) > 0 {
					// The ball lands on the word that starts first: a second voice
					// may be listed after the main one's words, and start before them.
					first := shown[0]
					for _, w := range shown[1:] {
						if w.StartMs < first.StartMs {
							first = w
						}
					}
					next = ballNext{ok: true, text: ntext, word: first}
				}
			}
			s.stageLine(c, stageLine{style: *o.stage, index: i, active: active, line: line, text: text, roman: roman, meaning: meaning,
				words: words, romanWords: romanWords, synced: synced, reading: reading, glide: glide, ball: ball, next: next, shift: shift})
			return
		}
		// The line, then in Latin letters, then its translation, which
		// screen readers read in this order too.
		plain := roman == "" && meaning == ""
		p := ui.Column(c)
		if largePage {
			vertical := size * 0.34
			if plain && synced {
				vertical = max(vertical, min(0.65*size, ls.room*0.045-size*0.6))
			}
			p.Padding(vertical, padX)
		} else if !plain {
			p.Padding(4, padX)
		}
		// Lines fade between their colours, the line sung now grows a
		// little, and on the now playing page and phone sheet the lines
		// around it blur the farther they are, while the lyrics follow the
		// song.
		ink = p.AnimateColor("ink", ink, lyricsFade)
		blur := float32(0)
		if o.sheet {
			// In the phone's now playing sheet, the line sung stands out by its
			// size too (#1057), and lines away from it blur progressively.
			lineRank(c, p, synced && active >= 0 && !s.lyricPick.picking(t.ID), i, active, 24)
			if synced && !readingLyrics(view) && !s.lyricPick.picking(t.ID) {
				dist := i + 1
				if active >= 0 {
					dist = max(i-active, active-i)
				}
				if dist > 0 {
					blur = sheetLyricsBlur * float32(min(dist, 4))
				}
			}
			blur = p.AnimateTo("blur", blur, lyricsFade)
		} else if synced {
			scale := float32(lyricsAside)
			if i == active {
				scale = 1
			}
			scale = p.AnimateTo("scale", scale, lyricsSpring)
			p.Scale(scale, scale).TransformOrigin(origin, 0.5)
			opacity := float32(1)
			if largePage && following && i != active {
				distance := min(max(i-active, active-i), 5)
				blur = lyricsBlur * float32(distance-1)
				opacity = [...]float32{1, 0.74, 0.52, 0.4, 0.31, 0.25}[distance]
				if i < active {
					opacity = min(1, opacity*1.25)
				}
			}
			p.Opacity(p.AnimateTo("distance", opacity, lyricsFade))
			blur = p.AnimateTo("blur", blur, lyricsFade)
		}
		if i == glideTo {
			p.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter, Animation: &lyricsSpring})
		}
		drawLine := func(line ui.Element) {
			line.Gap(gap).Children(func() {
				if plain && !largePage {
					s.lyricsText(c, text, size, weight, ink, words, shift, 24, 4)
					return
				}
				s.lyricsText(c, text, size, weight, ink, words, shift, 0, 0)
				if roman != "" {
					s.lyricsRoman(c, roman, sub, romanWords, shift)
				}
				if meaning != "" {
					translation := ui.Text(c, meaning).FontSize(sub).TextColor(k.muted)
					if largePage && i == active {
						translation.TextColor(k.text)
					}
				}
			})
		}
		if o.large {
			p.Children(func() {
				line := ui.Column(c)
				if largePage {
					line.AlignSelf(ui.Start)
				}
				lyricLineBlur(c, line, blur, i == active, drawLine)
			})
		} else {
			drawLine(p)
		}
		// A line plays the song from there, once it plays: a song that
		// loads isn't moved. While lines are chosen to share, it is chosen.
		if s.lyricPick.picking(t.ID) {
			s.pickLine(p, i, text)
		} else if synced && !s.st.Loading {
			p.Cursor(ui.CursorPointer)
			if p.Clicked() {
				s.tick(feelSelection)
				s.seekLine(line, shift)
			}
		}
	}).Grow(1).MinHeight(0)
	if o.sheet {
		list.Scrollbars(false)
		if synced && !s.lyricPick.picking(t.ID) {
			bounds := list.LayoutBounds()
			list.Padding(max(0, bounds.H/2-size), 0)
			if following {
				text, roman, meaning := x.line(active, ly.Lines[active].Text)
				view.centerOnResize(&ls.sheetLayout, lyricPageLayout{active, bounds.W, bounds.H, size, text, roman, meaning})
			}
			if following && s.phone.pages.Page == sheetLyrics {
				list.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: lyricEdges})
			}
		}
	}
	if o.stage != nil {
		// Room above the first line and below the last, so that the line sung
		// can sit in the middle of the window even at the song's ends.
		_, wh := c.Size()
		list.Padding(0.38*wh, 0)
	}
	if where == "page" {
		// Clear of the choices at their side (lyricsRail), which leave no room
		// for a scrollbar: the lyrics follow the song, and scroll all the same.
		pad := float32(0)
		if synced && !s.lyricPick.picking(t.ID) {
			pad = max(0, list.LayoutBounds().H/2-size)
		}
		list.Padding(pad, lyricsRailWidth, pad, 0).Scrollbars(false)
		// A moving gradient mask is rasterized again on every translated frame.
		// Let the page fade carry the lyrics until the list settles.
		if following && !s.lyricPick.picking(t.ID) && !s.move.fromBar && !s.move.leaving {
			list.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: lyricEdges})
		}
		if following {
			bounds := list.LayoutBounds()
			text, roman, meaning := x.line(active, ly.Lines[active].Text)
			view.centerOnResize(&ls.pageLayout, lyricPageLayout{active, bounds.W, bounds.H, size, text, roman, meaning})
		}
	}
	// Lyrics the user scrolls, to read back say, stop following the song
	// for a while, and never pull the page they're on.
	list.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputScroll && (!o.sheet || ev.DY != 0) || !o.sheet && ev.Kind == ui.InputPointerMove && ev.Button >= 0 {
			view.userAt = lyricsNow()
		}
		return s.scrollsInside(ev)
	})
	if o.stage != nil && synced && active >= 0 && active != view.scrolled && !readingLyrics(view) {
		view.scrolled = active
		// The line sung asked the full-screen lyrics to glide to it: they
		// don't jump there too.
		if !s.stage.glided {
			view.list.ScrollTo(active, ui.Center)
		}
	}
	s.stage.glided = false
}

// How the lines of synced lyrics move: the list glides, and a line grows,
// on a soft spring; colours and blur fade. Lines aside show at
// lyricsAside of their size, and blur by lyricsBlur DIPs a line away.
var (
	lyricEdges   = []ui.GradientStop{{Color: ui.Transparent, At: 0}, {Color: ui.RGB(0, 0, 0), At: 0.15}, {Color: ui.RGB(0, 0, 0), At: 0.85}, {Color: ui.Transparent, At: 1}}
	lyricsSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond}}
	lyricsFade   = ui.Animation{Duration: 400 * time.Millisecond, Ease: ui.EaseInOut, NonMotion: true}
)

const (
	lyricsAside     = 0.96
	lyricsBlur      = 0.6
	sheetLyricsBlur = 0.45
)

// lyricsLead is how far ahead of the position synced lyrics light up, at
// the speed the track plays at: the position comes every 250 ms, in which
// the track moves on 250 ms at its speed, so a line lights up no later
// than it starts.
func lyricsLead(speed float64) time.Duration {
	if speed <= 0 {
		speed = 1
	}
	return time.Duration(float64(250*time.Millisecond) * speed)
}

// lyricsCredit names where lyrics come from, and who gave them to it, as
// creditParts says.
func (s *shell) lyricsCredit(c *ui.Context, ly lyrics.Lyrics) {
	k := &s.lk
	ui.RichText(c).FontSize(k.captionSize()).TextColor(k.muted).Padding(16, 24).Children(func() {
		s.creditParts(c, ly)
	})
}

// creditParts writes the credit of the lyrics ly into a rich text: where
// they come from, linked to it for sources whose licence asks for the
// link, and who gave them to it, linked to their page, for sources that
// ask for that too, as Unison does: "lyrics from Unison · submitted by
// <name>".
func (s *shell) creditParts(c *ui.Context, ly lyrics.Lyrics) {
	k := &s.lk
	if ly.SourceURL == "" {
		ui.Text(c, k.sentence(locales.LyricsCreditFrom(ly.Source)))
	} else {
		ui.Text(c, k.sentence(locales.LyricsCreditFromLink()))
		s.linkOf(c, ly.Source, ly.SourceURL)
	}
	switch {
	case ly.By == "":
	case ly.ByURL == "":
		ui.Text(c, locales.LyricsCreditBy(ly.By))
	default:
		ui.Text(c, locales.LyricsCreditByLink())
		s.linkOf(c, ly.By, ly.ByURL)
	}
}

func (s *shell) emptyIn(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(s.lk.bodySize()).TextColor(s.lk.muted).Padding(8, 24)
}

// trackMenu is the menu of a track: play it, queue it, start its radio,
// like it, keep it in a mix, go to its artist or album, open it on its
// service.
func (s *shell) trackMenu(m *ui.Menu, t media.Track) { s.trackMenuAt(m, t, -1) }

// trackMenuAt is the menu of a track of the queue, the entry at queued, or
// of another track when queued is -1: in the queue, Play plays that entry,
// and the entry can be taken out, but the current one.
func (s *shell) trackMenuAt(m *ui.Menu, t media.Track, queued int) {
	one := []media.Track{t}
	if s.a.RecordingChoice(t.ID).Separate {
		if m.Item(locales.SearchGroupRestore()).Chosen() {
			s.separateRecording(t.ID, false)
		}
		m.Separator()
	}
	switch {
	case queued >= 0:
		if m.Item(locales.PlayerPlay()).Chosen() {
			s.playAt(queued)
		}
		if queued != s.st.Index && m.Item(locales.PanelPlayNext()).Chosen() {
			s.p.PlayNextAt(queued)
			s.notes = append(s.notes, notice(locales.PanelPlaysNext(t.Title)))
		}
		if queued != s.st.Index && m.Item(locales.PanelRemoveFromQueue()).Chosen() {
			s.p.RemoveAt(queued)
		}
	default:
		if m.Item(locales.PlayerPlay()).Chosen() {
			s.playTracks(one, 0)
		}
		if m.Item(locales.PanelPlayNext()).Chosen() {
			s.playNextTrack(t)
		}
		if m.Item(locales.PanelAddToQueue()).Chosen() {
			s.queueTrack(t)
		}
	}
	if t.CanStartRadio() && m.Item(locales.PanelStartRadio()).Chosen() {
		s.startRadio(t)
	}
	m.Separator()
	liked := s.a.IsLiked(t.ID)
	label := locales.PanelLike()
	if liked {
		label = locales.PanelUnlike()
	}
	if m.Item(label).Chosen() {
		s.setLiked(t, !liked)
	}
	disliked := s.a.IsDisliked(t.ID)
	label = locales.PlayerDislike()
	if disliked {
		label = locales.PanelRemoveDislike()
	}
	if m.Item(label).Chosen() {
		s.setDisliked(t, !disliked)
	}
	s.librarySongItem(m, t)
	s.addToMenus(m, one)
	s.addToSpotifyMenu(m, one)
	if !t.IsEpisode() {
		s.downloadItems(m, t)
	}
	s.localItems(m, t)
	s.copyItems(m, t)
	s.exportItem(m, t)
	s.exportCoverItem(m, t)
	s.trackInfoItem(m, t)
	m.Separator()
	for _, a := range t.Artists {
		if a.ID != "" {
			if m.Item(locales.PanelGoToArtist(a.Name)).Chosen() {
				s.navigate(artistPath(a.ID))
			}
			break
		}
	}
	if t.Album != nil && t.Album.ID != "" {
		if m.Item(locales.PanelGoToAlbum()).Chosen() {
			s.navigate(albumPath(t.Album.ID))
		}
	}
	s.episodeItems(m, t)
	if t.URL != "" {
		u := t.URL
		if m.Item(locales.PanelOpenIn(sourceName(t.Source))).Chosen() {
			go s.svc.System.OpenExternal(u)
		}
	}
	s.copySongItems(m, t)
	s.shareItem(m, s.songShare(t))
	if t.Source == media.SourceSpotify && !t.IsEpisode() {
		if m.Item(locales.PanelFindMatch()).Chosen() {
			if err := s.svc.Player.ForgetMatch(t.ID); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			} else {
				s.notes = append(s.notes, notice(locales.PanelMatchForgotten()))
			}
		}
	}
	s.movingCoverItem(m, t)
	// What plugins add to the menu of every track.
	if actions := s.plugins.TrackActions(); len(actions) > 0 {
		m.Separator()
		for _, a := range actions {
			if m.Item(a.Label).Chosen() {
				a.Run(t)
			}
		}
	}
}

// copyLinkItem is a menu's way to share what has a page on its service, at
// rawURL: it copies that link, which anyone can open. Without a link, the
// menu has no such item.
func (s *shell) copyLinkItem(m *ui.Menu, rawURL string) {
	if rawURL != "" && m.Item(locales.PanelCopyLink()).Chosen() {
		copyText(rawURL)
		s.notes = append(s.notes, notice(locales.PanelLinkCopied()))
	}
}

// startRadio plays track, then tracks like it.
func (s *shell) startRadio(t media.Track) {
	if t.Source == media.SourceFile {
		s.notes = append(s.notes, notice(locales.PanelRadioSources()))
		return
	}
	s.notes = append(s.notes, notice(locales.PanelStartingRadio(t.Title)))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		found, err := s.svc.Catalog.Radio(ctx, t)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
				return
			}
			s.playTracks(append([]media.Track{t}, player.RadioTracks(found, []media.Track{t})...), 0)
		})
	}()
}

// playNextTrack is a track's Play next: its menu's item, and a phone's
// swipe of its row.
func (s *shell) playNextTrack(t media.Track) {
	s.p.PlayNext([]media.Track{t})
	s.notes = append(s.notes, notice(locales.PanelPlaysNext(t.Title)))
}

// queueTrack is a track's Add to queue: its menu's item, and a phone's
// swipe of its row.
func (s *shell) queueTrack(t media.Track) {
	s.p.Enqueue([]media.Track{t})
	s.notes = append(s.notes, notice(locales.PanelAddedToQueue(t.Title)))
}

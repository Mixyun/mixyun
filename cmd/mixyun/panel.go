package main

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mixyun/mixyun/internal/media"
	"github.com/mixyun/mixyun/internal/player"
	"github.com/mixyun/mixyun/internal/settings"
	"github.com/mixyun/mixyun/locales"
	"github.com/mixyun/mixyun/lyrics"
)

// The queue keeps its width while the panel slides open.
func (s *shell) sidePanel(open *ui.Animated) {
	k := &s.lk
	w := s.panelWidth()
	panelAttrs := []mygostyle.Attr{mygostyle.NoShrink(true), mygostyle.Background(k.surface)}
	if k.floating {
		panelAttrs = append(panelAttrs, mygostyle.Margin(0, floatMargin, s.playerRoom()+floatMargin, 0), mygostyle.Radius(k.radius))
	} else {
		panelAttrs = append(panelAttrs, mygostyle.BorderWidth(0, 0, 0, 1), mygostyle.BorderColor(k.border))
	}
	panel := ui.Column().Style(panelAttrs...)
	panel.Style(mygostyle.Dynamic(func() mygostyle.Attr {
		o := open.Get()
		attrs := mygostyle.Of(mygostyle.Width(w * o))
		if k.floating || o < 1 {
			attrs = mygostyle.Of(attrs, mygostyle.Overflow(mygostyle.Clip))
		}
		return attrs
	}))
	panel.Children(func() {
		shown := ui.Column().Key("queue")
		shown.Style(mygostyle.Dynamic(func() mygostyle.Attr {
			o := open.Get()
			attrs := mygostyle.Of(mygostyle.Grow(1), mygostyle.MinHeight(0))
			if o < 1 {
				// shortcut: the panel closing still takes clicks and the focus
				// for its few frames, as mygo makes no element inert; mark it
				// so once it does.
				attrs = mygostyle.Of(attrs, mygostyle.Width(w), mygostyle.Shrink(0), mygostyle.Opacity(max(o, 0)))
			}
			return attrs
		}))
		shown.Children(func() { s.queuePanel() })
	})
}

// panelHead titles the panel, with its actions and a close button.
func (s *shell) panelHead(title string, actions func()) {
	k := &s.lk
	title = k.words(title)
	size := k.pivotSize()
	if k.headings != headingsLight {
		size = 22 * k.scale
	}
	ui.Row().Style(mygostyle.Padding(16, 16, 12, 24), mygostyle.Gap(8), mygostyle.NoShrink(true)).Children(func() {
		ui.Text(title).Style(mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(k.titleWeight())), mygostyle.Font(k.display), mygostyle.LetterSpacing(k.tracking(-0.02, size)), mygostyle.SingleLine(true), mygostyle.Grow(1), mygostyle.MinWidth(0))
		if actions != nil {
			actions()
		}
		s.closeQueueButton(title)
	})
}

const playerQueueScroll = "player-queue"

// queuePanel lists the track playing, and what plays next.
func (s *shell) queuePanel() {
	scroll := s.visitScroll("side-queue")
	ui.DynamicOn(s.queueViewKey, func(queueViewKey) {
		s.panelHead(locales.PanelUpNext(), func() { s.clearQueueButton() })
		s.queueScroll(false, scroll)
	})
}

// The deck already shows the current song. Give the first upcoming track
// the album art and let the remaining tracks read like a numbered set list.
func (s *shell) playbackQueue(stacked bool) {
	c := ui.Current()
	k := &s.lk
	w := c.Size().Peek().Width
	top := float32(0)
	if !stacked && s.nowControls.active {
		top = max(48, c.TitleBar().Peek().Height)
	}
	panel := ui.Column().Key("now-queue").Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Width(mygostyle.Fill), mygostyle.Overflow(mygostyle.Clip), mygostyle.Padding(top, 0, 0, 0))
	scroll := s.visitScroll(playerQueueScroll)
	panel.Children(func() {
		ui.DynamicOn(s.queueViewKey, func(queueViewKey) {
			title := k.words(locales.PanelUpNext())
			ui.Row().Style(mygostyle.NoShrink(true), mygostyle.Padding(6, 0, 6, 8), mygostyle.Align(mygostyle.Center), mygostyle.Gap(12)).Children(func() {
				ui.Text(title).Style(mygostyle.FontSize(k.size(1.1)), mygostyle.FontWeight(mygostyle.Weight(k.titleWeight())), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				if w >= 800 {
					ui.Text(locales.LibraryTrackCount(s.upcoming())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(withAlpha(k.text, 0.68)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				}
				ui.Spacer()
				s.clearQueueButton()
				s.closeQueueButton(title)
			})
			s.queueScroll(true, scroll)
		})
	})
}

func (s *shell) closeQueueButton(title string) {
	s.iconButton("close-panel", "close", locales.PanelClose(title), false, 16).OnClick(func() {
		s.showPanel("")
	})
}

// upcoming is how many entries of the queue come after the one playing.
func (s *shell) upcoming() int {
	if q, at := s.st.Queue, s.st.Index; at+1 < len(q) {
		return len(q) - at - 1
	}
	return 0
}

// clearQueueButton clears what plays next, while something does.
func (s *shell) clearQueueButton() {
	k := &s.lk
	if s.upcoming() == 0 {
		return
	}
	ink := k.accent
	if s.desktopPlaying() {
		ink = withAlpha(k.text, 0.8)
	}
	clear := s.buttonBase().Label(locales.PanelClearQueue()).Style(mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.TextColor(ink), mygostyle.Hover(mygostyle.TextColor(k.text)))
	if s.phone.on {
		clear.Style(mygostyle.MinWidth(44), mygostyle.Height(44))
	}
	clear.OnClick(func() {
		s.p.ClearUpcoming()
	})
	clear.Children(func() {
		ui.Text(k.words(locales.PanelClear())).Style(mygostyle.FontSize(k.smallSize()))
	})
}

// queueScroll lists the track playing and what plays next, as the queue panel
// and the phone's now playing sheet list them. A phone sheet passes the
// scroll state it keeps across edits until it closes.
func (s *shell) queueScroll(upcomingOnly bool, scrollState *ui.ScrollState) {
	k := &s.lk
	q, at := s.st.Queue, s.st.Index
	upcoming := s.upcoming()
	scrollAttrs := []mygostyle.Attr{mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Padding(0, 12, 24, 12)}
	if upcomingOnly {
		scrollAttrs = append(scrollAttrs, mygostyle.Padding(0, 0, 16, 0))
	}
	// The queue can contain the same track more than once. Its UID follows
	// the entry as the playing position and upcoming order change.
	const empty = -1
	items := make([]int, 0, upcoming+2)
	if _, ok := s.st.Current(); ok && !upcomingOnly {
		items = append(items, at)
	}
	for i := at + 1; i < len(q); i++ {
		items = append(items, i)
	}
	if upcoming == 0 {
		items = append(items, empty)
	}
	list := ui.List(items, func(i int) string {
		if i == empty {
			return ""
		}
		return q[i].UID
	}, func(i int, _ ui.ListRow) {
		if i == empty {
			text := locales.PanelQueueEmpty()
			if at < 0 {
				text = locales.PanelQueueStart()
			}
			ui.Text(text).Style(mygostyle.FontSize(k.bodySize()), mygostyle.TextColor(k.muted), mygostyle.Padding(16, 8))
			return
		}
		if i == at {
			ui.Text(k.words(locales.NowPlayingTitle())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.accent), mygostyle.Padding(0, 8, 6, 8))
		}
		if i == at+1 && !upcomingOnly {
			if s.phone.on {
				ui.Text(locales.PanelUpNext()).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.muted), mygostyle.Padding(14, 8, 6))
			} else {
				ui.Box().Style(mygostyle.Height(12))
			}
		}
		s.queueRow(i, q[i], i == at)
		if i == at+1 && upcomingOnly {
			ui.Box().Style(mygostyle.Height(1), mygostyle.Background(withAlpha(k.text, 0.19)), mygostyle.Margin(4, 8, 8, 8))
		}
	}).EstimatedRowHeight(queueRowHeight).KeepOffset(true).Style(scrollAttrs...)
	if scrollState != nil {
		// Keep the phone sheet where it scrolled as the queue changes.
		list.TrackScroll(scrollState)
	}
}

// queueRowHeight is the height of an entry of the queue.
const queueRowHeight = 56

// queueRow is an entry of the queue; the current one floods with the
// accent, and one the queue passes over is muted.
func (s *shell) queueRow(i int, it player.Item, current bool) {
	c := ui.Current()
	k := &s.lk
	t := it.Track
	playback := s.desktopPlaying()
	lead := playback && i == s.st.Index+1
	w := c.Size().Peek().Width
	narrow := playback && w < 760
	artSize := float32(40)
	rowAttrs := []mygostyle.Attr{mygostyle.Height(queueRowHeight), mygostyle.Padding(0, 8), mygostyle.Gap(10), mygostyle.Radius(k.radiusSm), mygostyle.Cursor(mygostyle.CursorDefault)}
	if playback {
		rowAttrs = append(rowAttrs, mygostyle.Radius(7), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center))
		artSize = 36
		if narrow {
			rowAttrs = append(rowAttrs, mygostyle.Gap(6), mygostyle.Padding(0, 4))
			artSize = 28
		}
		if lead {
			artSize = min(84, max(44, (w-500)*0.14))
			rowAttrs = append(rowAttrs, mygostyle.Height(artSize+28))
		}
	}
	ink, sub := k.text, k.muted
	skipped := it.Skip != "" && !current
	missing := s.missingFile(t)
	if skipped || missing {
		ink = k.muted
	}
	hovered := ui.NewSignal(false)
	switch {
	case playback:
		sub = withAlpha(k.text, 0.65)
		rowAttrs = append(rowAttrs, mygostyle.Hover(mygostyle.Background(withAlpha(k.text, 0.07))))
	case current && s.phone.on:
		rowAttrs = append(rowAttrs, mygostyle.Background(k.text.Alpha(0.065)))
		ink = k.phonePlayingInk()
	case current:
		rowAttrs = append(rowAttrs, mygostyle.Background(k.selected))
		ink, sub = k.selectedText, k.selectedSub
	default:
		rowAttrs = append(rowAttrs, mygostyle.Hover(mygostyle.Background(k.hover)))
	}
	row := ui.Row().Key("q-" + it.UID).Style(rowAttrs...)
	row.OnHover(hovered.Set)
	row.ContextMenu(func(m *ui.Menu) { s.trackMenuForEntry(m, t, it.UID) })
	if s.phone.on {
		artSize = 46
		row.Style(mygostyle.Height(64), mygostyle.Gap(12), mygostyle.Radius(k.radii.item), mygostyle.Align(mygostyle.Center))
		if !current {
			row.OnClick(func() { s.p.PlayEntry(it.UID) })
		}
	} else {
		row.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Clicks >= 2 && !current {
				s.p.PlayEntry(it.UID)
			}
		})
	}
	dragging := ui.NewSignal(false)
	if !current {
		s.reorderable(row, it.UID, dragging)
	}
	row.Children(func() {
		if s.phone.on && !current {
			grip := s.gripDrag("q-grip-"+it.UID, queueDrag{it.UID})
			grip.OnDragging(dragging.Set)
			grip.Draggable(ui.NewSignal(ui.Point{}), ui.DraggableOptions{Axis: mygostyle.Vertical, Bounds: &ui.Rect{}, Rigid: true})
		}
		art := s.buttonBase().Style(mygostyle.Width(artSize), mygostyle.Height(artSize), mygostyle.NoShrink(true), mygostyle.Cursor(mygostyle.CursorPointer)).Label(locales.PanelPlayTrack(t.Title))
		art.OnClick(func() {
			if current {
				s.p.Toggle()
			} else {
				s.p.PlayEntry(it.UID)
			}
		})
		art.Children(func() {
			if playback && !lead {
				ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
					ui.Show(func() bool { return hovered.Get() || art.FocusVisible() }, func() {
						ui.Icon(icon("play")).Style(mygostyle.FontSize(16), mygostyle.TextColor(k.text))
					}, func() {
						n := strconv.Itoa(i - s.st.Index)
						if len(n) < 2 {
							n = "0" + n
						}
						ui.Text(n).Style(mygostyle.FontFeatures("tnum"), mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(sub), mygostyle.SingleLine(true))
					})
				})
				return
			}
			if playback && len(t.Artwork) == 0 {
				ui.Box().Style(mygostyle.Width(artSize), mygostyle.Height(artSize), mygostyle.Radius(6), mygostyle.Background(withAlpha(k.text, 0.06)), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
					ui.Icon(icon("disc")).Style(mygostyle.FontSize(artSize/2), mygostyle.TextColor(k.muted))
				})
			} else {
				s.cover("q-cover-"+it.UID, t.Artwork, artSize, false)
			}
			ui.Show(func() bool { return hovered.Get() && !current }, func() {
				ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Width(artSize), mygostyle.Height(artSize), mygostyle.Background(k.scrim), mygostyle.Radius(k.scrimRadius()), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
					ui.Icon(icon("play")).Style(mygostyle.FontSize(14), mygostyle.TextColor(k.text))
				})
			})
		})
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
			if playback && !skipped {
				size, weight := k.size(1.03), k.leadWeight()
				if narrow {
					size = k.bodySize()
				}
				if lead {
					size, weight = k.size(min(1.5, max(1.05, artSize/52))), k.titleWeight()
				}
				textAttrs := []mygostyle.Attr{mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(weight)), mygostyle.TextColor(ink)}
				if lead {
					textAttrs = append(textAttrs, mygostyle.MaxLines(2))
				} else {
					textAttrs = append(textAttrs, mygostyle.SingleLine(true))
				}
				ui.Text(t.Title).Style(textAttrs...).Tooltip(t.Title)
			} else {
				s.queueTitle(t, skipped && it.Skip == player.SkipExplicit, ink, sub)
			}
			ui.Row().Style(mygostyle.Gap(6), mygostyle.MinWidth(0)).Children(func() {
				if !playback {
					if !s.phone.on {
						s.sourceMark(t.Source, current)
					}
					s.downloadMark("q-dl-"+it.UID, t, current)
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
				ui.Text(line).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(sub), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
			})
		})
		if playback {
			ui.Row().Style(mygostyle.Width(40), mygostyle.NoShrink(true), mygostyle.Justify(mygostyle.End)).Children(func() {
				ui.Show(func() bool { return !current && hovered.Get() }, func() {
					s.removeQueueButton(it)
				}, func() {
					if t.DurationMs > 0 {
						ui.Text(clockLength(ms(t.DurationMs))).Style(mygostyle.FontSize(k.captionSize()), mygostyle.TextColor(sub), mygostyle.FontFeatures("tnum"))
					}
				})
			})
			return
		}
		if s.phone.on {
			more := s.iconButton("q-more-"+it.UID, "more", locales.TracksMoreFor(t.Title), false, 20)
			s.trackActionsButton(more, t, it.UID, nil)
			return
		}
		if t.DurationMs > 0 {
			ui.Text(clockLength(ms(t.DurationMs))).Style(mygostyle.FontSize(k.captionSize()), mygostyle.TextColor(sub), mygostyle.FontFeatures("tnum"))
		}
		ui.Show(func() bool { return !current && hovered.Get() }, func() {
			s.removeQueueButton(it)
		})
	})
}

func (s *shell) removeQueueButton(it player.Item) {
	s.iconButton("q-remove-"+it.UID, "close", locales.PanelRemoveTrack(it.Track.Title), false, 14).OnClick(func() {
		s.p.RemoveEntry(it.UID)
	})
}

// queueDrag is an entry of the queue dragged, by its UID: what plays may
// move it meanwhile.
type queueDrag struct{ uid string }

// reorderable lets the user drag the upcoming entry of uid, at i, onto
// another, which takes it in its place, as the web interface's queue does:
// a line of the accent over an entry shows where it would go.
func (s *shell) reorderable(row ui.Element, uid string, dragging *ui.Signal[bool]) {
	over := ui.NewSignal(false)
	if !s.phone.on {
		row.Drag(queueDrag{uid})
		row.OnDragging(dragging.Set)
	}
	row.OnDragOver(func(d queueDrag, in bool) {
		over.Set(in && d.uid != uid)
	})
	row.OnDrop(func(d queueDrag, _ ui.Point) {
		if d.uid != uid {
			s.p.MoveEntry(d.uid, uid)
			s.tick(feelSelection)
		}
	})
	row.Style(mygostyle.Dynamic(func() mygostyle.Attr {
		if dragging.Get() {
			return mygostyle.Opacity(0.4)
		}
		if over.Get() {
			return mygostyle.Shadow(mygostyle.BoxShadow{Y: 2, Color: s.lk.accent, Inset: true})
		}
		return mygostyle.Attr{}
	}))
}

// Each lyrics view keeps its own scroll position.
type lyricsState struct {
	page lyricsScroll
	// sheet is the phone's now playing sheet's (nowsheet.go).
	sheet lyricsScroll
	// stage is the full-screen lyrics' (lyricsstage.go).
	stage lyricsScroll
	// previewAt is when the preview's made-up song started, in Settings
	// (lyricspreview.go).
	previewAt time.Time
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
	pageLayout lyricPageLayout
	// The root frame hook keeps the wave's rise across window rebuilds.
	frameSeeded  bool
	waveByWindow map[*ui.Context]*ui.Animated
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
	list         *ui.ListElement[int, int]
	scroll       *ui.ScrollState
	scrolled     int
	userAt       time.Time
	seekRevision uint64
	// autoFrames counts frames in which a programmatic scroll may still move
	// the list, so it isn't taken for the user reading back.
	autoFrames int
	// pendingRepeat asks for the last programmatic scroll to be asked again
	// after the frame lays out: a list just rebuilt may not have taken it.
	pendingRepeat bool
	pendingIndex  int
	pendingAlign  mygostyle.Alignment
	pendingAnim   *ui.Animation
}

func (v *lyricsScroll) scrollTo(i int, align mygostyle.Alignment) {
	if v.list != nil {
		v.autoFrames = 12
		v.list.ScrollTo(i, align)
		v.pendingRepeat, v.pendingIndex, v.pendingAlign, v.pendingAnim = true, i, align, nil
	}
}

func (v *lyricsScroll) scrollToAnim(i int, align mygostyle.Alignment, a ui.Animation) {
	if v.list != nil {
		v.autoFrames = 12
		v.list.ScrollTo(i, align, a)
		v.pendingRepeat, v.pendingIndex, v.pendingAlign, v.pendingAnim = true, i, align, &a
	}
}

func (v *lyricsScroll) visible() (first, last int) {
	if v.list == nil {
		return 0, -1
	}
	return v.list.Visible()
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
// restScale of their size, and those still to come at restOpacity too.
const (
	restScale   = 0.9
	restOpacity = 0.75
)

// lineRank sets line i of synced lyrics apart from the line sung, active,
// while on: smaller, and fainter when it's still to come, as the line sung
// grows back to its size. The line is scaled as it's drawn, not laid out
// again, so the lines keep their places as the song moves on: about the
// start of its words, padX in from its edge, halfway down.
func lineRank(line ui.Element, on bool, i, active int, padX float32) {
	c := ui.Current()
	scale, opacity := float32(1), float32(1)
	if on && i != active {
		scale = restScale
		if i > active {
			opacity = restOpacity
		}
	}
	if scale != 1 {
		x, dx := float32(0), padX*(1-scale)
		if c.Direction() == ui.RightToLeft {
			x, dx = 1, -dx
		}
		line.Style(mygostyle.Pose(mygostyle.Transform{X: dx, Scale: scale, OriginX: mygostyle.Frac(x), OriginY: mygostyle.Frac(0.5)}))
	}
	if opacity != 1 {
		line.Style(mygostyle.Opacity(opacity))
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
	sheet *sheetControls
	// stage, when set, shows them as the full-screen lyrics do
	// (lyricsstage.go), each line drawn in the style: with no switches,
	// share bar or note above them, and no way to choose lines to share.
	stage *lyricStyle
}

// The pager and its preview share the same load and completion signal.
func (s *shell) trackLyrics(t media.Track) *loaded[lyrics.Lyrics] {
	return fetch(s, "lyrics:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
}

// lyricsWith follows the playing track and highlights synchronized lines.
func (s *shell) lyricsWith(o lyricsOptions) {
	// Publish readiness once the new lyrics view has settled. A temporary
	// teardown during a theme refresh must not wake immersive controls.
	sheetReady, sheetSynced := false, false
	if o.sheet != nil {
		ui.AfterFrame(func() {
			o.sheet.synced.Set(sheetSynced)
			o.sheet.ready.Set(sheetReady)
		})
	}

	c := ui.Current()
	k := &s.lk
	ls := &s.lyricsView
	view, where := &ls.page, "page"
	switch {
	case o.stage != nil:
		view, where = &ls.stage, "stage"
	case o.sheet != nil:
		view, where = &ls.sheet, "sheet"
		// The sheet restores s.lk after mounting. Retained lines still need
		// the sheet palette when playback or scrolling updates the lyrics.
		sheetLook := *k
		k = &sheetLook
	}
	// The chosen lyric style shapes the now playing page and the phone's
	// lyrics sheet, in the theme's ink: its face, weight, line height, fade,
	// blur and the page's glow. The full-screen stage, for large screens,
	// draws the same style in its own white ink over the cover.
	pageStyled := where != "stage"
	var pageStyle lyricStyle
	if pageStyled {
		pageStyle = s.lyricStyleFor(s.set.LyricsStyle)
	}
	cur, ok := s.currentTrack()
	if !ok {
		s.lyricsEmpty(o, locales.LyricsPlayToSee())
		return
	}
	t := cur
	if t.IsEpisode() {
		// An episode has its details in their place (episodedetails.go); the
		// full-screen lyrics close for it (lyricsstage.go).
		if o.stage == nil {
			s.episodeDetails(t, o.large)
		}
		return
	}
	l := s.trackLyrics(t)
	if !l.ready() {
		s.lyricsEmpty(o, locales.LyricsLooking())
		return
	}
	if l.err != nil {
		if where == "page" {
			if errors.Is(l.err, lyrics.ErrNotFound) {
				s.pageLyricsStatus(t, locales.LyricsNotFound(), nil)
			} else {
				s.pageLyricsStatus(t, locales.LyricsLoadFailed(), l.err)
			}
			return
		}
		s.lyricsEmpty(o, l.err.Error())
		// A track without lyrics stays so; a failure may pass. The
		// full-screen lyrics refresh with the page (F5) instead.
		if !errors.Is(l.err, lyrics.ErrNotFound) && o.stage == nil {
			ui.Row().Style(mygostyle.Padding(0, 24, 8, 24)).Children(func() {
				s.button("lyrics-retry-"+where, locales.WidgetsTryAgain(), false).OnClick(func() {
					s.forget("lyrics:" + t.ID)
					if o.sheet != nil {
						s.refreshChrome()
					}
				})
			})
		}
		return
	}
	if l.value.Instrumental {
		s.lyricsEmpty(o, locales.LyricsInstrumental())
		return
	}
	ly := l.value
	synced := ly.Synced && !s.set.LyricsPlain
	seekPeek := func() uint64 {
		if s.playback != nil {
			return s.playback.SeekRevision.Peek()
		}
		return s.st.SeekRevision
	}
	seekGet := func() uint64 {
		if s.playback != nil {
			return s.playback.SeekRevision.Get()
		}
		return s.st.SeekRevision
	}
	seeked := view.seekRevision != seekPeek()
	view.seekRevision = seekPeek()
	if view.track != t.ID || (synced && seeked) {
		view.track, view.scrolled, view.userAt = t.ID, -1, time.Time{}
	}
	choices := lyricsChoiceOptions{quiet: o.stage != nil, controls: o.sheet}
	if where == "page" && s.nowControls.active {
		choices.top = max(48, c.TitleBar().Peek().Height) + 8
	}
	x := s.lyricsChoicesWith(t, ly, where, &choices)
	if o.stage == nil {
		if ly.Note != "" {
			s.lyricsNote(ly.Note, &choices)
		}
		s.lyricsShareBar(t, ly, where, choices.top)
	}
	// Keep the speed-dependent output delay out of the row builder.
	shift := s.svc.Catalog.LyricsOffset(t, ly)
	lyricTime := ui.NewMemo(func() time.Duration {
		s.watchLyricsTiming()
		if !synced {
			return 0
		}
		return s.lyricsAt(t, ly)
	})
	active := ui.NewMemo(func() int {
		if !synced {
			return -1
		}
		return activeLyric(ly.Lines, lyricTime.Get())
	})
	// Whether the user scrolled the lyrics to read back, which keeps them
	// where they scrolled for a while.
	reading := ui.NewSignal(readingLyrics(view))
	if o.sheet != nil {
		sheetReady = len(ly.Lines) > 0
		sheetSynced = sheetReady && synced
		ui.Watch(reading.Get, func(on, _ bool) { o.sheet.reading.Set(on) })
	}
	var cancelRead func()
	armRead := func() {
		if cancelRead != nil {
			cancelRead()
			cancelRead = nil
		}
		rem := lyricsPause() - lyricsNow().Sub(view.userAt)
		if rem < 0 {
			rem = 0
		}
		cancelRead = c.After(rem, func() {
			cancelRead = nil
			view.userAt = time.Time{}
			reading.Set(false)
		})
	}
	clearRead := func() {
		if cancelRead != nil {
			cancelRead()
			cancelRead = nil
		}
		view.userAt = time.Time{}
		if reading.Peek() {
			reading.Set(false)
		}
	}
	ui.OnCleanup(func() {
		if cancelRead != nil {
			cancelRead()
			cancelRead = nil
		}
	})
	if readingLyrics(view) {
		armRead()
	}
	markRead := func() {
		view.userAt = lyricsNow()
		reading.Set(true)
		armRead()
	}
	size, sub, weight := k.bodySize(), k.smallSize(), k.leadWeight()
	largePage := where == "page"
	scale := float32(1)
	if pageStyled {
		scale = float32(s.set.LyricsSize) * pageStyle.pageScale()
	}
	spacing := float32(1)
	if pageStyled {
		spacing = max(0.7, pageStyle.leading/1.2)
	}
	var padX, gap float32 = 24, 2
	if largePage {
		// Leave room for the controls and a full line of CJK lyrics.
		padX = min(12, o.pageWidth*0.02)
		measure := o.pageWidth - lyricsRailWidth - 2*padX
		size = min(max(k.size(1.25), measure/16), k.size(2.6)) * scale
		gap = 0.16 * size * spacing
		sub = max(k.bodySize(), size*0.5)
		weight = lyricsPageWeight
	} else if o.sheet != nil {
		size = min(max(k.size(1.4), (c.Size().Peek().Width-2*padX)/13), k.size(2)) * scale
		gap = size * 0.2 * spacing
		sub = max(k.bodySize(), size*0.6)
		weight = lyricsPageWeight
	} else if o.large {
		size = min(max(k.size(2), s.paneWidth()/40), k.size(3)) * scale
		sub = k.bodySize() * size / k.size(2)
		weight = lyricsPageWeight
	}
	if pageStyled {
		weight = pageStyle.weight
	}
	origin := float32(0)
	if ui.Untrack(c.Direction) == ui.RightToLeft {
		origin = 1
	}
	// The ball, and the room each line keeps for it, are for synced lyrics with
	// words timed: the others have no ball to keep room for.
	ball := o.stage != nil && s.lyricsBallOn() && synced && slices.ContainsFunc(ly.Lines, func(l lyrics.Line) bool { return len(l.Words) > 0 })
	n := len(ly.Lines) + 1
	items := make([]int, n)
	for i := range items {
		items[i] = i
	}
	glideTime := ui.NewMemo(func() time.Duration {
		return lyricGlideDuration(ly.Lines, active.Get(), s.playbackSpeed())
	})
	buildLine := func(i int, _ ui.ListRow) {
		if i == len(ly.Lines) {
			if o.stage != nil {
				s.stageCredit(ly)
			} else {
				s.lyricsCredit(ly)
			}
			return
		}
		line := ly.Lines[i]
		text, roman, meaning := x.line(i, line.Text)
		if text == "" {
			text = "♪"
		}
		if o.stage != nil {
			words, romanWords := x.words(i, line, text, roman)
			// The ball goes on from the line sung to the next, if its words have
			// times.
			var next ballNext
			if ball && synced && i+1 < len(ly.Lines) {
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
			live := &stageLineLive{index: i, synced: synced, active: active, read: reading, glide: glideTime}
			s.stageLine(stageLine{style: *o.stage, index: i, line: line, text: text, roman: roman, meaning: meaning,
				words: words, romanWords: romanWords, synced: synced, ball: ball, next: next, shift: shift, live: live,
				motionFn: func() settings.LyricBallMotion { return s.set.LyricsBallMotion }})
			return
		}
		// The line, then in Latin letters, then its translation, which
		// screen readers read in this order too.
		plain := roman == "" && meaning == ""
		p := ui.Column()
		// The visual focus can preview the opening line, or reveal the row
		// being read. Keep the actual cue for word timing and seeking.
		var hover *ui.Signal[bool]
		if largePage && synced {
			hover = ui.NewSignal(false)
			p.OnHover(hover.Set)
		}
		depth := func() lyricDepth {
			if !synced || reading.Get() || s.lyricPick.picking(t.ID) || (hover != nil && hover.Get() && s.nowControls.vis.Get()) {
				return pageStyle.depth(0)
			}
			return pageStyle.depth(i - max(active.Get(), 0))
		}
		scaleAnim, opacityAnim, blurAnim := animateLyricDepth(depth, glideTime, false)
		var phoneBlur *ui.Memo[float32]
		if o.sheet != nil && synced {
			phoneBlur = ui.NewMemo(func() float32 {
				if !o.sheet.lyricsStill.Get() || reading.Get() || i == active.Get() {
					return 0
				}
				// TextShadow takes twice the Gaussian sigma. Round to half-DIP
				// steps so animated lines can reuse the same cached glyphs.
				return float32(int(blurAnim.Get()*2 + 0.5))
			})
		}
		pAttrs := []mygostyle.Attr{}
		if largePage {
			vertical := size * 0.34 * spacing
			if plain && synced {
				vertical = max(vertical, min(0.65*size, ls.room*0.045-size*0.6))
			}
			pAttrs = append(pAttrs, mygostyle.Padding(vertical, padX))
		} else if !plain {
			pAttrs = append(pAttrs, mygostyle.Padding(4, padX))
		}
		p.Style(pAttrs...)
		p.Style(ui.LivePose(func() mygostyle.Transform {
			sc := scaleAnim.Get()
			dx := float32(0)
			if o.sheet != nil {
				dx = 24 * (1 - sc)
				if origin == 1 {
					dx = -dx
				}
			}
			return mygostyle.Transform{X: dx, Scale: sc, OriginX: mygostyle.Frac(origin), OriginY: mygostyle.Frac(0.5)}
		}), ui.LiveOpacity(opacityAnim))
		p.Style(mygostyle.Dynamic(func() mygostyle.Attr {
			if s.lyricPick.has(i) {
				return mygostyle.Of(mygostyle.Background(k.accent.Alpha(0.2)), mygostyle.Radius(k.radiusSm))
			}
			return mygostyle.Attr{}
		}))
		p.Style(mygostyle.Dynamic(func() mygostyle.Attr {
			if synced || s.lyricPick.picking(t.ID) {
				return mygostyle.Cursor(mygostyle.CursorPointer)
			}
			return mygostyle.Attr{}
		}))
		// Keep the colours on the row while its word-by-word painter comes
		// and goes. A new line takes over the highlight as the old one dims.
		lineWords, latinWords := x.words(i, line, text, roman)
		ink := func() mygostyle.Color {
			a := active.Get()
			switch {
			case i < a && !largePage:
				return k.muted
			case !synced || i != a:
				return k.text
			case largePage && len(lineWords) == 0 && s.onBackdrop() && len(t.Artwork) > 0:
				return mixUI(k.text, s.ambientOf(t.Artwork).Accent, 0.23)
			default:
				return k.accent
			}
		}
		var lineColor, translationColor *ui.AnimatedColor
		if largePage && synced {
			lineColor = ui.AnimateColorTo(ink, lyricsFade)
			if meaning != "" {
				translationColor = ui.AnimateColorTo(func() mygostyle.Color {
					if i == active.Get() {
						return k.text
					}
					return k.muted
				}, lyricsFade)
			}
		}
		p.Children(func() {
			if largePage && synced && i == 0 && line.TimeMs >= 2000 {
				ui.Show(func() bool { return active.Get() < 0 && !reading.Get() && !s.lyricPick.picking(t.ID) }, func() {
					introDots(ms(line.TimeMs), lyricTime.Get, size, padX, k.text)
				})
			}
			ui.Dynamic(func() {
				s.watchLyricsTiming()
				lineShift := s.svc.Catalog.LyricsOffset(t, ly)
				// The line sung now lights word by word, when its words have times
				// (lyricswords.go), and so does its romanization made on the
				// computer (lyricsromanize.go).
				var words, romanWords []lyrics.Word
				if synced && i == active.Get() {
					words, romanWords = lineWords, latinWords
				}
				mainText := func(lineInk mygostyle.Color, lineWords []lyrics.Word, px, py float32) ui.Element {
					if pageStyled {
						return s.lyricsTextIn(k, pageStyle.family, text, size, weight, lineInk, lineWords, lineShift, px, py).
							Style(mygostyle.LineHeight(pageStyle.leading))
					}
					return s.lyricsText(k, text, size, weight, lineInk, lineWords, lineShift, px, py)
				}
				drawLine := func(el ui.Element) {
					el.Style(mygostyle.Gap(gap)).Children(func() {
						if plain && !largePage {
							color := ink()
							softenPhoneLyric(phoneBlur, mainText(color, words, 24, 4), color)
							return
						}
						mainLabel := func() {
							color := ink()
							label := mainText(color, words, 0, 0)
							softenPhoneLyric(phoneBlur, label, color)
							if lineColor != nil && len(words) == 0 {
								label.Style(mygostyle.TextColor(lineColor.Get))
							}
						}
						if pageStyled && largePage && synced && i == active.Get() && pageStyle.glow > 0 && !reading.Get() {
							ui.Box().Children(func() {
								ui.Text(text).Style(
									mygostyle.Font(pageStyle.family), mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(weight)),
									mygostyle.LineHeight(pageStyle.leading), mygostyle.TextColor(ink().Alpha(0.45)),
									mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0),
								).Blur(pageStyle.glow / 2).PassThrough(true)
								mainLabel()
							})
						} else {
							mainLabel()
						}
						if roman != "" {
							softenPhoneLyric(phoneBlur, s.lyricsRoman(k, roman, sub, romanWords, lineShift), k.muted)
						}
						if meaning != "" {
							translationInk := mygostyle.TextColor(k.muted)
							if translationColor != nil {
								translationInk = mygostyle.TextColor(translationColor.Get)
							}
							softenPhoneLyric(phoneBlur, ui.Text(meaning).Style(mygostyle.FontSize(sub), translationInk), k.muted)
						}
					})
				}
				lineAttrs := []mygostyle.Attr{}
				if largePage {
					lineAttrs = append(lineAttrs, mygostyle.AlignSelf(mygostyle.Start), mygostyle.MinWidth(0), mygostyle.MaxWidth(mygostyle.Fill))
				}
				lineEl := ui.Column().Style(lineAttrs...)
				if o.sheet == nil {
					lineEl.Blur(func() float64 { return float64(blurAnim.Get()) })
				}
				drawLine(lineEl)
			})
		})
		// A line plays the song from there, once it plays: a song that
		// loads isn't moved. While lines are chosen to share, it is chosen.
		p.OnClick(func() {
			if o.sheet != nil && o.sheet.hidden.Peek() {
				o.sheet.activity()
				return
			}
			if s.lyricPick.picking(t.ID) {
				s.lyricPick.toggle(i, text)
				return
			}
			if !synced {
				return
			}
			loading := s.st.Loading
			if s.playback != nil {
				loading = s.playback.Loading.Peek()
			}
			if !loading {
				s.tick(feelSelection)
				s.seekLine(line, s.lyricsShift(t, ly))
			}
		})
	}
	// Observe reading gestures on the parent. OnScroll on a List would
	// replace MyGo's wheel and touchpad handling.
	var list *ui.ListElement[int, int]
	viewport := ui.Column().Style(mygostyle.Grow(1), mygostyle.MinHeight(0))
	viewport.OnScroll(func(ev ui.ScrollEvent) bool {
		if o.sheet != nil {
			return false
		}
		if ev.DY != 0 {
			// Changing reading mode can remove the hit lyric before MyGo
			// dispatches the same event to its list.
			c.Post(func() {
				if list.Valid() {
					markRead()
				}
			})
		}
		if largePage {
			return s.scrollsInside(ev)
		}
		return false
	}).Children(func() {
		list = ui.List(items, func(i int) int { return i }, buildLine)
		if synced && s.set.LyricsInterludeComments && s.sourceOn(t.Source) {
			s.interludeComments(t, ly.Lines, list.Element, k, o, active.Get, lyricTime.Get, reading.Get, markRead)
		}
	})
	list.Key("lyrics-"+where+"-"+t.ID).Style(mygostyle.Grow(1), mygostyle.MinHeight(0))
	var edge *ui.Memo[float32]
	if sheetSynced {
		edge = o.sheet.placeLyrics(viewport, list.Element)
	}
	view.list = list
	if view.scroll == nil {
		view.scroll = ui.NewScrollState()
	}
	list.TrackScroll(view.scroll)
	if o.sheet != nil {
		// The padding above the first line and gaps between rows also take
		// taps and pans, before the pager or enclosing sheet can take them.
		list.OnClick(o.sheet.activity)
		// Lyrics the user scrolls in the sheet, to read back say, stop
		// following the song for a while, and never pull the page they're on.
		list.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY == 0 {
				return false
			}
			view.pendingRepeat = false
			markRead()
			// Touch momentum measures the distance moved inside this callback.
			// Each delta must take effect before the next event in the frame.
			return list.ScrollBy(ev.DY)
		})
	}
	// The sheet receives every finger and fling delta in OnScroll. Its own
	// centering animation can still move by a fraction of a DIP after autoFrames.
	if o.sheet == nil {
		seenScroll := false
		ui.Watch(func() float32 { return view.scroll.Y() }, func(y, prev float32) {
			if !seenScroll {
				seenScroll = true
				return
			}
			if y != prev && view.autoFrames == 0 && !view.scroll.Scrolling() {
				markRead()
			}
		})
	}
	ui.AfterFrame(func() {
		// The last offset can arrive as Scrolling turns false. Keep the
		// landing covered even when the display draws hundreds of frames.
		if view.scroll.Scrolling() {
			view.autoFrames = 2
		} else if view.autoFrames > 0 {
			view.autoFrames--
		}
		if view.pendingRepeat {
			view.pendingRepeat = false
			if l := view.list; l != nil {
				if a := view.pendingAnim; a != nil {
					l.ScrollTo(view.pendingIndex, view.pendingAlign, *a)
				} else {
					l.ScrollTo(view.pendingIndex, view.pendingAlign)
				}
			}
		}
	})
	if o.stage != nil {
		// Room above the first line and below the last, so that the line sung
		// can sit in the middle of the window even at the song's ends.
		wh := c.Size().Peek().Height
		pad := 0.38 * wh
		list.Style(mygostyle.Padding(pad, 0))
		font := k.size(o.stage.size*float32(s.set.LyricsSize)) * s.stage.lineScale()
		list.Overscan(lyricOverscan(pad, font*(o.stage.leading+0.28)))
	}
	if where == "page" || o.sheet != nil && synced {
		// Clear of the choices at their side (lyricsRail), which leave no room
		// for a scrollbar: the lyrics follow the song, and scroll all the same.
		initialPad := float32(0)
		if ls.room > 0 {
			initialPad = max(0, ls.room/2-size)
		} else {
			initialPad = max(0, list.LayoutBounds().H/2-size)
		}
		padSig := ui.NewSignal(initialPad)
		// The virtual list counts only the unpadded center as its viewport.
		// Keep enough adjacent lines mounted to fill the fading edges too.
		ui.Effect(func() { list.Overscan(lyricOverscan(padSig.Get(), size*1.68)) })
		list.Style(mygostyle.Dynamic(func() mygostyle.Attr {
			pad := padSig.Get()
			if o.sheet != nil {
				return mygostyle.Padding(pad, 0)
			}
			return mygostyle.Padding(pad, lyricsRailWidth, pad, 0)
		}))
		list.Scrollbars(false)
		// Clip only the scrolling viewport. The translation and dictionary
		// retry controls above it must stay reachable when the bar appears.
		if edges := s.nowControls; o.sheet == nil && edges.active {
			height := max(c.TitleBar().Peek().Height, 48)
			covered := ui.NewSignal(float32(0))
			ui.AfterFrame(func() { covered.Set(max(0, height-list.LayoutBounds().Y)) })
			list.Style(mygostyle.ClipInset(func() mygostyle.Inset {
				if edges.vis.Get() {
					return mygostyle.Inset{Top: covered.Get()}
				}
				return mygostyle.Inset{}
			}))
		}
		ui.AfterFrame(func() {
			if !s.lyricPick.picking(t.ID) {
				pad := max(0, list.LayoutBounds().H/2-size)
				if pad != padSig.Peek() {
					padSig.Set(pad)
					if !reading.Peek() {
						if a := ui.Untrack(active.Get); a >= 0 {
							view.scrollTo(a, mygostyle.Center)
						}
					}
				}
				if a := ui.Untrack(active.Get); synced && a >= 0 && !reading.Peek() {
					bounds := list.LayoutBounds()
					text, roman, meaning := x.line(a, ly.Lines[a].Text)
					ls.pageLayout = lyricPageLayout{a, bounds.W, bounds.H, size, text, roman, meaning}
				}
			}
		})
		mask := ui.Mask{Image: ui.LinearGradient{Angle: 180, Stops: lyricEdges}}
		ui.Effect(func() {
			if s.move.moveRev != nil {
				s.move.moveRev.Get()
			}
			rd := reading.Get()
			pick := s.lyricPick.picking(t.ID)
			still := o.sheet == nil || o.sheet.lyricsStill.Get()
			if synced && (largePage || active.Get() >= 0) && !rd && !pick && !s.move.fromBar && !s.move.leaving && still {
				if edge != nil {
					inset := edge.Get()
					stops := slices.Clone(lyricEdges)
					for i := range stops {
						stops[i].At = inset + stops[i].At*(1-2*inset)
					}
					list.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 180, Stops: stops}})
				} else {
					list.Mask(mask)
				}
			} else {
				list.Mask()
			}
		})
	}
	if o.stage != nil && ball {
		ui.Watch(func() int { return active.Get() }, func(cur, _ int) {
			if cur < 0 || cur >= len(ly.Lines) || len(ly.Lines[cur].Words) == 0 {
				s.stage.ball = ballRig{}
			}
		})
	}
	if o.sheet == nil {
		list.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerMove {
				markRead()
			}
		})
	}
	// Preview the first line at its singing position so the first cue only
	// changes its emphasis, even when it wraps onto multiple lines.
	introAlign := mygostyle.Start
	if largePage {
		introAlign = mygostyle.Center
	}
	firstFollow := true
	ui.Watch(func() lyricFollow {
		return lyricFollow{active: active.Get(), seek: seekGet(), reading: reading.Get(), picking: s.lyricPick.picking(t.ID)}
	}, func(kf, prev lyricFollow) {
		// Keep the selected lines in place even if playback seeks. Handle
		// the new seek revision when the selection ends.
		if kf.picking {
			return
		}
		if firstFollow {
			firstFollow = false
			if synced {
				if kf.active >= 0 && !kf.reading {
					view.scrollTo(kf.active, mygostyle.Center)
					view.scrolled = kf.active
					return
				}
				if kf.active < 0 && !kf.reading {
					view.scrollTo(0, introAlign)
					view.scrolled = -1
					return
				}
			}
		}
		if kf.seek != view.seekRevision {
			view.seekRevision = kf.seek
			view.scrolled = -1
			clearRead()
			view.scrollTo(0, introAlign)
		}
		if !synced {
			return
		}
		if kf.active < 0 {
			if !kf.reading {
				view.scrollTo(0, introAlign)
				view.scrolled = -1
			}
			return
		}
		if kf.reading {
			return
		}
		// A long line can outlast the reading timeout. Return to it even
		// when its index has not changed since the user scrolled away.
		resume := prev.reading || prev.picking
		if kf.active == view.scrolled && !resume {
			return
		}
		// On the page and stage, Visible excludes the padding where the
		// neighbouring lines are drawn. Follow nearby lines by index instead.
		delta := kf.active - view.scrolled
		glide := ui.Animation{Duration: glideTime.Get(), Ease: ui.EaseInOut}
		near := delta >= -4 && delta <= 4
		if o.sheet != nil {
			first, last := view.visible()
			near = kf.active >= first && kf.active < last
		}
		if view.scrolled >= 0 && near {
			view.scrollToAnim(kf.active, mygostyle.Center, glide)
		} else {
			view.scrollTo(kf.active, mygostyle.Center)
		}
		view.scrolled = kf.active
	})
}

// lyricFollow is what the lyrics' scroll following reads.
type lyricFollow struct {
	active  int
	seek    uint64
	reading bool
	picking bool
}

// Aim to finish scrolling in the first third of a line, even at higher
// playback speeds. Bound the duration for rapid cues and long pauses.
func lyricGlideDuration(lines []lyrics.Line, active int, speed float64) time.Duration {
	if active < 0 || active+1 >= len(lines) {
		return 650 * time.Millisecond
	}
	gap := ms(lines[active+1].TimeMs - lines[active].TimeMs)
	interval := time.Duration(float64(gap) / speed)
	return min(750*time.Millisecond, max(160*time.Millisecond, interval/3))
}

// A zero-offset shadow uses MyGo's glyph atlas instead of filtering a
// full-width offscreen layer for each inactive line on every frame.
func softenPhoneLyric(blur *ui.Memo[float32], label ui.Element, color mygostyle.Color) {
	if blur == nil {
		return
	}
	label.Style(mygostyle.Dynamic(func() mygostyle.Attr {
		radius := blur.Get()
		if radius == 0 {
			return mygostyle.Attr{}
		}
		return mygostyle.Of(mygostyle.TextColor(color.Alpha(0)), ui.TextShadow(0, 0, radius, color))
	}))
}

// Brighten the incoming line before the scroll settles. At a 650 ms
// glide the fade-in, scale, fade-out and blur take 250, 400, 450 and 500 ms.
func animateLyricDepth(depth func() lyricDepth, glideTime *ui.Memo[time.Duration], ball bool) (focus, opacity, blur *ui.Animated) {
	initial := ui.Untrack(depth)
	focus = ui.NewAnimated(initial.scale, ui.Animation{})
	opacity = ui.NewAnimated(initial.opacity, ui.Animation{})
	blur = ui.NewAnimated(initial.blur, ui.Animation{})
	ui.Watch(depth, func(d, prev lyricDepth) {
		glide := glideTime.Get()
		fade := glide * 9 / 13
		if d.opacity > prev.opacity {
			fade = glide * 5 / 13
		}
		opacity.Animate(d.opacity, ui.Animation{Duration: fade})
		blur.Animate(d.blur, ui.Animation{Duration: glide * 10 / 13})
		if ball && d.scale == 1 {
			focus.Jump(1)
		} else {
			focus.Animate(d.scale, ui.Animation{Duration: glide * 8 / 13, Ease: ui.EaseInOut})
		}
	})
	return focus, opacity, blur
}

// The floating lyrics and notch keep their spring as the song advances.
var (
	lyricEdges   = []ui.GradientStop{{Color: mygostyle.Transparent, At: 0}, {Color: mygostyle.RGB(0, 0, 0), At: 0.15}, {Color: mygostyle.RGB(0, 0, 0), At: 0.85}, {Color: mygostyle.Transparent, At: 1}}
	lyricsSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond}}
	lyricsFade   = ui.Animation{Duration: 400 * time.Millisecond, Ease: ui.EaseInOut, NonMotion: true}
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
func (s *shell) lyricsCredit(ly lyrics.Lyrics) {
	k := &s.lk
	ui.RichText(func() {
		s.creditParts(ly)
	}).Style(mygostyle.FontSize(k.captionSize()), mygostyle.TextColor(k.muted), mygostyle.Padding(16, 24))
}

// creditParts writes the credit of the lyrics ly into a rich text: where
// they come from, linked to it for sources whose licence asks for the
// link, and who gave them to it, linked to their page, for sources that
// ask for that too, as Unison does: "lyrics from Unison · submitted by
// <name>".
func (s *shell) creditParts(ly lyrics.Lyrics) {
	k := &s.lk
	if ly.SourceURL == "" {
		ui.Text(k.sentence(locales.LyricsCreditFrom(ly.Source)))
	} else {
		ui.Text(k.sentence(locales.LyricsCreditFromLink()))
		s.linkOf(ly.Source, ly.SourceURL)
	}
	switch {
	case ly.By == "":
	case ly.ByURL == "":
		ui.Text(locales.LyricsCreditBy(ly.By))
	default:
		ui.Text(locales.LyricsCreditByLink())
		s.linkOf(ly.By, ly.ByURL)
	}
}

func (s *shell) emptyIn(text string) {
	ui.Text(text).Style(mygostyle.FontSize(s.lk.bodySize()), mygostyle.TextColor(s.lk.muted), mygostyle.Padding(8, 24))
}

// trackMenu is the menu of a track: play it, queue it, start its radio,
// like it, keep it in a mix, go to its artist or album, open it on its
// service.
func (s *shell) trackMenu(m *ui.Menu, t media.Track) { s.trackMenuForEntry(m, t, "") }

// An empty UID denotes a track outside the queue. A menu can outlive a
// reorder, so resolve queued actions on the player goroutine by entry UID.
func (s *shell) trackMenuForEntry(m *ui.Menu, t media.Track, uid string) {
	one := []media.Track{t}
	if s.a.RecordingChoice(t.ID).Separate {
		m.Item(locales.SearchGroupRestore()).OnClick(func() {
			s.separateRecording(t.ID, false)
		})
		m.Separator()
	}
	if uid != "" {
		m.Item(locales.PlayerPlay()).OnClick(func() {
			s.p.PlayEntry(uid)
		})
		if cur, ok := s.st.Current(); !ok || uid != cur.UID {
			m.Item(locales.PanelPlayNext()).OnClick(func() {
				s.p.PlayNextEntry(uid)
				s.pushNote(notice(locales.PanelPlaysNext(t.Title)))
			})
			m.Item(locales.PanelRemoveFromQueue()).OnClick(func() {
				s.p.RemoveEntry(uid)
			})
		}
	} else {
		m.Item(locales.PlayerPlay()).OnClick(func() {
			s.playTracks(one, 0)
		})
		m.Item(locales.PanelPlayNext()).OnClick(func() {
			s.playNextTrack(t)
		})
		m.Item(locales.PanelAddToQueue()).OnClick(func() {
			s.queueTrack(t)
		})
	}
	if t.CanStartRadio() {
		m.Item(locales.PanelStartRadio()).OnClick(func() {
			s.startRadio(t)
		})
	}
	m.Separator()
	liked := s.a.IsLiked(t.ID)
	label := locales.PanelLike()
	if liked {
		label = locales.PanelUnlike()
	}
	m.Item(label).OnClick(func() {
		s.setLiked(t, !liked)
	})
	s.pluginLikeMenu(m, t)
	disliked := s.a.IsDisliked(t.ID)
	label = locales.PlayerDislike()
	if disliked {
		label = locales.PanelRemoveDislike()
	}
	m.Item(label).OnClick(func() {
		s.setDisliked(t, !disliked)
	})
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
	s.commentMenu(m, t)
	s.trackInfoItem(m, t)
	m.Separator()
	for _, a := range t.Artists {
		if a.ID != "" {
			m.Item(locales.PanelGoToArtist(a.Name)).OnClick(func() {
				s.navigate(artistPath(a.ID))
			})
			break
		}
	}
	if t.Album != nil && t.Album.ID != "" {
		m.Item(locales.PanelGoToAlbum()).OnClick(func() {
			s.navigate(albumPath(t.Album.ID))
		})
	}
	s.episodeItems(m, t)
	if t.URL != "" {
		u := t.URL
		m.Item(locales.PanelOpenIn(sourceName(t.Source))).OnClick(func() {
			go s.svc.System.OpenExternal(u)
		})
	}
	s.copySongItems(m, t)
	s.shareItem(m, s.songShare(t))
	if t.Source == media.SourceSpotify && !t.IsEpisode() {
		m.Item(locales.PanelFindMatch()).OnClick(func() {
			if err := s.svc.Player.ForgetMatch(t.ID); err != nil {
				s.pushNote(noticeOf(err))
			} else {
				s.pushNote(notice(locales.PanelMatchForgotten()))
			}
		})
	}
	s.movingCoverItem(m, t)
	// What plugins add to the menu of every track.
	if actions := s.plugins.TrackActions(); len(actions) > 0 {
		m.Separator()
		for _, a := range actions {
			m.Item(a.Label).OnClick(func() {
				a.Run(t)
			})
		}
	}
}

// copyLinkItem is a menu's way to share what has a page on its service, at
// rawURL: it copies that link, which anyone can open. Without a link, the
// menu has no such item.
func (s *shell) copyLinkItem(m *ui.Menu, rawURL string) {
	if rawURL != "" {
		m.Item(locales.PanelCopyLink()).OnClick(func() {
			copyText(rawURL)
			s.pushNote(notice(locales.PanelLinkCopied()))
		})
	}
}

// startRadio plays track, then tracks like it.
func (s *shell) startRadio(t media.Track) {
	if t.Source == media.SourceFile {
		s.pushNote(notice(locales.PanelRadioSources()))
		return
	}
	s.pushNote(notice(locales.PanelStartingRadio(t.Title)))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		found, err := s.svc.Catalog.Radio(ctx, t)
		s.update(func() {
			if err != nil {
				s.pushNote(noticeOf(err))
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
	s.pushNote(notice(locales.PanelPlaysNext(t.Title)))
}

// queueTrack is a track's Add to queue: its menu's item, and a phone's
// swipe of its row.
func (s *shell) queueTrack(t media.Track) {
	s.p.Enqueue([]media.Track{t})
	s.pushNote(notice(locales.PanelAddedToQueue(t.Title)))
}

// lyricOverscan covers each end pad with single-line rows, plus one for
// fractional scrolling. Wrapped lines and translations take more room.
func lyricOverscan(pad, pitch float32) int { return max(2, int(pad/max(1, pitch))+2) }

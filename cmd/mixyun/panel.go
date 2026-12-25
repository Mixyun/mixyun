package main

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The queue keeps its width while the panel slides open.
func (s *shell) sidePanel(open float32) {
	k := &s.lk
	w := s.panelWidth()
	// TODO(mygo 1.0): .Width(w * open) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	panel := ui.Column().Style(mygostyle.Width(w*open), mygostyle.NoShrink(true), mygostyle.Background(k.surface))
	if k.floating || open < 1 {
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		panel.Clip()
	}
	if k.floating {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		panel.Margin(0, floatMargin, floatMargin, 0).Radius(k.radius)
	} else {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		panel.BorderWidth(0, 0, 0, 1).BorderColor(k.border)
	}
	panel.Children(func() {
		shown := ui.Column().Key("queue").Style(mygostyle.Grow(1), mygostyle.MinHeight(0))
		if open < 1 {
			// shortcut: the panel closing still takes clicks and the focus
			// for its few frames, as mygo makes no element inert; mark it
			// so once it does.
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			shown.Width(w).Shrink(0).Style(ui.LiveOpacity(max(open, 0)))
		}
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
		// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .LetterSpacing(k.tracking(-0.02, size)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(k.titleWeight())), mygostyle.Font(k.display), mygostyle.LetterSpacing(k.tracking(-0.02, size)), mygostyle.SingleLine(true), mygostyle.Grow(1), mygostyle.MinWidth(0))
		if actions != nil {
			actions()
		}
		s.closeQueueButton(title)
	})
}

// queuePanel lists the track playing, and what plays next.
func (s *shell) queuePanel() {
	s.panelHead(locales.PanelUpNext(), func() { s.clearQueueButton() })
	s.queueEntries()
}

// The deck already shows the current song. Give the first upcoming track
// the album art and let the remaining tracks read like a numbered set list.
func (s *shell) playbackQueue(stacked bool) {
	c := ui.Current()
	k := &s.lk
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	top := float32(0)
	if !stacked && s.nowControls.active {
		top = max(48, c.TitleBar().Height)
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	panel := ui.Column().Key("now-queue").Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Width(mygostyle.Fill), mygostyle.Overflow(mygostyle.Clip)).Padding(top, 0, 0)
	panel.Children(func() {
		title := k.words(locales.PanelUpNext())
		ui.Row().Style(mygostyle.NoShrink(true), mygostyle.Padding(6, 0, 6, 8), mygostyle.Align(mygostyle.Center), mygostyle.Gap(12)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.size(1.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(mygostyle.FontSize(k.size(1.1)), mygostyle.FontWeight(mygostyle.Weight(k.titleWeight())), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if w >= 800 {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(withAlpha(k.text, 0.68)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.LibraryTrackCount(s.upcoming())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(withAlpha(k.text, 0.68)), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
			}
			ui.Spacer()
			s.clearQueueButton()
			s.closeQueueButton(title)
		})
		s.queueScroll(true)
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
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	clear := s.buttonBase().Label(locales.PanelClearQueue()).Style(mygostyle.Cursor(mygostyle.CursorPointer))
	clear.OnClick(func() {
		s.p.ClearUpcoming()
	})
	ink := k.accent
	if s.desktopPlaying() {
		ink = withAlpha(k.text, 0.8)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if clear.Hovered() {
			ink = k.text
		}
	}
	clear.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.PanelClear())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(ink))
	})
}

// queueEntries is the track playing and what plays next, as the queue panel
// and the phone's now playing sheet list them.
func (s *shell) queueEntries() {
	s.queueScroll(false)
}

func (s *shell) queueScroll(upcomingOnly bool) {
	k := &s.lk
	q, at := s.st.Queue, s.st.Index
	upcoming := s.upcoming()
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	scroll := ui.ScrollView().Style(mygostyle.Grow(1), mygostyle.MinHeight(0)).Padding(0, 12, 24)
	if upcomingOnly {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		scroll.Padding(0, 0, 16)
	}
	scroll.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cur, ok := s.st.Current(); ok && !upcomingOnly {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Text(k.words(locales.NowPlayingTitle())).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(k.accent)).Padding(0, 8, 6)
			s.queueRow(at, cur, true)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if upcoming == 0 {
			text := locales.PanelQueueEmpty()
			if at < 0 {
				text = locales.PanelQueueStart()
			}
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(mygostyle.FontSize(k.bodySize()), mygostyle.TextColor(k.muted), mygostyle.Padding(16, 8))
			return
		}
		// The queue of a long playlist holds thousands of entries: those
		// near the view are built, and the others take their room.
		if upcomingOnly {
			at++
			s.queueRow(at, q[at], false)
			upcoming--
			// TODO(mygo 1.0): .Background(withAlpha(k.text, 0.19)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Box().Style(mygostyle.Height(1), mygostyle.Background(withAlpha(k.text, 0.19))).Margin(4, 8, 8)
		}
		list := ui.Column().Key("queue-upcoming")
		if !upcomingOnly {
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			list.Margin(12, 0, 0)
		}
		from, to := s.nearRows("queue-upcoming", list, upcoming, queueRowHeight)
		list.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if from > 0 {
				// TODO(mygo 1.0): .Height(float32(from) * queueRowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Height(float32(from) * queueRowHeight))
			}
			for i := at + 1 + from; i < at+1+to; i++ {
				s.queueRow(i, q[i], false)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if to < upcoming {
				// TODO(mygo 1.0): .Height(float32(upcoming-to) * queueRowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Height(float32(upcoming-to) * queueRowHeight))
			}
		})
	})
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
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	narrow := playback && w < 760
	artSize := float32(40)
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key("q-"+it.UID).Style(mygostyle.Height(queueRowHeight), mygostyle.Padding(0, 8), mygostyle.Gap(10), mygostyle.Radius(k.radiusSm), mygostyle.Cursor(mygostyle.CursorDefault))
	if playback {
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		row.Radius(7).Gap(12).AlignItems(mygostyle.Center)
		artSize = 36
		if narrow {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
			row.Gap(6).Padding(0, 4)
			artSize = 28
		}
		if lead {
			artSize = min(84, max(44, (w-500)*0.14))
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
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
		if hovers(row) {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Background(withAlpha(k.text, 0.07))
		}
	case current:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.selected)
		ink, sub = k.selectedText, k.selectedSub
	case hovers(row):
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(k.hover)
	}
	row.ContextMenu(func(m *ui.Menu) { s.trackMenuAt(m, t, i) })
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	if row.DoubleClicked() && !current {
		s.playAt(i)
	}
	if !current {
		s.reorderable(row, it.UID, i)
	}
	hovered := hovers(row)
	row.Children(func() {
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		art := s.buttonBase().Style(mygostyle.Width(artSize), mygostyle.Height(artSize), mygostyle.NoShrink(true), mygostyle.Cursor(mygostyle.CursorPointer)).Label(locales.PanelPlayTrack(t.Title))
		art.OnClick(func() {
			if current {
				s.p.Toggle()
			} else {
				s.playAt(i)
			}
		})
		art.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if playback && !lead {
				ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
					if hovered || art.FocusVisible() {
						// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon("play")).Style(mygostyle.FontSize(16), mygostyle.TextColor(k.text))
					} else {
						n := strconv.Itoa(i - s.st.Index)
						if len(n) < 2 {
							n = "0" + n
						}
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(n).Style(mygostyle.FontFeatures("tnum"), mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(sub), mygostyle.SingleLine(true))
					}
				})
				return
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if playback && len(t.Artwork) == 0 {
				// TODO(mygo 1.0): .Background(withAlpha(k.text, 0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(artSize), mygostyle.Height(artSize), mygostyle.Radius(6), mygostyle.Background(withAlpha(k.text, 0.06)), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("disc")).Style(mygostyle.FontSize(artSize/2), mygostyle.TextColor(k.muted))
				})
			} else {
				s.cover("q-cover-"+it.UID, t.Artwork, artSize, false)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hovered && !current {
				// TODO(mygo 1.0): .Background(k.scrim) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(k.scrimRadius()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Width(artSize), mygostyle.Height(artSize), mygostyle.Background(k.scrim), mygostyle.Radius(k.scrimRadius()), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon("play")).Style(mygostyle.FontSize(14), mygostyle.TextColor(k.text))
				})
			}
		})
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if playback && !skipped {
				size, weight := k.size(1.03), k.leadWeight()
				if narrow {
					size = k.bodySize()
				}
				if lead {
					size, weight = k.size(min(1.5, max(1.05, artSize/52))), k.titleWeight()
				}
				// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(weight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text := ui.Text(t.Title).Style(mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(weight)), mygostyle.TextColor(ink)).Tooltip(t.Title)
				if lead {
					// TODO(mygo 1.0): .MaxLines is an attribute now: put s.MaxLines(…) in the element's Style, given a signal or a function of the state
					text.MaxLines(2)
				} else {
					// TODO(mygo 1.0): .SingleLine is an attribute now: put s.SingleLine(true) in the element's Style, given a signal or a function of the state
					text.SingleLine()
				}
			} else {
				s.queueTitle(t, skipped && it.Skip == player.SkipExplicit, ink, sub)
			}
			ui.Row().Style(mygostyle.Gap(6), mygostyle.MinWidth(0)).Children(func() {
				if !playback {
					s.sourceMark(t.Source, current)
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
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(mygostyle.FontSize(k.smallSize()), mygostyle.TextColor(sub), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if playback {
			ui.Row().Style(mygostyle.Width(40), mygostyle.NoShrink(true), mygostyle.Justify(mygostyle.End)).Children(func() {
				if !current && hovered {
					s.removeQueueButton(it, i)
				} else if t.DurationMs > 0 {
					// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(clockLength(ms(t.DurationMs))).Style(mygostyle.FontSize(k.captionSize()), mygostyle.TextColor(sub), mygostyle.FontFeatures("tnum"))
				}
			})
			return
		}
		if t.DurationMs > 0 {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(clockLength(ms(t.DurationMs))).Style(mygostyle.FontSize(k.captionSize()), mygostyle.TextColor(sub), mygostyle.FontFeatures("tnum"))
		}
		if !current && hovered {
			s.removeQueueButton(it, i)
		}
	})
}

func (s *shell) removeQueueButton(it player.Item, i int) {
	s.iconButton("q-remove-"+it.UID, "close", locales.PanelRemoveTrack(it.Track.Title), false, 14).OnClick(func() {
		s.p.RemoveAt(i)
	})
}

// queueDrag is an entry of the queue dragged, by its UID: what plays may
// move it meanwhile.
type queueDrag struct{ uid string }

// reorderable lets the user drag the upcoming entry of uid, at i, onto
// another, which takes it in its place, as the web interface's queue does:
// a line of the accent over an entry shows where it would go.
func (s *shell) reorderable(row ui.Element, uid string, i int) {
	row.Drag(queueDrag{uid})
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if row.Dragging() {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		row.Style(ui.LiveOpacity(0.4))
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	if _, over := ui.DragOver[queueDrag](row); over {
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		row.InsetShadow(0, 2, 0, 0, s.lk.accent)
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	if d, ok := ui.Drop[queueDrag](row); ok {
		from := slices.IndexFunc(s.st.Queue, func(it player.Item) bool { return it.UID == d.uid })
		if from >= 0 && from != i {
			s.p.Move(from, i)
			s.tick(feelSelection)
		}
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
	pageLayout lyricPageLayout
}

type lyricPageLayout struct {
	index                int
	width, height, size  float32
	text, roman, meaning string
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// lyricsScroll is where a lyrics view scrolled, the line it last scrolled
// to, and when the user last scrolled it (lyricsNow).
type lyricsScroll struct {
	track        string
	list         ui.ListState
	scrolled     int
	userAt       time.Time
	seekRevision uint64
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
func lineRank(line ui.Element, on bool, i, active int, padX float32) {
	c := ui.Current()
	scale, opacity := float32(1), float32(1)
	if on && i != active {
		scale = restScale
		if i > active {
			opacity = restOpacity
		}
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	scale = line.Animate("rank-scale", scale, rankMotion)
	opacity = line.Animate("rank-opacity", opacity, rankMotion)
	if scale != 1 {
		x, dx := float32(0), padX*(1-scale)
		if c.Direction() == ui.RightToLeft {
			x, dx = 1, -dx
		}
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
		line.TransformOrigin(x, 0.5).Scale(scale, scale).Translate(dx, 0)
	}
	if opacity != 1 {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		line.Style(ui.LiveOpacity(opacity))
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
func (s *shell) lyricsWith(o lyricsOptions) {
	c := ui.Current()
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
		s.lyricsEmpty(o, locales.LyricsPlayToSee())
		return
	}
	t := cur.Track
	if t.IsEpisode() {
		// An episode has its details in their place (episodedetails.go); the
		// full-screen lyrics close for it (lyricsstage.go).
		if o.stage == nil {
			s.episodeDetails(t, o.large)
		}
		return
	}
	l := fetch(s, "lyrics:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !l.done:
		s.lyricsEmpty(o, locales.LyricsLooking())
		return
	case l.err != nil:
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
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Row().Padding(0, 24, 8).Children(func() {
				s.button("lyrics-retry-"+where, locales.WidgetsTryAgain(), false).OnClick(func() {
					s.forget("lyrics:" + t.ID)
				})
			})
		}
		return
	case l.value.Instrumental:
		s.lyricsEmpty(o, locales.LyricsInstrumental())
		return
	}
	ly := l.value
	synced := ly.Synced && !s.set.LyricsPlain
	seeked := view.seekRevision != s.st.SeekRevision
	view.seekRevision = s.st.SeekRevision
	if view.track != t.ID || (synced && seeked) {
		view.track, view.scrolled, view.userAt = t.ID, -1, time.Time{}
		view.list.ScrollTo(0, mygostyle.Start)
	}
	x := s.lyricsChoicesWith(t, ly, where, lyricsChoiceOptions{quiet: o.stage != nil})
	if o.stage == nil {
		s.lyricsShareBar(t, ly, where)
		if ly.Note != "" {
			s.lyricsNote(ly.Note)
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
	} else if o.large {
		size = min(max(k.size(2), s.paneWidth()/40), k.size(3))
		sub = k.bodySize() * size / k.size(2)
		weight = lyricsPageWeight
	}
	// Followed lyrics glide to the line sung now, as Apple Music's do: a
	// row the list has built glides there, one far off shows at once, as
	// do a new track's. The full-screen lyrics glide their own way, below.
	if synced && active < 0 && !readingLyrics(view) {
		view.list.ScrollTo(0, mygostyle.Start)
		view.scrolled = -1
	}
	following := synced && active >= 0 && !readingLyrics(view)
	glideTo := -1
	if o.stage == nil && following && active != view.scrolled {
		first, last := view.list.Visible()
		if view.scrolled >= 0 && active >= first && active <= last {
			glideTo = active
		} else {
			view.list.ScrollTo(active, mygostyle.Center)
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
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	list := ui.List(&view.list, n, func(i int) {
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
			s.stageLine(stageLine{style: *o.stage, index: i, active: active, line: line, text: text, roman: roman, meaning: meaning,
				words: words, romanWords: romanWords, synced: synced, reading: reading, glide: glide, ball: ball, next: next, shift: shift})
			return
		}
		// The line, then in Latin letters, then its translation, which
		// screen readers read in this order too.
		plain := roman == "" && meaning == ""
		p := ui.Column()
		if largePage {
			vertical := size * 0.34
			if plain && synced {
				vertical = max(vertical, min(0.65*size, ls.room*0.045-size*0.6))
			}
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			p.Padding(vertical, padX)
		} else if !plain {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			p.Padding(4, padX)
		}
		// Lines fade between their colours, the line sung now grows a
		// little, and on the now playing page and phone sheet the lines
		// around it blur the farther they are, while the lyrics follow the
		// song.
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		ink = p.AnimateColor("ink", ink, lyricsFade)
		blur := float32(0)
		if o.sheet {
			// In the phone's now playing sheet, the line sung stands out by its
			// size too (#1057), and lines away from it blur progressively.
			lineRank(p, synced && active >= 0 && !s.lyricPick.picking(t.ID), i, active, 24)
			if synced && !readingLyrics(view) && !s.lyricPick.picking(t.ID) {
				dist := i + 1
				if active >= 0 {
					dist = max(i-active, active-i)
				}
				if dist > 0 {
					blur = sheetLyricsBlur * float32(min(dist, 4))
				}
			}
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			blur = p.AnimateTo("blur", blur, lyricsFade)
		} else if synced {
			scale := float32(lyricsAside)
			if i == active {
				scale = 1
			}
			scale = p.AnimateTo("scale", scale, lyricsSpring)
			// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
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
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			p.Style(ui.LiveOpacity(p.AnimateTo("distance", opacity, lyricsFade)))
			blur = p.AnimateTo("blur", blur, lyricsFade)
		}
		if i == glideTo {
			p.ScrollIntoView(ui.ScrollIntoViewOptions{Align: mygostyle.Center, Animation: &lyricsSpring})
		}
		drawLine := func(line ui.Element) {
			// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
			line.Gap(gap).Children(func() {
				if plain && !largePage {
					s.lyricsText(text, size, weight, ink, words, shift, 24, 4)
					return
				}
				s.lyricsText(text, size, weight, ink, words, shift, 0, 0)
				if roman != "" {
					s.lyricsRoman(roman, sub, romanWords, shift)
				}
				if meaning != "" {
					// TODO(mygo 1.0): .FontSize(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					translation := ui.Text(meaning).Style(mygostyle.FontSize(sub), mygostyle.TextColor(k.muted))
					if largePage && i == active {
						// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
						translation.TextColor(k.text)
					}
				}
			})
		}
		if o.large {
			p.Children(func() {
				line := ui.Column()
				if largePage {
					// TODO(mygo 1.0): .AlignSelf is an attribute now: put s.AlignSelf(…) in the element's Style, given a signal or a function of the state
					line.AlignSelf(mygostyle.Start)
				}
				lyricLineBlur(line, blur, i == active, drawLine)
			})
		} else {
			drawLine(p)
		}
		// A line plays the song from there, once it plays: a song that
		// loads isn't moved. While lines are chosen to share, it is chosen.
		if s.lyricPick.picking(t.ID) {
			s.pickLine(p, i, text)
		} else if synced && !s.st.Loading {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			p.Cursor(mygostyle.CursorPointer)
			p.OnClick(func() {
				s.tick(feelSelection)
				s.seekLine(line, shift)
			})
		}
	}).Key("lyrics-"+where+"-"+t.ID).
		Style(mygostyle.Grow(1), mygostyle.MinHeight(0))
	if o.stage != nil {
		// Room above the first line and below the last, so that the line sung
		// can sit in the middle of the window even at the song's ends.
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, wh := c.Size()
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		list.Padding(0.38*wh, 0)
	}
	if where == "page" {
		// Clear of the choices at their side (lyricsRail), which leave no room
		// for a scrollbar: the lyrics follow the song, and scroll all the same.
		pad := float32(0)
		if synced && !s.lyricPick.picking(t.ID) {
			pad = max(0, list.LayoutBounds().H/2-size)
		}
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		list.Padding(pad, lyricsRailWidth, pad, 0).Scrollbars(false)
		if following && !s.lyricPick.picking(t.ID) {
			// TODO(mygo 1.0): masks are el.Mask(ui.Mask{Image: ui.LinearGradient{…}}) in 1.0
			list.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: lyricEdges})
		}
		if following {
			bounds := list.LayoutBounds()
			text, roman, meaning := x.line(active, ly.Lines[active].Text)
			layout := lyricPageLayout{active, bounds.W, bounds.H, size, text, roman, meaning}
			// Recenter the same line on resize or when extra lines arrive.
			// A new line already has its own scroll animation above.
			if ls.pageLayout.index == active && ls.pageLayout != layout {
				view.list.ScrollTo(active, mygostyle.Center)
			}
			ls.pageLayout = layout
		}
	}
	// Lyrics the user scrolls, to read back say, stop following the song
	// for a while, and never pull the page they're on.
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	list.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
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
			view.list.ScrollTo(active, mygostyle.Center)
		}
	}
	s.stage.glided = false
}

// How the lines of synced lyrics move: the list glides, and a line grows,
// on a soft spring; colours and blur fade. Lines aside show at
// lyricsAside of their size, and blur by lyricsBlur DIPs a line away.
var (
	lyricEdges   = []ui.GradientStop{{Color: mygostyle.Transparent, At: 0}, {Color: mygostyle.RGB(0, 0, 0), At: 0.15}, {Color: mygostyle.RGB(0, 0, 0), At: 0.85}, {Color: mygostyle.Transparent, At: 1}}
	lyricsSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond}}
	lyricsFade   = ui.Animation{Duration: 400 * time.Millisecond, Ease: ui.EaseInOut, NonMotion: true}
)

const (
	lyricsAside     = 0.96
	lyricsBlur      = 0.6
	sheetLyricsBlur = 1.0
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
	// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(s.lk.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(mygostyle.FontSize(s.lk.bodySize()), mygostyle.TextColor(s.lk.muted), mygostyle.Padding(8, 24))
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
		m.Item(locales.SearchGroupRestore()).OnClick(func() {
			s.separateRecording(t.ID, false)
		})
		m.Separator()
	}
	switch {
	case queued >= 0:
		m.Item(locales.PlayerPlay()).OnClick(func() {
			s.playAt(queued)
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if queued != s.st.Index && m.Item(locales.PanelPlayNext()).Chosen() {
			s.p.PlayNextAt(queued)
			s.notes = append(s.notes, notice(locales.PanelPlaysNext(t.Title)))
		}
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if queued != s.st.Index && m.Item(locales.PanelRemoveFromQueue()).Chosen() {
			s.p.RemoveAt(queued)
		}
	default:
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
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if t.CanStartRadio() && m.Item(locales.PanelStartRadio()).Chosen() {
		s.startRadio(t)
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
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.PanelFindMatch()).OnClick(func() {
			if err := s.svc.Player.ForgetMatch(t.ID); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			} else {
				s.notes = append(s.notes, notice(locales.PanelMatchForgotten()))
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
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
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
